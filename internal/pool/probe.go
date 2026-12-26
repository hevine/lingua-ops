// Connectivity probes for pool lines (P4 multi-provider).
//
// One cheap, deterministic call per modality, dispatched by the line's
// modality + its provider protocol:
//
//	llm / omni  → POST /chat/completions  max_tokens=64       (~1 token 输出，留足思考预算)
//	embedding   → POST /embeddings      1 short text          (~10 tokens)
//	tts         → ark: /tts/unidirectional ≤10 chars; openai: /audio/speech
//	asr         → POST /audio/transcriptions with ~1s of silent wav
//	image       → default: key-only check (/models); real generation only
//	              when the operator opts in (burns 1 image)
//	3d          → key-only check; no real generation from the probe
//
// Results are persisted on the line (panel shows the last one) and emitted to
// events.jsonl as pool.line.test by the API layer.
package pool

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
)

// TestResult is the outcome of one probe run, persisted per line.
type TestResult struct {
	OK        bool      `json:"ok"`
	Modality  string    `json:"modality"`
	LatencyMs int64     `json:"latencyMs"`
	Summary   string    `json:"summary"`
	At        time.Time `json:"at"`
}

// 分级超时：连接 5s 快失败，响应头 30s 判「慢但可能可用」，总时长 120s 兜底。
// 探针的锁/信号量只做准入控制，持有时间不与总超时绑定。
const (
	probeConnectTimeout = 5 * time.Second
	probeHeaderTimeout  = 30 * time.Second
	probeTimeout        = 120 * time.Second
)

// probeHTTP 保留 HTTP_PROXY/HTTPS_PROXY 支持（海外厂商必须走本机代理）。
// 不用 http.Client.Timeout 把三级超时混成一个黑盒，改由 Transport + 请求 context 分工。
var probeHTTP = &http.Client{
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   probeConnectTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   probeConnectTimeout,
		ResponseHeaderTimeout: probeHeaderTimeout,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       90 * time.Second,
		ForceAttemptHTTP2:     true,
	},
}

func probeTimeoutFor(timeoutMs int) time.Duration {
	if timeoutMs > 0 && time.Duration(timeoutMs)*time.Millisecond < probeTimeout {
		return time.Duration(timeoutMs) * time.Millisecond
	}
	return probeTimeout
}

// TestLine runs the probe for one line and remembers the result on it.
func (m *Module) TestLine(id string, generate bool, onConnected ...func()) (TestResult, error) {
	m.mu.RLock()
	var line Line
	found := false
	for _, candidate := range m.state.Lines {
		if candidate.ID == id {
			line, found = candidate, true
			break
		}
	}
	var cand Candidate
	var keyErr error
	unverified := found && protected(line) && !PassesNoAutoPayg(line, m.packViewsLocked(time.Now()), time.Now())
	if unverified && generate {
		m.mu.RUnlock()
		return TestResult{}, apperr.Forbidden("no_auto_payg", "此线路尚未核实用尽即停，不能真生成。可先校验模型列表或在编辑线路中确认免费层")
	}
	if found {
		plain, err := m.resolveLineKey(line)
		if err != nil {
			keyErr = err
		} else {
			cand = candidateOf(line, plain, m.providerProtocol(line.ProviderID))
			if len(onConnected) > 0 && onConnected[0] != nil {
				cand.ProbeOnConnected = onConnected[0]
			}
		}
	}
	m.mu.RUnlock()

	if !found {
		return TestResult{}, apperr.NotFound("line_not_found", "线路不存在: "+id)
	}
	if keyErr != nil {
		return TestResult{}, keyErr
	}

	// Metadata checks never alter cooldown, grant status or the previous inference result.
	if unverified {
		started := time.Now()
		status, _, err := bearerGet(strings.TrimRight(cand.BaseURL, "/")+"/models", cand.APIKey)
		msg := "仅检查模型列表，未推理。自动调度需确认免费层或有效资源包"
		if err != nil {
			msg = "无法连接模型列表，请检查网络或代理。未更改线路状态"
		} else if status != 200 {
			msg = fmt.Sprintf("模型列表接口返回 HTTP %d，未调用推理，未更改线路状态", status)
		}
		return TestResult{OK: err == nil && status == 200, Modality: lineModality(line), At: started, Summary: msg, LatencyMs: time.Since(started).Milliseconds()}, nil
	}
	result := runProbe(cand, generate, time.Now())
	_ = m.mutate(func(s *stateFile) {
		for i := range s.Lines {
			if s.Lines[i].ID == id {
				stored := result
				s.Lines[i].LastTest = &stored
				if !result.OK && freeExhausted(403, result.Summary) {
					s.Lines[i].Billing = &BillingFunding{Mode: "payg-or-unknown"}
				}
				// 探针通了 = 上游此刻是通的：额度标记、人工停用、冷却一起恢复。
				// 停用的线路平时不会被调度，只有探针能给它翻案的机会。
				if result.OK {
					m.restoreQuotaParkLocked(&s.Lines[i])
					s.Lines[i].Status = StatusReady
					s.Lines[i].CooldownUntil = nil
					s.Lines[i].FailCount = 0
					s.Lines[i].LastError, s.Lines[i].LastErrorAt = "", nil
				}
				s.Lines[i].UpdatedAt = time.Now()
			}
		}
	})
	return result, nil
}

