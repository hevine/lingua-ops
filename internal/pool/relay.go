package pool

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func zeroPrice() map[string]any {
	return map[string]any{"data_collection": "deny", "max_price": map[string]int{"prompt": 0, "completion": 0, "request": 0, "image": 0}, "allow_fallbacks": false}
}
func overseas(c Candidate) bool {
	if c.Modality != "" && c.Modality != "llm" && c.Modality != "omni" {
		return false
	}
	switch c.ProviderID {
	case "openrouter", "google-ai-studio", "groq", "zai-intl":
		return true
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Hostname() == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	for _, suffix := range []string{"cn", "qianwenaiapi.com", "aliyuncs.com", "volces.com", "tencentmaas.com", "bigmodel.cn", "xf-yun.com", "xiaomimimo.com", "qnaigc.com", "localhost", "127.0.0.1"} {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return false
		}
	}
	return true
}
func relayClient() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	raw := os.Getenv("POOL_RELAY_PROXY")
	if raw == "" {
		raw = "http://127.0.0.1:7897"
	}
	if raw == "direct" {
		t.Proxy = nil
	} else {
		t.Proxy = func(*http.Request) (*url.URL, error) { return url.Parse(raw) }
	}
	return &http.Client{Transport: t, Timeout: 10 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

var streamClient = relayClient()

func (a *API) relay(w http.ResponseWriter, r *http.Request) {
	p, ok := a.requireProject(w, r)
	if !ok {
		return
	}
	var in struct {
		LineID string         `json:"lineId"`
		Body   map[string]any `json:"body"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<20)).Decode(&in) != nil || in.Body == nil {
		http.Error(w, "invalid body", 400)
		return
	}
	lines, _, _ := a.mod.DispatchForProject(p, ProfileBalanced, nil, ModalityLLM)
	vision, _, _ := a.mod.DispatchForProject(p, ProfileVision, nil, ModalityLLM)
	lines = append(lines, vision...)
	for _, c := range lines {
		if c.KeyID != in.LineID || c.EgressMode != "via-governance" {
			continue
		}
		body := map[string]any{"model": c.Model, "stream": true}
		for _, k := range []string{"messages", "temperature", "max_tokens", "response_format", "reasoning_effort", "reasoning", "thinking", "enable_thinking", "stream_options"} {
			if v, ok := in.Body[k]; ok {
				body[k] = v
			}
		}
		if c.ProviderPrefs != nil {
			body["provider"] = c.ProviderPrefs
		}
		data, _ := json.Marshal(body)
		req, err := http.NewRequestWithContext(r.Context(), "POST", strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(data))
		if err != nil {
			http.Error(w, "invalid endpoint", 502)
			return
		}
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
		req.Header.Set("Content-Type", "application/json")
		res, err := streamClient.Do(req)
		if err != nil {
			http.Error(w, "proxy-unreachable", 503)
			return
		}
		defer res.Body.Close()
		if res.StatusCode/100 != 2 {
			data, _ := io.ReadAll(io.LimitReader(res.Body, 65536))
			w.WriteHeader(res.StatusCode)
			w.Write(bytes.ReplaceAll(data, []byte(c.APIKey), []byte("***")))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		buf := make([]byte, 16384)
		for {
			n, e := res.Body.Read(buf)
			if n > 0 {
				if _, err = w.Write(buf[:n]); err != nil {
					return
				}
				http.NewResponseController(w).Flush()
			}
			if e != nil {
				return
			}
		}
	}
	http.Error(w, "line unavailable", 403)
}
