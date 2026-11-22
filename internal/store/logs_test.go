package store

import "testing"

// TestParseLineLevelStripping guards the log viewer's three-column contract:
// the level column and the message must not repeat the same token. It also pins the
// anchored match so a level-looking word inside a message is not promoted.
func TestParseLineLevelStripping(t *testing.T) {
	cases := []struct {
		in      string
		level   string
		message string
	}{
		{"2026-11-22 19:54:25 DEBUG healthz probe served", "DEBUG", "healthz probe served"},
		{"2026-11-22 19:54:20 INFO probe service listening on :19101", "INFO", "probe service listening on :19101"},
		{"2026-11-22 19:54:25 INFO \"GET /healthz HTTP/1.1\" 200 -", "INFO", "\"GET /healthz HTTP/1.1\" 200 -"},
		{"[WARN] retrying upstream", "WARN", "retrying upstream"},
		{"ERROR: disk full", "ERROR", "disk full"},
		{"level=debug slow query", "DEBUG", "slow query"},
		{"WARNING - cache miss", "WARN", "cache miss"},
		{"user hit the ERROR page", "INFO", "user hit the ERROR page"},
		{"plain line without any level", "INFO", "plain line without any level"},
	}
	for _, c := range cases {
		got := parseLine(c.in)
		if got.Level != c.level {
			t.Errorf("parseLine(%q).Level = %q, want %q", c.in, got.Level, c.level)
		}
		if got.Message != c.message {
			t.Errorf("parseLine(%q).Message = %q, want %q", c.in, got.Message, c.message)
		}
	}
}
