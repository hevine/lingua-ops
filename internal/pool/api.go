// HTTP surface of the pool module, mounted at /api/pool/.
//
// Two trust levels share one mux:
//   - project endpoints (dispatch / usage / failure): Bearer token issued per
//     project at registration; key plaintext leaves only over loopback;
//   - admin endpoints (lines / packs / projects / stats): the console-wide
//     APP_API_TOKEN, enforced only when one is configured — same policy as the
//     rest of the panel.
package pool

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
	"github.com/pcxx/lingua-ops/internal/httpx"
)

const dispatchTTL = 60 * time.Second

// EventSink lets the console route pool failures into events.jsonl / SSE
// without the pool module depending on store or sse.
type EventSink func(eventType, severity, message string)

type API struct {
	mod      *Module
	apiToken string
	logger   *slog.Logger
	onEvent  EventSink
	mux      *http.ServeMux
}

// NewAPI builds the /api/pool/ handler. apiToken is the console-wide token
// (empty = panel is open, as today); logger feeds the shared middleware chain.
func NewAPI(mod *Module, apiToken string, logger *slog.Logger) *API {
	a := &API{mod: mod, apiToken: apiToken, logger: logger, mux: http.NewServeMux()}

	mux := a.mux

	// project endpoints
	mux.HandleFunc("GET /api/pool/dispatch", a.dispatch)
	mux.HandleFunc("POST /api/pool/usage", a.usage)
	mux.HandleFunc("POST /api/pool/failure", a.failure)

	// admin endpoints (panel)
	mux.HandleFunc("GET /api/pool/providers", a.admin(a.listProviders))
	mux.HandleFunc("POST /api/pool/providers", a.admin(a.addProvider))
	mux.HandleFunc("PATCH /api/pool/providers/{id}", a.admin(a.patchProvider))
	mux.HandleFunc("PUT /api/pool/providers/{id}/key", a.admin(a.setProviderKey))
	mux.HandleFunc("DELETE /api/pool/providers/{id}", a.admin(a.deleteProvider))
	mux.HandleFunc("GET /api/pool/lines", a.admin(a.listLines))
	mux.HandleFunc("POST /api/pool/lines", a.admin(a.addLine))
	mux.HandleFunc("PATCH /api/pool/lines/{id}", a.admin(a.patchLine))
	mux.HandleFunc("DELETE /api/pool/lines/{id}", a.admin(a.deleteLine))
	mux.HandleFunc("POST /api/pool/lines/{id}/reset", a.admin(a.resetLine))
	mux.HandleFunc("POST /api/pool/lines/{id}/test", a.admin(a.testLine))
	mux.HandleFunc("POST /api/pool/lines/reorder", a.admin(a.reorderLines))
	mux.HandleFunc("GET /api/pool/packs", a.admin(a.listPacks))
	mux.HandleFunc("POST /api/pool/packs", a.admin(a.addPack))
	mux.HandleFunc("PATCH /api/pool/packs/{id}", a.admin(a.patchPack))
	mux.HandleFunc("DELETE /api/pool/packs/{id}", a.admin(a.deletePack))
	mux.HandleFunc("GET /api/pool/projects", a.admin(a.listProjects))
	mux.HandleFunc("POST /api/pool/projects", a.admin(a.addProject))
	mux.HandleFunc("PATCH /api/pool/projects/{id}", a.admin(a.patchProject))
	mux.HandleFunc("DELETE /api/pool/projects/{id}", a.admin(a.deleteProject))
	mux.HandleFunc("GET /api/pool/stats", a.admin(a.stats))

	return a
}

// ServeHTTP delegates to the pool route table.
func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.mux.ServeHTTP(w, r) }

// SetEventSink wires failure reports into the console's event log.
func (a *API) SetEventSink(fn EventSink) { a.onEvent = fn }

func (a *API) bearer(r *http.Request) string {
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}

