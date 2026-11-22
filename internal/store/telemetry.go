package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/domain"
)

// ring is a fixed-capacity circular buffer of samples. A console keeps 24h of
// high-resolution telemetry in memory; older points come from JSONL on disk.
type ring struct {
	buf   []domain.MetricSample
	start int
	count int
}

func newRing(capacity int) *ring {
	return &ring{buf: make([]domain.MetricSample, capacity)}
}

func (r *ring) push(s domain.MetricSample) {
	if r.count < len(r.buf) {
		r.buf[(r.start+r.count)%len(r.buf)] = s
		r.count++
		return
	}
	r.buf[r.start] = s
	r.start = (r.start + 1) % len(r.buf)
}

func (r *ring) since(t time.Time) []domain.MetricSample {
	ms := t.UnixMilli()
	out := make([]domain.MetricSample, 0, r.count)
	for i := 0; i < r.count; i++ {
		s := r.buf[(r.start+i)%len(r.buf)]
		if s.T >= ms {
			out = append(out, s)
		}
	}
	return out
}

func (r *ring) latest() (domain.MetricSample, bool) {
	if r.count == 0 {
		return domain.MetricSample{}, false
	}
	return r.buf[(r.start+r.count-1)%len(r.buf)], true
}

// AppendSample records a point in memory and downsamples it to JSONL once a
// minute per service, so a restart can restore history without bloating disk.
func (s *Store) AppendSample(svcID string, sample domain.MetricSample) {
	s.mu.Lock()
	r, ok := s.metrics[svcID]
	if !ok {
		r = newRing(ringCapacity)
		s.metrics[svcID] = r
	}
	r.push(sample)
	s.mu.Unlock()

	s.persistMu.Lock()
	last, seen := s.lastPersist[svcID]
	if !seen || sample.T-last.UnixMilli() >= 60_000 {
		s.lastPersist[svcID] = time.UnixMilli(sample.T)
		s.persistMu.Unlock()
		s.appendSampleJSONL(svcID, sample)
		return
	}
	s.persistMu.Unlock()
}

func (s *Store) appendSampleJSONL(svcID string, sample domain.MetricSample) {
	day := time.UnixMilli(sample.T).Format("2006-01-02")
	path := s.dataPath("metrics", day+".jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	row := struct {
		S string              `json:"s"`
		P domain.MetricSample `json:"p"`
	}{S: svcID, P: sample}
	_ = json.NewEncoder(f).Encode(row)
}

// Samples returns telemetry newer than `since`, merging the in-memory ring with
// disk history when the requested window predates the ring.
func (s *Store) Samples(svcID string, since time.Time) []domain.MetricSample {
	s.mu.RLock()
	r := s.metrics[svcID]
	var inMem []domain.MetricSample
	if r != nil {
		inMem = r.since(since)
	}
	s.mu.RUnlock()

	disk := s.samplesFromDisk(svcID, since)
	if len(disk) == 0 {
		return inMem
	}
	// disk points older than the ring's first point, then ring points
	cutoff := since.UnixMilli()
	if len(inMem) > 0 {
		cutoff = inMem[0].T
	}
	out := make([]domain.MetricSample, 0, len(disk)+len(inMem))
	for _, p := range disk {
		if p.T < cutoff && p.T >= since.UnixMilli() {
			out = append(out, p)
		}
	}
	return append(out, inMem...)
}

func (s *Store) samplesFromDisk(svcID string, since time.Time) []domain.MetricSample {
	now := time.Now()
	if since.Before(now.AddDate(0, 0, -3)) {
		since = now.AddDate(0, 0, -3)
	}
	var out []domain.MetricSample
	for d := 0; d <= 3; d++ {
		day := since.AddDate(0, 0, d).Format("2006-01-02")
		path := s.dataPath("metrics", day+".jsonl")
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range splitLines(raw) {
			var row struct {
				S string              `json:"s"`
				P domain.MetricSample `json:"p"`
			}
			if err := json.Unmarshal(line, &row); err != nil {
				continue
			}
			if row.S == svcID && row.P.T >= since.UnixMilli() {
				out = append(out, row.P)
			}
		}
	}
	return out
}

