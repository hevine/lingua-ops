package pool

import (
	"sync"
	"time"
)

// leaseTTL 覆盖一次 LLM 调用的完整生命周期：调用方拿到候选后最多缓存 30s，
// 单次长输出通常几分钟；15 分钟足够，又不会让过期租约长期占内存。
const leaseTTL = 15 * time.Minute

// maxLeases 是内存里同时保留的租约上限，超出后淘汰最早过期的条目。
const maxLeases = 4096

// leaseEntry 是一次 dispatch 快照：哪个项目、拿到了哪些线路。
type leaseEntry struct {
	projectID string
	lines     map[string]bool
	expiresAt time.Time
}

type leaseStore struct {
	mu      sync.Mutex
	entries map[string]leaseEntry
}

func newLeaseStore() *leaseStore {
	return &leaseStore{entries: map[string]leaseEntry{}}
}

func (s *leaseStore) put(id, projectID string, lineIDs []string, now time.Time) {
	if id == "" {
		return
	}
	lines := make(map[string]bool, len(lineIDs))
	for _, lineID := range lineIDs {
		if lineID != "" {
			lines[lineID] = true
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked(now)
	if len(s.entries) >= maxLeases {
		s.evictSoonestLocked()
	}
	s.entries[id] = leaseEntry{projectID: projectID, lines: lines, expiresAt: now.Add(leaseTTL)}
}

func (s *leaseStore) get(id string, now time.Time) (leaseEntry, bool) {
	if id == "" {
		return leaseEntry{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.entries[id]
	if !ok {
		return leaseEntry{}, false
	}
	if !entry.expiresAt.After(now) {
		delete(s.entries, id)
		return leaseEntry{}, false
	}
	return entry, true
}

func (s *leaseStore) pruneLocked(now time.Time) {
	for id, entry := range s.entries {
		if !entry.expiresAt.After(now) {
			delete(s.entries, id)
		}
	}
}

func (s *leaseStore) evictSoonestLocked() {
	var soonestID string
	var soonest time.Time
	for id, entry := range s.entries {
		if soonestID == "" || entry.expiresAt.Before(soonest) {
			soonestID, soonest = id, entry.expiresAt
		}
	}
	if soonestID != "" {
		delete(s.entries, soonestID)
	}
}

// allowedLineSet 把项目的白名单转成集合；nil 表示不限制。
func allowedLineSet(project Project) map[string]bool {
	if len(project.AllowedLineIDs) == 0 {
		return nil
	}
	allowed := make(map[string]bool, len(project.AllowedLineIDs))
	for _, id := range project.AllowedLineIDs {
		allowed[id] = true
	}
	return allowed
}

// RememberLease 记录一次 dispatch 下发的线路集合，供 usage / failure 校验归属。
func (m *Module) RememberLease(id, projectID string, lines []Candidate) {
	if m.leases == nil || id == "" {
		return
	}
	ids := make([]string, 0, len(lines))
	for _, line := range lines {
		ids = append(ids, line.KeyID)
	}
	m.leases.put(id, projectID, ids, time.Now())
}

// AuthorizeReport 判断某个项目能否为 keyID 上报用量或失败。
//
// 租约有效时以租约为准：只能上报当时发给它的线路，且租约不能跨项目使用。
// 租约缺失或已过期时回落到项目可见性（沙箱隔离 + allowlist），保证老客户端
// 与手工排障上报不被误杀，同时挡住「拿自己的令牌去改别人线路状态」。
func (m *Module) AuthorizeReport(project Project, keyID, leaseID string) bool {
	if keyID == "" {
		return false
	}
	if entry, ok := m.leases.get(leaseID, time.Now()); ok {
		if entry.projectID != project.ID {
			return false
		}
		return entry.lines[keyID]
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	allowed := allowedLineSet(project)
	for i := range m.state.Lines {
		if m.state.Lines[i].ID == keyID {
			return lineVisible(m.state.Lines[i], allowed, project.Sandbox)
		}
	}
	return false
}
