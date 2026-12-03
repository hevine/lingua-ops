package sysinfo

import "testing"

// TestParseIostatCPU guards the bug that made the console report a constant
// 100%: on a Mac with three disks the CPU columns shift right, so the old code
// read fields[8] (a disk MB/s value) as the idle percentage. The parser must
// locate the `us sy id` header instead of trusting a fixed index.
func TestParseIostatCPU(t *testing.T) {
	// Actual macOS layout: disk, CPU and load-average columns share one header
	// line, so us/sy/id are not at index 0.
	out := `              disk0               disk4              disk5       cpu    load average
    KB/t  tps  MB/s     KB/t  tps  MB/s     KB/t  tps  MB/s  us sy id   1m   5m   15m
   35.56  141  4.89   125.34    0  0.00   142.61    0  0.00  15  8 77  35.37 24.37 16.24
   62.53 14705 897.92     0.00    0  0.00     0.00    0  0.00  40  8 52  35.37 24.37 16.24
`
	got, ok := parseIostatCPU(out)
	if !ok {
		t.Fatal("parseIostatCPU did not find the CPU section")
	}
	if got != 48 {
		t.Fatalf("parseIostatCPU = %.1f, want 48 (us+sy of the last row)", got)
	}
	if got == 100 {
		t.Fatal("regression: the parser is reading a disk column as idle again")
	}
}

func TestParseIostatCPUSeparateSection(t *testing.T) {
	// Older iostat versions print the CPU header on its own line.
	out := `              disk0
    KB/t  tps  MB/s
   18.05   26  0.46

              cpu
    us  sy  id
   17  15  68
   18  14  68
`
	got, ok := parseIostatCPU(out)
	if !ok {
		t.Fatal("separate CPU section was not parsed")
	}
	if got != 32 {
		t.Fatalf("parseIostatCPU = %.1f, want 32", got)
	}
}

func TestParseIostatCPURejectsMissingSection(t *testing.T) {
	out := `              disk0
    KB/t  tps  MB/s
   18.05   26  0.46
`
	if _, ok := parseIostatCPU(out); ok {
		t.Fatal("a report without a us/sy/id header must not be parsed")
	}
}
