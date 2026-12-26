// Package pool is the model-pool governance module: it owns the shared pool of
// LLM lines (platform + key + model) and resource packs (token grants) so every
// project draws from one place instead of keeping its own copy.
//
// Data layout (mirrors the console's existing style):
//   - data/pool/pool-state.json  lines / packs / projects, atomic tmp+rename
//   - data/pool/usage-*.jsonl    one append-only file per day, per-record usage
//
// Keys are sealed with AES-256-GCM (crypto.go); the master key comes from
// APP_POOL_MASTER_KEY or is auto-generated at data/pool/.masterkey (0600).
package pool

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
	"github.com/pcxx/lingua-ops/internal/config"
)

// Provider is a platform registration (multi-provider P4): one unified API key
// per platform, sealed; lines may carry their own key and override it.
type Provider struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Protocol       string    `json:"protocol"` // openai | ark
	BaseURL        string    `json:"baseUrl"`
	KeyCipher      string    `json:"keyCipher"`
	KeyMasked      string    `json:"keyMasked"`
	KeyFingerprint string    `json:"keyFingerprint"`
	Enabled        bool      `json:"enabled"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// Line is one callable route: a platform + a key + a model. Priority decides
// the base order (smaller first); the scheduler may reshuffle around it.
type Line struct {
	Billing        *BillingFunding `json:"billing,omitempty"`
	ID             string          `json:"id"`
	Label          string          `json:"label"`
	ProviderID     string          `json:"providerId"`
	BaseURL        string          `json:"baseUrl"`
	Model          string          `json:"model"`
	KeyCipher      string          `json:"keyCipher"`
	KeyMasked      string          `json:"keyMasked"`
	KeyFingerprint string          `json:"keyFingerprint"`
	Modality       string          `json:"modality"` // llm | embedding | tts | asr | image | video | 3d | omni | reranker
	// Params 携带每个模型的调用适配参数（图像生成：protocol/path/sizeMode/
	// watermark…）。调度器不解读它，dispatch 时原样下发，调用方据此适配
	// 不同生图模型，治理台加新模型不需要客户端改代码。
	Params map[string]any `json:"params,omitempty"`
	// Sandbox lines are only dispatchable to sandbox projects; production
	// projects can never draw from them, so a test key cannot burn real grants.
	Sandbox   bool `json:"sandbox,omitempty"`
	JSONMode  bool `json:"jsonMode"`
	TimeoutMs int  `json:"timeoutMs"`
	Priority  int  `json:"priority"`
	Enabled   bool `json:"enabled"`
	// Standby 标记由「用途隔离 Key-5」自动派生的热备线路：低优先级、独立于
	// 主力线路的状态桶，主力因 429/无效 Key 冷却后它仍是可用候选。
	Standby    bool   `json:"standby,omitempty"`
	StandbyFor string `json:"standbyFor,omitempty"` // 对应的主力线路 ID（幂等重建用）
	// Runtime state, persisted so a console restart does not lose cooldowns.
	Status        string     `json:"status"` // ready | cooling | exhausted | invalid
	CooldownUntil *time.Time `json:"cooldownUntil"`
	FailCount     int        `json:"failCount"`
	SuccessCount  int        `json:"successCount"`
	LastError     string     `json:"lastError"`
	// LastRawError keeps the upstream body verbatim. The classified LastError is
	// what the panel shows, but only the raw text tells "RPM 打满" from "TPD 用完" —
	// without it every 429 looks the same and the cooling window can't be tuned.
	LastRawError string      `json:"lastRawError,omitempty"`
	LastErrorAt  *time.Time  `json:"lastErrorAt"`
	LastUsedAt   *time.Time  `json:"lastUsedAt"`
	LastTest     *TestResult `json:"lastTest,omitempty"`
	CreatedAt    time.Time   `json:"createdAt"`
	UpdatedAt    time.Time   `json:"updatedAt"`
}

// Pack is a resource grant ("money", as opposed to lines which are "roads").
// Model "*" covers every pay-per-token base model of the provider.
// Unit defaults to token; non-token units (char/second/minute/image/request)
// are observation-only in P4: displayed and counted down, never auto-deducted.
type Pack struct {
	ID            string    `json:"id"`
	Label         string    `json:"label"`
	ProviderID    string    `json:"providerId"`
	Model         string    `json:"model"`
	Unit          string    `json:"unit"` // token(默认) | char | second | minute | image | request
	Modality      string    `json:"modality"`
	InitialTokens int64     `json:"initialTokens"`
	SnapshotAt    time.Time `json:"snapshotAt"`
	ExpiresAt     time.Time `json:"expiresAt"`
	Note          string    `json:"note"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// Project is a consumer of the pool API. Its Bearer token is stored sealed and
// is shown exactly once at issue time. AllowDispatch is the governance-side
// switch: when off, the project keeps its token but dispatch/usage/failure are
// rejected, so callers can be cut off without revolving keys.
type Project struct {
	ID            string    `json:"id"`
	TokenCipher   string    `json:"tokenCipher"`
	AllowDispatch bool      `json:"allowDispatch"`
	CreatedAt     time.Time `json:"createdAt"`
	// AllowedLineIDs is a per-project line whitelist. Empty means unrestricted
	// (backwards compatible); a non-empty list limits dispatch to those lines.
	AllowedLineIDs []string `json:"allowedLineIds,omitempty"`
	// Sandbox projects only see sandbox lines and never touch production state.
	Sandbox bool `json:"sandbox,omitempty"`
}

type stateFile struct {
	Version   int        `json:"version"`
	Providers []Provider `json:"providers"`
	Projects  []Project  `json:"projects"`
	Lines     []Line     `json:"lines"`
	Packs     []Pack     `json:"packs"`
}

const stateVersion = 3

const (
	StatusReady     = "ready"
	StatusCooling   = "cooling"
	StatusExhausted = "exhausted"
	StatusInvalid   = "invalid"
)

// Modalities and units (P4 multi-provider).
const (
	ModalityLLM       = "llm"
	ModalityEmbedding = "embedding"
	ModalityTTS       = "tts"
	ModalityASR       = "asr"
	ModalityImage     = "image"
	ModalityVideo     = "video" // 视频生成（百炼 wan3.0-video / videoretalk 等），只登记+测通，不进 chat dispatch
	Modality3D        = "3d"
	ModalityOmni      = "omni"
	ModalityReranker  = "reranker" // 重排序（检索配套），不是对话/向量，永不进 chat dispatch
)

var validModalities = map[string]bool{
	ModalityLLM: true, ModalityEmbedding: true, ModalityTTS: true, ModalityASR: true,
	ModalityImage: true, ModalityVideo: true, Modality3D: true, ModalityOmni: true, ModalityReranker: true,
}

