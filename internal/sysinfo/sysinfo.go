// Package sysinfo is the macOS host provider. Standard library plus the
// commands every Mac ships: vm_stat for memory, df/statfs for disk, iostat for
// CPU and sysctl for the load average and physical memory. Sampling runs in the
// background because iostat needs a one-second window; the collector reads the
// cached snapshot and never blocks on it.
package sysinfo

import (
	"bufio"
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/disk"
	"github.com/pcxx/lingua-ops/internal/domain"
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
	// Confidence is measured | estimated | stale | none. A number that could
	// not be read is flagged here instead of silently reported as zero.
	Confidence string
	Error      string
}

type Sampler struct {
	// DataDir is the path whose filesystem is reported as the disk metric.
	DataDir string

	mu        sync.RWMutex
	last      Snapshot
	primed    bool
	refreshMu sync.Mutex
}

// New returns a macOS host sampler. The zero value also works and reports the
// filesystem holding the working directory.
func New(dataDir string) *Sampler {
	if dataDir == "" {
		dataDir = "."
	}
	return &Sampler{DataDir: dataDir}
}

// Name identifies the provider in SourceMeta.
func (s *Sampler) Name() string { return "host" }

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

// Sample implements the metrics.HostProvider contract.
func (s *Sampler) Sample(context.Context) (domain.Resources, domain.SourceMeta, error) {
	snap := s.Collect()
	res := domain.Resources{
		CPUPercent:      snap.CPUPercent,
		Load1:           snap.Load1,
		MemUsedBytes:    snap.MemUsedBytes,
		MemTotalBytes:   snap.MemTotalBytes,
		DiskUsedPercent: snap.DiskUsedPercent,
		CPUCores:        snap.CPUCores,
		// A host has no cgroup quota. Reporting 0 keeps the UI from pretending
		// the machine's RAM is a per-service limit.
		MemLimitBytes: 0,
		Scope:         domainScopeHost,
	}
	confidence := snap.Confidence
	if confidence == "" {
		confidence = "measured"
	}
	meta := domain.SourceMeta{
		Kind: "host", Scope: domainScopeHost, Confidence: confidence,
		Stale: snap.Stale, Error: snap.Error, SampledAt: snap.At,
	}
	if confidence == "none" {
		msg := snap.Error
		if msg == "" {
			msg = "本机指标不可用"
		}
		return res, meta, errors.New(msg)
	}
	return res, meta, nil
}

const domainScopeHost = "host"

func (s *Sampler) refresh() {
	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	s.mu.RLock()
	prev, had := s.last, s.primed
	s.mu.RUnlock()

	snap := Snapshot{CPUCores: runtime.NumCPU(), At: time.Now()}
	var notes []string
	confidence := "measured"
	stale := false
	okMem, okCPU, okDisk := false, false, false

	if total, used, err := memory(); err != nil {
		notes = append(notes, "内存不可读: "+err.Error())
		if had {
			snap.MemTotalBytes, snap.MemUsedBytes = prev.MemTotalBytes, prev.MemUsedBytes
			stale = true
		}
	} else {
		snap.MemTotalBytes, snap.MemUsedBytes = total, used
		okMem = true
	}

	path := s.DataDir
	if path == "" {
		path = "."
	}
	if pct, err := disk.UsedPercent(path); err != nil {
		notes = append(notes, "磁盘不可读: "+err.Error())
		if had {
			snap.DiskUsedPercent = prev.DiskUsedPercent
			stale = true
		}
	} else {
		snap.DiskUsedPercent = pct
		okDisk = true
	}

	load, loadErr := load1()
	if loadErr != nil {
		notes = append(notes, "负载不可读: "+loadErr.Error())
		if had {
			load = prev.Load1
			stale = true
		}
	}
	snap.Load1 = load

	cpu := cpuPercent(snap.CPUCores, load, loadErr == nil)
	switch cpu.confidence {
	case "measured":
		snap.CPUPercent = cpu.percent
		okCPU = true
	case "estimated":
		snap.CPUPercent = cpu.percent
		okCPU = true
		if confidence == "measured" {
			confidence = "estimated"
		}
	default:
		if had {
			snap.CPUPercent = prev.CPUPercent
			stale = true
			okCPU = true
		}
	}
	if cpu.note != "" {
		notes = append(notes, cpu.note)
	}

	if !okMem && !okCPU && !okDisk {
		confidence = "none"
	} else if stale && confidence != "none" {
		confidence = "stale"
	} else if len(notes) > 0 && confidence == "measured" {
		confidence = "estimated"
	}

	snap.Confidence = confidence
	snap.Stale = stale
	snap.Error = strings.Join(notes, "; ")

	s.mu.Lock()
	s.last, s.primed = snap, true
	s.mu.Unlock()
}

