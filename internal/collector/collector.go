// Package collector is the telemetry loop. Every tick it samples each service
// (real process metrics, HTTP health probe, or the simulator), derives alerts,
// records the point in the store and broadcasts a snapshot over SSE.
package collector

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/domain"
	"github.com/pcxx/lingua-ops/internal/sim"
	"github.com/pcxx/lingua-ops/internal/sse"
	"github.com/pcxx/lingua-ops/internal/store"
	"github.com/pcxx/lingua-ops/internal/supervisor"
	"github.com/pcxx/lingua-ops/internal/sysinfo"
)

type Tick struct {
	At         time.Time            `json:"at"`
	Services   []domain.Runtime     `json:"services"`
	Counts     domain.Counts        `json:"counts"`
	Resources  domain.Resources     `json:"resources"`
	ServiceCPU float64              `json:"serviceCpu"`
	ServiceMem int64                `json:"serviceMem"`
	Alerts     []domain.Alert       `json:"alerts"`
	Sparks     map[string][]float64 `json:"sparks"`
}

type demoState struct {
	status        domain.Status
	startedAt     *time.Time
	degradedUntil time.Time
}

type Collector struct {
	st       *store.Store
	hub      *sse.Hub
	sup      *supervisor.Manager
	sys      *sysinfo.Sampler
	interval time.Duration

	mu       sync.RWMutex
	runtimes map[string]domain.Runtime
	demo     map[string]*demoState
	alerts   map[string][]domain.Alert
	restarts map[string]int
	cpuHigh  map[string]int
	memHigh  map[string]int
	lastTick Tick

	rndMu    sync.Mutex
	rnd      *rand.Rand
	memScale float64

	// discovered caches the pid we resolved for an observed service, so a port
	// lookup runs once per restart instead of once per tick.
	discovered map[string]int

	incidentSvc   string
	incidentUntil time.Time

	startedAt time.Time
	probe     *http.Client
}

func New(st *store.Store, hub *sse.Hub, sup *supervisor.Manager, interval time.Duration) *Collector {
	c := &Collector{
		st:         st,
		hub:        hub,
		sup:        sup,
		sys:        &sysinfo.Sampler{},
		interval:   interval,
		runtimes:   map[string]domain.Runtime{},
		demo:       map[string]*demoState{},
		alerts:     map[string][]domain.Alert{},
		restarts:   map[string]int{},
		cpuHigh:    map[string]int{},
		memHigh:    map[string]int{},
		discovered: map[string]int{},
		rnd:        rand.New(rand.NewSource(time.Now().UnixNano())),
		startedAt:  time.Now(),
		probe:      &http.Client{Timeout: 1500 * time.Millisecond},
	}
	return c
}

func (c *Collector) Run(ctx context.Context) {
	// Host counters are sampled independently: iostat needs a one second window
	// and must never delay the telemetry loop.
	go c.sys.Run(ctx, c.interval)

	c.backfill()
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	c.tick()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.tick()
		}
	}
}

func (c *Collector) StartedAt() time.Time { return c.startedAt }

// resources snapshots the host in domain shape; the sampler refreshes in the
// background so this never blocks the control loop.
func (c *Collector) resources() domain.Resources {
	snap := c.sys.Collect()
	return domain.Resources{
		CPUPercent:      snap.CPUPercent,
		Load1:           snap.Load1,
		MemUsedBytes:    snap.MemUsedBytes,
		MemTotalBytes:   snap.MemTotalBytes,
		DiskUsedPercent: snap.DiskUsedPercent,
		CPUCores:        snap.CPUCores,
	}
}

// demoMemScale keeps the synthetic fleet inside the host's physical memory. It is
// cached after the first computation and shared by backfill and the live loop —
// if backfill skipped it, the history would be written in unscaled units and the
// memory chart would show a thirty-fold cliff at process start.
func (c *Collector) demoMemScale(res domain.Resources) float64 {
	if c.memScale != 0 {
		return c.memScale
	}
	var baseline int64
	for _, svc := range c.st.ListServices() {
		if svc.Mode == domain.ModeDemo {
			baseline += int64(sim.ProfileFor(svc).BaseMemMB * (1 << 20))
		}
	}
	if baseline > 0 && res.MemTotalBytes > 0 {
		// Keep the synthetic fleet at a believable fraction of physical memory. A
		// laptop runs the console, the browser and the demo together, so 55% of RAM
		// made the host read as nearly full and drowned the real signal.
		c.memScale = clampF(float64(res.MemTotalBytes)*0.32/float64(baseline), 0.04, 1.6)
	} else {
		c.memScale = 1
	}
	return c.memScale
}