var validUnits = map[string]bool{
	"token": true, "char": true, "second": true, "minute": true, "image": true, "request": true,
	"credit": true, // 平台积分（如腾讯 tokenHub 的 3D 积分包），只观测不扣减
}

// ProtocolOpenAI-compatible platforms speak /chat/completions; ark adds its own
// TTS/ASR endpoints on top of the OpenAI-shaped core.
const (
	ProtocolOpenAI = "openai"
	ProtocolArk    = "ark"
)

// defaultProviders are seeded on first boot / v1→v2 migration so the panel has
// its platform tabs immediately (tencent-tokenhub is a reserved placeholder).
func defaultProviders(now time.Time) []Provider {
	return []Provider{
		{ID: "zhipu", Name: "智谱", Protocol: ProtocolOpenAI, BaseURL: "https://open.bigmodel.cn/api/paas/v4", Enabled: true, CreatedAt: now, UpdatedAt: now},
		{ID: "volcano-ark", Name: "火山方舟", Protocol: ProtocolArk, BaseURL: "https://ark.cn-beijing.volces.com/api/v3", Enabled: true, CreatedAt: now, UpdatedAt: now},
		{ID: "aliyun-bailian", Name: "阿里云百炼", Protocol: ProtocolOpenAI, BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", Enabled: true, CreatedAt: now, UpdatedAt: now},
		{ID: "tencent-tokenhub", Name: "腾讯 tokenHub", Protocol: ProtocolOpenAI, BaseURL: "https://tokenhub.tencentmaas.com/v1", Enabled: true, CreatedAt: now, UpdatedAt: now},
	}
}

// normalizeV2 upgrades a freshly loaded state in place: legacy entries get
// explicit modality/unit, missing providers are seeded. Returns true when the
// state changed and must be persisted.
// normalizeV3 upgrades existing projects to "allowed" so the new caller gate
// never silently cuts off a working integration on upgrade. Fresh projects are
// created allowed=true by IssueProject.
func normalizeV3(s *stateFile) bool {
	if s.Version >= 3 {
		return false
	}
	for i := range s.Projects {
		s.Projects[i].AllowDispatch = true
	}
	s.Version = 3
	return true
}

func normalizeV2(s *stateFile, now time.Time) bool {
	changed := false
	if s.Providers == nil {
		s.Providers = defaultProviders(now)
		changed = true
	}
	for i := range s.Lines {
		if s.Lines[i].Modality == "" {
			s.Lines[i].Modality = ModalityLLM
			changed = true
		}
	}
	for i := range s.Packs {
		if s.Packs[i].Unit == "" {
			s.Packs[i].Unit = "token"
			changed = true
		}
		if s.Packs[i].Modality == "" {
			s.Packs[i].Modality = ModalityLLM
			changed = true
		}
	}
	return changed
}

// Module owns pool state and serves the /api/pool/ endpoints.
type Module struct {
	cfg config.Config

	mu    sync.RWMutex
	state stateFile
	key   []byte

	usage *usageLog
	trash *trashStore
	// leases 保存最近 dispatch 的线路快照，用于校验 usage/failure 的归属。
	leases *leaseStore
	// reports 是最近处理过的上报 ID，用于 usage/failure 幂等。
	reports *reportStore
	// prices 是成本面板的单价表（data/pool/prices.json），与线路/资源包分开落盘：
	// 改价不需要碰池子状态，回滚也不会把线路一起动。
	prices *priceStore
}

func New(cfg config.Config) (*Module, error) {
	dir := filepath.Join(cfg.DataDir, "pool")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, apperr.Wrap("pool_init", "无法创建模型池数据目录", err)
	}

	key, err := loadOrCreateMasterKey(cfg.PoolMasterKey, dir)
	if err != nil {
		return nil, err
	}

	m := &Module{cfg: cfg, key: key, leases: newLeaseStore(), reports: newReportStore()}
	if err := m.loadState(); err != nil {
		return nil, err
	}
	usage, err := newUsageLog(dir)
	if err != nil {
		return nil, err
	}
	m.usage = usage
	trash, err := newTrashStore(dir)
	if err != nil {
		return nil, err
	}
	m.trash = trash
	prices, err := newPriceStore(dir)
	if err != nil {
		return nil, err
	}
	m.prices = prices
	return m, nil
}

// ---- state -----------------------------------------------------------------

func (m *Module) statePath() string {
	return filepath.Join(m.cfg.DataDir, "pool", "pool-state.json")
}

func (m *Module) loadState() error {
	raw, err := os.ReadFile(m.statePath())
	if err != nil {
		if os.IsNotExist(err) {
			m.state = stateFile{
				Version: stateVersion, Providers: defaultProviders(time.Now()),
				Projects: []Project{}, Lines: []Line{}, Packs: []Pack{},
			}
			return m.saveStateLocked()
		}
		return apperr.Wrap("pool_state_read", "无法读取模型池状态", err)
	}
	var file stateFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return apperr.Invalid("pool_state_parse", "模型池状态不是合法 JSON: "+err.Error())
	}
	if file.Projects == nil {
		file.Projects = []Project{}
	}
	if file.Lines == nil {
		file.Lines = []Line{}
	}
	if file.Packs == nil {
		file.Packs = []Pack{}
	}
	changed := normalizeV2(&file, time.Now())
	if normalizeV3(&file) {
		changed = true
	}
	if changed {
		if err := writeJSONAtomic(m.statePath(), file); err != nil {
			return err
		}
	}
	m.state = file
	return nil
}

// saveStateLocked persists the current state atomically (tmp + rename). Callers
// must hold mu for writing — or know they are the only writer (boot).
func (m *Module) saveStateLocked() error {
	payload := m.state
	payload.Version = stateVersion
	if err := writeJSONAtomic(m.statePath(), payload); err != nil {
		return err
	}
	return nil
}

// mutate applies fn under the write lock and persists afterwards.
func (m *Module) mutate(fn func(*stateFile)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	fn(&m.state)
	return m.saveStateLocked()
}

// mutateErr is mutate for fns that can reject the change; a rejected change is
// NOT persisted.
func (m *Module) mutateErr(fn func(*stateFile) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := fn(&m.state); err != nil {
		return err
	}
	return m.saveStateLocked()
}

// ---- project tokens --------------------------------------------------------

// ProjectByToken resolves a project Bearer token regardless of the caller gate
// (panel/diagnostics use it to tell "unknown token" from "disabled project").
func (m *Module) ProjectByToken(token string) (Project, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return Project{}, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, project := range m.state.Projects {
		plain, err := Open(m.key, project.TokenCipher)
		if err != nil {
			continue
		}
		if constantTimeEquals(plain, token) {
			return project, true
		}
	}
	return Project{}, false
}

