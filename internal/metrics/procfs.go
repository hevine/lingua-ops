package metrics

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/domain"
)

// procfsClockTicks is the Linux USER_HZ used by /proc/<pid>/stat. It is 100 on
// every mainstream distribution and cannot be queried without cgo.
const procfsClockTicks = 100.0

type procCounter struct {
	ticks uint64
	at    time.Time
}

// procfsProvider derives per-process metrics from /proc. Counters are kept per
// PID so a single process is never reported as a lifetime average.
type procfsProvider struct {
	mu   sync.Mutex
	last map[int]procCounter
}

func procAvailable() bool {
	_, err := os.Stat("/proc/self/stat")
	return err == nil
}

func newProcfsProvider() *procfsProvider {
	return &procfsProvider{last: map[int]procCounter{}}
}

func (p *procfsProvider) Name() string { return "procfs" }

func (p *procfsProvider) Sample(_ context.Context, svc domain.Service) (domain.ProcessMetrics, error) {
	m, err := p.samplePID(svc.PID, time.Now())
	if err != nil {
		return domain.ProcessMetrics{PID: svc.PID, Source: "procfs", Error: err.Error()}, err
	}
	m.Source = "procfs"
	return m, nil
}

func (p *procfsProvider) SampleBatch(_ context.Context, svcs []domain.Service) (map[string]domain.ProcessMetrics, error) {
	out := make(map[string]domain.ProcessMetrics, len(svcs))
	now := time.Now()
	for _, svc := range svcs {
		m, err := p.samplePID(svc.PID, now)
		if err != nil {
			m = domain.ProcessMetrics{PID: svc.PID, Source: "procfs", Error: err.Error()}
		}
		m.Source = "procfs"
		out[svc.ID] = m
	}
	return out, nil
}

func (p *procfsProvider) samplePID(pid int, now time.Time) (domain.ProcessMetrics, error) {
	if pid <= 0 {
		return domain.ProcessMetrics{}, errors.New("PID 未解析")
	}
	statPath := fmt.Sprintf("/proc/%d/stat", pid)
	raw, err := os.ReadFile(statPath)
	if err != nil {
		return domain.ProcessMetrics{}, fmt.Errorf("%s 不可读: %w", statPath, err)
	}
	utime, stime, startTicks, ok := parseProcStat(string(raw))
	if !ok {
		return domain.ProcessMetrics{}, fmt.Errorf("%s 格式无法解析", statPath)
	}
	ticks := utime + stime
	m := domain.ProcessMetrics{PID: pid}

	if status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid)); err == nil {
		m.MemBytes = parseStatusKB(string(status), "VmRSS") * 1024
		m.Threads = int(parseStatusKB(string(status), "Threads"))
	}

	if uptime, err := os.ReadFile("/proc/uptime"); err == nil {
		if fields := strings.Fields(string(uptime)); len(fields) > 0 {
			if up, err := strconv.ParseFloat(fields[0], 64); err == nil {
				started := up - float64(startTicks)/procfsClockTicks
				if started >= 0 {
					m.StartedAt = now.Add(-time.Duration(started * float64(time.Second)))
				}
			}
		}
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	prev, seen := p.last[pid]
	p.last[pid] = procCounter{ticks: ticks, at: now}
	if !seen || ticks < prev.ticks {
		m.Warming = true
		return m, nil
	}
	wall := now.Sub(prev.at).Seconds()
	if wall > 0 {
		m.CPU = round1((float64(ticks-prev.ticks) / procfsClockTicks) / wall * 100)
	}
	return m, nil
}

// parseProcStat extracts utime, stime and starttime (in clock ticks) from
// /proc/<pid>/stat. The comm field may contain spaces and parentheses, so the
// split starts after the last ')'.
func parseProcStat(raw string) (utime, stime, start uint64, ok bool) {
	end := strings.LastIndexByte(raw, ')')
	if end < 0 {
		return 0, 0, 0, false
	}
	fields := strings.Fields(raw[end+1:])
	// fields[0] is state (field 3), so utime (14) is index 11, stime (15) is
	// index 12 and starttime (22) is index 19.
	if len(fields) < 20 {
		return 0, 0, 0, false
	}
	u, err1 := strconv.ParseUint(fields[11], 10, 64)
	s, err2 := strconv.ParseUint(fields[12], 10, 64)
	st, err3 := strconv.ParseUint(fields[19], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return u, s, st, true
}

// parseStatusKB reads "Key:   1234 kB" style values from /proc/<pid>/status.
func parseStatusKB(raw, key string) int64 {
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == key+":" {
			v, err := strconv.ParseInt(fields[1], 10, 64)
			if err == nil {
				return v
			}
		}
	}
	return 0
}
