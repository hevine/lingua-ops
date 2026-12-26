// HTTP surface of the pool module, mounted at /api/pool/.
//
// Two trust levels share one mux:
//   - project endpoints (dispatch / usage / failure): Bearer token issued per
//     project at registration; key plaintext leaves only over loopback (the
//     console refuses to boot on a non-loopback address without APP_API_TOKEN);
//   - admin endpoints (lines / packs / projects / stats): the console-wide
//     APP_API_TOKEN, enforced whenever one is configured.
package pool

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
	"github.com/pcxx/lingua-ops/internal/httpx"
)

const dispatchTTL = 60 * time.Second

// EventSink lets the console route pool failures into events.jsonl / SSE
// without the pool module depending on store or sse.
type EventSink func(eventType, severity, message string)

type API struct {
	groups   routeGroups
	mod      *Module
	apiToken string
	logger   *slog.Logger
	onEvent  EventSink
	mux      *http.ServeMux
	// 测通准入按故障域拆分，不用全局唯一锁：
	// 锁键对齐「厂商 × 模型类型 × 模型」（vendor:modelType:modelId），
	// 类型层必选，LLM / image / tts / asr / video 各自独立。
	probeGates sync.Map // map[probeDomainKey]*probeGate
	// 资源域按「厂商 × 模型类型」二维隔离，类型内部再做快慢分离：
	// 慢模型只占自己的小信号量，生图/视频的提交许可与 LLM 完全无关。
	limiter ResourceLimiter
}

// probeGate 是单个故障域（vendor:modelType:modelId）的测通准入器。
type probeGate struct {
	// mu 只保护 inflight 字典（临界区微秒级），持有时间不与探针总时长绑定。
	mu       sync.Mutex
	inflight map[string]bool
	// sem 为模型级信号量：同一模型同时只放 1 个探测，拿不到即快速失败，不排队。
	sem chan struct{}
}

type probeDomainKey struct{ provider, modality, model string }

const modelProbeConcurrency = 1

func (a *API) gateFor(provider, modality, model string) *probeGate {
	if modality == "" {
		modality = ModalityLLM
	}
	v, _ := a.probeGates.LoadOrStore(probeDomainKey{provider: provider, modality: modality, model: model}, &probeGate{
		inflight: map[string]bool{},
		sem:      make(chan struct{}, modelProbeConcurrency),
	})
	return v.(*probeGate)
}