// backfill primes the ring buffer with one hour of synthetic history for demo
// services that have no samples yet, so the first page load already shows real
// shaped curves instead of an empty chart.
func (c *Collector) backfill() {
	if !c.st.Config().AllowSynthetic {
		return
	}
	now := time.Now()
	scale := c.demoMemScale(c.resources())
	step := 60 * time.Second
	for _, svc := range c.st.ListServices() {
		if svc.Mode != domain.ModeDemo {
			continue
		}
		if existing := c.st.Samples(svc.ID, now.Add(-50*time.Minute)); len(existing) >= 10 {
			continue
		}
		r := rand.New(rand.NewSource(seedUptime(svc.ID) + 7))
		var prev *domain.MetricSample
		for i := 60; i >= 1; i-- {
			ts := now.Add(-time.Duration(i) * step)
			sample := sim.NextSample(svc, prev, ts, r, scale)
			sample.Status = domain.StatusRunning
			c.st.AppendSample(svc.ID, sample)
			cp := sample
			prev = &cp
		}
	}
}

// Snapshot returns the most recent tick without touching any process.
func (c *Collector) Snapshot() Tick {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lastTick
}

func (c *Collector) Runtimes() []domain.Runtime {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]domain.Runtime, 0, len(c.runtimes))
	for _, rt := range c.runtimes {
		out = append(out, rt)
	}
	return out
}

func (c *Collector) Runtime(id string) (domain.Runtime, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	rt, ok := c.runtimes[id]
	return rt, ok
}

// AlertsFor returns the active alerts of one service.
func (c *Collector) AlertsFor(id string) []domain.Alert {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]domain.Alert(nil), c.alerts[id]...)
}

func (c *Collector) AllAlerts() []domain.Alert {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]domain.Alert, 0, len(c.alerts))
	for _, list := range c.alerts {
		out = append(out, list...)
	}
	return out
}

// SetDemoStatus lets the business layer drive the simulated lifecycle.
func (c *Collector) SetDemoStatus(id string, status domain.Status, startedAt *time.Time) {
	c.mu.Lock()
	st, ok := c.demo[id]
	if !ok {
		st = &demoState{}
		c.demo[id] = st
	}
	st.status = status
	if startedAt != nil {
		st.startedAt = startedAt
	}
	if status == domain.StatusDegraded {
		st.degradedUntil = time.Now().Add(45 * time.Second)
	} else if status == domain.StatusRunning {
		st.degradedUntil = time.Time{}
	}
	c.mu.Unlock()
}

// NoteExit records an unexpected exit from a supervised process.
func (c *Collector) NoteExit(svcID string, deliberate bool) {
	c.mu.Lock()
	if !deliberate {
		c.restarts[svcID]++
	}
	c.mu.Unlock()
}

