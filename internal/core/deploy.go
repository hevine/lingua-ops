package core

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
	"github.com/pcxx/lingua-ops/internal/deploy"
	"github.com/pcxx/lingua-ops/internal/domain"
	"github.com/pcxx/lingua-ops/internal/sse"
)

// DeployRequest is the payload of POST /api/deploy/run.
type DeployRequest struct {
	TargetID string             `json:"targetId"`
	Scope    domain.DeployScope `json:"scope"`
	Version  string             `json:"version"`
	Author   string             `json:"author"`
	Note     string             `json:"note"`
}

// DeployTargets reloads the file on every call so operators can fix a target
// without restarting the console.
func (m *Manager) DeployTargets() ([]domain.DeployTarget, error) {
	return deploy.LoadTargets(m.cfg.DeployTargetsPath)
}

func (m *Manager) DeployJobs(limit int) []domain.DeployJob {
	return m.st.DeployJobs(limit)
}

func (m *Manager) DeployJob(id string) (domain.DeployJob, bool) {
	return m.st.GetDeployJob(id)
}

func (m *Manager) DeployDryRun() bool { return m.cfg.DeployDryRun }

// CreateDeployJob validates, persists a queued job and starts the real runner
// in the background. Every transition is broadcast on the same SSE channel as
// releases, so the deploy page updates without polling.
func (m *Manager) CreateDeployJob(req DeployRequest) (domain.DeployJob, error) {
	if m.cfg.ReadOnly {
		return domain.DeployJob{}, apperr.Conflict("read_only", "当前为只读模式，已禁用一键上线")
	}
	targets, err := m.DeployTargets()
	if err != nil {
		return domain.DeployJob{}, err
	}
	var target domain.DeployTarget
	found := false
	for _, t := range targets {
		if t.ID == req.TargetID {
			target, found = t, true
			break
		}
	}
	if !found {
		return domain.DeployJob{}, apperr.NotFound("deploy_target_not_found", "部署目标不存在: "+req.TargetID)
	}
	for _, j := range m.st.DeployJobs(0) {
		if j.TargetID == target.ID && (j.Status == "running" || j.Status == "queued") {
			return domain.DeployJob{}, apperr.Conflict("deploy_in_progress", target.Name+" 已有上线任务在进行中")
		}
	}

	// An explicit scope from the UI wins; an empty one inherits the target's.
	scope := req.Scope
	if !scope.Code && !scope.SDK && !scope.Data && !scope.Env {
		scope = target.Scope
	}
	if !scope.Code && !scope.SDK && !scope.Data && !scope.Env {
		return domain.DeployJob{}, apperr.Invalid("deploy_scope_empty", "至少勾选一项：代码 / SDK / 数据 / 配置")
	}
	version := strings.TrimSpace(req.Version)
	if version == "" {
		version = time.Now().Format("20060102-150405")
	}
	job := domain.DeployJob{
		ID:         fmt.Sprintf("dep-%s-%02d", time.Now().Format("20060102-150405"), time.Now().Nanosecond()/10000000),
		TargetID:   target.ID,
		TargetName: target.Name,
		Version:    version,
		Scope:      scope,
		DryRun:     m.cfg.DeployDryRun,
		Status:     "queued",
		Author:     defaultIfEmpty(req.Author, "架构师"),
		Note:       req.Note,
		StartedAt:  time.Now(),
		Steps:      deploy.PlannedSteps(scope),
	}
	m.st.UpsertDeployJob(job)
	m.recordDeployEvent(target, "deploy.queued", domain.SeverityInfo,
		fmt.Sprintf("%s 一键上线已入队（%s）", target.Name, deploy.HostKey(target)), job)
	m.hub.Broadcast(sse.Message{Type: "deploy", Data: job})

	go m.runDeploy(job, target)
	return job, nil
}

func (m *Manager) runDeploy(job domain.DeployJob, target domain.DeployTarget) {
	job.Status = "running"
	m.st.UpsertDeployJob(job)
	m.hub.Broadcast(sse.Message{Type: "deploy", Data: job})

	runner := deploy.New(m.cfg)
	ctx := context.Background()

	for i := range job.Steps {
		step := &job.Steps[i]
		start := time.Now()
		step.Status = "running"
		step.StartedAt = &start
		m.st.UpsertDeployJob(job)
		m.hub.Broadcast(sse.Message{Type: "deploy", Data: job})

		detail, output, err := runner.RunStage(ctx, step.Key, target, job)
		fin := time.Now()
		step.FinishedAt = &fin
		step.DurationMs = fin.Sub(start).Milliseconds()
		step.Detail = detail
		step.Output = output
		if err != nil {
			step.Status = "failed"
			step.Detail = err.Error()
			job.Status = "failed"
			for j := i + 1; j < len(job.Steps); j++ {
				job.Steps[j].Status = "skipped"
			}
			m.st.UpsertDeployJob(job)
			m.recordDeployEvent(target, "deploy.failed", domain.SeverityCritical,
				fmt.Sprintf("%s 上线失败于「%s」：%v", target.Name, step.Label, err), job)
			m.hub.Broadcast(sse.Message{Type: "deploy", Data: job})
			return
		}
		step.Status = "success"
		m.st.UpsertDeployJob(job)
		m.hub.Broadcast(sse.Message{Type: "deploy", Data: job})
	}

	fin := time.Now()
	job.Status = "succeeded"
	job.FinishedAt = &fin
	m.st.UpsertDeployJob(job)
	m.recordDeployEvent(target, "deploy.succeeded", domain.SeverityInfo,
		fmt.Sprintf("%s 已上线 %s（%s）", target.Name, job.Version, deploy.HostKey(target)), job)
	m.hub.Broadcast(sse.Message{Type: "deploy", Data: job})
}

func (m *Manager) recordDeployEvent(t domain.DeployTarget, typ, severity, message string, job domain.DeployJob) {
	svc := domain.Service{ID: t.ID, Name: t.Name, Kind: domain.KindBackend, Group: "部署目标"}
	m.recordEvent(svc, typ, severity, message, map[string]any{
		"jobId": job.ID, "targetId": t.ID, "version": job.Version, "dryRun": job.DryRun,
	})
}
