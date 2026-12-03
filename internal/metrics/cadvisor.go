package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/config"
	"github.com/pcxx/lingua-ops/internal/domain"
)

// cadvisorProvider talks to the cAdvisor JSON API with net/http only. Fetching
// runs in the background: a slow or dead cAdvisor must never delay a tick.
// Failures keep the last good snapshot as `stale` for up to three cycles and
// then switch to unavailable instead of serving frozen numbers forever.
type cadvisorProvider struct {
	base    string
	timeout time.Duration
	match   map[string]string
	client  *http.Client

	fetchMu sync.Mutex
	lastCPU map[string]cpuMark

	mu      sync.RWMutex
	snap    *cadvisorSnapshot
	fails   int
	lastErr string
}

type cpuMark struct {
	usage uint64
	at    time.Time
}

type cadvisorSnapshot struct {
	at         time.Time
	cores      int
	memTotal   int64
	memUsed    int64
	cpuPercent float64
	diskPct    float64
	rootFound  bool
	rootWarm   bool
	containers map[string]domain.ProcessMetrics
}

type cadvisorMachine struct {
	NumCores       int    `json:"num_cores"`
	MemoryCapacity uint64 `json:"memory_capacity"`
	Filesystems    []struct {
		Device     string `json:"device"`
		Capacity   uint64 `json:"capacity"`
		Usage      uint64 `json:"usage"`
		Available  uint64 `json:"available"`
		Mountpoint string `json:"mountpoint"`
	} `json:"filesystems"`
}

type cadvisorContainer struct {
	Name    string            `json:"name"`
	Aliases []string          `json:"aliases"`
	Labels  map[string]string `json:"labels"`
	Stats   []cadvisorStat    `json:"stats"`
}

type cadvisorStat struct {
	Timestamp time.Time `json:"timestamp"`
	CPU       struct {
		Usage struct {
			Total uint64 `json:"total"`
		} `json:"usage"`
	} `json:"cpu"`
	Memory struct {
		Usage      uint64 `json:"usage"`
		WorkingSet uint64 `json:"working_set"`
		Limit      uint64 `json:"limit"`
	} `json:"memory"`
}

func newCadvisorProvider(cfg config.Config) *cadvisorProvider {
	timeout := cfg.CadvisorTimeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	return &cadvisorProvider{
		base:    strings.TrimRight(cfg.CadvisorURL, "/"),
		timeout: timeout,
		match:   cfg.CadvisorMatch,
		client:  &http.Client{Timeout: timeout},
		lastCPU: map[string]cpuMark{},
	}
}

func (p *cadvisorProvider) Name() string { return "cadvisor" }

// cadvisorHostProvider adapts the shared client to the HostProvider interface.
type cadvisorHostProvider struct{ *cadvisorProvider }

func (h *cadvisorHostProvider) Name() string { return "cadvisor" }

func (h *cadvisorHostProvider) Sample(ctx context.Context) (domain.Resources, domain.SourceMeta, error) {
	return h.cadvisorProvider.sampleHost(ctx)
}

func (h *cadvisorHostProvider) Run(ctx context.Context, every time.Duration) {
	h.cadvisorProvider.Run(ctx, every)
}

// Prime performs the first fetch synchronously. The collector calls it before
// backfilling so the demo memory budget is computed from a real snapshot.
func (h *cadvisorHostProvider) Prime(ctx context.Context) {
	h.cadvisorProvider.refresh(ctx)
}

// cadvisorServiceProvider adapts the same cached snapshot to per-service reads.
type cadvisorServiceProvider struct{ *cadvisorProvider }

func (s *cadvisorServiceProvider) Name() string { return "cadvisor" }

func (s *cadvisorServiceProvider) Sample(ctx context.Context, svc domain.Service) (domain.ProcessMetrics, error) {
	return s.cadvisorProvider.sampleService(ctx, svc)
}

// probe checks that the API answers before auto-selecting it.
func (p *cadvisorProvider) probe(ctx context.Context) error {
	var machine cadvisorMachine
	return p.getJSON(ctx, "/api/v1.3/machine", &machine)
}

// Run refreshes the container snapshot in the background. The first fetch is
// done by Prime so the collector can order it before the backfill.
func (p *cadvisorProvider) Run(ctx context.Context, every time.Duration) {
	if every <= 0 {
		every = 5 * time.Second
	}
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.refresh(ctx)
		}
	}
}

