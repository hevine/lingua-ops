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
	status, body, err := postJSON(
		strings.TrimRight(c.BaseURL, "/")+"/embeddings", c.APIKey,
		map[string]any{"model": c.Model, "input": []string{"测通"}})
	if err != nil {
		return false, failSummary(0, body, err)
	}
	if status != 200 {
		return false, failSummary(status, body, nil)
	}
	return true, "200 · embedding 探针通过（1 条短文本）"
}

// probeTTS synthesizes ≤10 characters. Ark uses its unidirectional streaming
// TTS endpoint; OpenAI-shaped platforms use /audio/speech.
func probeTTS(c Candidate) (bool, string) {
	var url string
	var payload map[string]any
	if c.Protocol == ProtocolArk {
		url = strings.TrimRight(c.BaseURL, "/") + "/tts/unidirectional"
		payload = map[string]any{
			"user":  map[string]string{"uid": "lingua-ops-probe"},
			"model": map[string]string{"name": c.Model},
			"req_params": map[string]any{
				"text":    "你好",
				"speaker": "zh_female_tianmeixiaoyuan_moon_bigtts",
				"audio_params": map[string]string{"format": "mp3"},
			},
		}
	} else {
		url = strings.TrimRight(c.BaseURL, "/") + "/audio/speech"
		payload = map[string]any{
			"model": c.Model, "input": "你好", "voice": "longxiaochun", "response_format": "mp3",
		}
	}
	status, body, err := postJSON(url, c.APIKey, payload)
	if err != nil {
		return false, failSummary(0, body, err)
	}
	if status != 200 {
		return false, failSummary(status, body, nil)
	}
	return true, "200 · TTS 探针通过（合成 2 字符）"
}

// probeASR transcribes ~1 second of generated silence (≈1–2s of quota).
func probeASR(c Candidate) (bool, string) {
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
