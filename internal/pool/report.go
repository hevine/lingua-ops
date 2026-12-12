package pool

import (
	"sync"
	"time"
)

const (
	reportTTL  = 10 * time.Minute
	maxReports = 8192
)

// reportStore 记住最近处理过的上报 ID：调用方超时重试/双重提交时，
// 第二次直接返回 duplicated，不再重复记账或重复刷新冷却。
type reportStore struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func newReportStore() *reportStore {
	return &reportStore{seen: map[string]time.Time{}}
}

// first 返回 true 表示这是第一次见到该 ID；空 ID 一律视为首次（不做去重）。
func (s *reportStore) first(id string, now time.Time) bool {
	if id == "" {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, at := range s.seen {
		if now.Sub(at) > reportTTL {
			delete(s.seen, key)
		}
	}
	if _, ok := s.seen[id]; ok {
		return false
	}
	if len(s.seen) >= maxReports {
		var oldestKey string
		var oldest time.Time
		for key, at := range s.seen {
			if oldestKey == "" || at.Before(oldest) {
				oldestKey, oldest = key, at
			}
		}
		if oldestKey != "" {
			delete(s.seen, oldestKey)
		}
	}
	s.seen[id] = now
	return true
}

// DuplicateReport reports whether this reportId was already handled recently.
func (m *Module) DuplicateReport(id string) bool {
	if m.reports == nil || id == "" {
		return false
	}
	return !m.reports.first(id, time.Now())
}