func (c *Collector) tick() {
	services := c.st.ListServices()
	now := time.Now()
	res := c.resources()

	realPids := make(map[string]int)
	for _, svc := range services {
		switch svc.Mode {
		case domain.ModeManaged:
			if pid, ok := c.sup.Running(svc.ID); ok {
				realPids[svc.ID] = pid
			}
		case domain.ModeObserved:
			if pid := c.resolveObserved(svc); pid > 0 {
				realPids[svc.ID] = pid
			}
		}
	}
	psInfo := readPsBatch(realPids)

	scale := c.demoMemScale(res)

	newRuntimes := make(map[string]domain.Runtime, len(services))
	newAlerts := make(map[string][]domain.Alert, len(services))
	statusByID := make(map[string]domain.Status, len(services))

	for _, svc := range services {
		rt := c.gather(svc, now, res, psInfo, realPids, scale)
		newRuntimes[svc.ID] = rt
		statusByID[svc.ID] = rt.Status
	}

	for _, svc := range services {
		rt := newRuntimes[svc.ID]
		newAlerts[svc.ID] = c.evaluate(svc, rt, newRuntimes)
	}

	c.mu.Lock()
	prev := c.runtimes
	c.runtimes = newRuntimes
	c.alerts = newAlerts
	c.mu.Unlock()

	c.emitTransitions(prev, newRuntimes)

	tick := Tick{At: now, Resources: res, Alerts: flatten(newAlerts), Sparks: map[string][]float64{}}
	since := now.Add(-time.Hour)
	for _, svc := range services {
		samples := c.st.Samples(svc.ID, since)
		if len(samples) > 40 {
			samples = samples[len(samples)-40:]
		}
		spark := make([]float64, 0, len(samples))
		for _, s := range samples {
			spark = append(spark, s.CPU)
		}
		tick.Sparks[svc.ID] = spark
	}
	for _, svc := range services {
		rt := newRuntimes[svc.ID]
		tick.Services = append(tick.Services, rt)
		tick.ServiceCPU += rt.CPU
		if rt.Status != domain.StatusStopped {
			tick.ServiceMem += rt.MemBytes
		}
	}
	tick.Counts = countOf(services, newRuntimes)
	tick.ServiceCPU = round1(tick.ServiceCPU)

	c.mu.Lock()
	c.lastTick = tick
	c.mu.Unlock()

	c.hub.Broadcast(sse.Message{Type: "tick", Data: tick})
}

