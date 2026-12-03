// Package metrics is the pluggable telemetry source layer. A HostProvider
// reports the resources of the instance the console runs in (cAdvisor, cgroup
// v2, cgroup v1, or the local macOS commands); a ServiceProvider reports one
// workload. Chain walks the documented priority list and never fabricates a
// number: when nothing works it returns an unavailable provider that carries a
// reason and confidence=none.
package metrics

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/pcxx/lingua-ops/internal/config"
	"github.com/pcxx/lingua-ops/internal/domain"
	"github.com/pcxx/lingua-ops/internal/sysinfo"
)

// Confidence levels attached to every SourceMeta.
const (
	ConfidenceMeasured  = "measured"
	ConfidenceEstimated = "estimated"
	ConfidenceStale     = "stale"
	ConfidenceNone      = "none"
)

// Scopes.
const (
	ScopeHost      = "host"
	ScopeContainer = "container"
	ScopePod       = "pod"
)

// HostProvider samples instance-level resources plus provenance metadata.
type HostProvider interface {
	Name() string
	Sample(ctx context.Context) (domain.Resources, domain.SourceMeta, error)
}

// ServiceProvider samples one workload. The Service passed in may carry a PID
// resolved by the collector; providers that map containers (cAdvisor) ignore it.
type ServiceProvider interface {
	Name() string
	Sample(ctx context.Context, svc domain.Service) (domain.ProcessMetrics, error)
}

// BatchServiceProvider is an optional optimisation: the ps provider can size
// every service with a single fork instead of one per tick.
type BatchServiceProvider interface {
	ServiceProvider
	SampleBatch(ctx context.Context, svcs []domain.Service) (map[string]domain.ProcessMetrics, error)
}

// BackgroundRunner is implemented by providers that need their own sampling
// goroutine (iostat needs a 1s window, cAdvisor must not block the tick).
type BackgroundRunner interface {
	Run(ctx context.Context, every time.Duration)
}

// Set is the resolved provider pair plus a human readable reason, exposed via
// /api/meta so an operator can see why a source was chosen.
type Set struct {
	Host    HostProvider
	Service ServiceProvider
	Reason  string
}

// Chain resolves the provider pair from configuration.
//
// Priority: cadvisor > cgroup v2 > cgroup v1 > host commands > unavailable.
// An explicit APP_METRICS_SOURCE never silently falls back: if the requested
// source is missing the console reports unavailable instead of switching the
// meaning of its numbers behind the operator's back.
func Chain(cfg config.Config) Set {
	src := strings.ToLower(strings.TrimSpace(cfg.MetricsSource))
	if src == "" {
		src = "auto"
	}
	root := cfg.CgroupRoot
	if root == "" {
		root = "/sys/fs/cgroup"
	}

	switch src {
	case "cadvisor":
		if cfg.CadvisorURL == "" {
			return unavailableSet("APP_METRICS_SOURCE=cadvisor 但未配置 APP_CADVISOR_URL")
		}
		p := newCadvisorProvider(cfg)
		return Set{Host: &cadvisorHostProvider{p}, Service: &cadvisorServiceProvider{p}, Reason: "显式指定 cAdvisor: " + p.base}
	case "cgroup":
		if p, ok := cgroupV2IfPresent(root, cfg.DataDir); ok {
			return Set{Host: p, Service: defaultServiceProvider(), Reason: "显式指定 cgroup v2: " + root}
		}
		if p, ok := cgroupV1IfPresent(root, cfg.DataDir); ok {
			return Set{Host: p, Service: defaultServiceProvider(), Reason: "显式指定 cgroup v1: " + root}
		}
		return unavailableSet("APP_METRICS_SOURCE=cgroup 但 " + root + " 下未找到 cgroup v2/v1")
	case "host":
		return Set{Host: sysinfo.New(cfg.DataDir), Service: defaultServiceProvider(), Reason: "显式指定本机命令采集"}
	}

	if cfg.CadvisorURL != "" {
		p := newCadvisorProvider(cfg)
		ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
		err := p.probe(ctx)
		cancel()
		if err == nil {
			return Set{Host: &cadvisorHostProvider{p}, Service: &cadvisorServiceProvider{p}, Reason: "自动探测命中 cAdvisor: " + p.base}
		}
		if p2, ok := cgroupV2IfPresent(root, cfg.DataDir); ok {
			return Set{Host: p2, Service: defaultServiceProvider(), Reason: "cAdvisor 探活失败（" + shortErr(err) + "），降级到 cgroup v2"}
		}
		return Set{Host: sysinfo.New(cfg.DataDir), Service: defaultServiceProvider(), Reason: "cAdvisor 探活失败（" + shortErr(err) + "），降级到本机命令"}
	}
	if p, ok := cgroupV2IfPresent(root, cfg.DataDir); ok {
		return Set{Host: p, Service: defaultServiceProvider(), Reason: "自动探测命中 cgroup v2: " + root}
	}
	if p, ok := cgroupV1IfPresent(root, cfg.DataDir); ok {
		return Set{Host: p, Service: defaultServiceProvider(), Reason: "自动探测命中 cgroup v1: " + root}
	}
	return Set{Host: sysinfo.New(cfg.DataDir), Service: defaultServiceProvider(), Reason: "未发现 cAdvisor/cgroup，使用本机命令采集"}
}

func defaultServiceProvider() ServiceProvider {
	if procAvailable() {
		return newProcfsProvider()
	}
	return &hostServiceProvider{}
}

func cgroupV2IfPresent(root, dataDir string) (*cgroupV2Provider, bool) {
	if !hasCgroupV2(root) {
		return nil, false
	}
	return newCgroupV2Provider(root, dataDir), true
}

func cgroupV1IfPresent(root, dataDir string) (*cgroupV1Provider, bool) {
	if !hasCgroupV1(root) {
		return nil, false
	}
	return newCgroupV1Provider(root, dataDir), true
}

func unavailableSet(reason string) Set {
	return Set{
		Host:    &unavailableHost{reason: reason},
		Service: &unavailableService{reason: reason},
		Reason:  reason,
	}
}

// unavailableHost is the honest terminal state of the chain. It returns the
// zero value with confidence=none and an error, never a plausible 0%/100%.
type unavailableHost struct{ reason string }

func (u *unavailableHost) Name() string { return "unavailable" }

func (u *unavailableHost) Sample(context.Context) (domain.Resources, domain.SourceMeta, error) {
	meta := domain.SourceMeta{
		Kind: "unavailable", Scope: "unknown", Confidence: ConfidenceNone,
		Error: u.reason, SampledAt: time.Now(),
	}
	return domain.Resources{Scope: "unknown"}, meta, errors.New(u.reason)
}

type unavailableService struct{ reason string }

func (u *unavailableService) Name() string { return "unavailable" }

func (u *unavailableService) Sample(context.Context, domain.Service) (domain.ProcessMetrics, error) {
	return domain.ProcessMetrics{Source: "unavailable"}, errors.New(u.reason)
}

func shortErr(err error) string {
	s := err.Error()
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}

// joinNotes builds a single meta error string from per-field problems.
func joinNotes(notes []string) string {
	return strings.Join(notes, "; ")
}

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }
