package store

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/pcxx/lingua-ops/internal/domain"
	"github.com/pcxx/lingua-ops/internal/sim"
)

// AppendLog writes one captured stdout line of a managed process into the daily
// log file. Rotation is by date, cleanup by retention.
func (s *Store) AppendLog(svcID, line string) {
	now := time.Now()
	dir := s.dataPath("logs", svcID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	path := filepath.Join(dir, now.Format("2006-01-02")+".log")

	s.logMu.Lock()
	defer s.logMu.Unlock()
	f, ok := s.logWriters[path]
	if !ok {
		var err error
		f, err = os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return
		}
		s.logWriters[path] = f
	}
	_, _ = f.WriteString(now.Format("2006-01-02 15:04:05") + " " + line + "\n")
}

// LogQuery describes a log request.
type LogQuery struct {
	Service domain.Service
	Day     time.Time
	Level   string
	Search  string
	Limit   int
	Live    bool
}

// ReadLogs resolves the log source in priority order: configured file (observed
// mode), locally captured file (managed mode), then the deterministic simulator.
// The returned source string is surfaced in the UI so operators know what they
// are looking at.
func (s *Store) ReadLogs(q LogQuery) ([]domain.LogLine, string) {
	limit := q.Limit
	if limit <= 0 || limit > 2000 {
		limit = 400
	}
	var lines []domain.LogLine
	source := "synthetic"

	if logPath := s.ResolvePath(q.Service.LogPath); logPath != "" {
		if st, err := os.Stat(logPath); err == nil && !st.IsDir() {
			lines = parseFileTail(logPath, q.Day, 2<<20)
			source = "file"
		}
	}
	if lines == nil {
		local := s.dataPath("logs", q.Service.ID, q.Day.Format("2006-01-02")+".log")
		if st, err := os.Stat(local); err == nil && st.Size() > 0 {
			lines = parseFileTail(local, q.Day, 2<<20)
			source = "captured"
		}
	}
	if lines == nil {
		if !s.cfg.AllowSynthetic {
			return nil, "empty"
		}
		until := q.Day.Add(24 * time.Hour)
		if sameDay(q.Day, time.Now()) {
			until = time.Now()
		}
		lines = sim.GenerateDay(q.Service, q.Day, until)
	}

	// A log viewer is only useful if lines are in time order, so enforce it at the
	// boundary instead of trusting every source (file tail, captured stdout and the
	// synthetic generator all feed this slice).
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].At.Before(lines[j].At) })

	filtered := make([]domain.LogLine, 0, len(lines))
	for _, l := range lines {
		if q.Level != "" && !strings.EqualFold(l.Level, q.Level) {
			continue
		}
		if q.Search != "" && !strings.Contains(strings.ToLower(l.Message), strings.ToLower(q.Search)) {
			continue
		}
		filtered = append(filtered, l)
	}
	if len(filtered) > limit {
		filtered = filtered[len(filtered)-limit:]
	}
	return filtered, source
}

func parseFileTail(path string, day time.Time, maxBytes int64) []domain.LogLine {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return nil
	}
	offset := int64(0)
	if st.Size() > maxBytes {
		offset = st.Size() - maxBytes
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		return nil
	}
	text := string(raw)
	if offset > 0 {
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = text[i+1:]
		}
	}

	out := make([]domain.LogLine, 0, 512)
	for _, ln := range strings.Split(text, "\n") {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		parsed := parseLine(ln)
		if !sameDay(parsed.At, day) && !parsed.At.IsZero() {
			continue
		}
		out = append(out, parsed)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

var (
	tsPattern = regexp.MustCompile(`^\[?(\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}:\d{2}(?:[.,]\d+)?|\d{2}:\d{2}:\d{2}(?:[.,]\d+)?)\]?\s*`)
	// Anchored at the start of the payload so a word inside the message ("user hit
	// the ERROR page") is not mistaken for the level. Covers the bracketed and
	// colon-suffixed forms emitted by Go/Java/Python loggers:
	//   "INFO msg", "[INFO] msg", "INFO: msg", "INFO - msg", "level=INFO msg"
	levelPattern = regexp.MustCompile(`(?i)^\s*(?:level=)?\[?\s*(TRACE|DEBUG|INFO|NOTICE|WARN(?:ING)?|ERR(?:OR)?|FATAL|PANIC)\b\s*\]?\s*(?:[:|-]\s*)?`)
)

func parseLine(raw string) domain.LogLine {
	line := domain.LogLine{At: time.Now(), Level: "INFO", Message: raw}
	rest := raw

	if loc := tsPattern.FindStringSubmatch(raw); loc != nil {
		ts := strings.ReplaceAll(loc[1], ",", ".")
		ts = strings.ReplaceAll(ts, "T", " ")
		var layout string
		if len(ts) <= 8 {
			layout = "15:04:05"
			now := time.Now()
			parsed, err := time.ParseInLocation(layout, ts, time.Local)
			if err == nil {
				line.At = time.Date(now.Year(), now.Month(), now.Day(), parsed.Hour(), parsed.Minute(), parsed.Second(), 0, time.Local)
			}
		} else {
			layout = "2006-01-02 15:04:05"
			if strings.Contains(ts, ".") {
				layout = "2006-01-02 15:04:05.000"
			}
			if parsed, err := time.ParseInLocation(layout, ts, time.Local); err == nil {
				line.At = parsed
			}
		}
		rest = strings.TrimSpace(raw[len(loc[0]):])
	}

	if loc := levelPattern.FindStringSubmatchIndex(rest); loc != nil {
		lv := strings.ToUpper(rest[loc[2]:loc[3]])
		switch {
		case strings.HasPrefix(lv, "WARN"):
			lv = "WARN"
		case lv == "ERR":
			lv = "ERROR"
		}
		line.Level = lv
		// Strip the token from the message: the UI already renders a dedicated
		// level column, so leaving it here printed "DEBUG DEBUG healthz ...".
		rest = strings.TrimSpace(rest[loc[1]:])
	}
	line.Message = rest
	return line
}

func sameDay(a, b time.Time) bool {
	a, b = a.In(time.Local), b.In(time.Local)
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

// PruneLogs removes log files older than the retention window.
func (s *Store) PruneLogs(retentionDays int) int {
	root := s.dataPath("logs")
	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	removed := 0
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if info.ModTime().Before(cutoff) {
			if os.Remove(path) == nil {
				removed++
			}
		}
		return nil
	})
	return removed
}

// LogFiles lists the days available for a service (for the date picker).
func (s *Store) LogFiles(svcID string) []string {
	dir := s.dataPath("logs", svcID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".log") {
			out = append(out, strings.TrimSuffix(e.Name(), ".log"))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
}
