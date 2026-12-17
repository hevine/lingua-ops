package pool

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIsResponsesAPI(t *testing.T) {
	cases := []struct {
		name   string
		params map[string]any
		want   bool
	}{
		{"无 params", nil, false},
		{"chat 默认", map[string]any{"protocol": "ark"}, false},
		{"api=responses", map[string]any{"api": "responses"}, true},
		{"api=Responses 大小写", map[string]any{"api": "Responses"}, true},
		{"path=/responses", map[string]any{"path": "/responses"}, true},
		{"path=/responses/ 尾斜杠", map[string]any{"path": "/responses/"}, true},
		{"path=/chat/completions", map[string]any{"path": "/chat/completions"}, false},
	}
	for _, tc := range cases {
		got := isResponsesAPI(Candidate{Params: tc.params})
		if got != tc.want {
			t.Errorf("%s: isResponsesAPI=%v want %v", tc.name, got, tc.want)
		}
	}
}

func TestProbeResponsesTranslation(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"output":[{"type":"message","content":[{"type":"output_text","text":"Hello, world!"}]}]}`))
	}))
	defer srv.Close()

	c := Candidate{
		BaseURL: srv.URL, APIKey: "sk-probe", Model: "doubao-seed-translation-250915",
		Modality: ModalityLLM,
		Params:   map[string]any{"api": "responses", "path": "/responses", "protocol": "ark"},
	}
	res := runProbe(c, false, time.Now())
	if !res.OK {
		t.Fatalf("probe 应通过: %+v", res)
	}
	if gotPath != "/responses" {
		t.Errorf("应打 /responses，实际 %s", gotPath)
	}
	if gotAuth != "Bearer sk-probe" {
		t.Errorf("鉴权头不对: %q", gotAuth)
	}
	if gotBody["model"] != "doubao-seed-translation-250915" {
		t.Errorf("model 字段不对: %v", gotBody["model"])
	}
	// input 必须是对象数组，且带 translation_options；纯字符串会被官方 400
	input, ok := gotBody["input"].([]any)
	if !ok || len(input) == 0 {
		t.Fatalf("translation 的 input 应为对象数组: %#v", gotBody["input"])
	}
	first, _ := input[0].(map[string]any)
	content, _ := first["content"].([]any)
	if len(content) == 0 {
		t.Fatalf("content 为空: %#v", first)
	}
	part, _ := content[0].(map[string]any)
	opts, _ := part["translation_options"].(map[string]any)
	if opts["source_language"] != "zh" || opts["target_language"] != "en" {
		t.Errorf("translation_options 缺失或不对: %#v", part["translation_options"])
	}
	if !strings.Contains(res.Summary, "responses 探针通过") || !strings.Contains(res.Summary, "Hello") {
		t.Errorf("summary 应含译文: %q", res.Summary)
	}
}

func TestProbeResponsesGenericAndError(t *testing.T) {
	var gotBody map[string]any
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		if r.URL.Path != "/responses" {
			t.Errorf("路径应 /responses，实际 %s", r.URL.Path)
		}
		w.WriteHeader(status)
		if status == 200 {
			_, _ = w.Write([]byte(`{"output":[]}`))
			return
		}
		_, _ = w.Write([]byte(`{"error":{"code":"InvalidEndpointOrModel.NotFound"}}`))
	}))
	defer srv.Close()

	// 非翻译模型：通用 ping + max_output_tokens
	c := Candidate{BaseURL: srv.URL, APIKey: "k", Model: "smart-router-ep", Modality: ModalityLLM,
		Params: map[string]any{"path": "/responses"}}
	res := runProbe(c, false, time.Now())
	if !res.OK {
		t.Fatalf("通用 responses 探针应通过: %+v", res)
	}
	if gotBody["input"] != "ping" || gotBody["max_output_tokens"] == nil {
		t.Errorf("通用 responses 负载不对: %#v", gotBody)
	}

	// 404 要如实反映失败，不伪装通过
	status = http.StatusNotFound
	res = runProbe(c, false, time.Now())
	if res.OK || !strings.Contains(res.Summary, "HTTP 404") {
		t.Errorf("404 应失败并带状态码: %+v", res)
	}
}