func (p *cadvisorProvider) refresh(ctx context.Context) {
	err := p.fetch(ctx)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err == nil {
		p.fails = 0
		p.lastErr = ""
		return
	}
	p.fails++
	p.lastErr = err.Error()
}

func (p *cadvisorProvider) fetch(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	var machine cadvisorMachine
	if err := p.getJSON(ctx, "/api/v1.3/machine", &machine); err != nil {
		return fmt.Errorf("cAdvisor machine: %w", err)
	}
	var containers []cadvisorContainer
	if err := p.getJSON(ctx, "/api/v1.3/containers/", &containers); err != nil {
		// Older builds only expose subcontainers.
		if err2 := p.getJSON(ctx, "/api/v1.3/subcontainers/", &containers); err2 != nil {
			return fmt.Errorf("cAdvisor containers: %w", err)
		}
	}

	p.fetchMu.Lock()
	defer p.fetchMu.Unlock()

	now := time.Now()
	cores := machine.NumCores
	if cores <= 0 {
		cores = runtime.NumCPU()
	}
	snap := &cadvisorSnapshot{
		at: now, cores: cores, memTotal: int64(machine.MemoryCapacity),
		containers: make(map[string]domain.ProcessMetrics),
	}

	for _, c := range containers {
		stat, ok := latestStat(c)
		if !ok {
			continue
		}
		mem := stat.Memory.Usage
		if mem == 0 {
			mem = stat.Memory.WorkingSet
		}
		m := domain.ProcessMetrics{MemBytes: int64(mem), Source: "cadvisor"}
		if stat.Memory.Limit > 0 {
			m.MemLimitBytes = int64(stat.Memory.Limit)
		}

		// Use the stat timestamp rather than the wall clock of the request: it is
		// the instant the counters were read, and it keeps the delta correct when
		// cAdvisor returns a slightly old sample.
		at := stat.Timestamp
		if at.IsZero() {
			at = now
		}
		key := containerKey(c)
		usage := stat.CPU.Usage.Total
		prev, seen := p.lastCPU[key]
		if !seen || usage < prev.usage || !at.After(prev.at) {
			m.Warming = true
		} else {
			wall := at.Sub(prev.at).Seconds()
			m.CPU = round1(float64(usage-prev.usage) / 1e9 / wall * 100)
		}
		p.lastCPU[key] = cpuMark{usage: usage, at: at}

		for _, alias := range containerKeys(c) {
			snap.containers[alias] = m
		}
		if isRootContainer(c) {
			snap.rootFound = true
			snap.rootWarm = m.Warming
			snap.memUsed = int64(mem)
			// Per-container CPU is "100 == one core"; the overview reports the
			// whole instance, so divide by the core count like every other host
			// provider does.
			snap.cpuPercent = round1(m.CPU / float64(cores))
		}
	}

	for _, fs := range machine.Filesystems {
		if fs.Mountpoint != "/" || fs.Capacity == 0 {
			continue
		}
		var used uint64
		if fs.Available > 0 {
			used = fs.Capacity - fs.Available
		} else {
			used = fs.Usage
		}
		snap.diskPct = round1(float64(used) / float64(fs.Capacity) * 100)
		break
	}

	p.mu.Lock()
	p.snap = snap
	p.mu.Unlock()
	return nil
}

func (p *cadvisorProvider) sampleHost(context.Context) (domain.Resources, domain.SourceMeta, error) {
	p.mu.RLock()
	snap, fails, lastErr := p.snap, p.fails, p.lastErr
	p.mu.RUnlock()

	meta := domain.SourceMeta{Kind: "cadvisor", Scope: ScopeHost, SampledAt: time.Now()}
	if snap == nil {
		meta.Confidence = ConfidenceNone
		meta.Error = "cAdvisor 尚未返回有效快照"
		if lastErr != "" {
			meta.Error += ": " + lastErr
		}
		return domain.Resources{Scope: ScopeHost}, meta, errors.New(meta.Error)
	}

	if fails >= 3 {
		meta.Confidence = ConfidenceNone
		meta.Stale = true
		meta.Error = fmt.Sprintf("cAdvisor 连续 %d 次失败: %s", fails, lastErr)
		return domain.Resources{Scope: ScopeHost}, meta, errors.New(meta.Error)
	}

	res := domain.Resources{
		CPUPercent:      snap.cpuPercent,
		Load1:           loadAvg(),
		MemUsedBytes:    snap.memUsed,
		MemTotalBytes:   snap.memTotal,
		DiskUsedPercent: snap.diskPct,
		CPUCores:        snap.cores,
		Scope:           ScopeHost,
	}
	meta.SampledAt = snap.at
	if fails > 0 {
		meta.Stale = true
		meta.Confidence = ConfidenceStale
		meta.Error = fmt.Sprintf("沿用上一次 cAdvisor 快照: %s", lastErr)
	} else {
		meta.Confidence = ConfidenceMeasured
	}
	if !snap.rootFound {
		meta.Confidence = ConfidenceEstimated
		meta.Error = joinNotes([]string{meta.Error, "cAdvisor 未返回根容器，实例 CPU/内存为 0"})
	} else if snap.rootWarm && meta.Confidence != ConfidenceStale {
		// The first counter read is a baseline, not an idle machine.
		meta.Confidence = ConfidenceEstimated
		meta.Error = joinNotes([]string{meta.Error, "实例 CPU 预热中：需要两次采样"})
	}
	return res, meta, nil
}