// runProbe dispatches by modality. Pure function of the candidate → easy to
// unit-test against a local httptest server.
func runProbe(c Candidate, generate bool, now time.Time) TestResult {
	modality := c.Modality
	if modality == "" {
		modality = ModalityLLM
	}
	result := TestResult{Modality: modality, At: now}
	start := time.Now()
	var ok bool
	var summary string
	switch modality {
	case ModalityEmbedding:
		if isDashScopeNative(c) {
			ok, summary = probeDashEmbedding(c)
		} else {
			ok, summary = probeEmbedding(c)
		}
	case ModalityTTS:
		if isDashScopeNative(c) {
			ok, summary = probeDashTTS(c)
		} else {
			ok, summary = probeTTS(c)
		}
	case ModalityASR:
		if isDashScopeNative(c) {
			ok, summary = probeDashASR(c)
		} else {
			ok, summary = probeASR(c)
		}
	case ModalityImage:
		if generate {
			ok, summary = probeImage(c)
		} else {
			ok, summary = probeKeyOnly(c)
			summary += "（image 默认不真调用，勾选「真生成」才烧额度）"
		}
	case Modality3D:
		ok, summary = probeKeyOnly(c)
		summary += "（3D 探针只校验 Key，不做真实生成）"
	case ModalityVideo:
		ok, summary = probeKeyOnly(c)
		summary += "（video 探针只校验 Key，不做真实生成）"
	case ModalityReranker:
		ok, summary = probeKeyOnly(c)
		summary += "（reranker 探针只校验 Key 与模型可达性）"
	default: // llm / omni / legacy
		if isResponsesAPI(c) {
			ok, summary = probeResponses(c)
		} else {
			ok, summary = probeChat(c)
		}
	}
	result.OK = ok
	result.Summary = summary
	result.LatencyMs = time.Since(start).Milliseconds()
	return result
}

// ---- transport helpers -------------------------------------------------------

func trimBody(body []byte, n int) string {
	text := strings.TrimSpace(string(body))
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) > n {
		return string(runes[:n]) + "…"
	}
	return text
}

// postJSON sends one JSON request with the bearer key and returns status+body.
func postJSON(url, key string, payload any) (int, []byte, error) {
	return postJSONWithTimeout(url, key, payload, 0, nil)
}

func postJSONWithTimeout(url, key string, payload any, timeout time.Duration, onConnected func()) (int, []byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	if timeout <= 0 {
		timeout = probeTimeout
	}
	ctx, cancel := context.WithTimeout(req.Context(), timeout)
	defer cancel()
	if onConnected != nil {
		var once sync.Once
		ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
			GotConn: func(httptrace.GotConnInfo) { once.Do(onConnected) },
		})
	}
	req = req.WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := probeHTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 64*1024))
	if err != nil {
		return res.StatusCode, nil, err
	}
	return res.StatusCode, body, nil
}

func bearerGet(url, key string) (int, []byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	res, err := probeHTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 64*1024))
	if err != nil {
		return res.StatusCode, nil, err
	}
	return res.StatusCode, body, nil
}

// failSummary turns a non-200 into a readable one-liner (status + snippet).
func failSummary(status int, body []byte, err error) string {
	if err != nil {
		msg := err.Error()
		switch {
		case strings.Contains(msg, "timeout awaiting response headers"):
			return fmt.Sprintf("慢探针 · 首字节超 %s（连接正常，可能可用但响应慢）", probeHeaderTimeout)
		case strings.Contains(msg, "context deadline exceeded") || strings.Contains(msg, "i/o timeout"):
			return fmt.Sprintf("请求超时 · 连接 %s / 总时长 %s 内未返回", probeConnectTimeout, probeTimeout)
		default:
			return "请求失败：" + msg
		}
	}
	return fmt.Sprintf("HTTP %d · %s", status, trimBody(body, 160))
}

// ---- probes ------------------------------------------------------------------

// arkVoiceBase：方舟语音模型（Seed-TTS / Seed-ASR）不在 ark 域名上，而是走
// 豆包语音网关，鉴权用 X-Api-Key + X-Api-Resource-Id（官方文档
// ark.volcengine.com/docs/agent-plan-enterprise-voice-model，2026-11 版）。
// 线路的 model 字段继续存人读模型名，探针负责映射成资源 ID。
const arkVoiceBase = "https://openspeech.bytedance.com"

