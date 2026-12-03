package collector

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/pcxx/lingua-ops/internal/config"
	"github.com/pcxx/lingua-ops/internal/domain"
	"github.com/pcxx/lingua-ops/internal/sse"
	"github.com/pcxx/lingua-ops/internal/store"
)

func newTestCollector(t *testing.T, svc domain.Service) *Collector {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{
		DataDir:         dir,
		RegistryPath:    filepath.Join(dir, "registry.json"),
		AllowSynthetic:  true,
		MetricsInterval: time.Second,
	}
	st, err := store.New(cfg)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	if _, err := st.UpsertService(svc); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	return New(st, sse.NewHub(), nil, cfg)
}

// TestIncidentMemoryStaysBounded guards the demo incident path: the memory bump is
// applied to a sample that is autoregressive on the previous one, so an absolute
// multiplier compounds every tick. The first version of this code drove a 40MB
// edge gateway to 656% of its quota within minutes, which is worse than no demo
// data at all because it teaches the wrong reading of the chart.
func TestIncidentMemoryStaysBounded(t *testing.T) {
	svc := domain.Service{
		ID: "edge-demo", Name: "edge", Kind: domain.KindEdge,
		Mode: domain.ModeDemo, Port: 443, HealthPath: "/healthz",
	}
	c := newTestCollector(t, svc)

	now := time.Now()
	// Force an incident that lasts for many ticks.
	c.mu.Lock()
	c.incidentSvc = svc.ID
	c.incidentUntil = now.Add(10 * time.Minute)
	c.mu.Unlock()

	res := domain.Resources{CPUCores: 8, MemTotalBytes: 8 << 30}
	scale := c.demoMemScale(res)
	start := time.Now()
	for i := 0; i < 40; i++ {
		rt := c.gather(svc, start.Add(time.Duration(i)*5*time.Second), res, map[string]domain.ProcessMetrics{}, map[string]int{}, scale)
		if rt.Status != domain.StatusDegraded {
			t.Fatalf("tick %d: incident should degrade the service, got %s", i, rt.Status)
		}
		if rt.MemPercent <= 0 || rt.MemPercent > 100 {
			t.Fatalf("tick %d: memory at %.1f%% of quota is not credible", i, rt.MemPercent)
		}
	}
}

// TestMemoryKeepsVaryingAcrossTicks makes sure the demo fleet reports a living
// number instead of a constant: a flat memory series is the fingerprint of the
// autoregressive term collapsing onto its floor.
func TestMemoryKeepsVaryingAcrossTicks(t *testing.T) {
	svc := domain.Service{
		ID: "backend-demo", Name: "api", Kind: domain.KindBackend,
		Mode: domain.ModeDemo, Port: 8080,
	}
	c := newTestCollector(t, svc)

	res := domain.Resources{CPUCores: 8, MemTotalBytes: 16 << 30}
	scale := c.demoMemScale(res)
	seen := map[int64]struct{}{}
	start := time.Now()
	for i := 0; i < 20; i++ {
		rt := c.gather(svc, start.Add(time.Duration(i)*5*time.Second), res, map[string]domain.ProcessMetrics{}, map[string]int{}, scale)
		seen[rt.MemBytes] = struct{}{}
	}
	if len(seen) < 5 {
		t.Fatalf("memory took only %d distinct values over 20 ticks; the series is stuck", len(seen))
	}
}

// TestParseETime covers the three shapes ps etime can take. Observed services get
// their uptime from this parse and nothing else, so a silent failure here means
// every real service reports "运行时长 0".
func TestParseETime(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
	}{
		{"07:31", 7*time.Minute + 31*time.Second},
		{"01:07:31", time.Hour + 7*time.Minute + 31*time.Second},
		{"3-01:07:31", 3*24*time.Hour + time.Hour + 7*time.Minute + 31*time.Second},
		{"100:00", 100 * time.Minute},
	}
	for _, c := range cases {
		got, ok := parseETime(c.in)
		if !ok || got != c.want {
			t.Fatalf("parseETime(%q) = %v,%v want %v", c.in, got, ok, c.want)
		}
	}
	if _, ok := parseETime("garbage"); ok {
		t.Fatal("parseETime should reject non-duration input")
	}
}