func (c *Collector) gather(svc domain.Service, now time.Time, res domain.Resources, psInfo map[int]procInfo, pids map[string]int, memScale float64) domain.Runtime {
	prevSample, hadPrev := c.st.LatestSample(svc.ID)
	var prev *domain.MetricSample
	if hadPrev {
		prev = &prevSample
	}

	c.rndMu.Lock()
	r := c.rnd
	c.rndMu.Unlock()

	rt := domain.Runtime{
		ServiceID: svc.ID,
		Status:    domain.StatusStopped,
		Health:    domain.Health{State: "unknown", CheckedAt: now},
		UpdatedAt: now,
	}

	switch svc.Mode {
	case domain.ModeManaged, domain.ModeObserved:
		pid := pids[svc.ID]
		rt.DataSource = "process"
		rt.Restarts = c.restarts[svc.ID]
		if pid == 0 {
			// No pid resolved. lsof/ps often cannot see a process owned by another
			// user, or are blocked outright by a sandbox, even when the workload is
			// serving. The HTTP probe is the tie-breaker: a healthy response means
			// the service is up and we must not report it as "stopped" just because
			// we cannot size it.
			if svc.Port > 0 {
				rt.Health = probe(rt, svc)
				if rt.Health.State == "ok" {
					rt.Status = domain.StatusRunning
					rt.DataSource = "probe"
					rt.LastError = "进程指标不可读（PID 未解析，仅端口探活）"
					c.st.AppendSample(svc.ID, domain.MetricSample{T: now.UnixMilli(), Status: rt.Status})
					return rt
				}
			}
			rt.LastError = "进程未运行"
			rt.MemPercent = 0
			return rt
		}
		rt.PID = pid
		rt.Status = domain.StatusRunning
		if info, ok := psInfo[pid]; ok {
			rt.CPU = info.CPU
			rt.MemBytes = info.RSS
			rt.Threads = info.Threads
			if res.MemTotalBytes > 0 {
				rt.MemPercent = round1(float64(info.RSS) / float64(res.MemTotalBytes) * 100)
			}
			if info.HasStart {
				started := info.Started
				rt.StartedAt = &started
			}
		} else {
			// The pid exists but ps returned nothing for it: the process belongs to
			// another user, or the tool is blocked by the environment. Report it as
			// running with a caveat instead of claiming the service is down — the
			// health probe below still tells us whether it actually serves traffic.
			rt.Status = domain.StatusUnknown
			rt.LastError = "进程指标不可读（ps 受限或属主不同）"
		}
		if started, ok := c.sup.StartedAt(svc.ID); ok && svc.Mode == domain.ModeManaged {
			rt.StartedAt = &started
		}
		if rt.StartedAt != nil {
			rt.UptimeSec = int64(now.Sub(*rt.StartedAt).Seconds())
		}
		if svc.Port > 0 {
			rt.Health = probe(rt, svc)
			if rt.Health.State == "fail" && rt.Status == domain.StatusRunning {
				rt.Status = domain.StatusDegraded
			}
			// A passing probe outranks an unreadable ps: the process is demonstrably
			// serving, so show it as running even when we cannot size it.
			if rt.Health.State == "ok" && rt.Status == domain.StatusUnknown {
				rt.Status = domain.StatusRunning
			}
		}
		c.st.AppendSample(svc.ID, domain.MetricSample{
			T: now.UnixMilli(), CPU: rt.CPU, Mem: rt.MemBytes, MemPct: rt.MemPercent,
			Threads: rt.Threads, Status: rt.Status,
		})
		return rt

	default: // demo
		rt.DataSource = "sim"
		rt.Restarts = int(seedRestarts(svc.ID))

		c.mu.Lock()
		state, exists := c.demo[svc.ID]
		if !exists {
			state = &demoState{status: domain.StatusRunning}
			c.demo[svc.ID] = state
		}
		c.mu.Unlock()

		status := state.status
		if status == "" {
			status = domain.StatusRunning
		}
		if status == domain.StatusStopped || status == domain.StatusStopping {
			rt.Status = status
			rt.Health = domain.Health{State: "unknown", Message: "进程已停止", CheckedAt: now}
			rt.CPU = 0
			c.st.AppendSample(svc.ID, domain.MetricSample{T: now.UnixMilli(), Status: status})
			return rt
		}

		if state.startedAt == nil {
			start := now.Add(-time.Duration(40+seedUptime(svc.ID)%3200) * time.Minute)
			state.startedAt = &start
		}
		if state.startedAt != nil {
			rt.StartedAt = state.startedAt
			rt.UptimeSec = int64(now.Sub(*state.startedAt).Seconds())
		}

		sample := sim.NextSample(svc, prev, now, r, memScale)
		// Occasional incident so the anomaly pipeline is demonstrable.
		// At most one service is degraded at a time, for minutes rather than
		// seconds: a console that flaps between degraded and recovered every
		// half minute is noise, not signal.
		c.mu.Lock()
		if c.incidentSvc != "" && now.After(c.incidentUntil) {
			c.incidentSvc = ""
		}
		if c.incidentSvc == "" && r.Float64() < 0.0004 {
			c.incidentSvc = svc.ID
			c.incidentUntil = now.Add(time.Duration(150+r.Intn(180)) * time.Second)
			state.degradedUntil = c.incidentUntil
		}
		incident := c.incidentSvc == svc.ID && now.Before(c.incidentUntil)
		if !incident {
			state.degradedUntil = time.Time{}
		}
		c.mu.Unlock()
		if incident {
			p := sim.ProfileForScaled(svc, memScale)
			sample.CPU = clampF(sample.CPU*2.1+22, 40, 98)
			// Anchor the memory spike to the profile instead of scaling the previous
			// sample: the sample we just produced is autoregressive on that history,
			// so multiplying it every tick compounds into a runaway curve.
			if floor := p.BaseMemMB * 1.18 * (1 << 20); float64(sample.Mem) < floor {
				sample.Mem = int64(floor)
				sample.MemPct = roundF(float64(sample.Mem)/(1<<20)/p.MemLimitMB*100, 1)
			}
			rt.Health = sim.Health(svc, now, r, true)
			rt.Status = domain.StatusDegraded
		} else {
			rt.Health = sim.Health(svc, now, r, false)
			rt.Status = domain.StatusRunning
			if rt.Health.State == "fail" {
				rt.Status = domain.StatusDegraded
			}
		}
		rt.PID = 40000 + int(seedRestarts(svc.ID))%20000
		rt.CPU = sample.CPU
		rt.MemBytes = sample.Mem
		rt.MemPercent = sample.MemPct
		rt.Threads = sample.Threads
		if rt.Status == domain.StatusDegraded {
			rt.LastError = "响应时间超过 SLO，已触发告警"
		}
		c.st.AppendSample(svc.ID, domain.MetricSample{
			T: now.UnixMilli(), CPU: rt.CPU, Mem: rt.MemBytes, MemPct: rt.MemPercent,
			Threads: rt.Threads, LatencyMs: sample.LatencyMs, Status: rt.Status,
		})
		return rt
	}
}

