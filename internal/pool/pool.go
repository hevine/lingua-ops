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
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
	"github.com/pcxx/lingua-ops/internal/config"
)

// Line is one callable route: a platform + a key + a model. Priority decides
// the base order (smaller first); the scheduler may reshuffle around it.
type Line struct {
	ID             string     `json:"id"`
	Label          string     `json:"label"`
	ProviderID     string     `json:"providerId"`
	BaseURL        string     `json:"baseUrl"`
	Model          string     `json:"model"`
	KeyCipher      string     `json:"keyCipher"`
	KeyMasked      string     `json:"keyMasked"`
	KeyFingerprint string     `json:"keyFingerprint"`
	JSONMode       bool       `json:"jsonMode"`
	TimeoutMs      int        `json:"timeoutMs"`
	Priority       int        `json:"priority"`
	Enabled        bool       `json:"enabled"`
	// Runtime state, persisted so a console restart does not lose cooldowns.
	Status        string     `json:"status"` // ready | cooling | exhausted | invalid
	CooldownUntil *time.Time `json:"cooldownUntil"`
	FailCount     int        `json:"failCount"`
	SuccessCount  int        `json:"successCount"`
	LastError     string     `json:"lastError"`
	LastErrorAt   *time.Time `json:"lastErrorAt"`
	LastUsedAt    *time.Time `json:"lastUsedAt"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

// Pack is a token grant ("money", as opposed to lines which are "roads").
// Model "*" covers every pay-per-token base model of the provider.
type Pack struct {
	ID            string    `json:"id"`
	Label         string    `json:"label"`
	ProviderID    string    `json:"providerId"`
	Model         string    `json:"model"`
	InitialTokens int64     `json:"initialTokens"`
	SnapshotAt    time.Time `json:"snapshotAt"`
	ExpiresAt     time.Time `json:"expiresAt"`
	Note          string    `json:"note"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// Project is a consumer of the pool API. Its Bearer token is stored sealed and
// is shown exactly once at issue time.
type Project struct {
	ID          string    `json:"id"`
	TokenCipher string    `json:"tokenCipher"`
	CreatedAt   time.Time `json:"createdAt"`
}

type stateFile struct {
	Version  int       `json:"version"`
	Projects []Project `json:"projects"`
	Lines    []Line    `json:"lines"`
	Packs    []Pack    `json:"packs"`
}

const stateVersion = 1

const (
	StatusReady     = "ready"
	StatusCooling   = "cooling"
	StatusExhausted = "exhausted"
	StatusInvalid   = "invalid"
)

// Module owns pool state and serves the /api/pool/ endpoints.
type Module struct {
	cfg config.Config

	mu    sync.RWMutex
	state stateFile
	key   []byte

	usage *usageLog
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

	m := &Module{cfg: cfg, key: key}
	if err := m.loadState(); err != nil {
		return nil, err
	}
	usage, err := newUsageLog(dir)
	if err != nil {
		return nil, err
	}
	m.usage = usage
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
			m.state = stateFile{Version: stateVersion, Projects: []Project{}, Lines: []Line{}, Packs: []Pack{}}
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

// ---- project tokens --------------------------------------------------------

// AuthenticateProject resolves a project Bearer token to its registered id.
func (m *Module) AuthenticateProject(token string) (string, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, project := range m.state.Projects {
		plain, err := Open(m.key, project.TokenCipher)
		if err != nil {
			continue
		}
		if constantTimeEquals(plain, token) {
			return project.ID, true
		}
	}
	return "", false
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
		created = Project{ID: id, TokenCipher: Seal(m.key, token), CreatedAt: time.Now()}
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

func (m *Module) DeleteProject(id string) error {
	return m.mutate(func(s *stateFile) {
		out := s.Projects[:0]
		for _, project := range s.Projects {
			if project.ID != id {
				out = append(out, project)
			}
		}
		s.Projects = out
	})
}

func (m *Module) ListProjects() []Project {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Project, len(m.state.Projects))
	copy(out, m.state.Projects)
	return out
}

// ---- lines -----------------------------------------------------------------

// LineView is what the panel sees: no key material, only masks.
type LineView struct {
	Line
	HasKey       bool `json:"hasKey"`
	PackStopped  bool `json:"packStopped"`
	UrgentExpiry int64 `json:"urgentExpiryMs"` // unix ms of earliest urgent pack covering this model; 0 = none
}

func (m *Module) listLineViewsLocked(now time.Time) []LineView {
	packs := m.packViewsLocked(now)
	views := make([]LineView, 0, len(m.state.Lines))
	for _, line := range m.state.Lines {
		view := LineView{Line: cloneLine(line), HasKey: line.KeyCipher != ""}
		view.KeyCipher = ""
		view.PackStopped = modelPackStopped(packs, line.Model, now)
		view.UrgentExpiry = urgentExpiryMs(packs, line.Model, line.ProviderID, now)
		views = append(views, view)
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

// ResolveLine returns the decrypted line configuration for one id. Used by the
// panel's "test connection" and by dispatch; NOT affected by cooldown state.
func (m *Module) ResolveLine(id string) (Candidate, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, line := range m.state.Lines {
		if line.ID != id {
			continue
		}
		if line.KeyCipher == "" {
			return Candidate{}, apperr.Conflict("line_no_key", "这条线路还没有配置 Key")
		}
		plain, err := Open(m.key, line.KeyCipher)
		if err != nil {
			return Candidate{}, apperr.Conflict("line_key_decrypt", "无法解密该线路的 Key，主密钥可能已更换")
		}
		return candidateOf(line, plain), nil
	}
	return Candidate{}, apperr.NotFound("line_not_found", "线路不存在: "+id)
}

// Candidate is a decrypted line ready to be called.
type Candidate struct {
	KeyID      string `json:"keyId"`
	Label      string `json:"label"`
	ProviderID string `json:"providerId"`
	BaseURL    string `json:"baseUrl"`
	APIKey     string `json:"apiKey"`
	Model      string `json:"model"`
	JSONMode   bool   `json:"jsonMode"`
	TimeoutMs  int    `json:"timeoutMs"`
	LastError  string `json:"lastError,omitempty"`
}

func candidateOf(line Line, apiKey string) Candidate {
	return Candidate{
		KeyID: line.ID, Label: line.Label, ProviderID: line.ProviderID,
		BaseURL: line.BaseURL, APIKey: apiKey, Model: line.Model,
		JSONMode: line.JSONMode, TimeoutMs: line.TimeoutMs, LastError: line.LastError,
	}
}

// AddLineInput is the panel's create payload. APIKey is required in plaintext
// and is sealed before anything touches the disk.
type AddLineInput struct {
	Label      string `json:"label"`
	ProviderID string `json:"providerId"`
	BaseURL    string `json:"baseUrl"`
	Model      string `json:"model"`
	APIKey     string `json:"apiKey"`
	JSONMode   *bool  `json:"jsonMode"`
	TimeoutMs  int    `json:"timeoutMs"`
	Priority   int    `json:"priority"`
	Enabled    *bool  `json:"enabled"`
}

func (m *Module) AddLine(input AddLineInput) (LineView, error) {
	input.Label = strings.TrimSpace(input.Label)
	input.ProviderID = strings.TrimSpace(input.ProviderID)
	input.BaseURL = strings.TrimSpace(strings.TrimRight(input.BaseURL, "/"))
	input.Model = strings.TrimSpace(input.Model)
	input.APIKey = strings.TrimSpace(input.APIKey)
	if input.BaseURL == "" {
		return LineView{}, apperr.Invalid("invalid_line", "请填写 Base URL")
	}
	if input.Model == "" {
		return LineView{}, apperr.Invalid("invalid_line", "请填写模型名")
	}
	if input.APIKey == "" {
		return LineView{}, apperr.Invalid("invalid_line", "请填写 API Key")
	}
	if input.ProviderID == "" {
		input.ProviderID = "custom"
	}
	if input.TimeoutMs <= 0 {
		input.TimeoutMs = 90000
	}
	enabled := input.Enabled == nil || *input.Enabled

	line := Line{
		ID: newID(), Label: input.Label, ProviderID: input.ProviderID,
		BaseURL: input.BaseURL, Model: input.Model,
		KeyCipher: Seal(m.key, input.APIKey), KeyMasked: MaskSecret(input.APIKey),
		KeyFingerprint: FingerprintSecret(input.APIKey),
		JSONMode:       input.JSONMode == nil || *input.JSONMode,
		TimeoutMs:      input.TimeoutMs, Priority: input.Priority, Enabled: enabled,
		Status: StatusReady, CreatedAt: time.Now(), UpdatedAt: time.Now(),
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
	Label      string `json:"label"`
	ProviderID string `json:"providerId"`
	BaseURL    string `json:"baseUrl"`
	Model      string `json:"model"`
	APIKey     string `json:"apiKey"`
	JSONMode   *bool  `json:"jsonMode"`
	TimeoutMs  *int   `json:"timeoutMs"`
	Priority   *int   `json:"priority"`
	Enabled    *bool  `json:"enabled"`
}

func (m *Module) PatchLine(id string, patch PatchLineInput) error {
	newKey := strings.TrimSpace(patch.APIKey)
	var sealed, masked, fingerprint string
	if newKey != "" {
		sealed = Seal(m.key, newKey)
		masked = MaskSecret(newKey)
		fingerprint = FingerprintSecret(newKey)
	}
	return m.mutate(func(s *stateFile) {
		for i := range s.Lines {
			line := &s.Lines[i]
			if line.ID != id {
				continue
			}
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
			if sealed != "" {
				line.KeyCipher, line.KeyMasked, line.KeyFingerprint = sealed, masked, fingerprint
				line.Status, line.CooldownUntil, line.FailCount = StatusReady, nil, 0
				line.LastError, line.LastErrorAt = "", nil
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
	})
}

func (m *Module) DeleteLine(id string) error {
	return m.mutate(func(s *stateFile) {
		out := s.Lines[:0]
		for _, line := range s.Lines {
			if line.ID != id {
				out = append(out, line)
			}
		}
		s.Lines = out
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
		view := LineView{Line: cloneLine(line), HasKey: line.KeyCipher != ""}
		view.KeyCipher = ""
		view.PackStopped = modelPackStopped(packs, line.Model, now)
		view.UrgentExpiry = urgentExpiryMs(packs, line.Model, line.ProviderID, now)
		return view, nil
	}
	return LineView{}, apperr.NotFound("line_not_found", "线路不存在: "+id)
}

// ---- packs -----------------------------------------------------------------

// PackView adds the estimated remainder on top of the stored record.
type PackView struct {
	Pack
	UsedTokens      int64  `json:"usedTokens"`
	RemainingTokens int64  `json:"remainingTokens"`
	DaysLeft        int    `json:"daysLeft"`
	Expired         bool   `json:"expired"`
	Urgent          bool   `json:"urgent"`
	ModelStopped    bool   `json:"modelStopped"` // 该模型显式包全灭，对应线路已停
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
			Urgent:          pack.Enabled && !expired && remaining > 0 && daysLeft <= 14,
		})
	}
	// Second pass: the stopped flag depends on every sibling pack of the model,
	// so it can only be computed once all views exist.
	for i := range views {
		if views[i].Model != "*" {
			views[i].ModelStopped = modelPackStopped(views, views[i].Model, now)
		}
	}
	return views
}

// PackInput is the create payload. Expiry accepts "2026-12-05" (local
// end-of-day) or a full RFC3339 timestamp, mirroring the TS panel.
type PackInput struct {
	Label         string `json:"label"`
	ProviderID    string `json:"providerId"`
	Model         string `json:"model"`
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
	if input.InitialTokens <= 0 {
		return Pack{}, apperr.Invalid("invalid_pack", "总额要填正整数（单位 token）")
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
	return m.mutate(func(s *stateFile) {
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
	})
}

func (m *Module) DeletePack(id string) error {
	return m.mutate(func(s *stateFile) {
		out := s.Packs[:0]
		for _, pack := range s.Packs {
			if pack.ID != id {
				out = append(out, pack)
			}
		}
		s.Packs = out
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

// effectiveStatus recomputes the persisted status against the clock, exactly
// like the TS pool: an expired cooldown means the line is ready again.
func effectiveStatus(line Line, now time.Time) string {
	if line.KeyCipher == "" {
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
func MaskSecret(secret string) string      { return maskSecret(secret) }
func FingerprintSecret(secret string) string { return fingerprintSecret(secret) }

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
