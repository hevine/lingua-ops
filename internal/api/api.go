// Package api is the controller layer: parse, call core, shape the response.
// No business rules live here.
package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
	"github.com/pcxx/lingua-ops/internal/config"
	"github.com/pcxx/lingua-ops/internal/core"
	"github.com/pcxx/lingua-ops/internal/domain"
	"github.com/pcxx/lingua-ops/internal/httpx"
	"github.com/pcxx/lingua-ops/internal/sse"
	"github.com/pcxx/lingua-ops/internal/store"
)

type API struct {
	core *core.Manager
	hub  *sse.Hub
	cfg  config.Config
	st   *store.Store
}

func New(mgr *core.Manager, hub *sse.Hub, cfg config.Config, st *store.Store) *API {
	return &API{core: mgr, hub: hub, cfg: cfg, st: st}
}

func (a *API) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", a.health)
	mux.HandleFunc("GET /api/ready", a.ready)
	mux.HandleFunc("GET /api/overview", a.overview)
	mux.HandleFunc("GET /api/services", a.listServices)
	mux.HandleFunc("POST /api/services", a.createService)
	mux.HandleFunc("GET /api/services/{id}", a.getService)
	mux.HandleFunc("PATCH /api/services/{id}", a.patchService)
	mux.HandleFunc("DELETE /api/services/{id}", a.deleteService)
	mux.HandleFunc("POST /api/services/{id}/start", a.startService)
	mux.HandleFunc("POST /api/services/{id}/stop", a.stopService)
	mux.HandleFunc("POST /api/services/{id}/restart", a.restartService)
	mux.HandleFunc("POST /api/services/start-all", a.startAllServices)
	mux.HandleFunc("POST /api/services/stop-all", a.stopAllServices)
	mux.HandleFunc("GET /api/services/{id}/metrics", a.metrics)
	mux.HandleFunc("GET /api/services/{id}/logs", a.logs)
	mux.HandleFunc("GET /api/services/{id}/detail", a.detail)
	mux.HandleFunc("GET /api/graph", a.graph)
	mux.HandleFunc("GET /api/events", a.events)
	mux.HandleFunc("GET /api/alerts", a.alerts)
	mux.HandleFunc("GET /api/releases", a.listReleases)
	mux.HandleFunc("POST /api/releases", a.createRelease)
	mux.HandleFunc("POST /api/releases/{id}/rollback", a.rollback)
	mux.HandleFunc("GET /api/deploy/targets", a.deployTargets)
	mux.HandleFunc("GET /api/deploy/jobs", a.deployJobs)
	mux.HandleFunc("GET /api/deploy/jobs/{id}", a.deployJob)
	mux.HandleFunc("POST /api/deploy/run", a.runDeploy)
	mux.HandleFunc("GET /api/stream", a.hub.Serve)
	mux.HandleFunc("GET /api/meta", a.meta)

	return mux
}

func (a *API) health(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, map[string]any{
		"status":  "ok",
		"env":     a.cfg.Env,
		"now":     time.Now(),
		"clients": a.hub.Clients(),
	})
}

func (a *API) ready(w http.ResponseWriter, r *http.Request) {
	svcs := a.st.ListServices()
	httpx.OK(w, map[string]any{
		"status":   "ready",
		"services": len(svcs),
		"registry": a.cfg.RegistryPath,
		"dataDir":  a.cfg.DataDir,
	})
}

func (a *API) meta(w http.ResponseWriter, r *http.Request) {
	hostProvider, serviceProvider := a.core.MetricsProviders()
	httpx.OK(w, map[string]any{
		"env":             a.cfg.Env,
		"registry":        a.cfg.RegistryPath,
		"dataDir":         a.cfg.DataDir,
		"intervalSec":     int(a.cfg.MetricsInterval.Seconds()),
		"readOnly":        a.cfg.ReadOnly,
		"synthetic":       a.cfg.AllowSynthetic,
		"retention":       a.cfg.LogRetentionDays,
		"authRequired":    a.cfg.APIToken != "",
		"metricsSource":   a.cfg.MetricsSource,
		"hostProvider":    hostProvider,
		"serviceProvider": serviceProvider,
		"cgroupRoot":      a.cfg.CgroupRoot,
		"cadvisorUrl":     a.cfg.CadvisorURL,
		"sourceMeta":      a.core.SourceMeta(),
	})
}

func (a *API) overview(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, a.core.Overview())
}

func (a *API) listServices(w http.ResponseWriter, r *http.Request) {
	view := a.core.Services()
	httpx.OK(w, map[string]any{"services": view, "total": len(view)})
}