func probe(rt domain.Runtime, svc domain.Service) domain.Health {
	path := svc.HealthPath
	if path == "" {
		path = "/healthz"
	}
	url := fmt.Sprintf("http://127.0.0.1:%d%s", svc.Port, path)
	start := time.Now()
	resp, err := probeClient.Get(url)
	lat := int(time.Since(start).Milliseconds())
	if err != nil {
		return domain.Health{State: "fail", Message: "探针请求失败: " + shortErr(err), LatencyMs: lat, CheckedAt: time.Now()}
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return domain.Health{State: "fail", Message: fmt.Sprintf("探针返回 %d", resp.StatusCode), LatencyMs: lat, CheckedAt: time.Now()}
	}
	return domain.Health{State: "ok", Message: "探针通过", LatencyMs: lat, CheckedAt: time.Now()}
}

var probeClient = &http.Client{Timeout: 1500 * time.Millisecond}

func shortErr(err error) string {
	s := err.Error()
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}

func (c *Collector) evaluate(svc domain.Service, rt domain.Runtime, all map[string]domain.Runtime) []domain.Alert {
	now := time.Now()
	var alerts []domain.Alert
	add := func(rule, sev, title, detail string) {
		alerts = append(alerts, domain.Alert{
			ID: svc.ID + ":" + rule, ServiceID: svc.ID, ServiceName: svc.Name,
			Rule: rule, Severity: sev, Title: title, Detail: detail, StartedAt: now,
		})
	}

	switch rt.Status {
	case domain.StatusCrashed:
		add("process_crashed", domain.SeverityCritical, "进程异常退出", rt.LastError)
	case domain.StatusStopped:
		if svc.Mode == domain.ModeManaged && svc.AutoStart {
			add("process_down", domain.SeverityCritical, "托管服务未运行", "该服务配置了自动拉起，但当前没有进程")
		}
	case domain.StatusDegraded:
		if rt.Health.State == "fail" {
			add("health_fail", domain.SeverityCritical, "健康检查失败", rt.Health.Message)
		}
	}

	if rt.Status == domain.StatusRunning || rt.Status == domain.StatusDegraded {
		if rt.CPU >= 85 {
			c.mu.Lock()
			c.cpuHigh[svc.ID]++
			n := c.cpuHigh[svc.ID]
			c.mu.Unlock()
			if n >= 2 {
				add("cpu_saturation", domain.SeverityWarning, "CPU 持续高位",
					fmt.Sprintf("最近 %d 次采样 CPU ≥ 85%%（当前 %.1f%%）", n, rt.CPU))
			}
		} else {
			c.mu.Lock()
			delete(c.cpuHigh, svc.ID)
			c.mu.Unlock()
		}

		if rt.MemPercent >= 88 {
			c.mu.Lock()
			c.memHigh[svc.ID]++
			n := c.memHigh[svc.ID]
			c.mu.Unlock()
			if n >= 2 {
				add("memory_pressure", domain.SeverityWarning, "内存接近上限",
					fmt.Sprintf("当前 %.1f%% 的内存配额，存在 OOM 风险", rt.MemPercent))
			}
		} else {
			c.mu.Lock()
			delete(c.memHigh, svc.ID)
			c.mu.Unlock()
		}

		for _, dep := range svc.DependsOn {
			if d, ok := all[dep]; ok {
				if d.Status == domain.StatusStopped || d.Status == domain.StatusCrashed {
					add("dependency_down:"+dep, domain.SeverityWarning, "依赖服务不可用",
						fmt.Sprintf("%s 当前状态 %s，本服务请求将失败", dep, d.Status))
					break
				}
			}
		}

		if rt.Restarts >= 3 {
			add("restart_loop", domain.SeverityWarning, "异常重启次数偏高",
				fmt.Sprintf("累计异常退出 %d 次，疑似崩溃循环", rt.Restarts))
		}
	}
	return alerts
}

