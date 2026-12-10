package store

import (
	"encoding/json"
	"os"
	"sort"

	"github.com/pcxx/lingua-ops/internal/domain"
)

// ---- deploy jobs -----------------------------------------------------------
// Same durability contract as releases: atomic tmp+rename, no history loss on
// restart. A job carries full step output so a failed run can be diagnosed
// after the console is closed.

func (s *Store) loadDeployJobs() error {
	raw, err := os.ReadFile(s.dataPath("deploy-jobs.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var list []domain.DeployJob
	if err := json.Unmarshal(raw, &list); err != nil {
		return err
	}
	for _, j := range list {
		s.deployJobs[j.ID] = j
	}
	return nil
}

func (s *Store) SaveDeployJobs() error {
	s.mu.RLock()
	list := make([]domain.DeployJob, 0, len(s.deployJobs))
	for _, j := range s.deployJobs {
		list = append(list, j)
	}
	s.mu.RUnlock()
	sort.Slice(list, func(i, j int) bool { return list[i].StartedAt.After(list[j].StartedAt) })
	return writeJSONAtomic(s.dataPath("deploy-jobs.json"), list)
}

func (s *Store) UpsertDeployJob(j domain.DeployJob) {
	s.mu.Lock()
	s.deployJobs[j.ID] = j
	s.mu.Unlock()
	_ = s.SaveDeployJobs()
}

func (s *Store) GetDeployJob(id string) (domain.DeployJob, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	j, ok := s.deployJobs[id]
	return j, ok
}

func (s *Store) DeployJobs(limit int) []domain.DeployJob {
	s.mu.RLock()
	list := make([]domain.DeployJob, 0, len(s.deployJobs))
	for _, j := range s.deployJobs {
		list = append(list, j)
	}
	s.mu.RUnlock()
	sort.Slice(list, func(i, j int) bool { return list[i].StartedAt.After(list[j].StartedAt) })
	if limit > 0 && len(list) > limit {
		list = list[:limit]
	}
	return list
}

func (s *Store) ActiveDeployCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := 0
	for _, j := range s.deployJobs {
		if j.Status == "running" || j.Status == "queued" {
			n++
		}
	}
	return n
}
