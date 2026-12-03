// Package core is the business layer. Controllers call it; it orchestrates the
// store, the collector, the supervisor and the release pipeline. It never
// touches http.Request/Response, so the same rules apply to SSE and HTTP.
package core

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
	"github.com/pcxx/lingua-ops/internal/collector"
	"github.com/pcxx/lingua-ops/internal/config"
	"github.com/pcxx/lingua-ops/internal/domain"
	"github.com/pcxx/lingua-ops/internal/sse"
	"github.com/pcxx/lingua-ops/internal/store"
	"github.com/pcxx/lingua-ops/internal/supervisor"
)

type Manager struct {
	st  *store.Store
	col *collector.Collector
	sup *supervisor.Manager
	hub *sse.Hub
	cfg config.Config
}

func New(st *store.Store, col *collector.Collector, sup *supervisor.Manager, hub *sse.Hub, cfg config.Config) *Manager {
	return &Manager{st: st, col: col, sup: sup, hub: hub, cfg: cfg}
}

// Detail is the payload of the service drawer.
type Detail struct {
	Service     domain.ServiceView    `json:"service"`
	Metrics     []domain.MetricSample `json:"metrics"`
	Alerts      []domain.Alert        `json:"alerts"`
	Events      []domain.Event        `json:"events"`
	Releases    []domain.Release      `json:"releases"`
	LogsPreview []domain.LogLine      `json:"logsPreview"`
	LogSource   string                `json:"logSource"`
	Impact      []domain.Service      `json:"impact"`
}

func (m *Manager) Services() []domain.ServiceView {
	svcs := m.st.ListServices()
	out := make([]domain.ServiceView, 0, len(svcs))
	for _, svc := range svcs {
		out = append(out, m.view(svc))
	}
	return out
}

func (m *Manager) view(svc domain.Service) domain.ServiceView {
	rt, ok := m.col.Runtime(svc.ID)
	if !ok {
		rt = domain.Runtime{ServiceID: svc.ID, Status: domain.StatusUnknown, Health: domain.Health{State: "unknown"}}
	}
	deps := m.st.Dependents(svc.ID)
	if deps == nil {
		deps = []string{}
	}
	if svc.DependsOn == nil {
		svc.DependsOn = []string{}
	}
	return domain.ServiceView{
		Service:    svc,
		Runtime:    rt,
		Dependents: deps,
	}
}

func (m *Manager) Service(id string) (domain.ServiceView, error) {
	svc, err := m.st.GetService(id)
	if err != nil {
		return domain.ServiceView{}, err
	}
	return m.view(svc), nil
}

func (m *Manager) Detail(id string) (Detail, error) {
	svc, err := m.st.GetService(id)
	if err != nil {
		return Detail{}, err
	}
	view := m.view(svc)

	since := time.Now().Add(-time.Hour)
	metrics := m.st.Samples(id, since)
	if len(metrics) == 0 {
		metrics = []domain.MetricSample{}
	}

	logs, source := m.st.ReadLogs(store.LogQuery{Service: svc, Day: time.Now(), Limit: 60})

	events := []domain.Event{}
	for _, e := range m.st.Events(400) {
		if e.ServiceID == id {
			events = append(events, e)
		}
	}
	if len(events) > 20 {
		events = events[:20]
	}

	impact := []domain.Service{}
	for _, other := range m.st.ListServices() {
		for _, dep := range other.DependsOn {
			if dep == id {
				impact = append(impact, other)
				break
			}
		}
	}
	sort.Slice(impact, func(i, j int) bool { return impact[i].Tier < impact[j].Tier })

	d := Detail{
		Service:     view,
		Metrics:     metrics,
		Alerts:      m.col.AlertsFor(id),
		Events:      events,
		Releases:    m.st.ReleasesFor(id),
		LogsPreview: nonNilLogs(logs),
		LogSource:   source,
		Impact:      impact,
	}
	if d.Alerts == nil {
		d.Alerts = []domain.Alert{}
	}
	if d.Events == nil {
		d.Events = []domain.Event{}
	}
	if d.Releases == nil {
		d.Releases = []domain.Release{}
	}
	if d.Impact == nil {
		d.Impact = []domain.Service{}
	}
	return d, nil
}

func nonNilLogs(l []domain.LogLine) []domain.LogLine {
	if l == nil {
		return []domain.LogLine{}
	}
	return l
}

func (m *Manager) Overview() domain.Overview {
	tick := m.col.Snapshot()
	host, _ := os.Hostname()
	alerts := tick.Alerts
	if alerts == nil {
		alerts = []domain.Alert{}
	}
	return domain.Overview{
		GeneratedAt:   time.Now(),
		Counts:        tick.Counts,
		Resources:     tick.Resources,
		SourceMeta:    tick.SourceMeta,
		ServiceCPU:    tick.ServiceCPU,
		ServiceMem:    tick.ServiceMem,
		Alerts:        alerts,
		Events:        m.st.Events(12),
		ActiveRelease: m.st.ActiveReleaseCount(),
		Uptime:        int64(time.Since(m.col.StartedAt()).Seconds()),
		Host:          host,
	}
}

