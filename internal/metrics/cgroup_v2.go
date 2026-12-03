package metrics

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/disk"
	"github.com/pcxx/lingua-ops/internal/domain"
)

// cgroupV2Provider reads the unified hierarchy. CPU utilisation is derived from
// two cpu.stat usage_usec samples; the first sample only primes the counter and
// is reported as estimated instead of a fake 0%.
type cgroupV2Provider struct {
	root    string
	dataDir string

	mu        sync.Mutex
	lastUsage uint64
	lastAt    time.Time
}

func newCgroupV2Provider(root, dataDir string) *cgroupV2Provider {
	if root == "" {
		root = "/sys/fs/cgroup"
	}
	if dataDir == "" {
		dataDir = "."
	}
	return &cgroupV2Provider{root: root, dataDir: dataDir}
}

func (p *cgroupV2Provider) Name() string { return "cgroup-v2" }

func (p *cgroupV2Provider) Sample(context.Context) (domain.Resources, domain.SourceMeta, error) {
	return p.sampleAt(time.Now())
}

func (p *cgroupV2Provider) sampleAt(now time.Time) (domain.Resources, domain.SourceMeta, error) {
	res := domain.Resources{Scope: ScopeContainer}
	meta := domain.SourceMeta{Kind: "cgroup-v2", Scope: ScopeContainer, SampledAt: now}
	var notes []string
	failures := 0

	if used, err := readUintField(filepath.Join(p.root, "memory.current")); err != nil {
		failures++
		notes = append(notes, "memory.current 不可读: "+err.Error())
	} else {
		res.MemUsedBytes = int64(used)
	}

	if limit, err := readMemoryLimitV2(filepath.Join(p.root, "memory.max")); err != nil {
		failures++
		notes = append(notes, "memory.max 不可读: "+err.Error())
	} else if limit == 0 {
		notes = append(notes, "memory.max=max（无内存限额）")
	} else {
		res.MemLimitBytes = int64(limit)
		res.MemTotalBytes = int64(limit)
	}

	cores, quota := p.cores(&notes)
	if !quota {
		meta.Confidence = ConfidenceEstimated
	}
	cpuOK, warming := p.readCPU(now, cores, quota, &res, &notes)
	if !cpuOK {
		failures++
	}
	if warming {
		meta.Confidence = ConfidenceEstimated
	}

	res.Load1 = loadAvg()

	if pct, err := disk.UsedPercent(p.dataDir); err != nil {
		failures++
		notes = append(notes, "磁盘不可读: "+err.Error())
	} else {
		res.DiskUsedPercent = pct
	}

	if failures > 0 {
		meta.Confidence = ConfidenceEstimated
	}
	if len(notes) > 0 {
		meta.Error = joinNotes(notes)
	}
	if failures >= 4 {
		meta.Confidence = ConfidenceNone
		meta.Stale = true
		return res, meta, errors.New(meta.Error)
	}
	if meta.Confidence == "" {
		meta.Confidence = ConfidenceMeasured
	}
	return res, meta, nil
}

// cores resolves the instance CPU allowance: cpu.max quota first, then the
// effective cpuset, then the host core count as a labelled fallback. The second
// return value reports whether the number came from a real quota.
func (p *cgroupV2Provider) cores(notes *[]string) (float64, bool) {
	quota, period, ok := readCPUMax(filepath.Join(p.root, "cpu.max"))
	if ok && quota > 0 && period > 0 {
		return float64(quota) / float64(period), true
	}
	if raw, err := os.ReadFile(filepath.Join(p.root, "cpuset.cpus.effective")); err == nil {
		if n := countCPUs(string(raw)); n > 0 {
			*notes = append(*notes, "cpu.max 未设配额，按 cpuset 可用核数计算")
			return float64(n), false
		}
	}
	*notes = append(*notes, "未发现 CPU 配额，按宿主核数估算")
	return float64(runtime.NumCPU()), false
}

func (p *cgroupV2Provider) readCPU(now time.Time, cores float64, quota bool, res *domain.Resources, notes *[]string) (ok, warming bool) {
	raw, err := os.ReadFile(filepath.Join(p.root, "cpu.stat"))
	if err != nil {
		*notes = append(*notes, "cpu.stat 不可读: "+err.Error())
		return false, false
	}
	usage, hasUsage := parseKeyUint(string(raw), "usage_usec")
	if !hasUsage {
		*notes = append(*notes, "cpu.stat 缺少 usage_usec")
		return false, false
	}

	if throttled, has := parseKeyUint(string(raw), "nr_throttled"); has && throttled > 0 {
		*notes = append(*notes, "容器已被 CPU 限流 "+strconv.FormatUint(throttled, 10)+" 次")
	}

	if cores <= 0 {
		cores = 1
	}
	if quota {
		res.CPUQuotaCores = round2(cores)
	}
	res.CPUCores = int(math.Ceil(cores - 0.001))
	if res.CPUCores < 1 {
		res.CPUCores = 1
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lastAt.IsZero() || usage < p.lastUsage {
		p.lastUsage, p.lastAt = usage, now
		*notes = append(*notes, "CPU 预热中：需要两次采样")
		res.CPUPercent = 0
		return true, true
	}
	wall := now.Sub(p.lastAt).Microseconds()
	delta := usage - p.lastUsage
	p.lastUsage, p.lastAt = usage, now
	if wall > 0 {
		res.CPUPercent = round1(float64(delta) / float64(wall) / cores * 100)
	}
	return true, false
}

// readMemoryLimitV2 returns 0 for the literal "max" limit.
func readMemoryLimitV2(path string) (uint64, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	s := strings.TrimSpace(string(raw))
	if s == "max" {
		return 0, nil
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, err
	}
	if v >= unlimitedLimit {
		return 0, nil
	}
	return v, nil
}

// readCPUMax parses "quota period" or "max period".
func readCPUMax(path string) (quota, period uint64, ok bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, false
	}
	fields := strings.Fields(string(raw))
	if len(fields) != 2 {
		return 0, 0, false
	}
	if fields[0] != "max" {
		q, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			return 0, 0, false
		}
		quota = q
	}
	per, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0, 0, false
	}
	return quota, per, true
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
