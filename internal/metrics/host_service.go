package metrics

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/pcxx/lingua-ops/internal/domain"
)

// hostServiceProvider is the historical ps sampler. It is kept for macOS where
// /proc does not exist; CPU is ps' lifetime average (100 == one core).
type hostServiceProvider struct{}

func (h *hostServiceProvider) Name() string { return "process" }

func (h *hostServiceProvider) Sample(ctx context.Context, svc domain.Service) (domain.ProcessMetrics, error) {
	batch, err := h.SampleBatch(ctx, []domain.Service{svc})
	if err != nil {
		return domain.ProcessMetrics{PID: svc.PID, Source: "process", Error: err.Error()}, err
	}
	m, ok := batch[svc.ID]
	if !ok {
		return domain.ProcessMetrics{PID: svc.PID, Source: "process", Error: "ps 未返回该 PID（受限或属主不同）"},
			fmt.Errorf("ps 未返回 pid %d", svc.PID)
	}
	return m, nil
}

// SampleBatch sizes all real pids in one ps call: forking once per tick
// instead of once per service.
func (h *hostServiceProvider) SampleBatch(_ context.Context, svcs []domain.Service) (map[string]domain.ProcessMetrics, error) {
	out := make(map[string]domain.ProcessMetrics, len(svcs))
	ids := make([]string, 0, len(svcs))
	for _, svc := range svcs {
		if svc.PID > 0 {
			ids = append(ids, strconv.Itoa(svc.PID))
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	// macOS ps has no thread-count column (`thcount` is rejected), so asking for
	// it makes the whole command fail and every service reports zero metrics.
	// CPU/RSS/etime are the portable columns; threads stay unknown (-1).
	raw, err := HostCommand("ps", "-o", "pid=,pcpu=,rss=,etime=", "-p", strings.Join(ids, ","))
	if err != nil {
		return nil, fmt.Errorf("ps 不可用: %w", err)
	}
	byPID := map[int]domain.ProcessMetrics{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		pid, err1 := strconv.Atoi(f[0])
		cpu, err2 := strconv.ParseFloat(f[1], 64)
		rss, err3 := strconv.ParseInt(f[2], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		m := domain.ProcessMetrics{
			PID: pid, CPU: round1(cpu), MemBytes: rss * 1024, Threads: -1, Source: "process",
		}
		if d, ok := ParseETime(f[3]); ok {
			m.StartedAt = time.Now().Add(-d)
		}
		byPID[pid] = m
	}
	for _, svc := range svcs {
		if m, ok := byPID[svc.PID]; ok {
			out[svc.ID] = m
		}
	}
	return out, nil
}

// ParseETime decodes ps etime: [[dd-]hh:]mm:ss.
func ParseETime(s string) (time.Duration, bool) {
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

// HostCommand runs a host tool. Long-lived service processes are often launched
// with a minimal PATH (launchd, systemd, docker) that omits /usr/sbin — where
// macOS puts lsof/ps helpers — so fall back to the well-known absolute
// locations before concluding the tool is unavailable.
func HostCommand(name string, args ...string) ([]byte, error) {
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
