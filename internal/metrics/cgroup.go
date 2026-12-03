package metrics

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// unlimitedLimit is the cgroup v1 sentinel for "no limit" (~9.22e18). Anything
// at or above this must never enter a division.
const unlimitedLimit = uint64(1) << 62

func hasCgroupV2(root string) bool {
	_, err := os.Stat(filepath.Join(root, "cgroup.controllers"))
	return err == nil
}

func hasCgroupV1(root string) bool {
	mem, err := os.Stat(filepath.Join(root, "memory"))
	if err != nil || !mem.IsDir() {
		return false
	}
	cpu, err := os.Stat(filepath.Join(root, "cpu"))
	return err == nil && cpu.IsDir()
}

// readUintField reads a whole file as one unsigned integer.
func readUintField(path string) (uint64, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	v, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return v, nil
}

// parseKeyUint extracts `key value` from a cgroup statistics file.
func parseKeyUint(raw, key string) (uint64, bool) {
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == key {
			v, err := strconv.ParseUint(fields[1], 10, 64)
			if err == nil {
				return v, true
			}
		}
	}
	return 0, false
}

// countCPUs counts the CPUs in a cpuset list such as "0-3,6,8-9".
func countCPUs(list string) int {
	total := 0
	for _, part := range strings.Split(strings.TrimSpace(list), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if i := strings.IndexByte(part, '-'); i > 0 {
			lo, err1 := strconv.Atoi(part[:i])
			hi, err2 := strconv.Atoi(part[i+1:])
			if err1 == nil && err2 == nil && hi >= lo {
				total += hi - lo + 1
			}
			continue
		}
		if _, err := strconv.Atoi(part); err == nil {
			total++
		}
	}
	return total
}

// loadAvg reads the 1-minute load. Inside a container this value belongs to the
// host; the UI hides it when Scope != host.
func loadAvg() float64 {
	raw, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return 0
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	return v
}