// AuthenticateProject resolves a project Bearer token to its registered id.
// A project whose governance switch is off authenticates as invalid, so every
// project endpoint is gated in one place.
func (m *Module) AuthenticateProject(token string) (string, bool) {
	project, ok := m.ProjectByToken(token)
	if !ok || !project.AllowDispatch {
		return "", false
	}
	return project.ID, true
}

// IssueProject creates a project and returns the freshly generated token. The
// plaintext is returned exactly once; only the sealed form is kept.
func (m *Module) IssueProject(id string) (Project, string, error) {
	id = strings.TrimSpace(id)
	if id == "" || strings.ContainsAny(id, " \t/") {
		return Project{}, "", apperr.Invalid("invalid_project", "项目 id 必填且不能含空格或斜杠")
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return Project{}, "", apperr.Internal("pool_internal", "生成项目令牌失败")
	}
	token := hex.EncodeToString(raw)

	var created Project
	err := m.mutate(func(s *stateFile) {
		for _, project := range s.Projects {
			if project.ID == id {
				return
			}
		}
		created = Project{ID: id, TokenCipher: Seal(m.key, token), AllowDispatch: true, CreatedAt: time.Now()}
		s.Projects = append(s.Projects, created)
	})
	if err != nil {
		return Project{}, "", err
	}
	if created.ID == "" {
		return Project{}, "", apperr.Conflict("project_exists", "项目已存在: "+id)
	}
	return created, token, nil
}

// ProjectPolicy is the governance policy attached to a project. Nil fields
// mean "leave unchanged"; AllowedLineIDs is only applied when AllowlistSet.
type ProjectPolicy struct {
	AllowDispatch  *bool
	Sandbox        *bool
	AllowedLineIDs []string
	AllowlistSet   bool
}

// SetProjectPolicy applies caller-gate + isolation settings in one mutation.
func (m *Module) SetProjectPolicy(id string, policy ProjectPolicy) error {
	return m.mutateErr(func(s *stateFile) error {
		for i := range s.Projects {
			project := &s.Projects[i]
			if project.ID != id {
				continue
			}
			m.auditLocked("patch", KindProject, project.ID, project.ID, project)
			if policy.AllowDispatch != nil {
				project.AllowDispatch = *policy.AllowDispatch
			}
			if policy.Sandbox != nil {
				project.Sandbox = *policy.Sandbox
			}
			if policy.AllowlistSet {
				allowed := make([]string, 0, len(policy.AllowedLineIDs))
				seen := map[string]bool{}
				for _, lineID := range policy.AllowedLineIDs {
					lineID = strings.TrimSpace(lineID)
					if lineID != "" && !seen[lineID] {
						seen[lineID] = true
						allowed = append(allowed, lineID)
					}
				}
				project.AllowedLineIDs = allowed
			}
			return nil
		}
		return apperr.NotFound("project_not_found", "项目不存在: "+id)
	})
}

// SetProjectAllowDispatch flips the caller gate for one project. Disabling is
// non-destructive: the token stays valid and can be re-enabled from the panel.
func (m *Module) SetProjectAllowDispatch(id string, allow bool) error {
	return m.SetProjectPolicy(id, ProjectPolicy{AllowDispatch: &allow})
}

func (m *Module) DeleteProject(id string) error {
	return m.mutateErr(func(s *stateFile) error {
		var found *Project
		for i := range s.Projects {
			if s.Projects[i].ID == id {
				found = &s.Projects[i]
				break
			}
		}
		if found == nil {
			return apperr.NotFound("project_not_found", "项目不存在: "+id)
		}
		if err := m.trashLocked(KindProject, found.ID, found.ID, found); err != nil {
			return err
		}
		m.auditLocked("delete", KindProject, found.ID, found.ID, found)
		out := s.Projects[:0]
		for _, project := range s.Projects {
			if project.ID != id {
				out = append(out, project)
			}
		}
		s.Projects = out
		return nil
	})
}

func (m *Module) ListProjects() []Project {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Project, len(m.state.Projects))
	copy(out, m.state.Projects)
	return out
}

// ---- providers (multi-platform registry) ------------------------------------

// ProviderView is the panel-facing provider: no key material, only masks.
type ProviderView struct {
	Provider
	HasKey bool `json:"hasKey"`
}

func (m *Module) ListProviderViews() []ProviderView {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]ProviderView, 0, len(m.state.Providers))
	for _, p := range m.state.Providers {
		view := ProviderView{Provider: p, HasKey: p.KeyCipher != ""}
		view.KeyCipher = ""
		out = append(out, view)
	}
	return out
}

// providerOf finds one provider by id (read lock held by caller).
func (s *stateFile) providerOf(id string) *Provider {
	for i := range s.Providers {
		if s.Providers[i].ID == id {
			return &s.Providers[i]
		}
	}
	return nil
}

// providerEnabled: 未登记的平台按启用处理（老数据/纯线路场景照常调度）。
func (s *stateFile) providerEnabled(id string) bool {
	provider := s.providerOf(id)
	return provider == nil || provider.Enabled
}

// AddProviderInput registers a platform. id must be a slug; protocol is
// openai (default) or ark.
type AddProviderInput struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	BaseURL  string `json:"baseUrl"`
	Enabled  *bool  `json:"enabled"`
}

