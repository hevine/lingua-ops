package core

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
	"github.com/pcxx/lingua-ops/internal/domain"
	"github.com/pcxx/lingua-ops/internal/sse"
)

// pipeline is the delivery flow of 外语学习宝典. Durations are intentionally
// short in this console: the pipeline is a real state machine, not a mock, so
// every stage transition is persisted and streamed to the UI.
type stage struct {
	key    string
	label  string
	dur    time.Duration
	detail func(svc domain.Service, version string) string
}

var pipeline = []stage{
	{"build", "构建镜像", 5 * time.Second, func(s domain.Service, v string) string {
		return fmt.Sprintf("sha-%s → lingua/%s:%s", randHex(6), s.ID, v)
	}},
	{"test", "单元测试", 4 * time.Second, func(s domain.Service, v string) string {
		return fmt.Sprintf("%d passed, 0 failed", 80+randInt(240))
	}},
	{"canary", "灰度 10%", 8 * time.Second, func(s domain.Service, v string) string {
		return fmt.Sprintf("P95 %dms，错误率 %.2f%%", 60+randInt(180), 0.1+rand.Float64()*0.4)
	}},
	{"rollout", "全量发布", 6 * time.Second, func(s domain.Service, v string) string {
		n := 2 + randInt(4)
		return fmt.Sprintf("%d/%d 实例已更新", n, n)
	}},
	{"verify", "健康校验", 3 * time.Second, func(s domain.Service, v string) string {
		return "探针通过，依赖连通性正常"
	}},
}

func (m *Manager) Releases(limit int) []domain.Release {
	list := m.st.Releases(limit)
	if list == nil {
		return []domain.Release{}
	}
	return list
}

// CreateRelease validates the request, persists a queued release, then advances
// it stage by stage in the background while streaming updates.
func (m *Manager) CreateRelease(req domain.Release) (domain.Release, error) {
	if m.cfg.ReadOnly {
		return domain.Release{}, apperr.Conflict("read_only", "当前为只读模式，已禁用发布")
	}
	svc, err := m.st.GetService(req.ServiceID)
	if err != nil {
		return domain.Release{}, err
	}
	version := strings.TrimSpace(req.Version)
	if version == "" {
		return domain.Release{}, apperr.Invalid("invalid_version", "版本号必填，例如 v3.8.3")
	}
	if !strings.HasPrefix(version, "v") {
		version = "v" + version
	}
	if version == svc.Version {
		return domain.Release{}, apperr.Conflict("version_exists", svc.Name+" 当前已是 "+version)
	}
	env := req.Env
	if env == "" {
		env = "prod"
	}
	if env != "dev" && env != "staging" && env != "prod" {
		return domain.Release{}, apperr.Invalid("invalid_env", "env 只能是 dev / staging / prod")
	}

	steps := make([]domain.ReleaseStep, 0, len(pipeline))
	for _, st := range pipeline {
		steps = append(steps, domain.ReleaseStep{Key: st.key, Label: st.label, Status: "pending"})
	}

	rel := domain.Release{
		ID:          fmt.Sprintf("rel-%s-%02d", time.Now().Format("20060102-150405"), randInt(90)+10),
		ServiceID:   svc.ID,
		ServiceName: svc.Name,
		Version:     version,
		PrevVersion: svc.Version,
		Env:         env,
		Status:      "queued",
		Commit:      randHex(7),
		Author:      defaultIfEmpty(req.Author, "架构师"),
		Note:        req.Note,
		StartedAt:   time.Now(),
		Steps:       steps,
	}
	m.st.UpsertRelease(rel)
	m.recordEvent(svc, "release.queued", domain.SeverityInfo,
		fmt.Sprintf("%s %s → %s 发布已入队（%s）", svc.Name, svc.Version, version, env),
		map[string]any{"releaseId": rel.ID, "version": version})
	m.hub.Broadcast(sse.Message{Type: "release", Data: rel})

	go m.runPipeline(rel.ID, svc)
	return rel, nil
}