func (a *API) getService(w http.ResponseWriter, r *http.Request) {
	svc, err := a.core.Service(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, svc)
}

func (a *API) detail(w http.ResponseWriter, r *http.Request) {
	d, err := a.core.Detail(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, d)
}

func (a *API) createService(w http.ResponseWriter, r *http.Request) {
	var svc domain.Service
	if err := decodeJSON(r, &svc); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	created, err := a.core.CreateService(svc)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, httpx.Envelope{Data: created})
}

type servicePatch struct {
	Name        *string            `json:"name"`
	Kind        *string            `json:"kind"`
	Group       *string            `json:"group"`
	Description *string            `json:"description"`
	Owner       *string            `json:"owner"`
	Tier        *int               `json:"tier"`
	Mode        *string            `json:"mode"`
	Cwd         *string            `json:"cwd"`
	Command     *string            `json:"command"`
	Args        *[]string          `json:"args"`
	Env         *map[string]string `json:"env"`
	Port        *int               `json:"port"`
	HealthPath  *string            `json:"healthPath"`
	HealthHost  *string            `json:"healthHost"`
	Container   *string            `json:"container"`
	LogSource   *string            `json:"logSource"`
	PID         *int               `json:"pid"`
	LogPath     *string            `json:"logPath"`
	RepoURL     *string            `json:"repoUrl"`
	Branch      *string            `json:"branch"`
	Version     *string            `json:"version"`
	DependsOn   *[]string          `json:"dependsOn"`
	Tags        *[]string          `json:"tags"`
	AutoStart   *bool              `json:"autoStart"`
}

func (a *API) patchService(w http.ResponseWriter, r *http.Request) {
	var patch servicePatch
	if err := decodeJSON(r, &patch); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	view, err := a.core.UpdateService(r.PathValue("id"), func(s *domain.Service) {
		if patch.Name != nil {
			s.Name = *patch.Name
		}
		if patch.Kind != nil {
			s.Kind = domain.Kind(*patch.Kind)
		}
		if patch.Group != nil {
			s.Group = *patch.Group
		}
		if patch.Description != nil {
			s.Description = *patch.Description
		}
		if patch.Owner != nil {
			s.Owner = *patch.Owner
		}
		if patch.Tier != nil {
			s.Tier = *patch.Tier
		}
		if patch.Mode != nil {
			s.Mode = domain.Mode(*patch.Mode)
		}
		if patch.Cwd != nil {
			s.Cwd = *patch.Cwd
		}
		if patch.Command != nil {
			s.Command = *patch.Command
		}
		if patch.Args != nil {
			s.Args = *patch.Args
		}
		if patch.Env != nil {
			s.Env = *patch.Env
		}
		if patch.Port != nil {
			s.Port = *patch.Port
		}
		if patch.HealthPath != nil {
			s.HealthPath = *patch.HealthPath
		}
		if patch.HealthHost != nil {
			s.HealthHost = *patch.HealthHost
		}
		if patch.Container != nil {
			s.Container = *patch.Container
		}
		if patch.LogSource != nil {
			s.LogSource = *patch.LogSource
		}
		if patch.PID != nil {
			s.PID = *patch.PID
		}
		if patch.LogPath != nil {
			s.LogPath = *patch.LogPath
		}
		if patch.RepoURL != nil {
			s.RepoURL = *patch.RepoURL
		}
		if patch.Branch != nil {
			s.Branch = *patch.Branch
		}
		if patch.Version != nil {
			s.Version = *patch.Version
		}
		if patch.DependsOn != nil {
			s.DependsOn = *patch.DependsOn
		}
		if patch.Tags != nil {
			s.Tags = *patch.Tags
		}
		if patch.AutoStart != nil {
			s.AutoStart = *patch.AutoStart
		}
	})
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, view)
}

func (a *API) deleteService(w http.ResponseWriter, r *http.Request) {
	if err := a.core.DeleteService(r.PathValue("id")); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, httpx.Envelope{Data: map[string]any{"deleted": true}})
}

func (a *API) startService(w http.ResponseWriter, r *http.Request) {
	view, err := a.core.Start(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, view)
}

func (a *API) stopService(w http.ResponseWriter, r *http.Request) {
	view, err := a.core.Stop(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, view)
}

func (a *API) restartService(w http.ResponseWriter, r *http.Request) {
	view, err := a.core.Restart(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, view)
}

func (a *API) startAllServices(w http.ResponseWriter, r *http.Request) {
	res, err := a.core.StartAll()
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, res)
}