func (p *cadvisorProvider) sampleService(_ context.Context, svc domain.Service) (domain.ProcessMetrics, error) {
	p.mu.RLock()
	snap, fails, lastErr := p.snap, p.fails, p.lastErr
	p.mu.RUnlock()

	if snap == nil {
		msg := "cAdvisor 尚未返回有效快照"
		if lastErr != "" {
			msg += ": " + lastErr
		}
		return domain.ProcessMetrics{Source: "cadvisor", Error: msg}, errors.New(msg)
	}
	if fails >= 3 {
		msg := fmt.Sprintf("cAdvisor 连续 %d 次失败: %s", fails, lastErr)
		return domain.ProcessMetrics{Source: "cadvisor", Error: msg}, errors.New(msg)
	}

	wanted := p.containerName(svc)
	m, ok := findContainer(snap.containers, wanted)
	if !ok {
		msg := fmt.Sprintf("cAdvisor 中未找到容器 %q", wanted)
		return domain.ProcessMetrics{Source: "cadvisor", Error: msg}, errors.New(msg)
	}
	m.Source = "cadvisor"
	return m, nil
}

func (p *cadvisorProvider) containerName(svc domain.Service) string {
	if v := p.match[svc.ID]; v != "" {
		return v
	}
	if svc.Container != "" {
		return svc.Container
	}
	return svc.ID
}

func findContainer(index map[string]domain.ProcessMetrics, wanted string) (domain.ProcessMetrics, bool) {
	if wanted == "" {
		return domain.ProcessMetrics{}, false
	}
	candidates := []string{wanted, strings.TrimPrefix(wanted, "/"), "/" + strings.TrimPrefix(wanted, "/")}
	for _, key := range candidates {
		if m, ok := index[key]; ok {
			return m, true
		}
	}
	// Container paths are prefixed by their cgroup hierarchy; accept a full
	// path suffix such as "/docker/<id>" for a configured short name.
	for key, m := range index {
		if strings.HasSuffix(key, "/"+strings.TrimPrefix(wanted, "/")) {
			return m, true
		}
	}
	return domain.ProcessMetrics{}, false
}

func containerKey(c cadvisorContainer) string {
	name := strings.TrimSpace(c.Name)
	if name == "" {
		name = "/"
	}
	return name
}

func containerKeys(c cadvisorContainer) []string {
	keys := map[string]struct{}{}
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" {
			return
		}
		keys[v] = struct{}{}
		keys[strings.TrimPrefix(v, "/")] = struct{}{}
		if base := path.Base(v); base != "." && base != "/" {
			keys[base] = struct{}{}
		}
	}
	add(c.Name)
	for _, a := range c.Aliases {
		add(a)
	}
	for k, v := range c.Labels {
		if k == "name" || k == "io.kubernetes.container.name" || k == "io.kubernetes.pod.name" {
			add(v)
		}
	}
	out := make([]string, 0, len(keys))
	for k := range keys {
		out = append(out, k)
	}
	return out
}

func isRootContainer(c cadvisorContainer) bool {
	return c.Name == "/" || c.Name == ""
}

func latestStat(c cadvisorContainer) (cadvisorStat, bool) {
	if len(c.Stats) == 0 {
		return cadvisorStat{}, false
	}
	best := c.Stats[0]
	for _, s := range c.Stats[1:] {
		if s.Timestamp.After(best.Timestamp) {
			best = s
		}
	}
	return best, true
}

func (p *cadvisorProvider) getJSON(ctx context.Context, path string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.base+path, nil)
	if err != nil {
		return err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		return fmt.Errorf("JSON 解析失败: %w", err)
	}
	return nil
}
