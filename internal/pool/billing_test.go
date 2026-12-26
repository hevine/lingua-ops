package pool

import (
	"testing"
	"time"
)

func testFreeProof() *BillingFunding {
	return &BillingFunding{Mode: "free-model", Proof: "official-free-list"}
}
func TestFundingBoundary(t *testing.T) {
	n := time.Now()
	l := Line{ProviderID: "p", Model: "m"}
	p := []PackView{{Pack: Pack{ProviderID: "p", Model: "m", Enabled: true, ExpiresAt: n.Add(time.Hour)}, RemainingTokens: 5}}
	if PassesNoAutoPayg(l, nil, n) || !PassesNoAutoPayg(l, p, n) || PassesNoAutoPayg(l, p, n.Add(time.Hour)) {
		t.Fatal("ledger")
	}
	l.Billing = &BillingFunding{Mode: "payg-or-unknown"}
	if PassesNoAutoPayg(l, p, n) {
		t.Fatal("explicit deny")
	}
	l.Billing = &BillingFunding{Mode: "free-tier-only", ConfirmedAt: &n}
	if !PassesNoAutoPayg(l, nil, n) {
		t.Fatal("confirmation")
	}
	m := newTestModule(t)
	l.ID = "a"
	m.state.Lines = []Line{l}
	if err := m.MarkFailure("a", ClassifyFailure(403, "AllocationQuota.FreeTierOnly", n)); err != nil || PassesNoAutoPayg(m.state.Lines[0], nil, n) {
		t.Fatal("exhaustion")
	}
}
func TestSeedreamMeterIsolation(t *testing.T) {
	now := time.Now()
	p := Pack{ID: "img", Model: "doubao-seedream-5", ProviderID: "volcano-ark", Unit: "token", Modality: "image", Enabled: true, InitialTokens: 5000, ExpiresAt: now.Add(time.Hour)}
	l := Line{Model: p.Model, ProviderID: p.ProviderID, Modality: "image"}
	b := funding(l, []PackView{{Pack: p, RemainingTokens: 5000}}, now)
	if b == nil || b.PackUnit != "token" {
		t.Fatal("missing image token evidence")
	}
	record := UsageRecord{Ts: now, OK: true, ProviderID: p.ProviderID, Model: p.Model, CompletionTokens: 300}
	if allocateUsed([]Pack{p}, []UsageRecord{record}, now)[p.ID] != 0 {
		t.Fatal("cross modality")
	}
	record.Kind = "keyframe"
	if allocateUsed([]Pack{p}, []UsageRecord{record}, now)[p.ID] != 300 {
		t.Fatal("missing media debit")
	}
}

func TestTaskSpecificDispatch(t *testing.T) {
	m := newTestModule(t)
	for _, tc := range []struct{ model, mod string }{{"qwen-mt-plus", "llm"}, {"qwen-mt-uni", "llm"}, {"qwen4", "llm"}, {"wan3.0-video", "video"}} {
		m.state.Lines = append(m.state.Lines, Line{ID: tc.model, Model: tc.model, Modality: tc.mod, ProviderID: "qwen-ai", KeyCipher: Seal(m.key, "fixture"), Enabled: true, Status: StatusReady, Billing: testFreeProof()})
	}
	for _, tc := range []struct {
		mt        bool
		mod, want string
	}{{true, "llm", "qwen-mt-plus"}, {false, "llm", "qwen4"}, {false, "video", "wan3.0-video"}} {
		lines, _, _ := m.dispatchGroup(Project{}, ProfileBalanced, nil, tc.mod, tc.mt)
		if len(lines) != 1 || lines[0].Model != tc.want {
			t.Fatal(tc.want, len(lines))
		}
	}
}
