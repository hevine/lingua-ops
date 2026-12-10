// Package store is the repository layer. Services live in a JSON registry that
// an operator can version-control; telemetry lives in append-only JSONL so the
// console never loses history on restart. All writes are atomic (tmp + rename).
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
	"github.com/pcxx/lingua-ops/internal/config"
	"github.com/pcxx/lingua-ops/internal/domain"
)

type Store struct {
	cfg config.Config

	mu       sync.RWMutex
	services map[string]domain.Service
	metrics  map[string]*ring
	events   []domain.Event
	releases map[string]domain.Release
	deployJobs map[string]domain.DeployJob

	persistMu   sync.Mutex
	lastPersist map[string]time.Time

	logMu      sync.Mutex
	logWriters map[string]*os.File
}

type registryFile struct {
	Version  int              `json:"version"`
	Services []domain.Service `json:"services"`
}

const ringCapacity = 17280 // 24h at 5s resolution

func New(cfg config.Config) (*Store, error) {
	for _, dir := range []string{
		cfg.DataDir,
		filepath.Join(cfg.DataDir, "metrics"),
		filepath.Join(cfg.DataDir, "logs"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, apperr.Wrap("store_init", "无法创建数据目录", err)
		}
	}

	s := &Store{
		cfg:         cfg,
		services:    map[string]domain.Service{},
		metrics:     map[string]*ring{},
		releases:    map[string]domain.Release{},
		deployJobs:  map[string]domain.DeployJob{},
		lastPersist: map[string]time.Time{},
		logWriters:  map[string]*os.File{},
	}

	if err := s.loadRegistry(); err != nil {
		return nil, err
	}
	if err := s.loadReleases(); err != nil {
		return nil, err
	}
	if err := s.loadDeployJobs(); err != nil {
		return nil, err
	}
	s.loadEvents()
	return s, nil
}

func (s *Store) Config() config.Config { return s.cfg }

// ---- registry --------------------------------------------------------------

func (s *Store) loadRegistry() error {
	raw, err := os.ReadFile(s.cfg.RegistryPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return apperr.Wrap("registry_read", "无法读取服务清单", err)
		}
		if !s.cfg.AllowSynthetic {
			return apperr.NotFound("registry_missing", "服务清单不存在: "+s.cfg.RegistryPath)
		}
		seed := defaultServices()
		s.mu.Lock()
		for _, svc := range seed {
			s.services[svc.ID] = svc
		}
		s.mu.Unlock()
		return s.SaveRegistry()
	}

	var file registryFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return apperr.Invalid("registry_parse", "服务清单不是合法 JSON: "+err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, svc := range file.Services {
		if strings.TrimSpace(svc.ID) == "" {
			return apperr.Invalid("registry_invalid", "存在缺少 id 的服务条目")
		}
		if svc.DependsOn == nil {
			svc.DependsOn = []string{}
		}
		if svc.Version == "" {
			svc.Version = "v0.0.0"
		}
		if svc.Mode == "" {
			svc.Mode = domain.ModeDemo
		}
		s.services[svc.ID] = svc
	}
	return validateGraph(s.services)
}

func (s *Store) SaveRegistry() error {
	s.mu.RLock()
	svcs := make([]domain.Service, 0, len(s.services))
	for _, svc := range s.services {
		svcs = append(svcs, svc)
	}
	s.mu.RUnlock()
	sortServices(svcs)

	payload := registryFile{Version: 1, Services: svcs}
	return writeJSONAtomic(s.cfg.RegistryPath, payload)
}

func (s *Store) ListServices() []domain.Service {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]domain.Service, 0, len(s.services))
	for _, svc := range s.services {
		out = append(out, cloneService(svc))
	}
	sortServices(out)
	return out
}

func (s *Store) GetService(id string) (domain.Service, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	svc, ok := s.services[id]
	if !ok {
		return domain.Service{}, apperr.NotFound("service_not_found", "服务不存在: "+id)
	}
	return cloneService(svc), nil
}

// UpsertService validates identity + dependency edges, then persists.
func (s *Store) UpsertService(svc domain.Service) (domain.Service, error) {
	if err := validateService(svc); err != nil {
		return domain.Service{}, err
	}
	s.mu.Lock()
	now := time.Now()
	if existing, ok := s.services[svc.ID]; ok {
		svc.CreatedAt = existing.CreatedAt
		if svc.PrevVersion == "" {
			svc.PrevVersion = existing.PrevVersion
		}
	} else {
		svc.CreatedAt = now
	}
	svc.UpdatedAt = now

	candidate := make(map[string]domain.Service, len(s.services)+1)
	for k, v := range s.services {
		candidate[k] = v
	}
	candidate[svc.ID] = svc
	s.mu.Unlock()

	if err := validateGraph(candidate); err != nil {
		return domain.Service{}, err
	}

	s.mu.Lock()
	s.services[svc.ID] = svc
	s.mu.Unlock()

	if err := s.SaveRegistry(); err != nil {
		return domain.Service{}, err
	}
	return cloneService(svc), nil
}

// PatchService applies a mutation under lock, then persists the registry.
func (s *Store) PatchService(id string, mutate func(*domain.Service)) (domain.Service, error) {
	s.mu.Lock()
	svc, ok := s.services[id]
	if !ok {
		s.mu.Unlock()
		return domain.Service{}, apperr.NotFound("service_not_found", "服务不存在: "+id)
	}
	mutate(&svc)
	svc.UpdatedAt = time.Now()
	s.services[id] = svc
	s.mu.Unlock()

	if err := s.SaveRegistry(); err != nil {
		return domain.Service{}, err
	}
	return cloneService(svc), nil
}