func memory() (total, used int64, err error) {
	out, err := exec.Command("sysctl", "-n", "hw.memsize").Output()
	if err != nil {
		return 0, 0, err
	}
	total, err = strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil || total <= 0 {
		return 0, 0, errors.New("hw.memsize 无法解析")
	}

	raw, err := exec.Command("vm_stat").Output()
	if err != nil {
		return total, 0, err
	}
	pageSize := int64(4096)
	var free, inactive, speculative, wired, compressed, purgeable int64
	sc := bufio.NewScanner(strings.NewReader(string(raw)))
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
	return total, used, nil
}

type cpuReading struct {
	percent    float64
	confidence string
	note       string
}

// cpuPercent prefers iostat's user+system share. The parser locates the
// `us sy id` header instead of assuming fixed column indexes: on a Mac with
// several disks the disk rows shift the columns and fields[8] is a disk MB/s
// value, which used to make the console report a constant 100%.
func cpuPercent(cores int, load float64, loadOK bool) cpuReading {
	iostatErr := "iostat 不可用"
	if out, err := exec.Command("iostat", "-c", "2").Output(); err == nil {
		if pct, ok := parseIostatCPU(string(out)); ok {
			return cpuReading{percent: round1(pct), confidence: "measured"}
		}
		iostatErr = "iostat 输出无法解析"
	}
	if loadOK && cores > 0 {
		pct := load / float64(cores) * 100
		if pct > 100 {
			pct = 100
		}
		return cpuReading{
			percent: round1(pct), confidence: "estimated",
			note: iostatErr + "，CPU 为 loadavg 估算值",
		}
	}
	return cpuReading{confidence: "none", note: "CPU 采样不可用"}
}

// parseIostatCPU finds the `us sy id` header (it may share a line with disk and
// load-average columns) and reads us+sy from the last CPU row.
func parseIostatCPU(out string) (float64, bool) {
	lines := strings.Split(out, "\n")
	usIdx, syIdx, header := -1, -1, -1
	for i, line := range lines {
		f := strings.Fields(line)
		for j := 0; j+2 < len(f); j++ {
			if f[j] == "us" && f[j+1] == "sy" && f[j+2] == "id" {
				usIdx, syIdx, header = j, j+1, i
				break
			}
		}
		if header >= 0 {
			break
		}
	}
	if header < 0 {
		return 0, false
	}
	var last []string
	for _, line := range lines[header+1:] {
		f := strings.Fields(line)
		if len(f) <= syIdx {
			continue
		}
		if _, err := strconv.ParseFloat(f[usIdx], 64); err != nil {
			continue
		}
		if _, err := strconv.ParseFloat(f[syIdx], 64); err != nil {
			continue
		}
		last = f
	}
	if last == nil {
		return 0, false
	}
	us, err1 := strconv.ParseFloat(last[usIdx], 64)
	sy, err2 := strconv.ParseFloat(last[syIdx], 64)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return us + sy, true
}

func load1() (float64, error) {
	out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output()
	if err != nil {
		return 0, err
	}
	for _, f := range strings.Fields(string(out)) {
		if v, err := strconv.ParseFloat(f, 64); err == nil {
			return v, nil
		}
	}
	return 0, errors.New("vm.loadavg 无法解析")
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}
