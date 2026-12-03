package metrics

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pcxx/lingua-ops/internal/config"
	"github.com/pcxx/lingua-ops/internal/domain"
)

type cadvisorStub struct {
	mu      sync.Mutex
	fail    bool
	ts      time.Time
	rootCPU uint64
	svcCPU  uint64
}

func (s *cadvisorStub) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1.3/machine", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.fail {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"num_cores":       4,
			"memory_capacity": 8 << 30,
			"filesystems": []map[string]any{{
				"mountpoint": "/", "capacity": 1_000_000_000, "available": 250_000_000,
			}},
		})
	})
	containers := func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.fail {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		ts := s.ts.Format(time.RFC3339Nano)
		root := map[string]any{
			"name": "/",
			"stats": []any{map[string]any{
				"timestamp": ts,
				"cpu":       map[string]any{"usage": map[string]any{"total": s.rootCPU}},
				"memory":    map[string]any{"usage": 1 << 30},
			}},
		}
		svc := map[string]any{
			"name":    "/docker/waiyu-api",
			"aliases": []string{"/waiyu-api"},
			"stats": []any{map[string]any{
				"timestamp": ts,
				"cpu":       map[string]any{"usage": map[string]any{"total": s.svcCPU}},
				"memory":    map[string]any{"usage": 256 << 20, "limit": 512 << 20},
			}},
		}
		_ = json.NewEncoder(w).Encode([]any{root, svc})
	}
	mux.HandleFunc("/api/v1.3/containers/", containers)
	mux.HandleFunc("/api/v1.3/subcontainers/", containers)
	return mux
}

func TestCadvisorCounterDiffAndContainerMapping(t *testing.T) {
	stub := &cadvisorStub{ts: time.Unix(1700000000, 0)}
	srv := httptest.NewServer(stub.handler())
	defer srv.Close()

	p := newCadvisorProvider(config.Config{
		CadvisorURL: srv.URL, CadvisorTimeout: 2 * time.Second,
		CadvisorMatch: map[string]string{"waiyu-api": "waiyu-api"},
	})
	host := &cadvisorHostProvider{p}
	svcProvider := &cadvisorServiceProvider{p}

	ctx := context.Background()
	if err := p.probe(ctx); err != nil {
		t.Fatalf("probe: %v", err)
	}
	p.refresh(ctx)

	res, meta, err := host.Sample(ctx)
	if err != nil {
		t.Fatalf("host sample: %v", err)
	}
	if res.CPUCores != 4 || res.MemTotalBytes != 8<<30 || res.MemUsedBytes != 1<<30 {
		t.Fatalf("host resources = %+v, want 4 cores / 8GiB / 1GiB used", res)
	}
	if res.DiskUsedPercent != 75 {
		t.Fatalf("disk = %.1f, want 75 from the root filesystem", res.DiskUsedPercent)
	}
	if meta.Confidence != ConfidenceEstimated || !strings.Contains(meta.Error, "预热") {
		t.Fatalf("first host read must be a warm-up, got %+v", meta)
	}

	m, err := svcProvider.Sample(ctx, domain.Service{ID: "waiyu-api"})
	if err != nil {
		t.Fatalf("service sample: %v", err)
	}
	if !m.Warming || m.CPU != 0 {
		t.Fatalf("first service read must be a warm-up, got %+v", m)
	}
	if m.MemBytes != 256<<20 || m.MemLimitBytes != 512<<20 {
		t.Fatalf("service memory = %d/%d, want 256MiB/512MiB", m.MemBytes, m.MemLimitBytes)
	}

	stub.mu.Lock()
	stub.ts = stub.ts.Add(2 * time.Second)
	stub.rootCPU = 4_000_000_000 //  4 core-seconds over 2s / 4 cores = 50%
	stub.svcCPU = 2_000_000_000  //  2 core-seconds over 2s = 100% of one core
	stub.mu.Unlock()
	p.refresh(ctx)

	m, err = svcProvider.Sample(ctx, domain.Service{ID: "waiyu-api"})
	if err != nil {
		t.Fatalf("second service sample: %v", err)
	}
	if m.CPU != 100 {
		t.Fatalf("service cpu = %.1f, want 100 from the counter delta", m.CPU)
	}
	res, _, err = host.Sample(ctx)
	if err != nil {
		t.Fatalf("second host sample: %v", err)
	}
	if res.CPUPercent != 50 {
		t.Fatalf("host cpu = %.1f, want 50", res.CPUPercent)
	}
}

func TestCadvisorFailureGoesStaleThenUnavailable(t *testing.T) {
	stub := &cadvisorStub{ts: time.Unix(1700000000, 0)}
	srv := httptest.NewServer(stub.handler())
	defer srv.Close()

	p := newCadvisorProvider(config.Config{CadvisorURL: srv.URL, CadvisorTimeout: time.Second})
	host := &cadvisorHostProvider{p}
	ctx := context.Background()
	p.refresh(ctx)

	stub.mu.Lock()
	stub.fail = true
	stub.mu.Unlock()
	p.refresh(ctx)

	res, meta, err := host.Sample(ctx)
	if err != nil {
		t.Fatalf("one failure should still serve the cached snapshot: %v", err)
	}
	if !meta.Stale || meta.Confidence != ConfidenceStale {
		t.Fatalf("one failure must be stale, got %+v", meta)
	}
	if res.MemTotalBytes != 8<<30 {
		t.Fatalf("cached snapshot lost: %+v", res)
	}

	p.refresh(ctx)
	p.refresh(ctx)
	_, meta, err = host.Sample(ctx)
	if err == nil {
		t.Fatal("three consecutive failures must surface an error")
	}
	if meta.Confidence != ConfidenceNone {
		t.Fatalf("confidence = %q, want none", meta.Confidence)
	}
}