func (s *Store) DeleteService(id string) error {
	s.mu.Lock()
	if _, ok := s.services[id]; !ok {
		s.mu.Unlock()
		return apperr.NotFound("service_not_found", "服务不存在: "+id)
	}
	for _, other := range s.services {
		for _, dep := range other.DependsOn {
			if dep == id {
				s.mu.Unlock()
				return apperr.Conflict("service_in_use", fmt.Sprintf("%s 仍依赖该服务，请先解除依赖", other.ID))
			}
		}
	}
	delete(s.services, id)
	delete(s.metrics, id)
	s.mu.Unlock()
	return s.SaveRegistry()
}

func validateService(svc domain.Service) error {
	if strings.TrimSpace(svc.ID) == "" {
		return apperr.Invalid("invalid_service", "服务 id 必填")
	}
	if strings.TrimSpace(svc.Name) == "" {
		return apperr.Invalid("invalid_service", "服务名称必填")
	}
	switch svc.Mode {
	case domain.ModeManaged:
		if strings.TrimSpace(svc.Command) == "" {
			return apperr.Invalid("invalid_service", "托管模式必须提供启动命令")
		}
	case domain.ModeObserved:
		// A bare port is enough: the collector resolves the pid from the listening
		// socket and probes health over HTTP. Requiring a pid here would reject the
		// most common onboarding case, and a stored pid goes stale on every restart.
		if svc.PID == 0 && svc.Port == 0 && svc.LogPath == "" {
			return apperr.Invalid("invalid_service", "只观测模式需提供端口、PID 或日志路径之一")
		}
	case domain.ModeDemo:
	default:
		return apperr.Invalid("invalid_service", "mode 只能是 managed / observed / demo")
	}
	if svc.Kind == "" {
		return apperr.Invalid("invalid_service", "kind 必填")
	}
	return nil
}

// validateGraph rejects unknown dependencies and cycles: a cycle would make the
// topology view meaningless and start-order undefined.
func validateGraph(services map[string]domain.Service) error {
	for _, svc := range services {
		for _, dep := range svc.DependsOn {
			if _, ok := services[dep]; !ok {
				return apperr.Invalid("unknown_dependency", fmt.Sprintf("%s 依赖了不存在的服务 %s", svc.ID, dep))
			}
			if dep == svc.ID {
				return apperr.Invalid("dependency_cycle", svc.ID+" 不能依赖自身")
			}
		}
	}
	state := map[string]int{} // 0 unvisited, 1 in-stack, 2 done
	var visit func(id string, path []string) error
	visit = func(id string, path []string) error {
		switch state[id] {
		case 1:
			return apperr.Invalid("dependency_cycle", "依赖成环: "+strings.Join(append(path, id), " → "))
		case 2:
			return nil
		}
		state[id] = 1
		svc, ok := services[id]
		if !ok {
			return nil
		}
		for _, dep := range svc.DependsOn {
			if err := visit(dep, append(path, id)); err != nil {
				return err
			}
		}
		state[id] = 2
		return nil
	}
	for id := range services {
		if err := visit(id, nil); err != nil {
			return err
		}
	}
	return nil
}

// Dependents returns the direct reverse edges of a service.
func (s *Store) Dependents(id string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []string
	for _, svc := range s.services {
		for _, dep := range svc.DependsOn {
			if dep == id {
				out = append(out, svc.ID)
			}
		}
	}
	sort.Strings(out)
	return out
}

// ---- helpers ---------------------------------------------------------------

func sortServices(list []domain.Service) {
	kindRank := map[domain.Kind]int{
		domain.KindEdge: 0, domain.KindBackend: 1, domain.KindASR: 2,
		domain.KindModel: 3, domain.KindWorker: 4, domain.KindStorage: 5,
	}
	sort.SliceStable(list, func(i, j int) bool {
		if kindRank[list[i].Kind] != kindRank[list[j].Kind] {
			return kindRank[list[i].Kind] < kindRank[list[j].Kind]
		}
		if list[i].Tier != list[j].Tier {
			return list[i].Tier < list[j].Tier
		}
		return list[i].Name < list[j].Name
	})
}

func cloneService(s domain.Service) domain.Service {
	if s.DependsOn != nil {
		s.DependsOn = append([]string(nil), s.DependsOn...)
	}
	if s.Args != nil {
		s.Args = append([]string(nil), s.Args...)
	}
	if s.Tags != nil {
		s.Tags = append([]string(nil), s.Tags...)
	}
	if s.Env != nil {
		env := make(map[string]string, len(s.Env))
		for k, v := range s.Env {
			env[k] = v
		}
		s.Env = env
	}
	return s
}

func writeJSONAtomic(path string, payload any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return apperr.Wrap("write_failed", "无法创建目录", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return apperr.Wrap("write_failed", "无法创建临时文件", err)
	}
	name := tmp.Name()
	defer os.Remove(name)

	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		tmp.Close()
		return apperr.Wrap("write_failed", "序列化失败", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return apperr.Wrap("write_failed", "落盘失败", err)
	}
	if err := tmp.Close(); err != nil {
		return apperr.Wrap("write_failed", "关闭临时文件失败", err)
	}
	if err := os.Rename(name, path); err != nil {
		return apperr.Wrap("write_failed", "替换目标文件失败", err)
	}
	return nil
}

func (s *Store) dataPath(parts ...string) string {
	all := append([]string{s.cfg.DataDir}, parts...)
	return filepath.Join(all...)
}

// Close releases cached file handles.
func (s *Store) Close() error {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	for k, f := range s.logWriters {
		_ = f.Sync()
		_ = f.Close()
		delete(s.logWriters, k)
	}
	return nil
}
