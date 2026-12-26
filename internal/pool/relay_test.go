package pool

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRelayBoundary(t *testing.T) {
	m := newTestModule(t)
	_, token, err := m.IssueProject("test")
	if err != nil {
		t.Fatal(err)
	}
	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["model"] != "safe:free" || body["models"] != nil || body["stream"] != true || !strings.Contains(string(mustJSON(body["provider"])), "max_price") {
			t.Error("unsafe body")
		}
		if hits == 2 {
			http.Error(w, "limit", 429)
			return
		}
		w.Write([]byte("data: hello\n\n"))
	}))
	defer server.Close()
	old := streamClient
	streamClient = server.Client()
	defer func() { streamClient = old }()
	m.state.Lines = []Line{{ID: "x", BaseURL: server.URL, ProviderID: "openrouter", Model: "safe:free", Enabled: true, Status: StatusReady, KeyCipher: Seal(m.key, "fake")}}
	a := NewAPI(m, "", nil)
	call := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/pool/relay/stream", strings.NewReader(`{"lineId":"x","body":{"model":"paid","models":["paid"],"provider":{}}}`))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		return w
	}
	if w := call(); w.Code != 403 || hits != 0 {
		t.Fatal(w.Code)
	}
	m.state.Lines[0].Billing = testFreeProof()
	if w := call(); w.Code != 200 || w.Body.String() != "data: hello\n\n" {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call(); w.Code != 429 {
		t.Fatal(w.Code)
	}
}
func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }
func TestUnverifiedProbeUsesMetadataOnly(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/models" {
			t.Error("unexpected inference")
		}
		w.Write([]byte("{}"))
	}))
	defer server.Close()
	m := newTestModule(t)
	m.state.Lines = []Line{{ID: "a", Model: "unverified", BaseURL: server.URL, KeyCipher: Seal(m.key, "fixture"), Status: StatusCooling}}
	if r, err := m.TestLine("a", false); err != nil || !r.OK {
		t.Fatal(err)
	}
	if _, err := m.TestLine("a", true); err == nil {
		t.Fatal("unverified generation allowed")
	}
	if m.state.Lines[0].Status != StatusCooling || m.state.Lines[0].LastTest != nil {
		t.Fatal("probe mutated status")
	}
}