// requireProject authenticates a pool consumer. The project query param must
// agree with the token to prevent one project reading another's candidates.
// A token that resolves to a disabled project gets a distinct message so the
// caller knows to flip the switch in the panel instead of rotating its key.
func (a *API) requireProject(w http.ResponseWriter, r *http.Request) (string, bool) {
	project, ok := a.mod.ProjectByToken(a.bearer(r))
	if !ok {
		httpx.Fail(w, r, apperr.Forbidden("pool_unauthorized", "项目令牌缺失或无效"))
		return "", false
	}
	if !project.AllowDispatch {
		httpx.Fail(w, r, apperr.Forbidden("pool_project_disabled", "该调用方已在服务治理台被停用，暂不允许使用模型池"))
		return "", false
	}
	if asked := r.URL.Query().Get("project"); asked != "" && asked != project.ID {
		httpx.Fail(w, r, apperr.Forbidden("pool_project_mismatch", "令牌与 project 参数不一致"))
		return "", false
	}
	return project.ID, true
}

// admin wraps a panel handler with the console-wide token check.
func (a *API) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.apiToken != "" && a.bearer(r) != a.apiToken {
			httpx.Fail(w, r, apperr.Forbidden("unauthorized", "访问令牌缺失或无效"))
			return
		}
		next(w, r)
	}
}

// ---- project endpoints -------------------------------------------------------

func (a *API) dispatch(w http.ResponseWriter, r *http.Request) {
	project, ok := a.requireProject(w, r)
	if !ok {
		return
	}
	profile, valid := ValidProfile(r.URL.Query().Get("profile"))
	if !valid {
		httpx.Fail(w, r, apperr.Invalid("invalid_profile", "profile 支持 balanced/interactive/long-output/deep/vision"))
		return
	}
	exclude := map[string]bool{}
	for _, id := range strings.Split(r.URL.Query().Get("exclude"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			exclude[id] = true
		}
	}

	lines, stopped, fellBack := a.mod.Dispatch(profile, exclude)
	lease := newLeaseID()
	if a.logger != nil {
		a.logger.Info("pool dispatch",
			"project", project, "profile", string(profile),
			"lines", len(lines), "fellBack", fellBack, "lease", lease)
	}
	httpx.OK(w, map[string]any{
		"lines":         lines,
		"stoppedModels": stopped,
		"leaseId":       lease,
		"ttlMs":         dispatchTTL.Milliseconds(),
	})
}

type usageRequest struct {
	Project          string `json:"project"`
	KeyID            string `json:"keyId"`
	ProviderID       string `json:"providerId"`
	Model            string `json:"model"`
	PromptTokens     int64  `json:"promptTokens"`
	CompletionTokens int64  `json:"completionTokens"`
	LatencyMs        int64  `json:"latencyMs"`
	OK               bool   `json:"ok"`
	Kind             string `json:"kind"`
	// Unit + Amount: P5 reservation for non-token usage; recorded, not deducted.
	Unit   string `json:"unit"`
	Amount int64  `json:"amount"`
}

func (a *API) usage(w http.ResponseWriter, r *http.Request) {
	project, ok := a.requireProject(w, r)
	if !ok {
		return
	}
	var req usageRequest
	if err := decodeBody(r, &req); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if req.Model == "" || req.ProviderID == "" {
		httpx.Fail(w, r, apperr.Invalid("invalid_usage", "providerId 与 model 必填"))
		return
	}
	record := UsageRecord{
		Ts: time.Now(), Project: project, ProviderID: req.ProviderID, Model: req.Model,
		KeyID: req.KeyID, PromptTokens: req.PromptTokens, CompletionTokens: req.CompletionTokens,
		LatencyMs: req.LatencyMs, OK: req.OK, Kind: strings.TrimSpace(req.Kind),
		Unit: strings.TrimSpace(req.Unit), Amount: req.Amount,
	}
	if err := a.mod.RecordUsage(record); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	// 成功即清冷却并记成功（对齐 markPoolSuccess），调用方不用再发一条上报。
	if req.OK && req.KeyID != "" {
		_ = a.mod.MarkSuccess(req.KeyID)
	}
	httpx.OK(w, map[string]any{"accepted": true})
}

type failureRequest struct {
	Project    string `json:"project"`
	KeyID      string `json:"keyId"`
	Model      string `json:"model"`
	Status     int    `json:"status"`
	Reason     string `json:"reason"`
	Message    string `json:"message"`
	Kind       string `json:"kind"`
	CooldownMs int64  `json:"cooldownMs"`
}