func (c *Collector) emitTransitions(prev, next map[string]domain.Runtime) {
	for id, rt := range next {
		old, ok := prev[id]
		if ok && old.Status == rt.Status {
			continue
		}
		svc, err := c.st.GetService(id)
		if err != nil {
			continue
		}
		var typ, sev, msg string
		switch rt.Status {
		case domain.StatusCrashed:
			// A managed service's unexpected exit is reported by supervisor.OnExit
			// with the pid and the real error; the state machine must not add a
			// second, less informative crash event.
			if svc.Mode == domain.ModeManaged {
				continue
			}
			typ, sev, msg = "service.crash", domain.SeverityCritical, svc.Name+" 进程异常退出"
		case domain.StatusDegraded:
			typ, sev, msg = "service.degraded", domain.SeverityWarning, svc.Name+" 进入降级状态："+rt.Health.Message
		case domain.StatusStopped:
			// core.Stop already records an explicit "已停止" event for managed and
			// demo services. Only observed workloads have no operator action to
			// report, so the state machine is their sole source of this event.
			if svc.Mode != domain.ModeObserved {
				continue
			}
			typ, sev, msg = "service.stopped", domain.SeverityInfo, svc.Name+" 已停止"
		case domain.StatusRunning:
			if ok && (old.Status == domain.StatusDegraded || old.Status == domain.StatusCrashed) {
				typ, sev, msg = "service.recovered", domain.SeverityInfo, svc.Name+" 已恢复正常"
			} else {
				continue
			}
		default:
			continue
		}
		evt := domain.Event{
			ID: fmt.Sprintf("evt-%d-%s", time.Now().UnixNano(), id), ServiceID: id, ServiceName: svc.Name,
			Type: typ, Severity: sev, Message: msg, At: time.Now(),
		}
		c.st.AppendEvent(evt)
		c.hub.Broadcast(sse.Message{Type: "event", Data: evt})
	}
}

func countOf(services []domain.Service, runtimes map[string]domain.Runtime) domain.Counts {
	var c domain.Counts
	for _, svc := range services {
		c.Total++
		switch svc.Mode {
		case domain.ModeManaged:
			c.Managed++
		case domain.ModeObserved:
			c.Observed++
		default:
			c.Demo++
		}
		rt := runtimes[svc.ID]
		switch rt.Status {
		case domain.StatusRunning:
			c.Running++
		case domain.StatusDegraded:
			c.Degraded++
		case domain.StatusCrashed:
			c.Crashed++
		default:
			c.Stopped++
		}
	}
	return c
}

