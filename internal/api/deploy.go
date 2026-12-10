package api

import (
	"net/http"

	"github.com/pcxx/lingua-ops/internal/apperr"
	"github.com/pcxx/lingua-ops/internal/core"
	"github.com/pcxx/lingua-ops/internal/domain"
	"github.com/pcxx/lingua-ops/internal/httpx"
)

func (a *API) deployTargets(w http.ResponseWriter, r *http.Request) {
	targets, err := a.core.DeployTargets()
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if targets == nil {
		targets = []domain.DeployTarget{}
	}
	httpx.OK(w, map[string]any{"targets": targets, "dryRun": a.core.DeployDryRun()})
}

func (a *API) deployJobs(w http.ResponseWriter, r *http.Request) {
	limit := httpx.ParseIntParam(r, "limit", 40)
	httpx.OK(w, map[string]any{
		"jobs":   a.core.DeployJobs(limit),
		"active": a.st.ActiveDeployCount(),
	})
}

func (a *API) deployJob(w http.ResponseWriter, r *http.Request) {
	job, ok := a.core.DeployJob(r.PathValue("id"))
	if !ok {
		httpx.Fail(w, r, apperr.NotFound("deploy_job_not_found", "上线记录不存在"))
		return
	}
	httpx.OK(w, job)
}

func (a *API) runDeploy(w http.ResponseWriter, r *http.Request) {
	var req core.DeployRequest
	if err := decodeJSON(r, &req); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	job, err := a.core.CreateDeployJob(req)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, httpx.Envelope{Data: job})
}
