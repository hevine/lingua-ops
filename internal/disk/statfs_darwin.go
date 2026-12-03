//go:build darwin

// Package disk reports the usage of the filesystem holding a path. The Statfs
// struct differs between macOS and Linux, so each platform has its own file.
package disk

import "syscall"

// UsedPercent returns the used share of the filesystem mounted at path.
func UsedPercent(path string) (float64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	total := float64(st.Blocks) * float64(st.Bsize)
	avail := float64(st.Bavail) * float64(st.Bsize)
	if total <= 0 {
		return 0, errNoSpace
	}
	return round1((total - avail) / total * 100), nil
}

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }
