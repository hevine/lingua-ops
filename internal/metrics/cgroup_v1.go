package metrics

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/disk"
	"github.com/pcxx/lingua-ops/internal/domain"
)

// cgroupV1Provider handles older kernels and Docker installs that still mount
// the split hierarchy. All CPU counters are cumulative nanoseconds.
type cgroupV1Provider struct {
	root    string
	dataDir string

	mu        sync.Mutex
	lastUsage uint64
	lastAt    time.Time
}

func newCgroupV1Provider(root, dataDir string) *cgroupV1Provider {
	if root == "" {
		root = "/sys/fs/cgroup"
	}
	if dataDir == "" {
		dataDir = "."
	}
	return &cgroupV1Provider{root: root, dataDir: dataDir}
}

func (p *cgroupV1Provider) Name() string { return "cgroup-v1" }

func (p *cgroupV1Provider) Sample(context.Context) (domain.Resources, domain.SourceMeta, error) {
	return p.sampleAt(time.Now())
}

func (p *cgroupV1Provider) sampleAt(now time.Time) (domain.Resources, domain.SourceMeta, error) {
	res := domain.Resources{Scope: ScopeContainer}
	meta := domain.SourceMeta{Kind: "cgroup-v1", Scope: ScopeContainer, SampledAt: now}
	var notes []string
	failures := 0

	if used, err := readUintField(filepath.Join(p.root, "memory", "memory.usage_in_bytes")); err != nil {
		failures++
		notes = append(notes, "memory.usage_in_bytes 不可读: "+err.Error())
	} else {
		res.MemUsedBytes = int64(used)
	}

	if limit, err := readMemoryLimitV1(filepath.Join(p.root, "memory", "memory.limit_in_bytes")); err != nil {
		failures++
		notes = append(notes, "memory.limit_in_bytes 不可读: "+err.Error())
	} else if limit == 0 {
		notes = append(notes, "memory.limit_in_bytes 为无限制哨兵（无内存限额）")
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

func (p *cgroupV1Provider) cores(notes *[]string) (float64, bool) {
	if quota, err := readUintField(filepath.Join(p.root, "cpu", "cpu.cfs_quota_us")); err == nil && quota > 0 {
		if period, err := readUintField(filepath.Join(p.root, "cpu", "cpu.cfs_period_us")); err == nil && period > 0 {
			return float64(quota) / float64(period), true
		}
	}
	for _, name := range []string{"cpuset.cpus.effective", "cpuset.cpus"} {
		if raw, err := os.ReadFile(filepath.Join(p.root, "cpuset", name)); err == nil {
			if n := countCPUs(string(raw)); n > 0 {
				*notes = append(*notes, "cpu.cfs_quota_us 未设配额，按 cpuset 可用核数计算")
				return float64(n), false
			}
		}
	}
	*notes = append(*notes, "未发现 CPU 配额，按宿主核数估算")
	return float64(runtime.NumCPU()), false
}

func (p *cgroupV1Provider) readCPU(now time.Time, cores float64, quota bool, res *domain.Resources, notes *[]string) (ok, warming bool) {
	usage, err := p.cpuUsage()
	if err != nil {
		*notes = append(*notes, "cpuacct.usage 不可读: "+err.Error())
		return false, false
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
	wall := now.Sub(p.lastAt).Nanoseconds()
	delta := usage - p.lastUsage
	p.lastUsage, p.lastAt = usage, now
	if wall > 0 {
		res.CPUPercent = round1(float64(delta) / float64(wall) / cores * 100)
	}
	return true, false
}

// cpuUsage tries the usual cpu/cpuacct location before the standalone cpuacct
// mount some distributions use.
func (p *cgroupV1Provider) cpuUsage() (uint64, error) {
	paths := []string{
		filepath.Join(p.root, "cpu", "cpuacct.usage"),
		filepath.Join(p.root, "cpuacct", "cpuacct.usage"),
	}
	var lastErr error
	for _, path := range paths {
		v, err := readUintField(path)
		if err == nil {
			return v, nil
		}
		lastErr = err
	}
	return 0, lastErr
}

// readMemoryLimitV1 returns 0 when the value is the "unlimited" sentinel.
func readMemoryLimitV1(path string) (uint64, error) {
	v, err := readUintField(path)
	if err != nil {
		return 0, err
	}
	if v >= unlimitedLimit {
		return 0, nil
	}
	return v, nil
}