// SourceMeta reports where the current resource numbers come from.
func (m *Manager) SourceMeta() domain.SourceMeta {
	return m.col.SourceMeta()
}

// MetricsProviders exposes the resolved provider names for /api/meta.
func (m *Manager) MetricsProviders() (string, string) {
	return m.col.Providers()
}

func (m *Manager) Metrics(id string, window time.Duration) ([]domain.MetricSample, error) {
	if _, err := m.st.GetService(id); err != nil {
		return nil, err
	}
	samples := m.st.Samples(id, time.Now().Add(-window))
	if samples == nil {
		samples = []domain.MetricSample{}
	}
	return samples, nil
}

func (m *Manager) Logs(id string, day time.Time, level, search string, limit int) ([]domain.LogLine, string, error) {
	svc, err := m.st.GetService(id)
	if err != nil {
		return nil, "", err
	}
	lines, source := m.st.ReadLogs(store.LogQuery{
		Service: svc, Day: day, Level: strings.ToUpper(level), Search: search, Limit: limit,
	})
	if lines == nil {
		lines = []domain.LogLine{}
	}
	return lines, source, nil
}

func (m *Manager) Events(limit int) []domain.Event {
	evts := m.st.Events(limit)
	if evts == nil {
		return []domain.Event{}
	}
	return evts
}

func (m *Manager) Alerts() []domain.Alert {
	alerts := m.col.AllAlerts()
	out := alerts[:0]
	for _, a := range alerts {
		out = append(out, a)
	}
	if out == nil {
		return []domain.Alert{}
	}
	sort.Slice(out, func(i, j int) bool {
		rank := map[string]int{domain.SeverityCritical: 0, domain.SeverityWarning: 1, domain.SeverityInfo: 2}
		if rank[out[i].Severity] != rank[out[j].Severity] {
			return rank[out[i].Severity] < rank[out[j].Severity]
		}
		return out[i].ServiceName < out[j].ServiceName
	})
	return out
}

func (m *Manager) Graph() domain.Graph {
	svcs := m.st.ListServices()
	g := domain.Graph{Nodes: []domain.GraphNode{}, Edges: []domain.GraphEdge{}}
	for _, svc := range svcs {
		rt, _ := m.col.Runtime(svc.ID)
		g.Nodes = append(g.Nodes, domain.GraphNode{
			ID: svc.ID, Name: svc.Name, Kind: svc.Kind, Group: svc.Group, Tier: svc.Tier,
			Status: rt.Status, Port: svc.Port, Dependents: len(m.st.Dependents(svc.ID)), Mode: svc.Mode,
		})
		for _, dep := range svc.DependsOn {
			g.Edges = append(g.Edges, domain.GraphEdge{From: svc.ID, To: dep})
		}
	}
	return g
}

// ---- lifecycle actions -----------------------------------------------------

func (m *Manager) Start(id string) (domain.ServiceView, error) {
	svc, err := m.st.GetService(id)
	if err != nil {
		return domain.ServiceView{}, err
	}
	if m.cfg.ReadOnly {
		return domain.ServiceView{}, apperr.Conflict("read_only", "当前为只读模式，已禁用进程操作")
	}
	if rt, ok := m.col.Runtime(id); ok && rt.Status == domain.StatusRunning {
		return m.view(svc), apperr.Conflict("already_running", svc.Name+" 已在运行")
	}

	switch svc.Mode {
	case domain.ModeManaged:
		pid, err := m.sup.Start(svc)
		if err != nil {
			return domain.ServiceView{}, err
		}
		m.recordEvent(svc, "service.start", domain.SeverityInfo,
			fmt.Sprintf("%s 由平台启动，pid=%d", svc.Name, pid), map[string]any{"pid": pid})
	case domain.ModeDemo:
		m.col.SetDemoStatus(id, domain.StatusStarting, nil)
		m.broadcast("service", m.view(svc))
		go func() {
			time.Sleep(1200 * time.Millisecond)
			now := time.Now()
			m.col.SetDemoStatus(id, domain.StatusRunning, &now)
			m.recordEvent(svc, "service.start", domain.SeverityInfo, svc.Name+" 已启动（演示实例）", nil)
			m.broadcast("service", m.view(svc))
		}()
	case domain.ModeObserved:
		return domain.ServiceView{}, apperr.Conflict("observed_mode",
			svc.Name+" 为只观测模式，请在宿主环境启动；平台只负责监控")
	}
	return m.view(svc), nil
}

