// Package sysinfo samples host pressure. macOS primitives only, standard library
// only: vm_stat for memory, df for disk, iostat for CPU. Sampling runs in the
// background because iostat needs a one-second window; the collector reads the
// cached snapshot and never blocks.
package sysinfo

import (
	"bufio"
	"context"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Snapshot struct {
	CPUPercent      float64
	Load1           float64
	MemUsedBytes    int64
	MemTotalBytes   int64
	DiskUsedPercent float64
	CPUCores        int
	At              time.Time
	Stale           bool
}

type Sampler struct {
	mu      sync.RWMutex
	last    Snapshot
	primed  bool
	refreshMu sync.Mutex
}

// Run refreshes the snapshot in the background until the context is cancelled.
func (s *Sampler) Run(ctx context.Context, every time.Duration) {
	s.refresh()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.refresh()
		}
	}
}

// Collect returns the latest snapshot, refreshing synchronously only on the very
// first call.
func (s *Sampler) Collect() Snapshot {
	s.mu.RLock()
	snap, primed := s.last, s.primed
	s.mu.RUnlock()
	if primed {
		return snap
	}
	s.refresh()
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.last
}

func (s *Sampler) refresh() {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	snap := Snapshot{CPUCores: runtime.NumCPU(), At: time.Now()}
	snap.MemTotalBytes, snap.MemUsedBytes = memory()
	snap.Load1 = load1()
	snap.DiskUsedPercent = diskUsed("/")
	snap.CPUPercent = cpuPercent(snap.CPUCores, snap.Load1)

	s.mu.Lock()
	s.last, s.primed = snap, true
	s.mu.Unlock()
}

func memory() (total, used int64) {
	if out, err := exec.Command("sysctl", "-n", "hw.memsize").Output(); err == nil {
		if v, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); err == nil {
			total = v
		}
	}
	out, err := exec.Command("vm_stat").Output()
	if err != nil {
		return total, 0
	}
	pageSize := int64(4096)
	var free, inactive, speculative, wired, compressed, purgeable int64
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := sc.Text()
		if strings.Contains(line, "page size of") {
			fields := strings.Fields(line)
			for j, f := range fields {
				if f == "of" && j+1 < len(fields) {
					if v, err := strconv.ParseInt(strings.Trim(fields[j+1], ","), 10, 64); err == nil {
						pageSize = v
					}
				}
			}
			continue
		}
		val := func(prefix string) int64 {
			if !strings.HasPrefix(line, prefix) {
				return 0
			}
			parts := strings.SplitN(line, ":", 2)
			if len(parts) != 2 {
				return 0
			}
			n, _ := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(parts[1]), "."), 10, 64)
			return n
		}
		free += val("Pages free")
		inactive += val("Pages inactive")
		speculative += val("Pages speculative")
		wired += val("Pages wired down")
		compressed += val("Pages occupied by compressor")
		purgeable += val("Pages purgeable")
	}
	available := (free + inactive + speculative + purgeable) * pageSize
	used = total - available
	if used <= 0 || used > total {
		used = (wired + compressed) * pageSize
	}
	return total, used
}

// cpuPercent prefers iostat's user+system share; falls back to a load-average
// estimate when iostat is unavailable (e.g. restricted sandboxes).
func cpuPercent(cores int, load float64) float64 {
	if out, err := exec.Command("iostat", "-c", "2").Output(); err == nil {
		var last []string
		for _, line := range strings.Split(string(out), "\n") {
			fields := strings.Fields(line)
			if len(fields) >= 11 {
				if _, err := strconv.ParseFloat(fields[8], 64); err == nil {
					last = fields
				}
			}
		}
		if last != nil {
			if idle, err := strconv.ParseFloat(last[8], 64); err == nil {
				cpu := 100 - idle
				if cpu < 0 {
					cpu = 0
				}
				return round1(cpu)
			}
		}
	}
	if cores <= 0 {
		return 0
	}
	cpu := load / float64(cores) * 100
	if cpu > 100 {
		cpu = 100
	}
	return round1(cpu)
}

func load1() float64 {
	out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output()
	if err != nil {
		return 0
	}
	for _, f := range strings.Fields(string(out)) {
		if v, err := strconv.ParseFloat(f, 64); err == nil {
			return v
		}
	}
	return 0
}

func diskUsed(path string) float64 {
	out, err := exec.Command("df", "-k", path).Output()
	if err != nil {
		return 0
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return 0
	}
	fields := strings.Fields(lines[len(lines)-1])
	if len(fields) < 5 {
		return 0
	}
	total, _ := strconv.ParseFloat(fields[1], 64)
	avail, _ := strconv.ParseFloat(fields[3], 64)
	if total <= 0 {
		return 0
	}
	return round1((total - avail) / total * 100)
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}