func (a *API) failure(w http.ResponseWriter, r *http.Request) {
	project, ok := a.requireProject(w, r)
	if !ok {
		return
	}
	var req failureRequest
	if err := decodeBody(r, &req); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if req.KeyID == "" {
		httpx.Fail(w, r, apperr.Invalid("invalid_failure", "keyId 必填"))
		return
	}

	// 客户端已按 TS 规则分类时直接采用（单一事实源，避免两边判定漂移）；
	// 否则用移植的同一套规则在服务端兜底分类。
	info := FailureInfo{Kind: req.Kind, CooldownMs: req.CooldownMs, Message: req.Message}
	if req.Kind == "" || req.CooldownMs <= 0 {
		body := req.Message
		if req.Reason != "" {
			body = req.Reason + " " + req.Message
		}
		info = ClassifyFailure(req.Status, body, time.Now())
		if info.Kind == "transient" && req.Reason == "timeout" {
			info.Message = req.Message
		}
	}
	if err := a.mod.MarkFailure(req.KeyID, info); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if a.onEvent != nil {
		a.onEvent("pool.line.failure", "warning",
			"模型池线路进入冷却 ["+project+"] "+req.KeyID+" "+info.Message)
	}
	httpx.OK(w, map[string]any{
		"applied":       true,
		"kind":          info.Kind,
		"cooldownUntil": time.Now().Add(time.Duration(info.CooldownMs) * time.Millisecond).Format(time.RFC3339),
	})
}

// ---- admin endpoints (panel) -------------------------------------------------

func (a *API) listProviders(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, map[string]any{"providers": a.mod.ListProviderViews()})
}

func (a *API) addProvider(w http.ResponseWriter, r *http.Request) {
	var input AddProviderInput
	if err := decodeBody(r, &input); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	view, err := a.mod.AddProvider(input)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, httpx.Envelope{Data: view})
}

func (a *API) patchProvider(w http.ResponseWriter, r *http.Request) {
	var patch PatchProviderInput
	if err := decodeBody(r, &patch); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := a.mod.PatchProvider(r.PathValue("id"), patch); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	for _, view := range a.mod.ListProviderViews() {
		if view.ID == r.PathValue("id") {
			httpx.OK(w, view)
			return
		}
	}
	httpx.Fail(w, r, apperr.NotFound("provider_not_found", "平台不存在: "+r.PathValue("id")))
}

// setProviderKey: the platform-unified key. Plaintext only crosses loopback in
// the request body; what touches the disk is the sealed v1 blob. Empty body
// key clears the key.
func (a *API) setProviderKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		APIKey string `json:"apiKey"`
	}
	if err := decodeBody(r, &body); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := a.mod.SetProviderKey(r.PathValue("id"), body.APIKey); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	for _, view := range a.mod.ListProviderViews() {
		if view.ID == r.PathValue("id") {
			httpx.OK(w, view)
			return
		}
	}
	httpx.Fail(w, r, apperr.NotFound("provider_not_found", "平台不存在: "+r.PathValue("id")))
}

func (a *API) deleteProvider(w http.ResponseWriter, r *http.Request) {
	if err := a.mod.DeleteProvider(r.PathValue("id")); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"deleted": true})
}

// testLine runs the modality probe. The result is persisted on the line and
// mirrored into events.jsonl so the operator can audit every real call.
func (a *API) testLine(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Generate bool `json:"generate"`
	}
	if r.ContentLength > 0 {
		if err := decodeBody(r, &body); err != nil {
			httpx.Fail(w, r, err)
			return
		}
	} else {
		defer r.Body.Close()
	}
	result, err := a.mod.TestLine(r.PathValue("id"), body.Generate)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if a.onEvent != nil {
		severity, verdict := "info", "通过"
		if !result.OK {
			severity, verdict = "warning", "失败"
		}
		a.onEvent("pool.line.test", severity,
			fmt.Sprintf("测通%s [%s] %s · %s", verdict, result.Modality, r.PathValue("id"), result.Summary))
	}
	httpx.OK(w, result)
}

