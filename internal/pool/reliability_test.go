package pool

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 平台级停用要真正影响调度，而不是只改面板。
func TestDispatchSkipsDisabledProvider(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Providers = []Provider{
		{ID: "on", Enabled: true, KeyCipher: Seal(m.key, "sk-on")},
		{ID: "off", Enabled: false, KeyCipher: Seal(m.key, "sk-off")},
	}
	m.state.Lines = []Line{
		{ID: "L1", ProviderID: "on", Billing: testFreeProof(), Model: "glm-4.5", Modality: ModalityLLM, Priority: 1, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "L2", ProviderID: "off", Billing: testFreeProof(), Model: "glm-4.5", Modality: ModalityLLM, Priority: 2, Enabled: true, Status: StatusReady, CreatedAt: now},
	}
	lines, _, _ := m.DispatchForProject(Project{ID: "p", AllowDispatch: true}, ProfileBalanced, nil, ModalityLLM)
	if len(lines) != 1 || lines[0].KeyID != "L1" {
		t.Fatalf("停用平台线路仍在候选里: %+v", lines)
	}
}

// TTS 的 char 资源包打空后必须停线，不能继续落到上游按量计费。
func TestTTSPackStopsLine(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{{
		ID: "T1", ProviderID: "xiaomi-mimo", Model: "mimo-v2.5-tts", Modality: ModalityTTS,
		Priority: 1, Enabled: true, Status: StatusReady, CreatedAt: now,
	}}
	m.state.Packs = []Pack{{
		ID: "pack-char", ProviderID: "xiaomi-mimo", Model: "mimo-v2.5-tts", Unit: "char",
		InitialTokens: 0, Enabled: true, ExpiresAt: now.AddDate(0, 1, 0), SnapshotAt: now.Add(-time.Hour),
	}}
	lines, stopped, _ := m.DispatchForProject(Project{ID: "p", AllowDispatch: true}, ProfileBalanced, nil, ModalityTTS)
	if len(lines) != 0 {
		t.Fatalf("char 包耗尽仍下发: %+v", lines)
	}
	if len(stopped) != 1 || stopped[0] != "mimo-v2.5-tts" {
		t.Fatalf("stoppedModels 未标记: %v", stopped)
	}
}

// 换平台统一 Key 后，沿用旧 Key 的冷却必须解除。
func TestProviderKeyRotationClearsCooldown(t *testing.T) {
	m := newTestModule(t)
	until := time.Now().Add(12 * time.Hour)
	m.state.Providers = []Provider{{ID: "p1", Enabled: true, KeyCipher: Seal(m.key, "sk-old")}}
	m.state.Lines = []Line{{
		ID: "L1", ProviderID: "p1", Model: "glm-4.5", Modality: ModalityLLM,
		Enabled: true, Status: StatusInvalid, CooldownUntil: &until, FailCount: 3, LastError: "401",
	}}
	if err := m.SetProviderKey("p1", "sk-new"); err != nil {
		t.Fatal(err)
	}
	for _, line := range m.state.Lines {
		if line.Status != StatusReady || line.CooldownUntil != nil || line.FailCount != 0 {
			t.Fatalf("换 Key 后冷却未清: %+v", line)
		}
	}
}

// 画像思考策略要变成候选上的显式指令，且只对可开关模型下发 off。
func TestThinkingDirective(t *testing.T) {
	off := withThinking([]Candidate{
		{Model: "glm-4.5-flash"},
		{Model: "glm-4.5-flash", LastError: "reasoning_content 占满 max_tokens"},
	}, ProfileInteractive)
	if off[0].Thinking != "off" {
		t.Fatalf("可开关模型应下发 off，got %q", off[0].Thinking)
	}
	if off[1].Thinking == "off" {
		t.Fatalf("始终思考的模型不能下发 off")
	}
	on := withThinking([]Candidate{{Model: "glm-4.5-pro"}}, ProfileDeep)
	if on[0].Thinking != "on" {
		t.Fatalf("deep 应下发 on，got %q", on[0].Thinking)
	}
	// 治理台默认关思考（2026-12-26 起）：balanced 对可开关模型默认下发 off，deep 再显式开。
	auto := withThinking([]Candidate{{Model: "glm-4.5-flash"}}, ProfileBalanced)
	if auto[0].Thinking != "off" {
		t.Fatalf("balanced 默认应下发 off，got %q", auto[0].Thinking)
	}
}

// 调用方超时重试同一个 reportId，服务端只能记一次账。
func TestUsageReportIdempotent(t *testing.T) {
	m := newTestModule(t)
	_, token, err := m.IssueProject("langutv")
	if err != nil {
		t.Fatal(err)
	}
	m.state.Lines = []Line{{
		ID: "L1", ProviderID: "p", Model: "glm-4.5", Modality: ModalityLLM,
		KeyCipher: Seal(m.key, "sk-1"), Priority: 1, Enabled: true, Status: StatusReady, CreatedAt: time.Now(),
	}}
	api := NewAPI(m, "", nil)
	body := `{"keyId":"L1","providerId":"p","model":"glm-4.5","promptTokens":10,"completionTokens":5,"ok":true,"reportId":"r-1"}`
	post := func() map[string]any {
		req := httptest.NewRequest(http.MethodPost, "/api/pool/usage", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("期望 200，得到 %d %s", rec.Code, rec.Body.String())
		}
		var out struct {
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out.Data
	}
	if first := post(); first["duplicated"] == true {
		t.Fatal("首次上报不应标记 duplicated")
	}
	if second := post(); second["duplicated"] != true {
		t.Fatalf("重复上报应标记 duplicated: %+v", second)
	}
}