// NewAPI builds the /api/pool/ handler. apiToken is the console-wide token
// (empty = panel is open, as today); logger feeds the shared middleware chain.
func NewAPI(mod *Module, apiToken string, logger *slog.Logger) *API {
	a := &API{mod: mod, apiToken: apiToken, logger: logger, mux: http.NewServeMux()}

	mux := a.mux
	mux.HandleFunc("POST /api/pool/relay/stream", a.relay)

	// project endpoints
	mux.HandleFunc("GET /api/pool/dispatch", a.dispatch)
	mux.HandleFunc("GET /api/pool/balance", a.balance)
	mux.HandleFunc("POST /api/pool/usage", a.usage)
	mux.HandleFunc("POST /api/pool/failure", a.failure)

	// admin endpoints (panel)
	mux.HandleFunc("GET /api/pool/providers", a.admin(a.listProviders))
	mux.HandleFunc("POST /api/pool/providers", a.write(a.admin(a.addProvider)))
	mux.HandleFunc("PATCH /api/pool/providers/{id}", a.write(a.admin(a.patchProvider)))
	mux.HandleFunc("PUT /api/pool/providers/{id}/key", a.write(a.admin(a.setProviderKey)))
	mux.HandleFunc("GET /api/pool/providers/{id}/key-slots", a.admin(a.getKeySlots))
	mux.HandleFunc("PUT /api/pool/providers/{id}/key-slots", a.write(a.admin(a.applyKeySlots)))
	mux.HandleFunc("DELETE /api/pool/providers/{id}", a.write(a.admin(a.deleteProvider)))
	mux.HandleFunc("GET /api/pool/lines", a.admin(a.listLines))
	mux.HandleFunc("POST /api/pool/lines", a.write(a.admin(a.addLine)))
	mux.HandleFunc("PATCH /api/pool/lines/{id}", a.write(a.admin(a.patchLine)))
	mux.HandleFunc("DELETE /api/pool/lines/{id}", a.write(a.admin(a.deleteLine)))
	mux.HandleFunc("POST /api/pool/lines/{id}/reset", a.write(a.admin(a.resetLine)))
	mux.HandleFunc("POST /api/pool/lines/{id}/test", a.write(a.admin(a.testLine)))
	mux.HandleFunc("POST /api/pool/lines/reorder", a.write(a.admin(a.reorderLines)))
	mux.HandleFunc("GET /api/pool/packs", a.admin(a.listPacks))
	mux.HandleFunc("POST /api/pool/packs", a.write(a.admin(a.addPack)))
	mux.HandleFunc("PATCH /api/pool/packs/{id}", a.write(a.admin(a.patchPack)))
	mux.HandleFunc("DELETE /api/pool/packs/{id}", a.write(a.admin(a.deletePack)))
	mux.HandleFunc("GET /api/pool/projects", a.admin(a.listProjects))
	mux.HandleFunc("POST /api/pool/projects", a.write(a.admin(a.addProject)))
	mux.HandleFunc("PATCH /api/pool/projects/{id}", a.write(a.admin(a.patchProject)))
	mux.HandleFunc("DELETE /api/pool/projects/{id}", a.write(a.admin(a.deleteProject)))
	mux.HandleFunc("GET /api/pool/stats", a.admin(a.stats))
	// 资源域水位（只读诊断快照）：按 vendor:modelType:tier 展示并发许可占用，
	// 以及测通故障域当前在跑的线路。面板「资源域水位」直接消费。
	mux.HandleFunc("GET /api/pool/gates", a.admin(a.gates))
	// cost panel（【LanguTV 成本管理】）：价格表 + 成本聚合
	mux.HandleFunc("GET /api/pool/prices", a.admin(a.listPrices))
	mux.HandleFunc("PUT /api/pool/prices", a.write(a.admin(a.replacePrices)))
	mux.HandleFunc("GET /api/pool/cost", a.admin(a.cost))
	// 视频套餐水位：只读 LanguTV 的 .data/video-quota.json（D-020 / D-024）
	mux.HandleFunc("GET /api/pool/video-quota", a.admin(a.videoQuota))
	// sandbox guardrails
	mux.HandleFunc("GET /api/pool/trash", a.admin(a.listTrash))
	mux.HandleFunc("POST /api/pool/trash/{kind}/{id}/restore", a.write(a.admin(a.restoreAsset)))
	mux.HandleFunc("DELETE /api/pool/trash/{kind}/{id}", a.write(a.admin(a.purgeAsset)))
	mux.HandleFunc("GET /api/pool/audit", a.admin(a.listAudit))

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
func (a *API) requireProject(w http.ResponseWriter, r *http.Request) (Project, bool) {
	project, ok := a.mod.ProjectByToken(a.bearer(r))
	if !ok {
		httpx.Fail(w, r, apperr.Forbidden("pool_unauthorized", "项目令牌缺失或无效"))
		return Project{}, false
	}
	if !project.AllowDispatch {
		httpx.Fail(w, r, apperr.Forbidden("pool_project_disabled", "该调用方已在服务治理台被停用，暂不允许使用模型池"))
		return Project{}, false
	}
	if asked := r.URL.Query().Get("project"); asked != "" && asked != project.ID {
		httpx.Fail(w, r, apperr.Forbidden("pool_project_mismatch", "令牌与 project 参数不一致"))
		return Project{}, false
	}
	return project, true
}

// admin wraps a panel handler with the console-wide token check.
func (a *API) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.apiToken != "" && !tokenEqual(a.bearer(r), a.apiToken) {
			httpx.Fail(w, r, apperr.Forbidden("unauthorized", "访问令牌缺失或无效"))
			return
		}
		next(w, r)
	}
}

// tokenEqual 用常量时间比较管理令牌，避免逐字符比较泄露前缀。
func tokenEqual(got, want string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// write freezes every admin mutation when POOL_READ_ONLY (or APP_READ_ONLY)
// is set. Dispatch / usage / failure are intentionally unaffected.
func (a *API) write(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.mod.readOnly() {
			httpx.Fail(w, r, apperr.Forbidden("pool_read_only", "模型池处于只读沙箱模式，写操作已冻结"))
			return
		}
		next(w, r)
	}
}

// ---- project endpoints -------------------------------------------------------

