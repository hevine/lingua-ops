// Connectivity probes for pool lines (P4 multi-provider).
//
// One cheap, deterministic call per modality, dispatched by the line's
// modality + its provider protocol:
//
//	llm / omni  → POST /chat/completions  max_tokens=1        (~1 token)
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
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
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

const probeTimeout = 12 * time.Second

var probeHTTP = &http.Client{Timeout: probeTimeout}

// TestLine runs the probe for one line and remembers the result on it.
func (m *Module) TestLine(id string, generate bool) (TestResult, error) {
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
	if found {
		plain, err := m.resolveLineKey(line)
		if err != nil {
			keyErr = err
		} else {
			cand = candidateOf(line, plain, m.providerProtocol(line.ProviderID))
		}
	}
	m.mu.RUnlock()

	if !found {
		return TestResult{}, apperr.NotFound("line_not_found", "线路不存在: "+id)
	}
	if keyErr != nil {
		return TestResult{}, keyErr
	}

	result := runProbe(cand, generate, time.Now())
	_ = m.mutate(func(s *stateFile) {
		for i := range s.Lines {
			if s.Lines[i].ID == id {
				stored := result
				s.Lines[i].LastTest = &stored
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
		ok, summary = probeEmbedding(c)
	case ModalityTTS:
		ok, summary = probeTTS(c)
	case ModalityASR:
		ok, summary = probeASR(c)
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
	case ModalityReranker:
		ok, summary = probeKeyOnly(c)
		summary += "（reranker 探针只校验 Key 与模型可达性）"
	default: // llm / omni / legacy
		ok, summary = probeChat(c)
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
		return "请求失败：" + err.Error()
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
func probeChat(c Candidate) (bool, string) {
	status, body, err := postJSON(
		strings.TrimRight(c.BaseURL, "/")+"/chat/completions", c.APIKey,
		map[string]any{
			"model":      c.Model,
			"messages":   []map[string]string{{"role": "user", "content": "ping"}},
			"max_tokens": 1,
			"stream":     false,
		})
	if err != nil {
		return false, failSummary(0, body, err)
	}
	if status != 200 {
		return false, failSummary(status, body, nil)
	}
	return true, "200 · chat 探针通过（max_tokens=1）"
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