func (m *Module) AddProvider(input AddProviderInput) (ProviderView, error) {
	input.ID = strings.ToLower(strings.TrimSpace(input.ID))
	input.Name = strings.TrimSpace(input.Name)
	input.BaseURL = strings.TrimRight(strings.TrimSpace(input.BaseURL), "/")
	if input.ID == "" || !slugPattern.MatchString(input.ID) {
		return ProviderView{}, apperr.Invalid("invalid_provider", "平台 ID 必填，只能用小写字母/数字/中划线")
	}
	if input.Name == "" {
		return ProviderView{}, apperr.Invalid("invalid_provider", "请填写平台名称")
	}
	if input.Protocol == "" {
		input.Protocol = ProtocolOpenAI
	}
	if input.Protocol != ProtocolOpenAI && input.Protocol != ProtocolArk {
		return ProviderView{}, apperr.Invalid("invalid_provider", "protocol 只支持 openai / ark")
	}
	provider := Provider{
		ID: input.ID, Name: input.Name, Protocol: input.Protocol, BaseURL: input.BaseURL,
		Enabled:   input.Enabled == nil || *input.Enabled,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	err := m.mutate(func(s *stateFile) {
		if s.providerOf(provider.ID) != nil {
			return
		}
		s.Providers = append(s.Providers, provider)
	})
	if err != nil {
		return ProviderView{}, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	found := m.state.providerOf(provider.ID)
	if found == nil {
		return ProviderView{}, apperr.Conflict("provider_exists", "平台已存在: "+provider.ID)
	}
	view := ProviderView{Provider: *found, HasKey: found.KeyCipher != ""}
	view.KeyCipher = ""
	return view, nil
}

// PatchProviderInput changes name / baseUrl / protocol / enabled.
type PatchProviderInput struct {
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	BaseURL  string `json:"baseUrl"`
	Enabled  *bool  `json:"enabled"`
}

func (m *Module) PatchProvider(id string, patch PatchProviderInput) error {
	baseURL := strings.TrimRight(strings.TrimSpace(patch.BaseURL), "/")
	if patch.Protocol != "" && patch.Protocol != ProtocolOpenAI && patch.Protocol != ProtocolArk {
		return apperr.Invalid("invalid_provider", "protocol 只支持 openai / ark")
	}
	return m.mutate(func(s *stateFile) {
		provider := s.providerOf(id)
		if provider == nil {
			return
		}
		if strings.TrimSpace(patch.Name) != "" {
			provider.Name = strings.TrimSpace(patch.Name)
		}
		if patch.Protocol != "" {
			provider.Protocol = patch.Protocol
		}
		if baseURL != "" {
			provider.BaseURL = baseURL
		}
		if patch.Enabled != nil {
			provider.Enabled = *patch.Enabled
		}
		provider.UpdatedAt = time.Now()
	})
}

// SetProviderKey seals the platform-unified key (empty string clears it).
func (m *Module) SetProviderKey(id, plain string) error {
	plain = strings.TrimSpace(plain)
	var sealed, masked, fingerprint string
	if plain != "" {
		sealed, masked, fingerprint = Seal(m.key, plain), MaskSecret(plain), FingerprintSecret(plain)
	}
	var missing bool
	err := m.mutate(func(s *stateFile) {
		provider := s.providerOf(id)
		if provider == nil {
			missing = true
			return
		}
		changed := provider.KeyFingerprint != "" && provider.KeyFingerprint != fingerprint
		provider.KeyCipher, provider.KeyMasked, provider.KeyFingerprint = sealed, masked, fingerprint
		provider.UpdatedAt = time.Now()
		// 换 Key 等于换了一个账号：沿用旧 Key 的 invalid/exhausted 状态继续挂
		// 24 小时会让人误以为新 Key 也不可用。这里只重置「使用平台统一 Key」
		// 的线路，自带 Key 的线路不受影响。
		for i := range s.Lines {
			line := &s.Lines[i]
			if line.ProviderID != id || line.KeyCipher != "" {
				continue
			}
			if changed && protected(*line) {
				line.Billing = &BillingFunding{Mode: "payg-or-unknown"}
			}
			line.Status = StatusReady
			line.CooldownUntil = nil
			line.FailCount = 0
			line.LastError = ""
			line.UpdatedAt = time.Now()
		}
	})
	if missing {
		return apperr.NotFound("provider_not_found", "平台不存在: "+id)
	}
	return err
}

func (m *Module) DeleteProvider(id string) error {
	return m.mutateErr(func(s *stateFile) error {
		for _, line := range s.Lines {
			if line.ProviderID == id {
				return apperr.Conflict("provider_in_use", "该平台仍有线路或资源包，先删除它们再删平台")
			}
		}
		for _, pack := range s.Packs {
			if pack.ProviderID == id {
				return apperr.Conflict("provider_in_use", "该平台仍有线路或资源包，先删除它们再删平台")
			}
		}
		provider := s.providerOf(id)
		if provider == nil {
			return apperr.NotFound("provider_not_found", "平台不存在: "+id)
		}
		if err := m.trashLocked(KindProvider, provider.ID, provider.Name, provider); err != nil {
			return err
		}
		m.auditLocked("delete", KindProvider, provider.ID, provider.Name, provider)
		out := s.Providers[:0]
		for _, item := range s.Providers {
			if item.ID != id {
				out = append(out, item)
			}
		}
		s.Providers = out
		return nil
	})
}

// ---- lines -----------------------------------------------------------------

// LineView is what the panel sees: no key material, only masks.
type LineView struct {
	FundingMode string `json:"fundingMode,omitempty"`
	Line
	HasKey       bool   `json:"hasKey"`
	KeySource    string `json:"keySource"` // line | provider | none
	PackStopped  bool   `json:"packStopped"`
	UrgentExpiry int64  `json:"urgentExpiryMs"` // unix ms of earliest urgent pack covering this model; 0 = none
}

// keySourceLocked resolves where a line's key comes from without decrypting:
// the line's own key wins, then the provider-unified key. Empty = no key.
func keySource(line Line, providers []Provider) string {
	if line.KeyCipher != "" {
		return "line"
	}
	for _, p := range providers {
		if p.ID == line.ProviderID && p.KeyCipher != "" {
			return "provider"
		}
	}
	return "none"
}

func (m *Module) listLineViewsLocked(now time.Time) []LineView {
	packs := m.packViewsLocked(now)
	views := make([]LineView, 0, len(m.state.Lines))
	for _, line := range m.state.Lines {
		views = append(views, m.lineViewLocked(line, packs, now))
	}
	sort.SliceStable(views, func(i, j int) bool {
		if views[i].Priority != views[j].Priority {
			return views[i].Priority < views[j].Priority
		}
		return views[i].CreatedAt.Before(views[j].CreatedAt)
	})
	return views
}

func (m *Module) ListLineViews() []LineView {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.listLineViewsLocked(time.Now())
}

// lineViewLocked builds the panel view for one line. Status is recomputed
// against the clock so an expired cooldown shows as ready immediately.
func (m *Module) lineViewLocked(line Line, packs []PackView, now time.Time) LineView {
	source := keySource(line, m.state.Providers)
	view := LineView{Line: cloneLine(line), HasKey: source != "none", KeySource: source}
	view.KeyCipher = ""
	view.Status = effectiveStatus(line, source != "none", now)
	if view.Status == StatusReady {
		view.CooldownUntil = nil
	}
	modality := line.Modality
	if modality == "" {
		modality = ModalityLLM
	}
	if protected(line) {
		view.FundingMode = "payg-or-unknown"
		if b := funding(line, packs, now); b != nil && PassesNoAutoPayg(line, packs, now) {
			view.FundingMode = b.Mode
		}
	}
	view.PackStopped = packStopForModality(packs, line, modality, now)
	view.UrgentExpiry = urgentExpiryMs(packs, line.ProviderID, line.Model, now)
	return view
}

// ResolveLine returns the decrypted line configuration for one id. Used by the
// panel's "test connection" and by dispatch; NOT affected by cooldown state.
// Key resolution: line key first, then the provider-unified key.
func (m *Module) ResolveLine(id string) (Candidate, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, line := range m.state.Lines {
		if line.ID != id {
			continue
		}
		plain, err := m.resolveLineKey(line)
		if err != nil {
			return Candidate{}, err
		}
		return candidateOf(line, plain, m.providerProtocol(line.ProviderID)), nil
	}
	return Candidate{}, apperr.NotFound("line_not_found", "线路不存在: "+id)
}

// resolveLineKey decrypts the effective key for a line (line override →
// provider unified key). Caller must hold at least the read lock.
func (m *Module) resolveLineKey(line Line) (string, error) {
	cipher, source := line.KeyCipher, "线路"
	if cipher == "" {
		if provider := m.state.providerOf(line.ProviderID); provider != nil && provider.KeyCipher != "" {
			cipher, source = provider.KeyCipher, "平台 "+provider.Name
		}
	}
	if cipher == "" {
		return "", apperr.Conflict("line_no_key", "这条线路还没有配置 Key（线路与平台统一 Key 均为空）")
	}
	plain, err := Open(m.key, cipher)
	if err != nil {
		return "", apperr.Conflict("line_key_decrypt", "无法解密"+source+"的 Key，主密钥可能已更换")
	}
	if plain == "" {
		return "", apperr.Conflict("line_no_key", source+"的 Key 为空")
	}
	return plain, nil
}

// Candidate is a decrypted line ready to be called.
type Candidate struct {
	Standby       bool            `json:"standby,omitempty"`
	EgressMode    string          `json:"egressMode,omitempty"`
	ProviderPrefs map[string]any  `json:"providerPrefs,omitempty"`
	Billing       *BillingFunding `json:"billing,omitempty"`
	KeyID         string          `json:"keyId"`
	Label         string          `json:"label"`
	ProviderID    string          `json:"providerId"`
	// Bucket is the upstream quota this candidate draws from. Lines sharing one
	// account (same provider + same key) share one bucket: gateways such as Qiniu
	// meter RPM/TPM per UID, so one 429 means all of them are limited at once.
	Bucket  string `json:"bucket,omitempty"`
	BaseURL string `json:"baseUrl"`
	// NativeBaseURL 仅原生方言线路（params.protocol=dashscope）填充：调用方
	// 走 DashScope /api/v1/services/* 时用这个 base；普通 OpenAI 线路留空。
	NativeBaseURL string `json:"nativeBaseUrl,omitempty"`
	APIKey        string `json:"apiKey"`
	Model         string `json:"model"`
	Modality      string `json:"modality"`
	// Params 与 Line.Params 同源，dispatch 时原样透传给调用方
	Params    map[string]any `json:"params,omitempty"`
	Protocol  string         `json:"protocol"`
	JSONMode  bool           `json:"jsonMode"`
	TimeoutMs int            `json:"timeoutMs"`
	// Thinking 是治理台按画像算出的思考指令：off / on；空表示 auto（调用方自定）。
	// 调用方据此下发各家参数，避免每接一个厂商都要在客户端补一套画像判断。
	Thinking  string `json:"thinking,omitempty"`
	LastError string `json:"lastError,omitempty"`
	// ProbeOnConnected 仅供测通：连接建立时回调，用于尽早释放厂商级信号量。
	// 不参与 dispatch 序列化，也不参与调度决策。
	ProbeOnConnected func() `json:"-"`
}

func candidateOf(line Line, apiKey, protocol string) Candidate {
	c := Candidate{
		Standby: line.Standby, Billing: line.Billing, KeyID: line.ID, Label: line.Label, ProviderID: line.ProviderID,
		BaseURL: line.BaseURL, APIKey: apiKey, Model: line.Model,
		Modality: line.Modality, Protocol: protocol, Params: line.Params,
		JSONMode: line.JSONMode, TimeoutMs: line.TimeoutMs, LastError: line.LastError,
	}
	// 原生方言线路：把协议标记为 dashscope，并附带换算好的原生 base URL，
	// 调用方据此走 /api/v1/services/*，无需自己解析兼容域名。
	if line.ProviderID == "openrouter" {
		c.ProviderPrefs = zeroPrice()
	}
	if overseas(c) {
		c.EgressMode = "via-governance"
	}
	if line.Params != nil {
		if p, _ := line.Params["protocol"].(string); strings.EqualFold(p, "dashscope") {
			c.Protocol = "dashscope"
			c.NativeBaseURL = dashBase(Candidate{BaseURL: line.BaseURL})
		}
	}
	return c
}

// providerProtocol returns the wire protocol of a provider (openai when the
// provider is unregistered — legacy lines carry their own base URLs).
func (m *Module) providerProtocol(providerID string) string {
	if provider := m.state.providerOf(providerID); provider != nil && provider.Protocol != "" {
		return provider.Protocol
	}
	return ProtocolOpenAI
}

// AddLineInput is the panel's create payload. APIKey may stay empty when the
// provider has a unified key (key fallback); it is sealed before anything
// touches the disk.
type AddLineInput struct {
	Billing    *BillingFunding `json:"billing,omitempty"`
	Label      string          `json:"label"`
	ProviderID string          `json:"providerId"`
	BaseURL    string          `json:"baseUrl"`
	Model      string          `json:"model"`
	APIKey     string          `json:"apiKey"`
	Modality   string          `json:"modality"`
	Params     map[string]any  `json:"params,omitempty"`
	Sandbox    *bool           `json:"sandbox"`
	JSONMode   *bool           `json:"jsonMode"`
	TimeoutMs  int             `json:"timeoutMs"`
	Priority   int             `json:"priority"`
	Enabled    *bool           `json:"enabled"`
}

func (m *Module) AddLine(input AddLineInput) (LineView, error) {
	input.Label = strings.TrimSpace(input.Label)
	input.ProviderID = strings.TrimSpace(input.ProviderID)
	input.BaseURL = strings.TrimSpace(strings.TrimRight(input.BaseURL, "/"))
	input.Model = strings.TrimSpace(input.Model)
	input.APIKey = strings.TrimSpace(input.APIKey)
	if input.Model == "" {
		return LineView{}, apperr.Invalid("invalid_line", "请填写模型名")
	}
	if input.ProviderID == "" {
		input.ProviderID = "custom"
	}
	if input.Modality == "" {
		input.Modality = ModalityLLM
	}
	if !validModalities[input.Modality] {
		return LineView{}, apperr.Invalid("invalid_line", "modality 只支持 llm/embedding/tts/asr/image/video/3d/omni/reranker")
	}
	// Key 可为空：平台统一 Key 兜底；两边都为空的线路照样允许登记（面板标
	// 「缺 Key」、不参与调度），支持「先录清单、后补 Key」的运维顺序。
	m.mu.RLock()
	if provider := m.state.providerOf(input.ProviderID); provider != nil && input.BaseURL == "" {
		input.BaseURL = strings.TrimRight(provider.BaseURL, "/")
	}
	m.mu.RUnlock()
	if input.BaseURL == "" {
		return LineView{}, apperr.Invalid("invalid_line", "请填写 Base URL")
	}
	if input.TimeoutMs <= 0 {
		input.TimeoutMs = 90000
	}
	enabled := input.Enabled == nil || *input.Enabled

	line := Line{
		ID: newID(), Label: input.Label, ProviderID: input.ProviderID,
		BaseURL: input.BaseURL, Model: input.Model, Modality: input.Modality,
		Params: input.Params, Billing: input.Billing,
		Sandbox:   input.Sandbox != nil && *input.Sandbox,
		JSONMode:  input.JSONMode == nil || *input.JSONMode,
		TimeoutMs: input.TimeoutMs, Priority: input.Priority, Enabled: enabled,
		Status: StatusReady, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if input.APIKey != "" {
		line.KeyCipher = Seal(m.key, input.APIKey)
		line.KeyMasked = MaskSecret(input.APIKey)
		line.KeyFingerprint = FingerprintSecret(input.APIKey)
	}
	if err := m.mutate(func(s *stateFile) {
		if line.Priority == 0 {
			max := 0
			for _, existing := range s.Lines {
				if existing.Priority > max {
					max = existing.Priority
				}
			}
			line.Priority = max + 10
		}
		s.Lines = append(s.Lines, line)
	}); err != nil {
		return LineView{}, err
	}
	return m.LineView(line.ID)
}

// PatchLineInput mirrors the TS pool panel: an empty APIKey keeps the old key.
type PatchLineInput struct {
	Billing    *BillingFunding `json:"billing,omitempty"`
	Label      string          `json:"label"`
	ProviderID string          `json:"providerId"`
	BaseURL    string          `json:"baseUrl"`
	Model      string          `json:"model"`
	APIKey     string          `json:"apiKey"`
	Modality   string          `json:"modality"`
	Params     map[string]any  `json:"params,omitempty"`
	Sandbox    *bool           `json:"sandbox"`
	JSONMode   *bool           `json:"jsonMode"`
	TimeoutMs  *int            `json:"timeoutMs"`
	Priority   *int            `json:"priority"`
	Enabled    *bool           `json:"enabled"`
}

func (m *Module) PatchLine(id string, patch PatchLineInput) error {
	newKey := strings.TrimSpace(patch.APIKey)
	var sealed, masked, fingerprint string
	if newKey != "" {
		sealed = Seal(m.key, newKey)
		masked = MaskSecret(newKey)
		fingerprint = FingerprintSecret(newKey)
	}
	return m.mutateErr(func(s *stateFile) error {
		for i := range s.Lines {
			line := &s.Lines[i]
			if line.ID != id {
				continue
			}
			m.auditLocked("patch", KindLine, line.ID, line.Label, line)
			old := *line
			if strings.TrimSpace(patch.Label) != "" {
				line.Label = strings.TrimSpace(patch.Label)
			}
			if strings.TrimSpace(patch.ProviderID) != "" {
				line.ProviderID = strings.TrimSpace(patch.ProviderID)
			}
			if strings.TrimSpace(patch.BaseURL) != "" {
				line.BaseURL = strings.TrimRight(strings.TrimSpace(patch.BaseURL), "/")
			}
			if strings.TrimSpace(patch.Model) != "" {
				line.Model = strings.TrimSpace(patch.Model)
			}
			if patch.Modality != "" {
				if !validModalities[patch.Modality] {
					return apperr.Invalid("invalid_line", "modality 只支持 llm/embedding/tts/asr/image/video/3d/omni/reranker")
				}
				line.Modality = patch.Modality
			}
			if patch.Params != nil {
				line.Params = patch.Params
			}
			if patch.Sandbox != nil {
				line.Sandbox = *patch.Sandbox
			}
			if sealed != "" {
				line.KeyCipher, line.KeyMasked, line.KeyFingerprint = sealed, masked, fingerprint
				line.Status, line.CooldownUntil, line.FailCount = StatusReady, nil, 0
				line.LastError, line.LastErrorAt = "", nil
			}
			if old.Model != line.Model || old.ProviderID != line.ProviderID || old.BaseURL != line.BaseURL || old.Modality != line.Modality || sealed != "" {
				line.Billing = &BillingFunding{Mode: "payg-or-unknown"}
			}
			if patch.Billing != nil {
				line.Billing = patch.Billing
			}
			if patch.JSONMode != nil {
				line.JSONMode = *patch.JSONMode
			}
			if patch.TimeoutMs != nil && *patch.TimeoutMs > 0 {
				line.TimeoutMs = *patch.TimeoutMs
			}
			if patch.Priority != nil {
				line.Priority = *patch.Priority
			}
			if patch.Enabled != nil {
				line.Enabled = *patch.Enabled
			}
			line.UpdatedAt = time.Now()
		}
		return nil
	})
}

func (m *Module) DeleteLine(id string) error {
	return m.mutateErr(func(s *stateFile) error {
		line := s.lineOf(id)
		if line == nil {
			return apperr.NotFound("line_not_found", "线路不存在: "+id)
		}
		if err := m.trashLocked(KindLine, line.ID, line.Label, line); err != nil {
			return err
		}
		m.auditLocked("delete", KindLine, line.ID, line.Label, line)
		out := s.Lines[:0]
		for _, item := range s.Lines {
			if item.ID != id {
				out = append(out, item)
			}
		}
		s.Lines = out
		return nil
	})
}

// ResetLine clears cooldown and error bookkeeping ("恢复" button).
func (m *Module) ResetLine(id string) error {
	return m.mutate(func(s *stateFile) {
		for i := range s.Lines {
			line := &s.Lines[i]
			if line.ID != id {
				continue
			}
			line.Status, line.CooldownUntil, line.FailCount = StatusReady, nil, 0
			line.LastError, line.LastErrorAt = "", nil
			line.UpdatedAt = time.Now()
		}
	})
}

// ReorderLines assigns priorities (i+1)*10 in the given order.
func (m *Module) ReorderLines(ids []string) error {
	rank := make(map[string]int, len(ids))
	for i, id := range ids {
		rank[id] = (i + 1) * 10
	}
	return m.mutate(func(s *stateFile) {
		now := time.Now()
		for i := range s.Lines {
			if priority, ok := rank[s.Lines[i].ID]; ok {
				s.Lines[i].Priority = priority
				s.Lines[i].UpdatedAt = now
			}
		}
	})
}

func (m *Module) LineView(id string) (LineView, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	now := time.Now()
	packs := m.packViewsLocked(now)
	for _, line := range m.state.Lines {
		if line.ID != id {
			continue
		}
		return m.lineViewLocked(line, packs, now), nil
	}
	return LineView{}, apperr.NotFound("line_not_found", "线路不存在: "+id)
}

// ---- packs -----------------------------------------------------------------

// PackView adds the estimated remainder on top of the stored record.
type PackView struct {
	Pack
	UsedTokens      int64 `json:"usedTokens"`
	RemainingTokens int64 `json:"remainingTokens"`
	DaysLeft        int   `json:"daysLeft"`
	Expired         bool  `json:"expired"`
	Urgent          bool  `json:"urgent"`
	ModelStopped    bool  `json:"modelStopped"` // 该模型显式包全灭，对应线路已停
}

func (m *Module) ListPackViews() []PackView {
	m.mu.RLock()
	defer m.mu.RUnlock()
	packs := m.packViewsLocked(time.Now())
	sort.SliceStable(packs, func(i, j int) bool {
		if !packs[i].ExpiresAt.Equal(packs[j].ExpiresAt) {
			return packs[i].ExpiresAt.Before(packs[j].ExpiresAt)
		}
		return packs[i].CreatedAt.Before(packs[j].CreatedAt)
	})
	return packs
}

// packViewsLocked estimates every pack's remainder from real usage since its
// snapshot. Caller must hold at least the read lock.
func (m *Module) packViewsLocked(now time.Time) []PackView {
	records := m.usage.snapshot()
	used := allocateUsed(m.state.Packs, records, now)
	views := make([]PackView, 0, len(m.state.Packs))
	for _, pack := range m.state.Packs {
		consumed := used[pack.ID]
		remaining := pack.InitialTokens - consumed
		if remaining < 0 {
			remaining = 0
		}
		expired := !pack.ExpiresAt.After(now)
		daysLeft := int(math.Ceil(pack.ExpiresAt.Sub(now).Hours() / 24))
		if daysLeft < 0 {
			daysLeft = 0
		}
		views = append(views, PackView{
			Pack:            pack,
			UsedTokens:      consumed,
			RemainingTokens: remaining,
			DaysLeft:        daysLeft,
			Expired:         expired,
			Urgent:          isTokenUnit(pack) && pack.Enabled && !expired && remaining > 0 && daysLeft <= 14,
		})
	}
	// Second pass: the stopped flag depends on every sibling pack of the model,
	// so it can only be computed once all views exist.
	for i := range views {
		if views[i].Model != "*" {
			views[i].ModelStopped = modelPackStopped(views, views[i].Model, views[i].ProviderID, now)
		}
	}
	return views
}

// PackInput is the create payload. Expiry accepts "2026-12-05" (local
// end-of-day) or a full RFC3339 timestamp, mirroring the TS panel. Unit
// defaults to token; other units are observation-only in P4.
type PackInput struct {
	Label         string `json:"label"`
	ProviderID    string `json:"providerId"`
	Model         string `json:"model"`
	Unit          string `json:"unit"`
	Modality      string `json:"modality"`
	InitialTokens int64  `json:"initialTokens"`
	ExpiresAt     string `json:"expiresAt"`
	Note          string `json:"note"`
	Enabled       *bool  `json:"enabled"`
}

func (m *Module) AddPack(input PackInput) (PackView, error) {
	pack, err := m.buildPack(input)
	if err != nil {
		return PackView{}, err
	}
	if err := m.mutate(func(s *stateFile) {
		s.Packs = append(s.Packs, pack)
	}); err != nil {
		return PackView{}, err
	}
	return m.PackView(pack.ID)
}

func (m *Module) buildPack(input PackInput) (Pack, error) {
	input.Label = strings.TrimSpace(input.Label)
	input.Model = strings.TrimSpace(input.Model)
	if input.ProviderID = strings.TrimSpace(input.ProviderID); input.ProviderID == "" {
		return Pack{}, apperr.Invalid("invalid_pack", "请选择资源包所属平台（provider）")
	}
	if input.Model == "" {
		input.Model = "*"
	}
	if input.Label == "" {
		return Pack{}, apperr.Invalid("invalid_pack", "请填写资源包名称")
	}
	if input.Unit == "" {
		input.Unit = "token"
	}
	if !validUnits[input.Unit] {
		return Pack{}, apperr.Invalid("invalid_pack", "unit 只支持 token/char/second/minute/image/request/credit")
	}
	if input.Modality == "" {
		input.Modality = ModalityLLM
	}
	if !validModalities[input.Modality] {
		return Pack{}, apperr.Invalid("invalid_pack", "modality 只支持 llm/embedding/tts/asr/image/video/3d/omni/reranker")
	}
	if input.InitialTokens <= 0 {
		return Pack{}, apperr.Invalid("invalid_pack", "总额要填正整数（按资源包单位计）")
	}
	expiresAt, err := normalizeExpiry(input.ExpiresAt)
	if err != nil {
		return Pack{}, err
	}
	if !expiresAt.After(time.Now()) {
		return Pack{}, apperr.Invalid("invalid_pack", "这个资源包已经过期了，不用配置")
	}
	now := time.Now()
	enabled := input.Enabled == nil || *input.Enabled
	return Pack{
		ID: newID(), Label: input.Label, ProviderID: input.ProviderID, Model: input.Model,
		Unit: input.Unit, Modality: input.Modality,
		InitialTokens: input.InitialTokens, ExpiresAt: expiresAt, SnapshotAt: now,
		Note: strings.TrimSpace(input.Note), Enabled: enabled, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// PackPatch: changing InitialTokens re-snapshots (operator aligned the console
// balance), matching the TS semantics.
type PackPatch struct {
	Label         string `json:"label"`
	ProviderID    string `json:"providerId"`
	Model         string `json:"model"`
	Unit          string `json:"unit"`
	Modality      string `json:"modality"`
	InitialTokens *int64 `json:"initialTokens"`
	ExpiresAt     string `json:"expiresAt"`
	Note          string `json:"note"`
	Enabled       *bool  `json:"enabled"`
}

func (m *Module) PatchPack(id string, patch PackPatch) error {
	var expiresAt time.Time
	if strings.TrimSpace(patch.ExpiresAt) != "" {
		parsed, err := normalizeExpiry(patch.ExpiresAt)
		if err != nil {
			return err
		}
		expiresAt = parsed
	}
	return m.mutateErr(func(s *stateFile) error {
		now := time.Now()
		for i := range s.Packs {
			pack := &s.Packs[i]
			if pack.ID != id {
				continue
			}
			if strings.TrimSpace(patch.Label) != "" {
				pack.Label = strings.TrimSpace(patch.Label)
			}
			if strings.TrimSpace(patch.ProviderID) != "" {
				pack.ProviderID = strings.TrimSpace(patch.ProviderID)
			}
			if strings.TrimSpace(patch.Model) != "" {
				pack.Model = strings.TrimSpace(patch.Model)
			}
			if patch.Unit != "" {
				if !validUnits[patch.Unit] {
					return apperr.Invalid("invalid_pack", "unit 只支持 token/char/second/minute/image/request/credit")
				}
				pack.Unit = patch.Unit
			}
			if patch.Modality != "" {
				if !validModalities[patch.Modality] {
					return apperr.Invalid("invalid_pack", "modality 只支持 llm/embedding/tts/asr/image/video/3d/omni/reranker")
				}
				pack.Modality = patch.Modality
			}
			if patch.InitialTokens != nil && *patch.InitialTokens > 0 && *patch.InitialTokens != pack.InitialTokens {
				pack.InitialTokens = *patch.InitialTokens
				pack.SnapshotAt = now // 新总额 = 重新对齐控制台余量，扣减基点重置
			}
			if !expiresAt.IsZero() {
				pack.ExpiresAt = expiresAt
			}
			if strings.TrimSpace(patch.Note) != "" {
				pack.Note = strings.TrimSpace(patch.Note)
			}
			if patch.Enabled != nil {
				pack.Enabled = *patch.Enabled
			}
			pack.UpdatedAt = now
		}
		return nil
	})
}

func (m *Module) DeletePack(id string) error {
	return m.mutateErr(func(s *stateFile) error {
		pack := s.packOf(id)
		if pack == nil {
			return apperr.NotFound("pack_not_found", "资源包不存在: "+id)
		}
		if err := m.trashLocked(KindPack, pack.ID, pack.Label, pack); err != nil {
			return err
		}
		m.auditLocked("delete", KindPack, pack.ID, pack.Label, pack)
		out := s.Packs[:0]
		for _, item := range s.Packs {
			if item.ID != id {
				out = append(out, item)
			}
		}
		s.Packs = out
		return nil
	})
}

func (m *Module) PackView(id string) (PackView, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	now := time.Now()
	views := m.packViewsLocked(now)
	for _, view := range views {
		if view.ID == id {
			return view, nil
		}
	}
	return PackView{}, apperr.NotFound("pack_not_found", "资源包不存在: "+id)
}

// ---- helpers ---------------------------------------------------------------

func cloneLine(line Line) Line {
	return line
}

func normalizeExpiry(raw string) (time.Time, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return time.Time{}, apperr.Invalid("invalid_pack", "请填写到期时间")
	}
	// 纯日期补成当天 23:59:59（本地时区），和 TS 面板一致
	if len(text) == 10 && text[4] == '-' && text[7] == '-' {
		parsed, err := time.ParseInLocation("2006-01-02", text, time.Local)
		if err != nil {
			return time.Time{}, apperr.Invalid("invalid_pack", "到期时间格式不对，填 2026-12-05 这样的日期即可")
		}
		return parsed.Add(23*time.Hour + 59*time.Minute + 59*time.Second), nil
	}
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}, apperr.Invalid("invalid_pack", "到期时间格式不对，填 2026-12-05 这样的日期即可")
	}
	return parsed, nil
}

// isTokenUnit: only token packs carry scheduling semantics (auto-deduct, stop
// rules, urgency). Other units are observation-only in P4.
func isTokenUnit(pack Pack) bool {
	return pack.Unit == "" || pack.Unit == "token"
}

// effectiveStatus recomputes the persisted status against the clock, exactly
// like the TS pool: an expired cooldown means the line is ready again.
func effectiveStatus(line Line, hasKey bool, now time.Time) string {
	if !hasKey {
		return StatusReady // unset keys never reach the scheduler anyway
	}
	if line.Status == StatusInvalid {
		if line.CooldownUntil != nil && line.CooldownUntil.After(now) {
			return StatusInvalid
		}
		return StatusReady
	}
	if line.Status == StatusCooling || line.Status == StatusExhausted {
		if line.CooldownUntil != nil && line.CooldownUntil.After(now) {
			return line.Status
		}
		return StatusReady
	}
	return StatusReady
}

func maskSecret(secret string) string {
	text := strings.TrimSpace(secret)
	if text == "" {
		return ""
	}
	if len(text) <= 8 {
		return "••••"
	}
	return text[:3] + "••••" + text[len(text)-4:]
}

func fingerprintSecret(secret string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(secret)))
	return hex.EncodeToString(sum[:])[:10]
}