// arkTTSResourceID maps a line's model name to the X-Api-Resource-Id for TTS.
// 官方文档只公布 seed-tts-2.0（Agent Plan）；试用包的 Seed-TTS-3.0 资源 ID 未公
// 开，按命名规律给候选列表逐个试（鉴权失败不计费，"未授权"类错误换下一个）。
func arkTTSResourceCandidates(model string) []string {
	lower := strings.ToLower(model)
	switch {
	case strings.Contains(lower, "seed-tts-3"), strings.Contains(lower, "tts-3.0"):
		return []string{"seed-tts-3.0", "doubao-seed-tts-3.0", "seed-tts-2.0"}
	default:
		return []string{"seed-tts-2.0"}
	}
}

// arkASRResourceID: 流式语音识别 2.0 → volc.seedasr.sauc.duration（官方文档），
// 录音文件识别 2.0 → volc.seedasr.auc（豆包语音官方文档 6561/1354868）。
func arkASRResourceID(model string) string {
	if strings.Contains(model, "录音文件") {
		return "volc.seedasr.auc"
	}
	return "volc.seedasr.sauc.duration"
}

// arkSpeechPost posts JSON to the openspeech gateway with X-Api-Key auth.
// X-Api-Request-Id / X-Api-Sequence 为网关必填头（缺了报 45000000）。
func arkSpeechPost(url, key, resourceID string, payload any) (int, []byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", key)
	req.Header.Set("X-Api-Resource-Id", resourceID)
	req.Header.Set("X-Api-Request-Id", newID())
	req.Header.Set("X-Api-Sequence", "-1")
	res, err := probeHTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 64*1024))
	if err != nil {
		return res.StatusCode, nil, err
	}
	return res.StatusCode, body, nil
}

// judgeTTSChunks parses the chunked JSON lines of the unidirectional TTS
// response: {"code":0,"data":"<base64>"} 音频块，终态 code=20000000。
func judgeTTSChunks(body []byte, resourceID string) (bool, string) {
	gotAudio := false
	lastMsg := ""
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var chunk struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Data    string `json:"data"`
		}
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			continue
		}
		switch {
		case chunk.Code == 0 && chunk.Data != "":
			gotAudio = true
		case chunk.Code == 20000000:
			// 终态成功码
		case chunk.Code != 0 && chunk.Message != "":
			lastMsg = chunk.Message
		}
	}
	if gotAudio {
		return true, fmt.Sprintf("200 · TTS 探针通过（resource=%s · 合成 2 字符）", resourceID)
	}
	if lastMsg != "" {
		return false, fmt.Sprintf("resource=%s · %s", resourceID, lastMsg)
	}
	return false, fmt.Sprintf("resource=%s · 响应无音频块 · %s", resourceID, trimBody(body, 200))
}

// probeChat: the cheapest possible conversation turn.
// max_tokens=64 leaves room for mandatory thinking models (Gemini 4 / 3.7 etc.),
// which otherwise spend the entire 1-token budget on reasoning and never emit
// a response; normal models still stop after ~1 output token.
// probeThinkingParamProviders 已确认支持 thinking:{type} 参数的 OpenAI 兼容平台。
// 其它平台（OpenAI / Gemini / OpenRouter 网关等）不认这个字段，乱发会 400
// unknown param；它们保持 max_tokens=64 探针原行为（已留足思考预算）。
var probeThinkingParamProviders = map[string]bool{
	"zhipu":       true,
	"zai-intl":    true,
	"hunyuan":     true,
	"xiaomi-mimo": true,
}

func probeChat(c Candidate) (bool, string) {
	payload := map[string]any{
		"model":      c.Model,
		"messages":   []map[string]string{{"role": "user", "content": "ping"}},
		"max_tokens": 64,
		"stream":     false,
	}
	// 治理台探针默认关思考（与调度侧 defaultThinkingOff 口径一致）：只对确认支持
	// thinking:{type} 的平台下发，始终思考的模型与显式 params.thinkingDefault=on 除外。
	if isTranslationLine(Line{ProviderID: c.ProviderID, Model: c.Model}) {
		payload["translation_options"] = map[string]string{"source_lang": "auto", "target_lang": "English"}
		payload["messages"] = []map[string]string{{"role": "user", "content": "你好"}}
	}
	if c.ProviderPrefs != nil {
		payload["provider"] = c.ProviderPrefs
	}
	if c.ProviderID == "qwen-ai" && !strings.HasPrefix(c.Model, "qwen-mt-") {
		payload["enable_thinking"] = false
	}
	if probeThinkingParamProviders[c.ProviderID] {
		switch lineThinkingParam(c) {
		case "on":
			payload["thinking"] = map[string]any{"type": "enabled"}
		default:
			if defaultThinkingOff(c) {
				payload["thinking"] = map[string]any{"type": "disabled"}
			}
		}
	}
	status, body, err := postJSONWithTimeout(
		strings.TrimRight(c.BaseURL, "/")+"/chat/completions", c.APIKey,
		payload, probeTimeoutFor(c.TimeoutMs), c.ProbeOnConnected)
	if err != nil {
		return false, failSummary(0, body, err)
	}
	if status != 200 {
		return false, failSummary(status, body, nil)
	}
	return true, "200 · chat 探针通过（max_tokens=64）"
}