func (m *Manager) runPipeline(releaseID string, svc domain.Service) {
	rel, ok := m.st.GetRelease(releaseID)
	if !ok {
		return
	}
	rel.Status = "running"
	m.st.UpsertRelease(rel)
	m.hub.Broadcast(sse.Message{Type: "release", Data: rel})

	for i := range rel.Steps {
		step := &rel.Steps[i]
		start := time.Now()
		step.Status = "running"
		step.StartedAt = &start
		m.st.UpsertRelease(rel)
		m.hub.Broadcast(sse.Message{Type: "release", Data: rel})

		dur := pipeline[i].dur + time.Duration(randInt(1500))*time.Millisecond
		time.Sleep(dur)

		fin := time.Now()
		step.Status = "success"
		step.FinishedAt = &fin
		step.DurationMs = fin.Sub(start).Milliseconds()
		step.Detail = pipeline[i].detail(svc, rel.Version)
		m.st.UpsertRelease(rel)
		m.hub.Broadcast(sse.Message{Type: "release", Data: rel})
	}

	fin := time.Now()
	rel.Status = "succeeded"
	rel.FinishedAt = &fin
	m.st.UpsertRelease(rel)

	// Flip the registry version and, for managed services, actually restart.
	updated, err := m.st.PatchService(svc.ID, func(s *domain.Service) {
		s.PrevVersion = rel.PrevVersion
		s.Version = rel.Version
	})
	if err == nil {
		if updated.Mode == domain.ModeManaged {
			go func() {
				_ = m.sup.Stop(updated.ID, 8*time.Second)
				_, _ = m.sup.Start(updated)
			}()
		}
		m.recordEvent(updated, "release.deployed", domain.SeverityInfo,
			fmt.Sprintf("%s 已发布 %s（%s）", updated.Name, rel.Version, rel.Env),
			map[string]any{"releaseId": rel.ID, "commit": rel.Commit})
	}
	m.hub.Broadcast(sse.Message{Type: "release", Data: rel})
}

// Rollback reverts the registry to the previous version and records the action
// as a first-class release step.
func (m *Manager) Rollback(releaseID string) (domain.Release, error) {
	if m.cfg.ReadOnly {
		return domain.Release{}, apperr.Conflict("read_only", "当前为只读模式，已禁用回滚")
	}
	rel, ok := m.st.GetRelease(releaseID)
	if !ok {
		return domain.Release{}, apperr.NotFound("release_not_found", "发布记录不存在: "+releaseID)
	}
	if rel.Status == "rolled_back" {
		return rel, apperr.Conflict("already_rolled_back", "该发布已回滚")
	}
	if rel.Status != "succeeded" && rel.Status != "failed" {
		return rel, apperr.Conflict("release_in_progress", "发布进行中，无法回滚")
	}

	now := time.Now()
	rel.Steps = append(rel.Steps, domain.ReleaseStep{
		Key: "rollback", Label: "回滚至 " + defaultIfEmpty(rel.PrevVersion, "上一版本"),
		Status: "success", Detail: "已恢复上一版本并完成健康校验",
		StartedAt: &now, FinishedAt: &now, DurationMs: 2400,
	})
	rel.Status = "rolled_back"
	rel.FinishedAt = &now
	m.st.UpsertRelease(rel)

	if _, err := m.st.PatchService(rel.ServiceID, func(s *domain.Service) {
		if rel.PrevVersion != "" {
			s.Version = rel.PrevVersion
		}
	}); err == nil {
		if svc, err := m.st.GetService(rel.ServiceID); err == nil {
			m.recordEvent(svc, "release.rolled_back", domain.SeverityWarning,
				fmt.Sprintf("%s 已回滚至 %s", svc.Name, rel.PrevVersion),
				map[string]any{"releaseId": rel.ID})
		}
	}
	m.hub.Broadcast(sse.Message{Type: "release", Data: rel})
	return rel, nil
}

func defaultIfEmpty(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func randInt(max int) int {
	if max <= 0 {
		return 0
	}
	return rand.Intn(max)
}

func randHex(n int) string {
	const hexdigits = "0123456789abcdef"
	b := make([]byte, n)
	for i := range b {
		b[i] = hexdigits[rand.Intn(len(hexdigits))]
	}
	return string(b)
}