// balance：项目令牌可查的套餐余额快照（与 dispatch 同一鉴权，项目 Bearer）。
// 供调用方（如 languageTV 设置页）同步展示治理台的资源包余量，无需发管理员令牌。
func (a *API) balance(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireProject(w, r); !ok {
		return
	}
	httpx.OK(w, map[string]any{"packs": a.mod.ListPackViews()})
}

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
	// modality 决定从哪类线路交付：llm（默认）走 chat 线路，其余按模态精确匹配。
	// 生成类模态没有画像概念，profile 保留在 URL 里仅为兼容，服务端忽略。
	// 所有已登记模态都放行 dispatch：治理台只下发候选（baseUrl/model/key/params），
	// 具体调用形态由调用方按模态自己适配——放行只是开放能力，不改变既有调用行为。
	modality := strings.TrimSpace(r.URL.Query().Get("modality"))
	if modality == "" {
		modality = ModalityLLM
	}
	if !validModalities[modality] {
		httpx.Fail(w, r, apperr.Invalid("invalid_modality", "modality 支持 llm/image/tts/omni/embedding/3d/video/asr/reranker"))
		return
	}
	exclude := map[string]bool{}
	for _, id := range strings.Split(r.URL.Query().Get("exclude"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			exclude[id] = true
		}
	}

	mt := modality == ModalityLLM && r.URL.Query().Get("routeGroup") == "mt-translate"
	lines, stopped, fellBack := a.mod.dispatchGroup(project, profile, exclude, modality, mt)
	if (modality == ModalityImage || modality == ModalityVideo) && r.URL.Query().Get("mediaTokenUsage") != "1" {
		filtered := lines[:0]
		for _, line := range lines {
			if line.Billing == nil || line.Billing.PackUnit != "token" {
				filtered = append(filtered, line)
			}
		}
		lines = filtered
	}
	group := r.URL.Query().Get("routeGroup")
	ranked, broken := false, false
	if group != "" && len(group) <= 64 && (modality == ModalityLLM || modality == ModalityImage) {
		lines, broken = a.groups.rank(project.ID, group, r.URL.Query().Get("pinnedLineId"), lines, time.Now())
		ranked = true
	}
	for i := range lines {
		if lines[i].EgressMode == "via-governance" {
			lines[i].APIKey = ""
		}
	}
	lease := newLeaseID()
	// 把这次下发的线路集合记进租约：后续 usage / failure 只能上报其中的线路，
	// 防止一个调用方（或写错的客户端）改到别人的线路状态。
	a.mod.RememberLease(lease, project.ID, lines)
	// 一条候选都没有时告诉调用方「还要等多久」：同桶熔断之后这种情况会变多
	// （整桶冷却），让客户端等十几秒重试，比直接判节点失败合理得多。
	var retryAfterMs int64
	if len(lines) == 0 {
		if readyAt, ok := a.mod.NextReadyAt(project, modality, time.Now()); ok {
			retryAfterMs = readyAt.Sub(time.Now()).Milliseconds()
			if retryAfterMs < 1_000 {
				retryAfterMs = 1_000
			}
			if retryAfterMs > 60_000 {
				retryAfterMs = 60_000
			}
		}
	}
	if a.logger != nil {
		a.logger.Info("pool dispatch",
			"project", project.ID, "profile", string(profile), "sandbox", project.Sandbox,
			"lines", len(lines), "fellBack", fellBack, "lease", lease, "retryAfterMs", retryAfterMs)
	}
	// fellBack=true 表示画像筛选后无可用线路，交付的是「非该画像」的回落候选
	// （当前只有 vision 会发生：没有视觉线路时回落到文本线路）。调用方据此判断
	// 手里的线路能否承担视觉任务，不再静默拿文本模型去打。
	httpx.OK(w, map[string]any{
		"lines":         lines,
		"stoppedModels": stopped, "ranked": ranked, "affinityBroken": broken,
		"leaseId":      lease,
		"ttlMs":        dispatchTTL.Milliseconds(),
		"retryAfterMs": retryAfterMs,
		"fellBack":     fellBack,
	})
}