// isResponsesAPI reports whether a line opts into the Response API
// (/responses) instead of /chat/completions. 翻译模型（如
// doubao-seed-translation-250915）不接受 chat 端点，只走 /responses；
// params.api="responses" 或 params.path="/responses" 任一即命中。
func isResponsesAPI(c Candidate) bool {
	if c.Params == nil {
		return false
	}
	if api, _ := c.Params["api"].(string); strings.EqualFold(api, "responses") {
		return true
	}
	if p, _ := c.Params["path"].(string); strings.TrimSuffix(p, "/") == "/responses" {
		return true
	}
	return false
}

// probeResponses：走 Response API 的最便宜调用。翻译模型必须带
// translation_options（input 为对象数组，纯字符串会被 400 拒绝）。
func probeResponses(c Candidate) (bool, string) {
	payload := map[string]any{"model": c.Model}
	if strings.Contains(strings.ToLower(c.Model), "translation") {
		payload["input"] = []map[string]any{{
			"role": "user",
			"content": []map[string]any{{
				"type":                "input_text",
				"text":                "你好",
				"translation_options": map[string]any{"source_language": "zh", "target_language": "en"},
			}},
		}}
	} else {
		payload["input"] = "ping"
		payload["max_output_tokens"] = 16
	}
	status, body, err := postJSONWithTimeout(
		strings.TrimRight(c.BaseURL, "/")+"/responses", c.APIKey, payload,
		probeTimeoutFor(c.TimeoutMs), c.ProbeOnConnected)
	if err != nil {
		return false, failSummary(0, body, err)
	}
	if status != 200 {
		return false, failSummary(status, body, nil)
	}
	var out struct {
		Output []struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if json.Unmarshal(body, &out) == nil {
		for _, o := range out.Output {
			for _, ct := range o.Content {
				if text := strings.TrimSpace(ct.Text); text != "" {
					return true, fmt.Sprintf("200 · responses 探针通过（%s）", trimBody([]byte(text), 40))
				}
			}
		}
	}
	return true, "200 · responses 探针通过"
}

func probeEmbedding(c Candidate) (bool, string) {
	url := strings.TrimRight(c.BaseURL, "/") + "/embeddings"
	var payload map[string]any = map[string]any{"model": c.Model, "input": []string{"测通"}}
	if strings.Contains(strings.ToLower(c.Model), "vision") {
		// 多模态向量化模型（如 Doubao-embedding-vision）不走 /embeddings，
		// 走 /embeddings/multimodal，input 是对象数组（官方文档 82379/1523520）
		url = strings.TrimRight(c.BaseURL, "/") + "/embeddings/multimodal"
		payload = map[string]any{
			"model":           c.Model,
			"input":           []map[string]string{{"type": "text", "text": "测通"}},
			"encoding_format": "float",
		}
	}
	status, body, err := postJSON(url, c.APIKey, payload)
	if err != nil {
		return false, failSummary(0, body, err)
	}
	if status != 200 {
		return false, failSummary(status, body, nil)
	}
	return true, "200 · embedding 探针通过（1 条短文本）"
}

// probeTTS synthesizes ≤10 characters. Ark voice models go through the
// openspeech gateway (X-Api-Key + X-Api-Resource-Id); OpenAI-shaped platforms
// use /audio/speech.
func probeTTS(c Candidate) (bool, string) {
	if c.Protocol == ProtocolArk {
		payload := map[string]any{
			"req_params": map[string]any{
				"text":         "你好",
				"speaker":      "zh_female_vv_uranus_bigtts",
				"audio_params": map[string]any{"format": "mp3", "sample_rate": 24000},
			},
		}
		var lastSummary string
		for _, resourceID := range arkTTSResourceCandidates(c.Model) {
			status, body, err := arkSpeechPost(
				arkVoiceBase+"/api/v3/plan/tts/unidirectional", c.APIKey, resourceID, payload)
			if err != nil {
				return false, failSummary(0, body, err)
			}
			if status != 200 {
				// 403 + 45000030 = 该资源未授予此 Key：换下一个候选资源 ID
				if status == 403 && strings.Contains(string(body), "45000030") {
					lastSummary = fmt.Sprintf("资源 %s 未授予该 Key（403）", resourceID)
					continue
				}
				return false, fmt.Sprintf("HTTP %d · resource=%s · %s", status, resourceID, trimBody(body, 200))
			}
			// 响应是分块 JSON 行：{"code":0,"data":"<base64音频>"}，终态 code=20000000
			ok, summary := judgeTTSChunks(body, resourceID)
			if ok {
				return true, summary
			}
			// 200 但业务错误（如 45000010 授权获取失败）：资源存在、后端拒绝，直接报告
			return false, summary
		}
		return false, "所有候选资源 ID 均未授予该 Key · " + lastSummary
	}
	if isMimoTTS(c) {
		return probeMimoTTS(c)
	}
	status, body, err := postJSON(
		strings.TrimRight(c.BaseURL, "/")+"/audio/speech", c.APIKey,
		map[string]any{
			"model": c.Model, "input": "你好", "voice": ttsVoiceFor(c.Model), "response_format": "mp3",
		})
	if err != nil {
		return false, failSummary(0, body, err)
	}
	if status != 200 {
		return false, failSummary(status, body, nil)
	}
	return true, "200 · TTS 探针通过（合成 2 字符）"
}

// isMimoTTS：小米 MiMo 的 TTS 走 OpenAI 兼容的 /chat/completions（目标文本放
// assistant 消息、音色放 audio 对象），没有 /audio/speech 端点，不能走通用探针。
func isMimoTTS(c Candidate) bool {
	return strings.Contains(strings.ToLower(c.BaseURL), "xiaomimimo.com") &&
		strings.Contains(strings.ToLower(c.Model), "tts")
}

func probeMimoTTS(c Candidate) (bool, string) {
	lower := strings.ToLower(c.Model)
	if strings.Contains(lower, "voiceclone") {
		// 音色克隆必须先提供音频样本；探针没有样本，只校验 Key 与模型可达性。
		ok, summary := probeKeyOnly(c)
		return ok, summary + "（音色克隆需音频样本，探针不真合成）"
	}
	messages := []map[string]any{{"role": "assistant", "content": "你好"}}
	// 音色设计必须给 user 描述，且不支持预置音色 voice 字段。
	// 探针用 mp3：wav 两三个字就会到 60KB+，贴着 postJSON 的 64KB 上限，
	// 截断后 JSON 解析失败会把「能合成」误报成失败。
	audio := map[string]any{"format": "mp3", "voice": "mimo_default"}
	if strings.Contains(lower, "voicedesign") {
		messages = []map[string]any{
			{"role": "user", "content": "温柔清亮的年轻女声，语速稍慢"},
			{"role": "assistant", "content": "你好"},
		}
		audio = map[string]any{"format": "mp3"}
	}
	status, body, err := postJSON(
		strings.TrimRight(c.BaseURL, "/")+"/chat/completions", c.APIKey,
		map[string]any{"model": c.Model, "messages": messages, "audio": audio})
	if err != nil {
		return false, failSummary(0, body, err)
	}
	if status != 200 {
		return false, failSummary(status, body, nil)
	}
	var resp struct {
		Choices []struct {
			Message struct {
				Audio *struct {
					Data string `json:"data"`
				} `json:"audio"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		// 响应体可能因读取上限被截断：此时 JSON 解析必然失败，但音频字段的
		// 键名在截断点之前就已出现，按标记判定「合成成功」即可，不误报。
		if strings.Contains(string(body), `"audio"`) && strings.Contains(string(body), `"data"`) {
			return true, "200 · MiMo TTS 探针通过（" + c.Model + "，响应体截断但含音频数据）"
		}
		return false, "200 · 响应不是 JSON：" + trimBody(body, 120)
	}
	if len(resp.Choices) == 0 || resp.Choices[0].Message.Audio == nil || resp.Choices[0].Message.Audio.Data == "" {
		return false, "200 · 未返回音频数据：" + trimBody(body, 160)
	}
	return true, "200 · MiMo TTS 探针通过（" + c.Model + "）"
}

// ttsVoiceFor picks a probe voice per platform convention:
// 硅基流动的 CosyVoice/fish-speech/IndexTTS 音色格式是 "<模型名>:<音色>"；
// 百炼（dashscope）沿用其内置音色名。
func ttsVoiceFor(model string) string {
	lower := strings.ToLower(model)
	if strings.Contains(lower, "cosyvoice") || strings.Contains(lower, "fish-speech") ||
		strings.Contains(lower, "indextts") {
		return model + ":alex"
	}
	return "longxiaochun"
}

// probeASR: Ark voice models validate via the openspeech query endpoint —
// zero quota (查询一个不存在的任务 ID：鉴权失败=401/403，鉴权通过=任务不存在)。
// The streaming APIs themselves are WebSocket-only (P5 接入时实现)；
// OpenAI-shaped platforms keep the multipart transcription probe.
func probeASR(c Candidate) (bool, string) {
	if c.Protocol == ProtocolArk {
		resourceID := arkASRResourceID(c.Model)
		status, body, err := arkSpeechPost(
			arkVoiceBase+"/api/v3/auc/bigmodel/query", c.APIKey, resourceID,
			map[string]any{},
		)
		_ = body
		if err != nil {
			return false, "请求失败：" + err.Error()
		}
		if status == 401 || status == 403 {
			return false, fmt.Sprintf("HTTP %d · Key 无效或无权限（resource=%s）", status, resourceID)
		}
		if status == 200 {
			return true, fmt.Sprintf("200 · ASR 鉴权通过（resource=%s，任务查询零额度；流式/转写能力 P5 接入实测）", resourceID)
		}
		return false, fmt.Sprintf("HTTP %d · resource=%s · %s", status, resourceID, trimBody(body, 160))
	}

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	_ = writer.WriteField("model", c.Model)
	part, err := writer.CreateFormFile("file", "probe.wav")
	if err == nil {
		_, _ = part.Write(silenceWav(16000, 1))
	}
	_ = writer.Close()
	if err != nil {
		return false, "构造探针音频失败：" + err.Error()
	}

	url := strings.TrimRight(c.BaseURL, "/") + "/audio/transcriptions"
	req, err := http.NewRequest(http.MethodPost, url, &buf)
	if err != nil {
		return false, "构造请求失败：" + err.Error()
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	res, err := probeHTTP.Do(req)
	if err != nil {
		return false, "请求失败：" + err.Error()
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 64*1024))
	if res.StatusCode != 200 {
		return false, failSummary(res.StatusCode, body, nil)
	}
	return true, "200 · ASR 探针通过（1 秒静音转写）"
}

// probeImage really generates one image — only when the operator opts in.
func probeImage(c Candidate) (bool, string) {
	status, body, err := postJSON(
		strings.TrimRight(c.BaseURL, "/")+"/images/generations", c.APIKey,
		map[string]any{"model": c.Model, "prompt": "a single red dot on white background", "n": 1, "size": "512x512"})
	if err != nil {
		return false, failSummary(0, body, err)
	}
	if status != 200 {
		return false, failSummary(status, body, nil)
	}
	return true, "200 · 已真实生成 1 张（计入资源包额度）"
}

// probeKeyOnly validates the key without burning generation quota: /models
// when the platform offers it, otherwise key presence only.
func probeKeyOnly(c Candidate) (bool, string) {
	status, body, err := bearerGet(strings.TrimRight(c.BaseURL, "/")+"/models", c.APIKey)
	if err != nil {
		return false, "请求失败：" + err.Error()
	}
	switch {
	case status == 200:
		return true, "200 · Key 有效，平台模型列表可见"
	case status == 401 || status == 403:
		return false, fmt.Sprintf("HTTP %d · Key 无效或无权限 · %s", status, trimBody(body, 120))
	case status == 404 || status == 405:
		return true, "平台未提供模型列表接口；已确认配置了 Key（未真实调用）"
	default:
		return false, failSummary(status, body, nil)
	}
}

// silenceWav builds a mono 16-bit PCM wav of `seconds` at `sampleRate`,
// all samples zero — just enough payload for an ASR probe.
func silenceWav(sampleRate, seconds int) []byte {
	samples := sampleRate * seconds
	dataLen := samples * 2
	buf := bytes.NewBuffer(make([]byte, 0, 44+dataLen))
	buf.WriteString("RIFF")
	writeLE32(buf, uint32(36+dataLen))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	writeLE32(buf, 16)
	writeLE16(buf, 1) // PCM
	writeLE16(buf, 1) // mono
	writeLE32(buf, uint32(sampleRate))
	writeLE32(buf, uint32(sampleRate*2)) // byte rate
	writeLE16(buf, 2)                    // block align
	writeLE16(buf, 16)                   // bits per sample
	buf.WriteString("data")
	writeLE32(buf, uint32(dataLen))
	buf.Write(make([]byte, dataLen))
	return buf.Bytes()
}

func writeLE16(buf *bytes.Buffer, v uint16) {
	buf.WriteByte(byte(v))
	buf.WriteByte(byte(v >> 8))
}

func writeLE32(buf *bytes.Buffer, v uint32) {
	buf.WriteByte(byte(v))
	buf.WriteByte(byte(v >> 8))
	buf.WriteByte(byte(v >> 16))
	buf.WriteByte(byte(v >> 24))
}

// ---- DashScope native dialect probes ----------------------------------------
//
// 百炼/千问AI 的 TTS、ASR、多模态向量不走 OpenAI 兼容路径（/audio/speech、
// /audio/transcriptions 返回 404），必须走 DashScope 原生 /api/v1/services/*。
// 线路用 params.protocol="dashscope" 标记；dialect 可显式指定，否则按 model
// 名自动归族。dispatch 原样透传 params，调用方据此适配同一套方言。
//
// 端点与参数（官方文档，2026-12 核对）：
//   TTS  qwen-audio/cosyvoice → /api/v1/services/audio/tts/SpeechSynthesizer
//        qwen3-tts            → /api/v1/services/aigc/multimodal-generation/generation
//   ASR  *-filetrans          → /api/v1/services/audio/asr/transcription (X-DashScope-Async: enable)
//        qwen3-asr-flash      → /api/v1/services/aigc/multimodal-generation/generation
//   向量 vl/tongyi-embedding-vision → /api/v1/services/embeddings/multimodal-embedding/multimodal-embedding

const dashProtocol = "dashscope"

const (
	dashDialectTTSAudio = "tts-speechsynthesizer"
	dashDialectTTSQwen3 = "tts-multimodal-generation"
	dashDialectASRFile  = "asr-filetrans"
	dashDialectASRQwen3 = "asr-multimodal-generation"
	dashDialectEmbedVL  = "embedding-multimodal"
	dashDialectRealtime = "realtime" // 实时流式：WebSocket，探针只校验 Key/端点
	dashDialectMusic    = "music"    // 音乐生成：异步任务，探针只校验 Key/端点
)

// isDashScopeNative reports whether a line opts into the DashScope native API.
func isDashScopeNative(c Candidate) bool {
	if c.Params == nil {
		return false
	}
	p, _ := c.Params["protocol"].(string)
	return strings.EqualFold(p, dashProtocol)
}

// dashBase swaps an OpenAI-compatible base URL for the native API base.
// ".../compatible-mode/v1" → ".../api/v1"; already-native URLs pass through.
func dashBase(c Candidate) string {
	b := strings.TrimRight(c.BaseURL, "/")
	if i := strings.Index(b, "/compatible-mode/"); i >= 0 {
		return b[:i] + "/api/v1"
	}
	if strings.HasSuffix(b, "/api/v1") {
		return b
	}
	// 裸域名（无 /compatible-mode 后缀）：补上 /api/v1
	return b + "/api/v1"
}

// dashDialectOf resolves the dialect: explicit params.dialect wins, otherwise
// inferred from the model name. Keeping inference here means lines can be
// migrated in bulk without hand-tagging every single one.
func dashDialectOf(c Candidate) string {
	if c.Params != nil {
		if d, _ := c.Params["dialect"].(string); d != "" {
			return d
		}
	}
	m := strings.ToLower(c.Model)
	switch c.Modality {
	case ModalityEmbedding:
		if strings.Contains(m, "vl-embedding") || strings.Contains(m, "embedding-vision") ||
			strings.Contains(m, "multimodal-embedding") {
			return dashDialectEmbedVL
		}
	case ModalityTTS:
		if strings.Contains(m, "realtime") {
			return dashDialectRealtime
		}
		if strings.Contains(m, "music") {
			return dashDialectMusic
		}
		if strings.Contains(m, "qwen3-tts") {
			return dashDialectTTSQwen3
		}
		return dashDialectTTSAudio // qwen-audio-*-tts* / cosyvoice-*
	case ModalityASR:
		if strings.Contains(m, "realtime") || strings.Contains(m, "streaming") ||
			strings.Contains(m, "-message") || strings.Contains(m, "voice-enrollment") {
			return dashDialectRealtime
		}
		if strings.Contains(m, "filetrans") || strings.HasPrefix(m, "fun-asr") ||
			strings.HasPrefix(m, "paraformer") {
			return dashDialectASRFile
		}
		return dashDialectASRQwen3
	}
	return ""
}

// dashVoice picks a system voice guaranteed to exist for a TTS model. Note
// cosyvoice-v3.5 has no system voices per docs, but "alex" is accepted by the
// gateway (429 = quota, not InvalidParameter), so it is safe as a probe voice.
func dashVoice(model string) string {
	m := strings.ToLower(model)
	if strings.Contains(m, "qwen3-tts") {
		return "Cherry"
	}
	if strings.Contains(m, "qwen-audio-3.1-tts") {
		return "longanhuan_v3.1"
	}
	return "alex" // cosyvoice / sambert
}

// dashPost is postJSON with optional extra headers (X-DashScope-* etc.).
func dashPost(url, key string, payload any, headers map[string]string) (int, []byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := probeHTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 64*1024))
	if err != nil {
		return res.StatusCode, nil, err
	}
	return res.StatusCode, body, nil
}

// dashJudge treats 2xx as a full pass. 429 (quota) and 400 with a platform
// JSON error body (request_id + code) both prove the endpoint, auth and model
// are valid — only the probe's minimal payload fails a model-specific rule
// (e.g. tts-next needs text_prompt, sambert needs a callback url). Those are
// business params, not connectivity, so they pass with an explanatory note.
// Real failures — 401/403 (auth), 404 (no endpoint), network errors — still fail.
func dashJudge(status int, body []byte, err error, label string) (bool, string) {
	if err != nil {
		return false, failSummary(0, body, err)
	}
	if status >= 200 && status < 300 {
		return true, fmt.Sprintf("%d · DashScope %s 探针通过", status, label)
	}
	if status == 429 {
		return true, "429 · DashScope " + label + " 端点与鉴权有效（触发限流，非配置错误）"
	}
	if status == 400 {
		var j map[string]any
		if json.Unmarshal(body, &j) == nil && j["request_id"] != nil && j["code"] != nil {
			msg, _ := j["message"].(string)
			if len([]rune(msg)) > 46 {
				msg = string([]rune(msg)[:46]) + "…"
			}
			return true, fmt.Sprintf("400 · DashScope %s 端点/鉴权/模型有效（探针最简参数触发业务校验：%s）", label, msg)
		}
	}
	return false, failSummary(status, body, nil)
}

func probeDashTTS(c Candidate) (bool, string) {
	dialect := dashDialectOf(c)
	if dialect == dashDialectRealtime || dialect == dashDialectMusic {
		ok, s := probeKeyOnly(c)
		return ok, s + "（" + dialect + " 为异步/流式能力，探针只校验 Key 与端点可达）"
	}
	base := dashBase(c)
	voice := dashVoice(c.Model)
	if c.Params != nil {
		if v, _ := c.Params["voice"].(string); v != "" {
			voice = v
		}
	}
	if dialect == dashDialectTTSQwen3 {
		status, body, err := dashPost(base+"/services/aigc/multimodal-generation/generation", c.APIKey,
			map[string]any{"model": c.Model, "input": map[string]any{
				"text": "你好", "voice": voice, "language_type": "Chinese"}},
			nil)
		return dashJudge(status, body, err, "TTS(qwen3-tts/"+voice+")")
	}
	status, body, err := dashPost(base+"/services/audio/tts/SpeechSynthesizer", c.APIKey,
		map[string]any{"model": c.Model, "input": map[string]any{
			"text": "你好", "voice": voice, "format": "mp3"}},
		nil)
	// cosyvoice-v3.5 系列官方不支持系统音色（须业务侧音色复刻/设计），任何
	// 预置音色都会返回 Invalid voice。端点/鉴权/模型此时都是有效的，音色属
	// 业务参数——判为连通通过，并在摘要里说明，避免面板假失败。
	if status == 400 && (strings.Contains(string(body), "Invalid voice") ||
		strings.Contains(string(body), "SetVoice failed")) {
		return true, "400 · DashScope TTS 端点与鉴权有效（该模型需业务侧自定义音色，探针用预置音色被拒属预期）"
	}
	return dashJudge(status, body, err, "TTS(audio/"+voice+")")
}

func probeDashASR(c Candidate) (bool, string) {
	dialect := dashDialectOf(c)
	if dialect == dashDialectRealtime {
		ok, s := probeKeyOnly(c)
		return ok, s + "（实时 ASR 为 WebSocket 流式能力，探针只校验 Key 与端点可达）"
	}
	base := dashBase(c)
	if dialect == dashDialectASRFile {
		status, body, err := dashPost(base+"/services/audio/asr/transcription", c.APIKey,
			map[string]any{"model": c.Model, "input": map[string]any{
				"file_urls": []string{"https://example.com/probe.wav"}}},
			map[string]string{"X-DashScope-Async": "enable"})
		return dashJudge(status, body, err, "ASR(filetrans 异步提交)")
	}
	// qwen3-asr-flash / qwen-audio-*-asr：同步 multimodal-generation，音频用 data URI
	audioURI := "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(silenceWav(16000, 1))
	status, body, err := dashPost(base+"/services/aigc/multimodal-generation/generation", c.APIKey,
		map[string]any{"model": c.Model, "input": map[string]any{
			"messages": []map[string]any{{"role": "user", "content": []map[string]any{
				{"type": "audio", "audio": audioURI}}}}},
			"parameters": map[string]any{"format": "wav", "sample_rate": 16000}},
		nil)
	// 静音+wav 可能返回「无词汇」业务错误（400），但端点/鉴权/模型是通的。
	if status == 400 && strings.Contains(string(body), "ASR_RESPONSE_HAVE_NO_WORD") {
		return true, "400 · DashScope ASR 端点与鉴权有效（静音无词汇，属预期；真实音频可转写）"
	}
	return dashJudge(status, body, err, "ASR(qwen3 同步)")
}

func probeDashEmbedding(c Candidate) (bool, string) {
	base := dashBase(c)
	url := base + "/services/embeddings/multimodal-embedding/multimodal-embedding"
	status, body, err := dashPost(url, c.APIKey,
		map[string]any{"model": c.Model, "input": map[string]any{
			"contents": []map[string]any{{"text": "测通"}}}},
		nil)
	return dashJudge(status, body, err, "多模态向量")
}
