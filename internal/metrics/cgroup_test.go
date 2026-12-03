package metrics

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeCgroupFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCgroupV2LimitAndCPUCounter(t *testing.T) {
	root := t.TempDir()
	writeCgroupFile(t, root, "cgroup.controllers", "cpu memory pids\n")
	writeCgroupFile(t, root, "memory.current", "134217728\n")
	writeCgroupFile(t, root, "memory.max", "536870912\n")
	writeCgroupFile(t, root, "cpu.max", "100000 100000\n")
	writeCgroupFile(t, root, "cpu.stat", "usage_usec 1000000\nnr_throttled 0\nthrottled_usec 0\n")

	p := newCgroupV2Provider(root, t.TempDir())
	t0 := time.Unix(1700000000, 0)

	// First read only establishes the baseline and must say so.
	res, meta, err := p.sampleAt(t0)
	if err != nil {
		t.Fatalf("first sample: %v", err)
	}
	if res.MemLimitBytes != 536870912 || res.MemTotalBytes != 536870912 {
		t.Fatalf("mem limit = %d / total = %d, want 512MiB", res.MemLimitBytes, res.MemTotalBytes)
	}
	if res.CPUCores != 1 || res.CPUQuotaCores != 1 {
		t.Fatalf("cores = %d quota = %v, want 1", res.CPUCores, res.CPUQuotaCores)
	}
	if res.CPUPercent != 0 || !strings.Contains(meta.Error, "预热") {
		t.Fatalf("first sample must be a warm-up, got cpu=%.1f err=%q", res.CPUPercent, meta.Error)
	}
	if meta.Confidence != ConfidenceEstimated {
		t.Fatalf("warm-up confidence = %q, want estimated", meta.Confidence)
	}

	// +1s of CPU on a one-core quota over a 2s wall clock == 50%.
	writeCgroupFile(t, root, "cpu.stat", "usage_usec 2000000\nnr_throttled 0\nthrottled_usec 0\n")
	res, meta, err = p.sampleAt(t0.Add(2 * time.Second))
	if err != nil {
		t.Fatalf("second sample: %v", err)
	}
	if res.CPUPercent != 50 {
		t.Fatalf("cpu = %.1f, want 50 from the counter delta", res.CPUPercent)
	}
	if meta.Confidence != ConfidenceMeasured {
		t.Fatalf("confidence = %q, want measured", meta.Confidence)
	}
}

func TestCgroupV2UnlimitedMemory(t *testing.T) {
	root := t.TempDir()
	writeCgroupFile(t, root, "cgroup.controllers", "cpu memory\n")
	writeCgroupFile(t, root, "memory.current", "1024\n")
	writeCgroupFile(t, root, "memory.max", "max\n")
	writeCgroupFile(t, root, "cpu.max", "max 100000\n")
	writeCgroupFile(t, root, "cpu.stat", "usage_usec 10\n")

	p := newCgroupV2Provider(root, t.TempDir())
	res, meta, err := p.sampleAt(time.Now())
	if err != nil {
		t.Fatalf("sample: %v", err)
	}
	if res.MemLimitBytes != 0 || res.MemTotalBytes != 0 {
		t.Fatalf("unlimited memory must report 0 limit, got %d/%d", res.MemLimitBytes, res.MemTotalBytes)
	}
	if !strings.Contains(meta.Error, "无内存限额") {
		t.Fatalf("unlimited memory must be labelled, err=%q", meta.Error)
	}
}

func TestCgroupV1SentinelIsUnlimited(t *testing.T) {
	root := t.TempDir()
	writeCgroupFile(t, root, "memory/memory.usage_in_bytes", "2048\n")
	// Real cgroup v1 "unlimited" sentinel (PAGE_COUNTER_MAX rounded to a page).
	writeCgroupFile(t, root, "memory/memory.limit_in_bytes", "9223372036854771712\n")
	writeCgroupFile(t, root, "cpu/cpu.cfs_quota_us", "200000\n")
	writeCgroupFile(t, root, "cpu/cpu.cfs_period_us", "100000\n")
	writeCgroupFile(t, root, "cpu/cpuacct.usage", "0\n")

	p := newCgroupV1Provider(root, t.TempDir())
	t0 := time.Unix(1700000000, 0)
	res, _, err := p.sampleAt(t0)
	if err != nil {
		t.Fatalf("first sample: %v", err)
	}
	if res.MemLimitBytes != 0 || res.MemTotalBytes != 0 {
		t.Fatalf("v1 sentinel must be treated as unlimited, got %d", res.MemLimitBytes)
	}
	if res.CPUCores != 2 {
		t.Fatalf("cores = %d, want 2 from quota/period", res.CPUCores)
	}

	// 2s of CPU across a 2-core quota over 1s == 100%.
	writeCgroupFile(t, root, "cpu/cpuacct.usage", "2000000000\n")
	res, meta, err := p.sampleAt(t0.Add(time.Second))
	if err != nil {
		t.Fatalf("second sample: %v", err)
	}
	if res.CPUPercent != 100 {
		t.Fatalf("cpu = %.1f, want 100 (2ns-ns per second over 2 cores)", res.CPUPercent)
	}
	if res.CPUQuotaCores != 2 {
		t.Fatalf("quota cores = %v, want 2", res.CPUQuotaCores)
	}
	if strings.Contains(meta.Error, "NaN") {
		t.Fatal("unlimited sentinel leaked into a division")
	}
}

func TestParseProcStat(t *testing.T) {
	raw := "1234 (python 3) S 1 1234 1234 0 -1 4194560 1000 0 0 0 30 20 0 0 20 0 8 0 500 123456 789 18446744073709551615"
	utime, stime, start, ok := parseProcStat(raw)
	if !ok {
		t.Fatal("parseProcStat failed")
	}
	if utime != 30 || stime != 20 || start != 500 {
		t.Fatalf("got utime=%d stime=%d start=%d, want 30/20/500", utime, stime, start)
	}
	if _, _, _, ok := parseProcStat("garbage"); ok {
		t.Fatal("garbage must be rejected")
	}
}