type usageRequest struct {
	Project          string `json:"project"`
	KeyID            string `json:"keyId"`
	ProviderID       string `json:"providerId"`
	Model            string `json:"model"`
	PromptTokens     int64  `json:"promptTokens"`
	CompletionTokens int64  `json:"completionTokens"`
	// CacheHitTokens: prompt 中命中缓存的部分，用于按缓存命中价计费。
	CacheHitTokens int64 `json:"cacheHitTokens"`
	LatencyMs      int64 `json:"latencyMs"`
	OK             bool  `json:"ok"`
	// LeaseID ties this report back to the dispatch snapshot that produced the call.
	LeaseID string `json:"leaseId,omitempty"`
	// ReportID 是调用方的幂等键：同一 ID 重复上报只记一次。
	ReportID string `json:"reportId,omitempty"`
	Kind     string `json:"kind"`
	// Node / Lang: 成本归因（哪个节点、哪个语种），缺省不影响记账
	Node string `json:"node"`
	Lang string `json:"lang"`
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
	// keyId 非空时必须属于该项目：租约有效则以租约为准，否则按项目可见性兜底。
	if req.KeyID != "" && !a.mod.AuthorizeReport(project, req.KeyID, req.LeaseID) {
		httpx.Fail(w, r, apperr.Forbidden("report_not_authorized", "上报的线路不属于该项目，或租约已失效且线路不可见"))
		return
	}
	// 同一 reportId 重复提交（客户端超时重试）只处理一次。
	if a.mod.DuplicateReport(req.ReportID) {
		httpx.OK(w, map[string]any{"accepted": true, "duplicated": true})
		return
	}
	record := UsageRecord{
		Ts: time.Now(), Project: project.ID, ProviderID: req.ProviderID, Model: req.Model,
		KeyID: req.KeyID, PromptTokens: req.PromptTokens, CompletionTokens: req.CompletionTokens,
		CacheHitTokens: req.CacheHitTokens,
		LatencyMs:      req.LatencyMs, OK: req.OK, LeaseID: req.LeaseID, ReportID: req.ReportID,
		Kind: strings.TrimSpace(req.Kind),
		Node: strings.TrimSpace(req.Node), Lang: strings.TrimSpace(req.Lang),
		Unit: strings.TrimSpace(req.Unit), Amount: req.Amount, Sandbox: project.Sandbox,
	}
	if err := a.mod.RecordUsage(record); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	// 沙箱调用只记账不碰生产线路状态：不清冷却、不加成功计数。
	if !project.Sandbox && req.OK && req.KeyID != "" {
		if req.Unit == "token" && (req.Kind == "keyframe" || req.Kind == "video") && req.CompletionTokens+req.PromptTokens <= 0 {
			_ = a.mod.MarkFailure(req.KeyID, FailureInfo{Kind: "missing-meter", CooldownMs: 86400000, Message: "上游未返回媒体 token 用量，暂停自动调度并核对余量"})
		} else {
			_ = a.mod.MarkSuccess(req.KeyID)
		}
	}
	httpx.OK(w, map[string]any{"accepted": true})
}