func newID() string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	dst := make([]byte, 36)
	hex.Encode(dst[0:8], raw[0:4])
	dst[8] = '-'
	hex.Encode(dst[9:13], raw[4:6])
	dst[13] = '-'
	hex.Encode(dst[14:18], raw[6:8])
	dst[18] = '-'
	hex.Encode(dst[19:23], raw[8:10])
	dst[23] = '-'
	hex.Encode(dst[24:36], raw[10:16])
	return string(dst)
}

func constantTimeEquals(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := 0; i < len(a); i++ {
		v |= a[i] ^ b[i]
	}
	return v == 0
}

// MaskSecret / FingerprintSecret are reused by the API layer for display.
func MaskSecret(secret string) string        { return maskSecret(secret) }
func FingerprintSecret(secret string) string { return fingerprintSecret(secret) }

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// writeJSONAtomic persists payload via tmp file + rename, same durability
// pattern as the console's registry/releases writer.
func writeJSONAtomic(path string, payload any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return apperr.Wrap("pool_write", "无法创建目录", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return apperr.Wrap("pool_write", "无法创建临时文件", err)
	}
	name := tmp.Name()
	defer os.Remove(name)

	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		tmp.Close()
		return apperr.Wrap("pool_write", "序列化失败", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return apperr.Wrap("pool_write", "落盘失败", err)
	}
	if err := tmp.Close(); err != nil {
		return apperr.Wrap("pool_write", "关闭临时文件失败", err)
	}
	if err := os.Rename(name, path); err != nil {
		return apperr.Wrap("pool_write", "替换目标文件失败", err)
	}
	return nil
}

// loadOrCreateMasterKey mirrors the TS secret store: env first, then a
// generated key file with 0600 permissions. Hex (32 bytes) / base64 (32 bytes)
// / passphrase inputs are all accepted.
func loadOrCreateMasterKey(fromEnv, dir string) ([]byte, error) {
	if text := strings.TrimSpace(fromEnv); text != "" {
		return normalizeKey(text), nil
	}
	path := filepath.Join(dir, ".masterkey")
	if raw, err := os.ReadFile(path); err == nil {
		if text := strings.TrimSpace(string(raw)); text != "" {
			return normalizeKey(text), nil
		}
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, apperr.Internal("pool_init", "生成模型池主密钥失败")
	}
	generated := base64.StdEncoding.EncodeToString(raw)
	if err := os.WriteFile(path, []byte(generated+"\n"), 0o600); err != nil {
		return nil, apperr.Wrap("pool_init", "无法写入模型池主密钥文件", err)
	}
	return normalizeKey(generated), nil
}
