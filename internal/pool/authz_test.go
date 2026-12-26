package pool

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 租约只允许上报当时下发给本项目的线路；跨项目租约直接拒绝。
func TestAuthorizeReport(t *testing.T) {
	m := newTestModule(t)
	m.state.Lines = []Line{
		{ID: "L1", ProviderID: "xiaomi-mimo", Modality: ModalityLLM, Enabled: true, Status: StatusReady},
		{ID: "L2", ProviderID: "xiaomi-mimo", Modality: ModalityLLM, Sandbox: true, Enabled: true, Status: StatusReady},
		{ID: "L3", ProviderID: "xiaomi-mimo", Modality: ModalityLLM, Enabled: true, Status: StatusReady},
	}
	prod := Project{ID: "prod", AllowDispatch: true}
	other := Project{ID: "other", AllowDispatch: true}
	sandbox := Project{ID: "sbx", AllowDispatch: true, Sandbox: true}
	scoped := Project{ID: "scoped", AllowDispatch: true, AllowedLineIDs: []string{"L3"}}

	m.RememberLease("lease-1", "prod", []Candidate{{KeyID: "L1"}})

	cases := []struct {
		name      string
		project   Project
		keyID     string
		leaseID   string
		wantAllow bool
	}{
		{name: "租约内线路", project: prod, keyID: "L1", leaseID: "lease-1", wantAllow: true},
		{name: "租约外线路", project: prod, keyID: "L2", leaseID: "lease-1"},
		{name: "跨项目租约", project: other, keyID: "L1", leaseID: "lease-1"},
		{name: "无租约按可见性放行", project: prod, keyID: "L1", wantAllow: true},
		{name: "无租约沙箱线路拒绝", project: prod, keyID: "L2"},
		{name: "沙箱项目只能报沙箱线路", project: sandbox, keyID: "L2", wantAllow: true},
		{name: "沙箱项目不能报生产线路", project: sandbox, keyID: "L1"},
		{name: "allowlist 外拒绝", project: scoped, keyID: "L1"},
		{name: "allowlist 内放行", project: scoped, keyID: "L3", wantAllow: true},
		{name: "未知线路拒绝", project: prod, keyID: "missing"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := m.AuthorizeReport(tc.project, tc.keyID, tc.leaseID); got != tc.wantAllow {
				t.Fatalf("AuthorizeReport=%v, want %v", got, tc.wantAllow)
			}
		})
	}
}

// 租约过期后回落到可见性判断，保证老客户端与手工排障不被误杀。
func TestAuthorizeReportExpiredLeaseFallsBack(t *testing.T) {
	m := newTestModule(t)
	m.state.Lines = []Line{
		{ID: "L1", ProviderID: "p", Modality: ModalityLLM, Enabled: true, Status: StatusReady},
	}
	prod := Project{ID: "prod", AllowDispatch: true}
	m.leases.put("old-lease", "other", []string{"L1"}, time.Now().Add(-time.Hour))
	if !m.AuthorizeReport(prod, "L1", "old-lease") {
		t.Fatal("过期租约应按项目可见性放行，而不是永久拒绝")
	}
}

// HTTP 层回归：同一个项目，租约里没有的线路不能上报用量/失败。
func TestReportRejectsLineOutsideLease(t *testing.T) {
	m := newTestModule(t)
	_, token, err := m.IssueProject("languageTV")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	m.state.Lines = []Line{
		{ID: "L1", ProviderID: "xiaomi-mimo", Model: "mimo-v2.6-flash", Modality: ModalityLLM,
			Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-1"), KeyFingerprint: "fp-1", Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "L2", ProviderID: "xiaomi-mimo", Model: "mimo-v2.6-pro", Modality: ModalityLLM,
			Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-2"), KeyFingerprint: "fp-2", Priority: 20, Enabled: true, Status: StatusReady, CreatedAt: now},
	}
	api := NewAPI(m, "", nil)

	do := func(method, path, body, auth string) *httptest.ResponseRecorder {
		t.Helper()
		var reader *strings.Reader
		if body == "" {
			reader = strings.NewReader("")
		} else {
			reader = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, path, reader)
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		return rec
	}

	rec := do(http.MethodGet, "/api/pool/dispatch?project=languageTV&exclude=L2", "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("dispatch 期望 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	var dispatchResp struct {
		Data struct {
			LeaseID string `json:"leaseId"`
			Lines   []struct {
				KeyID string `json:"keyId"`
			} `json:"lines"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &dispatchResp); err != nil {
		t.Fatal(err)
	}
	lease := dispatchResp.Data.LeaseID
	if lease == "" || len(dispatchResp.Data.Lines) != 1 || dispatchResp.Data.Lines[0].KeyID != "L1" {
		t.Fatalf("dispatch 结果不符: lease=%q lines=%+v", lease, dispatchResp.Data.Lines)
	}

	usage := func(keyID, leaseID string) *httptest.ResponseRecorder {
		body := `{"keyId":"` + keyID + `","providerId":"xiaomi-mimo","model":"mimo-v2.6-flash","ok":true,"leaseId":"` + leaseID + `"}`
		return do(http.MethodPost, "/api/pool/usage", body, token)
	}
	if rec := usage("L1", lease); rec.Code != http.StatusOK {
		t.Fatalf("租约内上报期望 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	if rec := usage("L2", lease); rec.Code != http.StatusForbidden {
		t.Fatalf("租约外上报期望 403，得到 %d %s", rec.Code, rec.Body.String())
	}

	failure := func(keyID, leaseID string) *httptest.ResponseRecorder {
		body := `{"keyId":"` + keyID + `","model":"mimo-v2.6-pro","status":429,"kind":"rate","cooldownMs":60000,"leaseId":"` + leaseID + `"}`
		return do(http.MethodPost, "/api/pool/failure", body, token)
	}
	if rec := failure("L2", lease); rec.Code != http.StatusForbidden {
		t.Fatalf("租约外失败上报期望 403，得到 %d %s", rec.Code, rec.Body.String())
	}

	// 不带租约的老客户端按可见性兜底：本项目可见的生产线路仍然放行。
	if rec := usage("L2", ""); rec.Code != http.StatusOK {
		t.Fatalf("无租约可见线路期望 200，得到 %d %s", rec.Code, rec.Body.String())
	}
}

// 未知分类必须回到服务端规则；超大冷却要被截断到 24h。
func TestFailureKindNormalizedAndCooldownClamped(t *testing.T) {
	m := newTestModule(t)
	_, token, err := m.IssueProject("languageTV")
	if err != nil {
		t.Fatal(err)
	}
	m.state.Lines = []Line{
		{ID: "L1", ProviderID: "xiaomi-mimo", Model: "mimo-v2.6-flash", Modality: ModalityLLM,
			KeyCipher: Seal(m.key, "sk-1"), Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: time.Now()},
	}
	api := NewAPI(m, "", nil)
	body := `{"keyId":"L1","model":"mimo-v2.6-flash","status":429,"kind":"whatever","cooldownMs":9999999999,"message":"429 rate limit"}`
	req := httptest.NewRequest(http.MethodPost, "/api/pool/failure", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, line := range m.state.Lines {
		if line.ID != "L1" {
			continue
		}
		until := line.CooldownUntil
		if until.After(time.Now().Add(25 * time.Hour)) {
			t.Fatalf("冷却未被截断: %v", until)
		}
		if line.FailCount == 0 {
			t.Fatal("未知 kind 应被服务端重新分类并记账")
		}
	}
}