func (a *API) listLines(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, map[string]any{"lines": a.mod.ListLineViews()})
}

func (a *API) addLine(w http.ResponseWriter, r *http.Request) {
	var input AddLineInput
	if err := decodeBody(r, &input); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	view, err := a.mod.AddLine(input)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, httpx.Envelope{Data: view})
}

func (a *API) patchLine(w http.ResponseWriter, r *http.Request) {
	var patch PatchLineInput
	if err := decodeBody(r, &patch); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := a.mod.PatchLine(r.PathValue("id"), patch); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	view, err := a.mod.LineView(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, view)
}

func (a *API) deleteLine(w http.ResponseWriter, r *http.Request) {
	if err := a.mod.DeleteLine(r.PathValue("id")); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"deleted": true})
}

func (a *API) resetLine(w http.ResponseWriter, r *http.Request) {
	if err := a.mod.ResetLine(r.PathValue("id")); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	view, err := a.mod.LineView(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, view)
}

func (a *API) reorderLines(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := decodeBody(r, &body); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if len(body.IDs) == 0 {
		httpx.Fail(w, r, apperr.Invalid("invalid_reorder", "ids 不能为空"))
		return
	}
	if err := a.mod.ReorderLines(body.IDs); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"lines": a.mod.ListLineViews()})
}

func (a *API) listPacks(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, map[string]any{"packs": a.mod.ListPackViews()})
}

func (a *API) addPack(w http.ResponseWriter, r *http.Request) {
	var input PackInput
	if err := decodeBody(r, &input); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	view, err := a.mod.AddPack(input)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, httpx.Envelope{Data: view})
}

func (a *API) patchPack(w http.ResponseWriter, r *http.Request) {
	var patch PackPatch
	if err := decodeBody(r, &patch); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := a.mod.PatchPack(r.PathValue("id"), patch); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	view, err := a.mod.PackView(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, view)
}

func (a *API) deletePack(w http.ResponseWriter, r *http.Request) {
	if err := a.mod.DeletePack(r.PathValue("id")); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"deleted": true})
}

func (a *API) listProjects(w http.ResponseWriter, r *http.Request) {
	projects := a.mod.ListProjects()
	type projectView struct {
		ID            string    `json:"id"`
		AllowDispatch bool      `json:"allowDispatch"`
		CreatedAt     time.Time `json:"createdAt"`
	}
	out := make([]projectView, 0, len(projects))
	for _, project := range projects {
		out = append(out, projectView{
			ID: project.ID, AllowDispatch: project.AllowDispatch, CreatedAt: project.CreatedAt,
		})
	}
	httpx.OK(w, map[string]any{"projects": out})
}

func (a *API) addProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if err := decodeBody(r, &body); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	_, token, err := a.mod.IssueProject(body.ID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	// Token is shown exactly once — the stored form is sealed.
	httpx.WriteJSON(w, http.StatusCreated, httpx.Envelope{Data: map[string]any{
		"id": body.ID, "token": token,
	}})
}

// patchProject flips the per-project caller gate. Body: {"allowDispatch":bool}.
func (a *API) patchProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AllowDispatch *bool `json:"allowDispatch"`
	}
	if err := decodeBody(r, &body); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if body.AllowDispatch == nil {
		httpx.Fail(w, r, apperr.Invalid("invalid_project", "allowDispatch 必填"))
		return
	}
	id := r.PathValue("id")
	if err := a.mod.SetProjectAllowDispatch(id, *body.AllowDispatch); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"id": id, "allowDispatch": *body.AllowDispatch})
}

func (a *API) deleteProject(w http.ResponseWriter, r *http.Request) {
	if err := a.mod.DeleteProject(r.PathValue("id")); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"deleted": true})
}

func (a *API) stats(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, a.mod.Stats(httpx.ParseIntParam(r, "days", 14)))
}

// ---- helpers ---------------------------------------------------------------

func decodeBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		return apperr.Invalid("invalid_body", "请求体不是合法 JSON: "+err.Error())
	}
	return nil
}

func newLeaseID() string {
	raw := make([]byte, 12)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}