func flatten(m map[string][]domain.Alert) []domain.Alert {
	out := make([]domain.Alert, 0, len(m))
	sevRank := map[string]int{domain.SeverityCritical: 0, domain.SeverityWarning: 1, domain.SeverityInfo: 2}
	for _, list := range m {
		out = append(out, list...)
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if sevRank[out[j].Severity] < sevRank[out[i].Severity] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

// roundF rounds to the given number of decimals; used for derived display values
// such as memory-as-percent-of-limit.
func roundF(v float64, digits int) float64 {
	p := math.Pow(10, float64(digits))
	return math.Round(v*p) / p
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func seedRestarts(id string) int64 {
	var h uint64 = 1469598103934665603
	for i := 0; i < len(id); i++ {
		h ^= uint64(id[i])
		h *= 1099511628211
	}
	return int64(h % 3)
}

func seedUptime(id string) int64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(id); i++ {
		h = (h + uint64(id[i])) * 1099511628211
	}
	return int64(h % 5000)
}

// ---- process metrics -------------------------------------------------------

type procInfo struct {
	CPU      float64
	RSS      int64
	Threads  int
	Started  time.Time
	HasStart bool
}

// readPsBatch samples all real pids in one ps call: forking once per tick
// instead of once per service.
func readPsBatch(pids map[string]int) map[int]procInfo {
	out := map[int]procInfo{}
	if len(pids) == 0 {
		return out
	}
	ids := make([]string, 0, len(pids))
	for _, pid := range pids {
		ids = append(ids, strconv.Itoa(pid))
	}
	raw, err := execCommand("ps", "-o", "pid=,pcpu=,rss=,thcount=,etime=", "-p", strings.Join(ids, ","))
	if err != nil {
		return out
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		cpu, err2 := strconv.ParseFloat(f[1], 64)
		rss, err3 := strconv.ParseInt(f[2], 10, 64)
		th, err4 := strconv.Atoi(f[3])
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			continue
		}
		info := procInfo{CPU: round1(cpu), RSS: rss * 1024, Threads: th}
		// etime is the only portable way to learn when a process we do not
		// supervise started; without it observed services would always report an
		// uptime of zero, which is the first thing an operator looks at.
		if len(f) >= 5 {
			if d, ok := parseETime(f[4]); ok {
				info.Started = time.Now().Add(-d)
				info.HasStart = true
			}
		}
		out[pid] = info
	}
	return out
}

// parseETime decodes ps etime: [[dd-]hh:]mm:ss.
func parseETime(s string) (time.Duration, bool) {
	var days int
	if i := strings.IndexByte(s, '-'); i > 0 {
		d, err := strconv.Atoi(s[:i])
		if err != nil {
			return 0, false
		}
		days = d
		s = s[i+1:]
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	n := len(parts)
	num := func(i int) (int, bool) {
		v, err := strconv.Atoi(parts[i])
		return v, err == nil
	}
	sec, ok := num(n - 1)
	if !ok {
		return 0, false
	}
	min, ok := num(n - 2)
	if !ok {
		return 0, false
	}
	var hour int
	if n == 3 {
		if hour, ok = num(0); !ok {
			return 0, false
		}
	}
	return time.Duration(days)*24*time.Hour +
		time.Duration(hour)*time.Hour +
		time.Duration(min)*time.Minute +
		time.Duration(sec)*time.Second, true
}

// pidOnPort asks lsof who is listening on the port. Returns 0 when lsof is not
// available or nothing is bound.
func pidOnPort(port int) int {
	out, err := execCommand("lsof", "-nP", fmt.Sprintf("-iTCP:%d", port), "-sTCP:LISTEN", "-t")
	if err != nil {
		return 0
	}
	for _, f := range strings.Fields(string(out)) {
		if pid, convErr := strconv.Atoi(f); convErr == nil && pid > 0 {
			return pid
		}
	}
	return 0
}

// resolveObserved finds the pid of a workload the console does not supervise. The
// registry only stores a hint: a restarted process gets a new pid, so we fall back
// to whoever is listening on the declared port. Without this every restart would
// silently flip the service to "stopped" until someone edited the JSON by hand.
func (c *Collector) resolveObserved(svc domain.Service) int {
	c.mu.Lock()
	cached := c.discovered[svc.ID]
	c.mu.Unlock()
	if cached > 0 && supervisor.Alive(cached) {
		return cached
	}
	if svc.PID > 0 && supervisor.Alive(svc.PID) {
		c.mu.Lock()
		c.discovered[svc.ID] = svc.PID
		c.mu.Unlock()
		return svc.PID
	}
	if svc.Port <= 0 {
		return 0
	}
	pid := pidOnPort(svc.Port)
	if pid > 0 {
		c.mu.Lock()
		c.discovered[svc.ID] = pid
		c.mu.Unlock()
	}
	return pid
}

// execCommand runs a host tool. Long-lived service processes are often launched
// with a minimal PATH (launchd, systemd, docker) that omits /usr/sbin — where
// macOS puts lsof — so fall back to the well-known absolute locations before
// concluding the tool is unavailable. A missing lsof would otherwise make every
// observed service look "stopped" on a machine where the port is actually live.
func execCommand(name string, args ...string) ([]byte, error) {
	if _, err := exec.LookPath(name); err != nil {
		for _, prefix := range []string{"/usr/sbin/", "/usr/bin/", "/sbin/", "/bin/"} {
			if _, statErr := os.Stat(prefix + name); statErr == nil {
				name = prefix + name
				break
			}
		}
	}
	return exec.Command(name, args...).Output()
}
