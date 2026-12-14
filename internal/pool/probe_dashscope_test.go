package pool

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDashBaseSwap(t *testing.T) {
	cases := map[string]string{
		"https://maas.qianwenaiapi.com/compatible-mode/v1":              "https://maas.qianwenaiapi.com/api/v1",
		"https://ws-x.cn-beijing.maas.aliyuncs.com/compatible-mode/v1/": "https://ws-x.cn-beijing.maas.aliyuncs.com/api/v1",
		"https://dashscope.aliyuncs.com/api/v1":                         "https://dashscope.aliyuncs.com/api/v1",
		"https://dashscope.aliyuncs.com":                                "https://dashscope.aliyuncs.com/api/v1",
	}
	for in, want := range cases {
		got := dashBase(Candidate{BaseURL: in})
		if got != want {
			t.Errorf("dashBase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDashDialectInference(t *testing.T) {
	cases := []struct {
		model, modality, want string
	}{
		{"qwen3-vl-embedding", ModalityEmbedding, dashDialectEmbedVL},
		{"tongyi-embedding-vision-plus", ModalityEmbedding, dashDialectEmbedVL},
		{"qwen3-tts-flash", ModalityTTS, dashDialectTTSQwen3},
		{"qwen-audio-3.1-tts-flash", ModalityTTS, dashDialectTTSAudio},
		{"cosyvoice-v3.5-flash", ModalityTTS, dashDialectTTSAudio},
		{"qwen3-tts-flash-realtime", ModalityTTS, dashDialectRealtime},
		{"fun-music-v1", ModalityTTS, dashDialectMusic},
		{"qwen3-asr-flash-filetrans", ModalityASR, dashDialectASRFile},
		{"fun-asr", ModalityASR, dashDialectASRFile},
		{"qwen3-asr-flash", ModalityASR, dashDialectASRQwen3},
		{"fun-asr-realtime", ModalityASR, dashDialectRealtime},
		{"qwen3-asr-flash-realtime", ModalityASR, dashDialectRealtime},
	}
	for _, tc := range cases {
		c := Candidate{Model: tc.model, Modality: tc.modality}
		if got := dashDialectOf(c); got != tc.want {
			t.Errorf("dialect(%s/%s) = %q, want %q", tc.modality, tc.model, got, tc.want)
		}
	}
	// 显式 dialect 优先
	c := Candidate{Model: "qwen3-tts-flash", Modality: ModalityTTS,
		Params: map[string]any{"dialect": dashDialectTTSAudio}}
	if got := dashDialectOf(c); got != dashDialectTTSAudio {
		t.Errorf("显式 dialect 未生效: %q", got)
	}
	// 未标记 protocol 时不应走原生
	if isDashScopeNative(Candidate{Params: map[string]any{"path": "/x"}}) {
		t.Error("无 protocol=dashscope 不应判定为原生")
	}
	if !isDashScopeNative(Candidate{Params: map[string]any{"protocol": "dashscope"}}) {
		t.Error("protocol=dashscope 应判定为原生")
	}
}

func TestDashProbesHitNativePaths(t *testing.T) {
	var gotPath string
	var gotAsync string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAsync = r.Header.Get("X-DashScope-Async")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		switch {
		case strings.HasSuffix(r.URL.Path, "/SpeechSynthesizer"),
			strings.HasSuffix(r.URL.Path, "/multimodal-generation/generation"),
			strings.HasSuffix(r.URL.Path, "/asr/transcription"),
			strings.HasSuffix(r.URL.Path, "/multimodal-embedding/multimodal-embedding"):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"output":{"audio":{"url":"http://x"}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	base := Candidate{BaseURL: srv.URL + "/compatible-mode/v1", APIKey: "sk-probe",
		Params: map[string]any{"protocol": "dashscope"}}

	// TTS qwen3 → multimodal-generation
	c := base
	c.Model, c.Modality = "qwen3-tts-flash", ModalityTTS
	res := runProbe(c, false, time.Now())
	if !res.OK || !strings.HasSuffix(gotPath, "/multimodal-generation/generation") {
		t.Fatalf("qwen3-tts 路径不对: ok=%v path=%s %s", res.OK, gotPath, res.Summary)
	}

	// TTS cosyvoice → SpeechSynthesizer
	c = base
	c.Model, c.Modality = "cosyvoice-v3.5-flash", ModalityTTS
	res = runProbe(c, false, time.Now())
	if !res.OK || !strings.HasSuffix(gotPath, "/SpeechSynthesizer") {
		t.Fatalf("cosyvoice 路径不对: ok=%v path=%s %s", res.OK, gotPath, res.Summary)
	}

	// ASR filetrans → asr/transcription + async header
	c = base
	c.Model, c.Modality = "fun-asr", ModalityASR
	res = runProbe(c, false, time.Now())
	if !res.OK || !strings.HasSuffix(gotPath, "/asr/transcription") || gotAsync != "enable" {
		t.Fatalf("filetrans 路径/头不对: ok=%v path=%s async=%s %s", res.OK, gotPath, gotAsync, res.Summary)
	}

	// 多模态向量 → multimodal-embedding，input.contents
	c = base
	c.Model, c.Modality = "qwen3-vl-embedding", ModalityEmbedding
	res = runProbe(c, false, time.Now())
	if !res.OK || !strings.HasSuffix(gotPath, "/multimodal-embedding/multimodal-embedding") {
		t.Fatalf("向量路径不对: ok=%v path=%s %s", res.OK, gotPath, res.Summary)
	}
	input, _ := gotBody["input"].(map[string]any)
	if _, ok := input["contents"]; !ok {
		t.Fatalf("向量探针应用 input.contents: %v", gotBody)
	}
}

func TestDashJudge429IsPass(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"code":"Throttling.RateQuota"}`))
	}))
	defer srv.Close()
	c := Candidate{BaseURL: srv.URL + "/compatible-mode/v1", APIKey: "sk-probe",
		Model: "cosyvoice-v3.5-flash", Modality: ModalityTTS,
		Params: map[string]any{"protocol": "dashscope"}}
	res := runProbe(c, false, time.Now())
	if !res.OK || !strings.Contains(res.Summary, "429") {
		t.Fatalf("429 应判为端点有效: ok=%v %s", res.OK, res.Summary)
	}
}

func TestCandidateOfMarksDashScope(t *testing.T) {
	line := Line{ID: "L1", ProviderID: "qwen-ai", Model: "qwen3-vl-embedding",
		Modality: ModalityEmbedding, BaseURL: "https://maas.qianwenaiapi.com/compatible-mode/v1",
		Params: map[string]any{"protocol": "dashscope"}}
	c := candidateOf(line, "sk-x", "openai")
	if c.Protocol != "dashscope" {
		t.Errorf("protocol 应为 dashscope, got %s", c.Protocol)
	}
	if c.NativeBaseURL != "https://maas.qianwenaiapi.com/api/v1" {
		t.Errorf("nativeBaseUrl 不对: %s", c.NativeBaseURL)
	}
	// 普通线路不受影响
	line2 := Line{ID: "L2", BaseURL: "https://x/v1", Params: nil}
	c2 := candidateOf(line2, "sk-x", "openai")
	if c2.Protocol != "openai" || c2.NativeBaseURL != "" {
		t.Errorf("普通线路不应被标记: %+v", c2)
	}
}

func TestDashTTSInvalidVoiceIsPass(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"InvalidParameter","message":"[cosyvoice:]Engine error [418]: Invalid voice, SetVoice failed"}`))
	}))
	defer srv.Close()
	c := Candidate{BaseURL: srv.URL + "/compatible-mode/v1", APIKey: "sk-probe",
		Model: "cosyvoice-v3.5-plus", Modality: ModalityTTS,
		Params: map[string]any{"protocol": "dashscope"}}
	res := runProbe(c, false, time.Now())
	if !res.OK || !strings.Contains(res.Summary, "自定义音色") {
		t.Fatalf("音色错误应判端点有效: ok=%v %s", res.OK, res.Summary)
	}
}

func TestDashJudge400PlatformErrorIsPass(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"request_id":"abc","code":"InvalidParameter","message":"text_prompt must not be empty."}`))
	}))
	defer srv.Close()
	c := Candidate{BaseURL: srv.URL + "/compatible-mode/v1", APIKey: "sk-probe",
		Model: "qwen-audio-3.1-tts-next", Modality: ModalityTTS,
		Params: map[string]any{"protocol": "dashscope"}}
	res := runProbe(c, false, time.Now())
	if !res.OK || !strings.Contains(res.Summary, "业务校验") {
		t.Fatalf("400 平台错误应判端点有效: ok=%v %s", res.OK, res.Summary)
	}
	// 401 仍须失败
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"code":"InvalidApiKey","message":"bad key"}`))
	}))
	defer bad.Close()
	c.BaseURL = bad.URL + "/compatible-mode/v1"
	res = runProbe(c, false, time.Now())
	if res.OK {
		t.Fatalf("401 必须判失败: %s", res.Summary)
	}
}