func (m *Manager) Stop(id string) (domain.ServiceView, error) {
	svc, err := m.st.GetService(id)
	if err != nil {
		return domain.ServiceView{}, err
	}
	if m.cfg.ReadOnly {
		return domain.ServiceView{}, apperr.Conflict("read_only", "当前为只读模式，已禁用进程操作")
	}

	switch svc.Mode {
	case domain.ModeManaged:
		if err := m.sup.Stop(id, 8*time.Second); err != nil {
			return domain.ServiceView{}, err
		}
		m.recordEvent(svc, "service.stop", domain.SeverityInfo, svc.Name+" 已停止", nil)
	case domain.ModeDemo:
		m.col.SetDemoStatus(id, domain.StatusStopping, nil)
		m.broadcast("service", m.view(svc))
		go func() {
			time.Sleep(700 * time.Millisecond)
			m.col.SetDemoStatus(id, domain.StatusStopped, nil)
			m.recordEvent(svc, "service.stop", domain.SeverityInfo, svc.Name+" 已停止（演示实例）", nil)
			m.broadcast("service", m.view(svc))
		}()
	case domain.ModeObserved:
		return domain.ServiceView{}, apperr.Conflict("observed_mode",
			svc.Name+" 为只观测模式，平台不干预其进程")
	}
	return m.view(svc), nil
}

func (m *Manager) Restart(id string) (domain.ServiceView, error) {
	svc, err := m.st.GetService(id)
	if err != nil {
		return domain.ServiceView{}, err
	}
	if m.cfg.ReadOnly {
		return domain.ServiceView{}, apperr.Conflict("read_only", "当前为只读模式，已禁用进程操作")
	}
	switch svc.Mode {
	case domain.ModeManaged:
		if err := m.sup.Stop(id, 8*time.Second); err != nil {
			// Already stopped is acceptable for a restart.
			if e, ok := err.(*apperr.Error); !ok || e.Code != "not_running" {
				return domain.ServiceView{}, err
			}
		}
		pid, err := m.sup.Start(svc)
		if err != nil {
			return domain.ServiceView{}, err
		}
		m.recordEvent(svc, "service.restart", domain.SeverityWarning,
			fmt.Sprintf("%s 已重启，pid=%d", svc.Name, pid), map[string]any{"pid": pid})
	case domain.ModeDemo:
		go func() {
			m.col.SetDemoStatus(id, domain.StatusStopping, nil)
			m.broadcast("service", m.view(svc))
			time.Sleep(700 * time.Millisecond)
			m.col.SetDemoStatus(id, domain.StatusStarting, nil)
			m.broadcast("service", m.view(svc))
			time.Sleep(1200 * time.Millisecond)
			now := time.Now()
			m.col.SetDemoStatus(id, domain.StatusRunning, &now)
			m.recordEvent(svc, "service.restart", domain.SeverityWarning, svc.Name+" 已重启（演示实例）", nil)
			m.broadcast("service", m.view(svc))
		}()
	case domain.ModeObserved:
		return domain.ServiceView{}, apperr.Conflict("observed_mode", svc.Name+" 为只观测模式，平台不干预其进程")
	}
	return m.view(svc), nil
}

func (m *Manager) CreateService(svc domain.Service) (domain.ServiceView, error) {
	if m.cfg.ReadOnly {
		return domain.ServiceView{}, apperr.Conflict("read_only", "当前为只读模式")
	}
	saved, err := m.st.UpsertService(svc)
	if err != nil {
		return domain.ServiceView{}, err
	}
	m.recordEvent(saved, "service.registered", domain.SeverityInfo, saved.Name+" 已登记到服务清单", nil)
	return m.view(saved), nil
}

func (m *Manager) UpdateService(id string, mutate func(*domain.Service)) (domain.ServiceView, error) {
	if m.cfg.ReadOnly {
		return domain.ServiceView{}, apperr.Conflict("read_only", "当前为只读模式")
	}
	updated, err := m.st.PatchService(id, mutate)
	if err != nil {
		return domain.ServiceView{}, err
	}
	m.recordEvent(updated, "service.updated", domain.SeverityInfo, updated.Name+" 配置已更新", nil)
	return m.view(updated), nil
}

func (m *Manager) DeleteService(id string) error {
	if m.cfg.ReadOnly {
		return apperr.Conflict("read_only", "当前为只读模式")
	}
	svc, err := m.st.GetService(id)
	if err != nil {
		return err
	}
	if err := m.st.DeleteService(id); err != nil {
		return err
	}
	m.recordEvent(svc, "service.removed", domain.SeverityWarning, svc.Name+" 已从服务清单移除", nil)
	return nil
}

func (m *Manager) recordEvent(svc domain.Service, typ, severity, message string, meta map[string]any) {
	evt := domain.Event{
		ID:          fmt.Sprintf("evt-%d-%s", time.Now().UnixNano(), svc.ID),
		ServiceID:   svc.ID,
		ServiceName: svc.Name,
		Type:        typ,
		Severity:    severity,
		Message:     message,
		At:          time.Now(),
		Meta:        meta,
	}
	m.st.AppendEvent(evt)
	m.hub.Broadcast(sse.Message{Type: "event", Data: evt})
}

func (m *Manager) broadcast(typ string, data any) {
	m.hub.Broadcast(sse.Message{Type: typ, Data: data})
}