func (a *API) stopAllServices(w http.ResponseWriter, r *http.Request) {
	res, err := a.core.StopAll()
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, res)
}

func (a *API) metrics(w http.ResponseWriter, r *http.Request) {
	window, err := parseWindow(r.URL.Query().Get("window"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	samples, err := a.core.Metrics(r.PathValue("id"), window)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	maxPoints := httpx.ParseIntParam(r, "points", 180)
	httpx.OK(w, map[string]any{
		"samples": downsample(samples, maxPoints),
		"window":  window.String(),
		"raw":     len(samples),
	})
}

func (a *API) logs(w http.ResponseWriter, r *http.Request) {
	day := time.Now()
	if raw := r.URL.Query().Get("date"); raw != "" {
		parsed, err := time.ParseInLocation("2006-01-02", raw, time.Local)
		if err != nil {
			httpx.Fail(w, r, apperr.Invalid("invalid_date", "date 需为 YYYY-MM-DD"))
			return
		}
		day = parsed
	}
	limit := httpx.ParseIntParam(r, "limit", 300)
	lines, source, err := a.core.Logs(r.PathValue("id"), day, r.URL.Query().Get("level"), r.URL.Query().Get("q"), limit)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{
		"lines":  lines,
		"source": source,
		"date":   day.Format("2006-01-02"),
		"count":  len(lines),
	})
}

func (a *API) graph(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, a.core.Graph())
}

func (a *API) events(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, map[string]any{"events": a.core.Events(httpx.ParseIntParam(r, "limit", 60))})
}

func (a *API) alerts(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, map[string]any{"alerts": a.core.Alerts()})
}

func (a *API) listReleases(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, map[string]any{"releases": a.core.Releases(httpx.ParseIntParam(r, "limit", 40))})
}

func (a *API) createRelease(w http.ResponseWriter, r *http.Request) {
	var req domain.Release
	if err := decodeJSON(r, &req); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	rel, err := a.core.CreateRelease(req)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, httpx.Envelope{Data: rel})
}

func (a *API) rollback(w http.ResponseWriter, r *http.Request) {
	rel, err := a.core.Rollback(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, rel)
}

// ---- helpers ---------------------------------------------------------------

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		return apperr.Invalid("invalid_body", "请求体不是合法 JSON: "+err.Error())
	}
	return nil
}

func parseWindow(raw string) (time.Duration, error) {
	if raw == "" {
		return time.Hour, nil
	}
	switch strings.ToLower(raw) {
	case "30m":
		return 30 * time.Minute, nil
	case "1h":
		return time.Hour, nil
	case "3h":
		return 3 * time.Hour, nil
	case "6h":
		return 6 * time.Hour, nil
	case "12h":
		return 12 * time.Hour, nil
	case "24h", "1d":
		return 24 * time.Hour, nil
	}
	if d, err := time.ParseDuration(raw); err == nil && d > 0 && d <= 72*time.Hour {
		return d, nil
	}
	return 0, apperr.Invalid("invalid_window", "window 支持 30m/1h/3h/6h/12h/24h")
}

// downsample bucket-averages samples so the chart receives a bounded payload
// regardless of the selected window.
func downsample(samples []domain.MetricSample, maxPoints int) []domain.MetricSample {
	if maxPoints < 10 {
		maxPoints = 180
	}
	if len(samples) <= maxPoints {
		if samples == nil {
			return []domain.MetricSample{}
		}
		return samples
	}
	bucket := float64(len(samples)) / float64(maxPoints)
	out := make([]domain.MetricSample, 0, maxPoints)
	for i := 0; i < maxPoints; i++ {
		start := int(float64(i) * bucket)
		end := int(float64(i+1) * bucket)
		if start >= len(samples) {
			break
		}
		if end > len(samples) {
			end = len(samples)
		}
		if end <= start {
			continue
		}
		var cpu, memPct float64
		var mem int64
		var threads, latency int
		var n int
		for _, s := range samples[start:end] {
			cpu += s.CPU
			mem += s.Mem
			memPct += s.MemPct
			threads += s.Threads
			latency += s.LatencyMs
			n++
		}
		if n == 0 {
			continue
		}
		out = append(out, domain.MetricSample{
			T:         samples[start].T,
			CPU:       round1(cpu / float64(n)),
			Mem:       mem / int64(n),
			MemPct:    round1(memPct / float64(n)),
			Threads:   threads / n,
			LatencyMs: latency / n,
			Status:    samples[end-1].Status,
			Source:    samples[end-1].Source,
		})
	}
	return out
}

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

var _ = strconv.Itoa