// LatestSample exposes the last point for a service (used for cold starts).
func (s *Store) LatestSample(svcID string) (domain.MetricSample, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if r, ok := s.metrics[svcID]; ok {
		return r.latest()
	}
	return domain.MetricSample{}, false
}

// ---- events ----------------------------------------------------------------

const maxEvents = 2000

func (s *Store) AppendEvent(evt domain.Event) {
	s.mu.Lock()
	s.events = append(s.events, evt)
	if len(s.events) > maxEvents {
		s.events = s.events[len(s.events)-maxEvents:]
	}
	s.mu.Unlock()

	path := s.dataPath("events.jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_ = json.NewEncoder(f).Encode(evt)
}

func (s *Store) Events(limit int) []domain.Event {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > len(s.events) {
		limit = len(s.events)
	}
	out := make([]domain.Event, 0, limit)
	for i := len(s.events) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, s.events[i])
	}
	return out
}

func (s *Store) loadEvents() {
	raw, err := os.ReadFile(s.dataPath("events.jsonl"))
	if err != nil {
		if s.cfg.AllowSynthetic {
			s.events = append(s.events, seedEvents()...)
			sort.SliceStable(s.events, func(i, j int) bool { return s.events[i].At.Before(s.events[j].At) })
		}
		return
	}
	var evts []domain.Event
	for _, line := range splitLines(raw) {
		var e domain.Event
		if err := json.Unmarshal(line, &e); err == nil {
			evts = append(evts, e)
		}
	}
	if len(evts) > maxEvents {
		evts = evts[len(evts)-maxEvents:]
	}
	s.events = evts
}

// ---- releases --------------------------------------------------------------

func (s *Store) loadReleases() error {
	path := s.dataPath("releases.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			for _, r := range seedReleases() {
				s.releases[r.ID] = r
			}
			return nil
		}
		return err
	}
	var list []domain.Release
	if err := json.Unmarshal(raw, &list); err != nil {
		return err
	}
	for _, r := range list {
		s.releases[r.ID] = r
	}
	return nil
}

func (s *Store) SaveReleases() error {
	s.mu.RLock()
	list := make([]domain.Release, 0, len(s.releases))
	for _, r := range s.releases {
		list = append(list, r)
	}
	s.mu.RUnlock()
	sortReleases(list)
	return writeJSONAtomic(s.dataPath("releases.json"), list)
}

func (s *Store) UpsertRelease(r domain.Release) {
	s.mu.Lock()
	s.releases[r.ID] = r
	s.mu.Unlock()
	_ = s.SaveReleases()
}

func (s *Store) GetRelease(id string) (domain.Release, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.releases[id]
	return r, ok
}

func (s *Store) Releases(limit int) []domain.Release {
	s.mu.RLock()
	list := make([]domain.Release, 0, len(s.releases))
	for _, r := range s.releases {
		list = append(list, r)
	}
	s.mu.RUnlock()
	sortReleases(list)
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	return list
}

func (s *Store) ReleasesFor(svcID string) []domain.Release {
	all := s.Releases(0)
	out := make([]domain.Release, 0, 4)
	for _, r := range all {
		if r.ServiceID == svcID {
			out = append(out, r)
		}
	}
	return out
}

func (s *Store) ActiveReleaseCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := 0
	for _, r := range s.releases {
		if r.Status == "running" || r.Status == "queued" {
			n++
		}
	}
	return n
}

// ---- misc ------------------------------------------------------------------

func splitLines(raw []byte) [][]byte {
	var out [][]byte
	start := 0
	for i, b := range raw {
		if b == '\n' {
			if i > start {
				out = append(out, raw[start:i])
			}
			start = i + 1
		}
	}
	if start < len(raw) {
		out = append(out, raw[start:])
	}
	return out
}

var _ = sync.Mutex{}
var _ = filepath.Join

func sortReleases(list []domain.Release) {
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].StartedAt.After(list[j].StartedAt)
	})
}
