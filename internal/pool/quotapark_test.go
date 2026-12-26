package pool

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// 额度停用标记的识别：只摘末尾的额度类【…】，别的括号不动。
func TestRestoreQuotaLabelOnlyStripsQuotaMarker(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
		ok   bool
	}{
		{"人工写的耗尽标记", "qwen4-35b-a3b 【免费额度已耗尽，待续额度/换模型】", "qwen4-35b-a3b", true},
		{"带前缀的耗尽标记", "百炼 qwen3.5-ocr 【免费额度已耗尽，待续额度/换模型】", "百炼 qwen3.5-ocr", true},
		{"治理台自己挂的标记", "qwen4-35b-a3b " + quotaParkMark, "qwen4-35b-a3b", true},
		{"热备线路不动", "qwen3.5-ocr · 热备", "qwen3.5-ocr · 热备", false},
		{"普通标签不动", "GLM-4-Flash", "GLM-4-Flash", false},
		{"非额度的尾部括号不动", "模型 【热备标记】", "模型 【热备标记】", false},
		{"中段的额度括号不动", "模型 【额度说明】 v2", "模型 【额度说明】 v2", false},
	}
	for _, tc := range cases {
		got, ok := restoreQuotaLabel(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: restoreQuotaLabel(%q) = (%q, %v)，want (%q, %v)", tc.name, tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestMarkQuotaParkedIsIdempotent(t *testing.T) {
	once := markQuotaParked("qwen4-35b-a3b")
	if once != "qwen4-35b-a3b "+quotaParkMark {
		t.Fatalf("挂标记结果不对: %q", once)
	}
	if twice := markQuotaParked(once); twice != once {
		t.Fatalf("不该重复挂标记: %q", twice)
	}
	if got := markQuotaParked(""); got != quotaParkMark {
		t.Fatalf("空标签应只留标记: %q", got)
	}
}

// 额度失败挂标记 → 真的出了一次内容就摘掉标记并恢复启用。
func TestQuotaFailureMarksLabelAndSuccessRestores(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{{
		ID: "L1", ProviderID: "qwen-ai", Model: "qwen4-35b-a3b", KeyCipher: Seal(m.key, "sk-1"),
		Priority: 10, Enabled: true, Status: StatusReady, Label: "qwen4-35b-a3b", CreatedAt: now,
	}}

	if err := m.MarkFailure("L1", FailureInfo{Kind: "quota", CooldownMs: 60000, Message: "额度用尽（403）"}); err != nil {
		t.Fatal(err)
	}
	m.mu.RLock()
	label := m.state.Lines[0].Label
	m.mu.RUnlock()
	if _, ok := restoreQuotaLabel(label); !ok {
		t.Fatalf("额度失败后标签应挂上停用标记: %q", label)
	}

	if err := m.MarkSuccess("L1"); err != nil {
		t.Fatal(err)
	}
	m.mu.RLock()
	line := m.state.Lines[0]
	m.mu.RUnlock()
	if line.Label != "qwen4-35b-a3b" {
		t.Fatalf("出过内容后标签应恢复: %q", line.Label)
	}
	if line.Status != StatusReady {
		t.Fatalf("状态应恢复 ready: %s", line.Status)
	}
}

// 停用中的线路一旦真的出了内容，启用状态也要跟着回来（这就是「标签跟着线路走」）。
func TestSuccessReEnablesParkedLine(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{{
		ID: "L1", ProviderID: "qwen-ai", Model: "qwen4-35b-a3b", KeyCipher: Seal(m.key, "sk-1"),
		Priority: 10, Enabled: false, Status: StatusExhausted,
		Label: "qwen4-35b-a3b 【免费额度已耗尽，待续额度/换模型】", CreatedAt: now,
	}}
	if err := m.MarkSuccess("L1"); err != nil {
		t.Fatal(err)
	}
	m.mu.RLock()
	line := m.state.Lines[0]
	m.mu.RUnlock()
	if !line.Enabled {
		t.Fatal("出过内容的线路应恢复启用")
	}
	if line.Label != "qwen4-35b-a3b" {
		t.Fatalf("标签应恢复: %q", line.Label)
	}
}

// 热备线路不许被误拉成主力。
func TestStandbyLineIsNotReEnabled(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{{
		ID: "S1", ProviderID: "qwen-ai", Model: "qwen4-35b-a3b", KeyCipher: Seal(m.key, "sk-1"),
		Priority: 90, Enabled: false, Status: StatusExhausted, Standby: true, StandbyFor: "L1",
		Label: "qwen4-35b-a3b · 热备 【免费额度已耗尽，待续额度/换模型】", CreatedAt: now,
	}}
	if err := m.MarkSuccess("S1"); err != nil {
		t.Fatal(err)
	}
	m.mu.RLock()
	line := m.state.Lines[0]
	m.mu.RUnlock()
	if line.Enabled {
		t.Fatal("热备线路不该被拉成主力")
	}
	if line.Label != "qwen4-35b-a3b · 热备" {
		t.Fatalf("标签仍应恢复: %q", line.Label)
	}
}

// 同桶连坐的兄弟不该被挂上标记：只有真正报过错的那条才挂。
func TestQuotaFailureMarksOnlyTheFailedLine(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	shared := Seal(m.key, "sk-shared")
	m.state.Lines = []Line{
		{ID: "L1", ProviderID: "qwen-ai", Model: "m1", KeyCipher: shared, KeyFingerprint: "fp", Priority: 10, Enabled: true, Status: StatusReady, Label: "m1", CreatedAt: now},
		{ID: "L2", ProviderID: "qwen-ai", Model: "m2", KeyCipher: shared, KeyFingerprint: "fp", Priority: 20, Enabled: true, Status: StatusReady, Label: "m2", CreatedAt: now},
	}
	if err := m.MarkFailure("L1", FailureInfo{Kind: "quota", CooldownMs: 60000, Message: "额度用尽（403）"}); err != nil {
		t.Fatal(err)
	}
	m.mu.RLock()
	l1, l2 := m.state.Lines[0], m.state.Lines[1]
	m.mu.RUnlock()
	if _, ok := restoreQuotaLabel(l1.Label); !ok {
		t.Fatalf("报错的线应挂标记: %q", l1.Label)
	}
	if l2.Label != "m2" {
		t.Fatalf("同桶兄弟不该挂标记: %q", l2.Label)
	}
	if l2.Status != StatusExhausted {
		t.Fatalf("同桶兄弟仍应被带着冷却: %s", l2.Status)
	}
}

// 探针通过 = 上游此刻是通的：停用中的额度停用线一并翻案。
func TestProbeSuccessRestoresParkedLine(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()

	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{{
		ID: "L1", ProviderID: "qwen-ai", Model: "qwen4-35b-a3b", BaseURL: srv.URL,
		Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-1"), Priority: 10, Enabled: false, Status: StatusExhausted,
		Label: "qwen4-35b-a3b 【免费额度已耗尽，待续额度/换模型】", CreatedAt: now,
	}}
	res, err := m.TestLine("L1", false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK {
		t.Fatalf("探针应通过: %+v", res)
	}
	m.mu.RLock()
	line := m.state.Lines[0]
	m.mu.RUnlock()
	if !line.Enabled {
		t.Fatal("探针通过后应恢复启用")
	}
	if line.Label != "qwen4-35b-a3b" {
		t.Fatalf("探针通过后标签应恢复: %q", line.Label)
	}
	if line.Status != StatusReady || line.CooldownUntil != nil {
		t.Fatalf("探针通过后冷却应清除: %s %v", line.Status, line.CooldownUntil)
	}
}