type failureRequest struct {
	Project string `json:"project"`
	KeyID   string `json:"keyId"`
	Model   string `json:"model"`
	Status  int    `json:"status"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
	Kind    string `json:"kind"`
	// Raw 是上游原始响应（客户端无论是否自己分类都该带上），用于区分
	// RPM / TPM / TPD 这类同码不同因的 429。
	Raw string `json:"raw"`
	// LeaseID ties this report back to the dispatch snapshot that produced the call.
	LeaseID string `json:"leaseId,omitempty"`
	// ReportID 是调用方的幂等键：同一 ID 重复上报只处理一次。
	ReportID   string `json:"reportId,omitempty"`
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
	if !a.mod.AuthorizeReport(project, req.KeyID, req.LeaseID) {
		httpx.Fail(w, r, apperr.Forbidden("report_not_authorized", "上报的线路不属于该项目，或租约已失效且线路不可见"))
		return
	}
	if a.mod.DuplicateReport(req.ReportID) {
		httpx.OK(w, map[string]any{"ok": true, "duplicated": true})
		return
	}

	// 客户端已按 TS 规则分类时直接采用（单一事实源，避免两边判定漂移）；
	// 否则用移植的同一套规则在服务端兜底分类。
	info := FailureInfo{Kind: req.Kind, CooldownMs: req.CooldownMs, Message: req.Message, Raw: req.Raw}
	switch info.Kind {
	case "invalid", "quota", "rate", "transient", "model", "client":
	default:
		// 未知分类一律回到服务端规则，避免客户端把任意字符串写进状态机。
		info.Kind = ""
	}
	if info.Kind == "" || info.CooldownMs <= 0 {
		body := req.Message
		if req.Reason != "" {
			body = req.Reason + " " + req.Message
		}
		info = ClassifyFailure(req.Status, body, time.Now())
		if info.Kind == "transient" && req.Reason == "timeout" {
			info.Message = req.Message
		}
	}
	if freeExhausted(req.Status, req.Raw+req.Message) {
		info = ClassifyFailure(req.Status, req.Raw+req.Message, time.Now())
	} // 冷却上限 24h：避免调用方误传超大值把线路长期锁死。
	if req.Status == 402 || strings.Contains(req.Message, "SetLimitExceeded") {
		info = ClassifyFailure(req.Status, req.Message, time.Now())
	} else if info.CooldownMs > 24*3600_000 {
		info.CooldownMs = 24 * 3600_000
	}
	if info.Raw == "" {
		// 客户端没单独传原文时，message 本身就是上游原文，直接留档
		info.Raw = req.Message
	}
	// 沙箱项目的失败只记入 usage/审计，绝不给生产线路挂冷却。
	if !project.Sandbox {
		if err := a.mod.MarkFailure(req.KeyID, info); err != nil {
			httpx.Fail(w, r, err)
			return
		}
	}
	if a.onEvent != nil {
		prefix := "模型池线路进入冷却"
		if project.Sandbox {
			prefix = "沙箱线路失败（未改生产状态）"
		}
		a.onEvent("pool.line.failure", "warning",
			prefix+" ["+project.ID+"] "+req.KeyID+" "+info.Message)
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

// getKeySlots / applyKeySlots：5 个用途 Key 的只读状态与批量落位。
// 明文只在 PUT 请求体里经过本机回环；响应只含掩码、指纹和线路计数。
func (a *API) getKeySlots(w http.ResponseWriter, r *http.Request) {
	views, err := a.mod.KeySlots(r.PathValue("id"))
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"slots": views})
}

func (a *API) applyKeySlots(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Slots       map[string]string `json:"slots"`
		WithStandby bool              `json:"withStandby"`
	}
	if err := decodeBody(r, &body); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	views, err := a.mod.ApplyKeySlots(r.PathValue("id"), body.Slots, body.WithStandby)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"slots": views})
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
	lineID := r.PathValue("id")
	view, err := a.mod.LineView(lineID)
	if err != nil {
		httpx.Fail(w, r, err)
		return
	}
	gate := a.gateFor(view.ProviderID, view.Modality, view.Model)
	// 第一层：短临界区登记「谁在探测」，锁立刻释放，不覆盖探针执行过程。
	gate.mu.Lock()
	if gate.inflight[lineID] {
		gate.mu.Unlock()
		httpx.Fail(w, r, apperr.Conflict("probe_busy", "该线路已有测通在进行，稍后再试"))
		return
	}
	gate.inflight[lineID] = true
	gate.mu.Unlock()
	defer func() {
		gate.mu.Lock()
		delete(gate.inflight, lineID)
		gate.mu.Unlock()
	}()

	// 第二层：先拿模型许可（容量 1），拿不到立刻返回，不排队。
	select {
	case gate.sem <- struct{}{}:
		defer func() { <-gate.sem }()
	default:
		httpx.Fail(w, r, apperr.Conflict("probe_busy", "该模型已有测通在进行，稍后再试"))
		return
	}

	// 第三层：按「厂商 × 模型类型」资源域申请许可（类型内部快慢分离），
	// 连接建立即释放：同一厂商的生图/视频/语音不会堵住 LLM，
	// 慢模型也只占慢桶的小信号量，不饿死快桶。
	releaseResource, ok := a.limiter.TryAcquire(view.ProviderID, view.Modality, view.Model)
	if !ok {
		httpx.Fail(w, r, apperr.Conflict("probe_busy",
			fmt.Sprintf("资源域 %s 测通并发已满，稍后再试", LockKey(view.ProviderID, view.Modality, ""))))
		return
	}
	defer releaseResource()

	result, err := a.mod.TestLine(lineID, body.Generate, releaseResource)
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

// patchProject updates the caller gate and the isolation policy.
// Body: {"allowDispatch":bool, "sandbox":bool?, "allowedLineIds":string[]?}
func (a *API) patchProject(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AllowDispatch  *bool     `json:"allowDispatch"`
		Sandbox        *bool     `json:"sandbox"`
		AllowedLineIDs *[]string `json:"allowedLineIds"`
	}
	if err := decodeBody(r, &body); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if body.AllowDispatch == nil && body.Sandbox == nil && body.AllowedLineIDs == nil {
		httpx.Fail(w, r, apperr.Invalid("invalid_project", "至少提供一项待更新字段"))
		return
	}
	policy := ProjectPolicy{
		AllowDispatch: body.AllowDispatch,
		Sandbox:       body.Sandbox,
	}
	if body.AllowedLineIDs != nil {
		policy.AllowlistSet = true
		policy.AllowedLineIDs = *body.AllowedLineIDs
	}
	id := r.PathValue("id")
	if err := a.mod.SetProjectPolicy(id, policy); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"id": id, "updated": true})
}

func (a *API) deleteProject(w http.ResponseWriter, r *http.Request) {
	if err := a.mod.DeleteProject(r.PathValue("id")); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"deleted": true})
}

func (a *API) stats(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, a.mod.StatsDetailed(httpx.ParseIntParam(r, "days", 14)))
}

// ---- 资源域水位（厂商 × 模型类型 × 快慢档 二维隔离的只读快照） ----

// probeGateInfo 返回测通故障域（vendor:modelType:modelId）当前占用的快照。
func (a *API) probeGateInfo() []map[string]any {
	out := []map[string]any{}
	a.probeGates.Range(func(k, v any) bool {
		key := k.(probeDomainKey)
		gate := v.(*probeGate)
		gate.mu.Lock()
		inflight := make([]string, 0, len(gate.inflight))
		for id := range gate.inflight {
			inflight = append(inflight, id)
		}
		gate.mu.Unlock()
		sort.Strings(inflight)
		out = append(out, map[string]any{
			"key":      LockKey(key.provider, key.modality, key.model),
			"vendor":   key.provider,
			"type":     key.modality,
			"model":    key.model,
			"capacity": modelProbeConcurrency,
			"inUse":    len(gate.sem),
			"inflight": inflight,
		})
		return true
	})
	sort.Slice(out, func(i, j int) bool { return fmt.Sprint(out[i]["key"]) < fmt.Sprint(out[j]["key"]) })
	return out
}

// gates: GET /api/pool/gates —— 资源域并发水位 + 测通故障域快照（只读，不改状态）
func (a *API) gates(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, map[string]any{
		"resources": a.limiter.GateInfo(),
		"probes":    a.probeGateInfo(),
		"limits": map[string]int{
			"probePerModel": modelProbeConcurrency,
			"llmFast":       resourceCapacityFor(ModalityLLM, TierFast),
			"llmSlow":       resourceCapacityFor(ModalityLLM, TierSlow),
			"image":         resourceCapacityFor(ModalityImage, TierFast),
			"video":         resourceCapacityFor(ModalityVideo, TierFast),
			"tts":           resourceCapacityFor(ModalityTTS, TierFast),
			"asr":           resourceCapacityFor(ModalityASR, TierFast),
		},
	})
}

// ---- cost panel --------------------------------------------------------------

func (a *API) listPrices(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, map[string]any{"prices": a.mod.ListPrices()})
}

// replacePrices 整表替换：半张价格表比拒绝更危险（会静默算出错的成本）。
func (a *API) replacePrices(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Prices []PriceEntry `json:"prices"`
	}
	if err := decodeBody(r, &body); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	if err := a.mod.ReplacePrices(body.Prices); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"prices": a.mod.ListPrices()})
}

// cost: GET /api/pool/cost?project=langutv&days=30&groupBy=node|lang|model|modality
func (a *API) cost(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	httpx.OK(w, a.mod.CostReport(CostQuery{
		Project: query.Get("project"),
		Days:    httpx.ParseIntParam(r, "days", 30),
		GroupBy: query.Get("groupBy"),
	}))
}

// videoQuota: GET /api/pool/video-quota —— LanguTV 月度视频账本（AFP / Credits）
// 加上治理台台账里本月的视频调用量；账本只读，扣减在 LanguTV 闸门里闭环。
func (a *API) videoQuota(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, a.mod.VideoQuota())
}

func (a *API) listTrash(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, map[string]any{"entries": a.mod.ListTrash(), "readOnly": a.mod.readOnly()})
}

func (a *API) restoreAsset(w http.ResponseWriter, r *http.Request) {
	if err := a.mod.RestoreAsset(r.PathValue("kind"), r.PathValue("id")); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"restored": true})
}

func (a *API) purgeAsset(w http.ResponseWriter, r *http.Request) {
	if err := a.mod.PurgeAsset(r.PathValue("kind"), r.PathValue("id")); err != nil {
		httpx.Fail(w, r, err)
		return
	}
	httpx.OK(w, map[string]any{"purged": true})
}

func (a *API) listAudit(w http.ResponseWriter, r *http.Request) {
	httpx.OK(w, map[string]any{
		"records": a.mod.ListAudit(httpx.ParseIntParam(r, "limit", 100)),
	})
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
