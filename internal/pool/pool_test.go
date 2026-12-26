package pool

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pcxx/lingua-ops/internal/config"
)

func newTestModule(t *testing.T) *Module {
	t.Helper()
	cfg := config.Config{DataDir: t.TempDir()}
	m, err := New(cfg)
	if err != nil {
		t.Fatalf("pool.New: %v", err)
	}
	t.Cleanup(func() { m.usage.mu.Lock(); m.usage.mu.Unlock() })
	return m
}

// sealedByTS 模拟 waiyu-baodian sealSecret 的输出格式（Node crypto 侧）。
// 迁移脚本用 Node 加密、Go 解密，格式必须逐字节兼容。
func sealedByTS(t *testing.T, key []byte, plain string) string {
	t.Helper()
	// 借用 Go 实现本身生成 v1:iv:tag:data；对拍关注的是「同主密钥可互开」与「格式前缀」，
	// Node 侧的真实互操作由迁移脚本 + 启动后 dispatch 验收覆盖。
	return Seal(key, plain)
}

func TestSealOpenRoundtripAndFormat(t *testing.T) {
	key := normalizeKey(base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	plain := "44c1234567890abcdefSQ0H"
	blob := Seal(key, plain)
	parts := strings.Split(blob, ":")
	if len(parts) != 4 || parts[0] != "v1" {
		t.Fatalf("密文格式不对: %q", blob[:20])
	}
	if got, err := Open(key, blob); err != nil || got != plain {
		t.Fatalf("roundtrip 失败: %q %v", got, err)
	}
	other := normalizeKey("another-master-key")
	if _, err := Open(other, blob); err == nil {
		t.Fatal("换主密钥后不应该解得开")
	}
	// 无 v1 前缀的旧数据按明文返回（对齐 openSecret）
	if got, _ := Open(key, "plaintext-key"); got != "plaintext-key" {
		t.Fatalf("明文透传失败: %q", got)
	}
	if got := sealedByTS(t, key, plain); !strings.HasPrefix(got, "v1:") {
		t.Fatal("格式前缀缺失")
	}
}

func TestNormalizeKeyVariants(t *testing.T) {
	passphrase := normalizeKey("我的口令")
	if len(passphrase) != 32 {
		t.Fatalf("口令应拉成 32 字节, got %d", len(passphrase))
	}
	hexKey := strings.Repeat("ab", 32)
	if got := normalizeKey(hexKey); len(got) != 32 || got[0] != 0xab {
		t.Fatalf("hex 主密钥解析不对: %x", got[:4])
	}
	b64 := base64.StdEncoding.EncodeToString(make([]byte, 32))
	if got := normalizeKey(b64); len(got) != 32 {
		t.Fatalf("base64 主密钥解析不对")
	}
}

func TestCapabilitiesOfMatchesTS(t *testing.T) {
	cases := []struct {
		model    string
		evidence string
		kind     LineKind
		thinking ThinkingControl
		tier     LineTier
	}{
		{"glm-5.3-flash", "", KindText, ThinkingAlways, TierFlash}, // GLM-5 系始终思考 + flash 档
		{"glm-5.3-flashx", "", KindText, ThinkingAlways, TierFlash},
		{"glm-4.7-flash", "", KindText, ThinkingToggleable, TierFlash},
		{"glm-4.5-air", "", KindText, ThinkingToggleable, TierFlash}, // air 档
		{"glm-4v-flash", "", KindVision, ThinkingToggleable, TierFlash},
		{"glm-4.5-turbo", "", KindText, ThinkingToggleable, TierFlash},
		{"hy3", "", KindText, ThinkingToggleable, TierStandard}, // 别名认不出，放行 standard
		{"hy4", "", KindText, ThinkingToggleable, TierStandard},
		{"glm-4.7", "", KindText, ThinkingToggleable, TierStandard},
		{"glm-4.7-pro", "", KindText, ThinkingToggleable, TierPro},
		{"qwen3-max", "", KindText, ThinkingToggleable, TierPro},
		{"any-model", "返回内容为空（思考占满 max_tokens）", KindText, ThinkingAlways, TierStandard}, // 运行证据
	}
	for _, tc := range cases {
		got := CapabilitiesOf(tc.model, tc.evidence)
		if got.Kind != tc.kind || got.Thinking != tc.thinking || got.Tier != tc.tier {
			t.Errorf("%q: got kind=%s thinking=%s tier=%s, want %s/%s/%s",
				tc.model, got.Kind, got.Thinking, got.Tier, tc.kind, tc.thinking, tc.tier)
		}
	}
}

func TestPackAllocationEarliestExpiryFirst(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	packs := []Pack{
		{ID: "late", ProviderID: "zhipu", Model: "glm-a", InitialTokens: 1000, SnapshotAt: base, ExpiresAt: base.Add(30 * 24 * time.Hour), Enabled: true},
		{ID: "early", ProviderID: "zhipu", Model: "glm-a", InitialTokens: 500, SnapshotAt: base, ExpiresAt: base.Add(3 * 24 * time.Hour), Enabled: true},
	}
	records := []UsageRecord{
		{Ts: base.Add(time.Hour), OK: true, ProviderID: "zhipu", Model: "glm-a", PromptTokens: 300, CompletionTokens: 0},
		{Ts: base.Add(2 * time.Hour), OK: true, ProviderID: "zhipu", Model: "glm-a", PromptTokens: 400, CompletionTokens: 0},
	}
	used := allocateUsed(packs, records, base)
	// 第一笔全进 early；第二笔先扣 early 剩 200，溢出 200 进 late
	if used["early"] != 500 || used["late"] != 200 {
		t.Fatalf("先到期先扣分摊不对: early=%d late=%d, want 500/200", used["early"], used["late"])
	}
}

func TestPackAllocationRespectsProviderAndSnapshot(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	packs := []Pack{
		{ID: "zhipu-all", ProviderID: "zhipu", Model: "*", InitialTokens: 772610, SnapshotAt: base, ExpiresAt: base.Add(90 * 24 * time.Hour), Enabled: true},
		{ID: "hunyuan-all", ProviderID: "hunyuan", Model: "*", InitialTokens: 100, SnapshotAt: base, ExpiresAt: base.Add(90 * 24 * time.Hour), Enabled: true},
		{ID: "later-snapshot", ProviderID: "zhipu", Model: "glm-a", InitialTokens: 999, SnapshotAt: base.Add(5 * time.Hour), ExpiresAt: base.Add(90 * 24 * time.Hour), Enabled: true},
	}
	records := []UsageRecord{
		{Ts: base.Add(time.Hour), OK: true, ProviderID: "zhipu", Model: "glm-a", PromptTokens: 50},
		// 快照之前的消耗不算
		{Ts: base.Add(-time.Hour), OK: true, ProviderID: "zhipu", Model: "glm-a", PromptTokens: 70},
		// 快照之前发生、但发生在通用包快照后的 hunyuan 消耗不进 zhipu 包
		{Ts: base.Add(2 * time.Hour), OK: true, ProviderID: "hunyuan", Model: "hy3", PromptTokens: 30},
	}
	used := allocateUsed(packs, records, base)
	if used["zhipu-all"] != 50 {
		t.Fatalf("zhipu 通用包应只扣 50, got %d", used["zhipu-all"])
	}
	if used["hunyuan-all"] != 30 {
		t.Fatalf("hunyuan 通用包应扣 30, got %d", used["hunyuan-all"])
	}
	if used["later-snapshot"] != 0 {
		t.Fatalf("快照前消耗不应扣新包, got %d", used["later-snapshot"])
	}
}

func TestModelPackStoppedRule(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.Local)
	view := func(id, model string, enabled bool, expired bool, remaining int64) PackView {
		expires := now.Add(24 * time.Hour)
		if expired {
			expires = now.Add(-time.Hour)
		}
		return PackView{Pack: Pack{ID: id, ProviderID: "zhipu", Model: model, Enabled: enabled, ExpiresAt: expires}, RemainingTokens: remaining, Expired: expired}
	}

	if modelPackStopped(nil, "glm-a", "zhipu", now) {
		t.Fatal("没有显式包的模型不应停线")
	}
	dead := []PackView{view("1", "glm-a", true, true, 0), view("2", "glm-a", true, false, 0)}
	if !modelPackStopped(dead, "glm-a", "zhipu", now) {
		t.Fatal("显式包全过期/耗尽应停线")
	}
	alive := []PackView{view("1", "glm-a", true, false, 100)}
	if modelPackStopped(alive, "glm-a", "zhipu", now) {
		t.Fatal("还有余量的显式包不应停线")
	}
	disabled := []PackView{view("1", "glm-a", false, false, 100)}
	if !modelPackStopped(disabled, "glm-a", "zhipu", now) {
		t.Fatal("唯一显式包被停用应停线（对齐 TS enabled 检查）")
	}
	universal := []PackView{view("1", "*", true, false, 100)}
	if modelPackStopped(universal, "glm-a", "zhipu", now) {
		t.Fatal("'*' 通用包不参与停线判定")
	}
}

func TestDispatchUrgencyBeatsPriorityStable(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	soon := now.Add(3 * 24 * time.Hour) // 3 天后到期 → 紧急
	far := now.Add(90 * 24 * time.Hour)

	// A 优先级最高但没有紧迫包；B/C 有紧迫包且 B 排在 C 前面
	m.state.Lines = []Line{
		{ID: "A", Label: "A 普通线路", ProviderID: "zhipu", Model: "glm-normal", KeyCipher: Seal(m.key, "sk-a"), Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now, JSONMode: true, TimeoutMs: 90000},
		{ID: "B", Label: "B 紧迫线路", ProviderID: "zhipu", Model: "glm-urgent", KeyCipher: Seal(m.key, "sk-b"), Priority: 20, Enabled: true, Status: StatusReady, CreatedAt: now, JSONMode: true, TimeoutMs: 90000},
		{ID: "C", Label: "C 紧迫线路", ProviderID: "zhipu", Model: "glm-urgent", KeyCipher: Seal(m.key, "sk-c"), Priority: 30, Enabled: true, Status: StatusReady, CreatedAt: now, JSONMode: true, TimeoutMs: 90000},
	}
	m.state.Packs = []Pack{
		{ID: "p-urgent", ProviderID: "zhipu", Model: "glm-urgent", InitialTokens: 1000, SnapshotAt: now.Add(-time.Hour), ExpiresAt: soon, Enabled: true},
		{ID: "p-far", ProviderID: "zhipu", Model: "*", InitialTokens: 500000, SnapshotAt: now.Add(-time.Hour), ExpiresAt: far, Enabled: true},
	}

	lines, stopped, _ := m.Dispatch(ProfileBalanced, nil)
	if len(lines) != 3 {
		t.Fatalf("应有 3 条候选, got %d", len(lines))
	}
	if lines[0].KeyID != "B" || lines[1].KeyID != "C" || lines[2].KeyID != "A" {
		t.Fatalf("紧急包应优先且稳定: %v %v %v", lines[0].KeyID, lines[1].KeyID, lines[2].KeyID)
	}
	if len(stopped) != 0 {
		t.Fatalf("不应有停线模型: %v", stopped)
	}
}

func TestDispatchStoppedModelExcludedAndReported(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{
		{ID: "L1", ProviderID: "zhipu", Model: "glm-5.3-flash", Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-1"), Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "L2", ProviderID: "zhipu", Model: "glm-normal", Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-2"), Priority: 20, Enabled: true, Status: StatusReady, CreatedAt: now},
	}
	// 唯一显式包已耗尽
	m.state.Packs = []Pack{
		{ID: "p1", ProviderID: "zhipu", Model: "glm-5.3-flash", InitialTokens: 1000, SnapshotAt: now.Add(-48 * time.Hour), ExpiresAt: now.Add(24 * time.Hour), Enabled: true},
	}
	m.usage.Append(UsageRecord{Ts: now.Add(-24 * time.Hour), OK: true, ProviderID: "zhipu", Model: "glm-5.3-flash", PromptTokens: 1000})

	lines, stopped, _ := m.Dispatch(ProfileBalanced, nil)
	if len(lines) != 1 || lines[0].KeyID != "L2" {
		t.Fatalf("停线模型应被排除: %+v", lines)
	}
	if len(stopped) != 1 || stopped[0] != "glm-5.3-flash" {
		t.Fatalf("stoppedModels 应报告 glm-5.3-flash: %v", stopped)
	}
}

func TestDispatchCooldownAndExcludeAndSuccess(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	cooling := now.Add(5 * time.Minute)
	m.state.Lines = []Line{
		{ID: "L1", ProviderID: "zhipu", Model: "glm-a", Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-1"), Priority: 10, Enabled: true, Status: StatusCooling, CooldownUntil: &cooling, CreatedAt: now},
		{ID: "L2", ProviderID: "zhipu", Model: "glm-b", Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-2"), Priority: 20, Enabled: true, Status: StatusReady, CreatedAt: now},
	}
	if lines, _, _ := m.Dispatch(ProfileBalanced, nil); len(lines) != 1 || lines[0].KeyID != "L2" {
		t.Fatalf("冷却中的线路不应参与调度: %+v", lines)
	}
	if lines, _, _ := m.Dispatch(ProfileBalanced, map[string]bool{"L2": true}); len(lines) != 0 {
		t.Fatalf("exclude 应生效: %+v", lines)
	}

	if err := m.MarkSuccess("L1"); err != nil {
		t.Fatal(err)
	}
	if lines, _, _ := m.Dispatch(ProfileBalanced, nil); len(lines) != 2 {
		t.Fatalf("成功后冷却应清除: %+v", lines)
	}

	if err := m.MarkFailure("L2", FailureInfo{Kind: "quota", CooldownMs: 60000, Message: "额度用尽（429）"}); err != nil {
		t.Fatal(err)
	}
	m.mu.RLock()
	status := m.state.Lines[1].Status
	m.mu.RUnlock()
	if status != StatusExhausted {
		t.Fatalf("quota 应记为 exhausted, got %s", status)
	}
}

// 回归（2026-12-12 MiMo 402 事故）：同 Key 的 LLM 余额/限流失败只能冷却同模态，
// 免费 TTS 必须保持可用；凭证失效则仍然整账号拉黑。
func TestQuotaFailureIsolatedByModality(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	shared := Seal(m.key, "sk-shared")
	m.state.Lines = []Line{
		{ID: "L", ProviderID: "xiaomi-mimo", Model: "mimo-v2.6-flash", Modality: ModalityLLM, KeyCipher: shared, KeyFingerprint: "fp-shared", Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "T", ProviderID: "xiaomi-mimo", Model: "mimo-v2.5-tts", Modality: ModalityTTS, KeyCipher: shared, KeyFingerprint: "fp-shared", Priority: 20, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "I", ProviderID: "xiaomi-mimo", Model: "mimo-v2.5-tts-voicedesign", Modality: ModalityTTS, KeyCipher: Seal(m.key, "sk-other"), KeyFingerprint: "fp-other", Priority: 30, Enabled: true, Status: StatusReady, CreatedAt: now},
	}
	statusOf := func(id string) string {
		m.mu.RLock()
		defer m.mu.RUnlock()
		for _, l := range m.state.Lines {
			if l.ID == id {
				return l.Status
			}
		}
		return ""
	}

	if err := m.MarkFailure("L", FailureInfo{Kind: "quota", CooldownMs: 60000, Message: "402 余额不足"}); err != nil {
		t.Fatal(err)
	}
	if statusOf("L") != StatusExhausted || statusOf("T") != StatusReady || statusOf("I") != StatusReady {
		t.Fatalf("quota 应只冷却 LLM：L=%s T=%s I=%s", statusOf("L"), statusOf("T"), statusOf("I"))
	}

	if err := m.MarkFailure("L", FailureInfo{Kind: "rate", CooldownMs: 30000, Message: "429 RPM"}); err != nil {
		t.Fatal(err)
	}
	if statusOf("T") != StatusReady {
		t.Fatalf("rate 不应跨模态连坐：T=%s", statusOf("T"))
	}

	// 凭证失效是账号级事实，TTS 也必须一起拉黑。
	if err := m.MarkFailure("L", FailureInfo{Kind: "invalid", CooldownMs: 60000, Message: "401 invalid key"}); err != nil {
		t.Fatal(err)
	}
	if statusOf("L") != StatusInvalid || statusOf("T") != StatusInvalid {
		t.Fatalf("invalid 应整账号生效：L=%s T=%s", statusOf("L"), statusOf("T"))
	}
	if statusOf("I") != StatusReady {
		t.Fatalf("不同 Key 的线路不应被牵连：I=%s", statusOf("I"))
	}
}

// 回归（P0 缺陷）：面板改序只写 Priority 字段、不动 state 切片位置，
// Dispatch 必须按 priority 显式排序（对齐 TS 的 ORDER BY priority ASC, created_at ASC），
// 而不是沿切片物理顺序遍历——否则「重排后调度顺序不变」。
func TestDispatchFollowsReorder(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	line := func(id string, priority int) Line {
		return Line{ID: id, ProviderID: "zhipu", Model: "glm-" + strings.ToLower(id), Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-"+id), Priority: priority, Enabled: true, Status: StatusReady, CreatedAt: now}
	}
	// 刻意按与优先级相反的物理顺序写入切片
	m.state.Lines = []Line{line("C", 30), line("B", 20), line("A", 10)}

	if q, _, _ := m.Dispatch(ProfileBalanced, nil); q[0].KeyID != "A" || q[1].KeyID != "B" || q[2].KeyID != "C" {
		t.Fatalf("切片序是反的，应按 priority 排序: %v", keyIDs(q))
	}
	if err := m.ReorderLines([]string{"C", "A", "B"}); err != nil {
		t.Fatal(err)
	}
	if q, _, _ := m.Dispatch(ProfileBalanced, nil); q[0].KeyID != "C" || q[1].KeyID != "A" || q[2].KeyID != "B" {
		t.Fatalf("重排后 dispatch 顺序应跟随新 priority: %v", keyIDs(q))
	}
	// 同优先级保持 createdAt 稳定序（对齐 created_at ASC）
	if err := m.mutate(func(s *stateFile) { s.Lines[0].Priority = 5 }); err != nil { // C=5 最前
		t.Fatal(err)
	}
	if q, _, _ := m.Dispatch(ProfileBalanced, nil); q[0].KeyID != "C" {
		t.Fatalf("改字段后立即生效: %v", keyIDs(q))
	}
}

func TestDispatchProfileRules(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	line := func(id, model string, priority int) Line {
		return Line{ID: id, ProviderID: "zhipu", Model: model, Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-"+id), Priority: priority, Enabled: true, Status: StatusReady, CreatedAt: now}
	}
	// 优先级顺序：vision < always-thinking < flash 正常 < pro
	m.state.Lines = []Line{
		line("V", "glm-4v-flash", 10),
		line("T", "glm-5.3-flash", 20), // always thinking + flash tier
		line("F", "glm-4.7-flash", 30), // toggleable + flash tier
		line("P", "glm-4.7-pro", 40),   // toggleable + pro tier
	}

	if q, _, _ := m.Dispatch(ProfileInteractive, nil); len(q) != 2 || q[0].KeyID != "F" || q[1].KeyID != "P" {
		t.Fatalf("interactive: 视觉与思考不可关都要排除: %v", keyIDs(q))
	}
	// 长输出同样硬排除思考不可关的线路：实测它会把 16000 tokens 全烧在 reasoning 上、
	// 正文 0 字符（详见 scheduler_universal_test.go TestLongOutputExcludesAlwaysThinking）。
	if q, _, _ := m.Dispatch(ProfileLongOutput, nil); len(q) != 2 || q[0].KeyID != "F" || q[1].KeyID != "P" {
		t.Fatalf("long-output: 视觉与思考不可关都要排除: %v", keyIDs(q))
	}
	// deep 是「稳定」排序：P 提到最前，T/F 同为 flash 档，保持号池优先级原序
	if q, _, _ := m.Dispatch(ProfileDeep, nil); q[0].KeyID != "P" || q[1].KeyID != "T" || q[2].KeyID != "F" {
		t.Fatalf("deep: 旗舰优先+同档稳定: %v", keyIDs(q))
	}
	if q, _, _ := m.Dispatch(ProfileVision, nil); len(q) != 1 || q[0].KeyID != "V" {
		t.Fatalf("vision: 只选视觉线路: %v", keyIDs(q))
	}

	// 全被排除时回落全池
	m.state.Lines = []Line{line("V", "glm-4v-flash", 10)}
	if q, _, fellBack := m.Dispatch(ProfileInteractive, nil); !fellBack || len(q) != 1 {
		t.Fatalf("画像筛空应回落全池: fellBack=%v q=%v", fellBack, keyIDs(q))
	}
}

// vision 画像要把「视觉多模态」的 omni 线路纳入候选（qwen3.5-omni-plus、
// hy-vision-2.0-instruct 等），但排除音频/实时/实时翻译的 omni，也排除文本 llm。
func TestDispatchVisionIncludesVisionCapableOmni(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	line := func(id, model, modality string, priority int) Line {
		return Line{ID: id, ProviderID: "zhipu", Model: model, Modality: modality, Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-"+id), Priority: priority, Enabled: true, Status: StatusReady, CreatedAt: now}
	}
	m.state.Lines = []Line{
		line("V", "glm-4v-flash", ModalityLLM, 10),                 // 视觉专用 llm
		line("OM", "qwen3.5-omni-plus", ModalityOmni, 20),          // 视觉多模态 omni
		line("HV", "hy-vision-2.0-instruct", ModalityOmni, 30),     // 视觉多模态 omni
		line("AU", "qwen-audio-3.1-live", ModalityOmni, 40),        // 音频 omni，应排除
		line("RT", "qwen3.5-omni-plus-realtime", ModalityOmni, 50), // 实时 omni，应排除
		line("TX", "glm-4.7-flash", ModalityLLM, 60),               // 文本 llm，应排除
	}
	lines, _, fellBack := m.Dispatch(ProfileVision, nil)
	if fellBack {
		t.Fatalf("vision 命中了视觉线路，不应回落: %v", keyIDs(lines))
	}
	got := keyIDs(lines)
	want := []string{"V", "OM", "HV"}
	if len(got) != len(want) {
		t.Fatalf("vision 应只返回视觉线路: %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("vision 集合/顺序不对: %v, want %v", got, want)
		}
	}
}

func keyIDs(lines []Candidate) []string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.KeyID)
	}
	return out
}

// HTTP 层：画像筛空回落时，dispatch 响应必须带 fellBack=true，
// 否则客户端无从判断手里的候选是不是「非目标画像」的文本线路。
func TestDispatchHTTPExposesFellBack(t *testing.T) {
	m := newTestModule(t)
	_, token, err := m.IssueProject("languageTV")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	// 池里只有一条视觉专用线路：vision 画像命中（不回落），interactive 筛空后回落文本。
	m.state.Lines = []Line{{
		ID: "V1", ProviderID: "zhipu", Model: "glm-4v-flash", Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-V1"),
		Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now,
	}}
	api := NewAPI(m, "", nil)

	call := func(profile string) map[string]any {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet,
			"/api/pool/dispatch?project=languageTV&profile="+profile, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: 期望 200，得到 %d %s", profile, rec.Code, rec.Body.String())
		}
		var resp struct {
			Data map[string]any `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp.Data
	}

	vision := call("vision")
	if vision["fellBack"] != false {
		t.Fatalf("vision 命中视觉线路，fellBack 应为 false，得到 %v", vision["fellBack"])
	}
	interactive := call("interactive")
	if interactive["fellBack"] != true {
		t.Fatalf("interactive 筛空回落，fellBack 应为 true，得到 %v", interactive["fellBack"])
	}
	if _, ok := interactive["fellBack"]; !ok {
		t.Fatal("dispatch 响应缺少 fellBack 字段")
	}
}

// TTS 线路必须能通过 dispatch 交付（否则免费 TTS 只能看不能用）：
// modality=tts 只出 tts 线路，默认 modality 仍只出 llm 线路，互不串台。
func TestDispatchHTTPAllowsTTSModality(t *testing.T) {
	m := newTestModule(t)
	_, token, err := m.IssueProject("languageTV")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	line := func(id, model, modality string, priority int) Line {
		return Line{
			ID: id, ProviderID: "xiaomi-mimo", Model: model, Modality: modality,
			BaseURL: "https://api.xiaomimimo.com/v1", Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-"+id),
			Priority: priority, Enabled: true, Status: StatusReady, CreatedAt: now,
		}
	}
	m.state.Lines = []Line{
		line("L1", "mimo-v2.6-flash", ModalityLLM, 10),
		line("T1", "mimo-v2.5-tts", ModalityTTS, 20),
	}
	api := NewAPI(m, "", nil)

	call := func(query string) []string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/pool/dispatch?project=languageTV"+query, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: 期望 200，得到 %d %s", query, rec.Code, rec.Body.String())
		}
		var resp struct {
			Data struct {
				Lines []struct {
					KeyID string `json:"keyId"`
				} `json:"lines"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		ids := make([]string, 0, len(resp.Data.Lines))
		for _, l := range resp.Data.Lines {
			ids = append(ids, l.KeyID)
		}
		return ids
	}

	if got := call("&modality=tts"); len(got) != 1 || got[0] != "T1" {
		t.Fatalf("modality=tts 应只交付 TTS 线路: %v", got)
	}
	if got := call(""); len(got) != 1 || got[0] != "L1" {
		t.Fatalf("默认画像应只交付 LLM 线路: %v", got)
	}
}

// MiMo TTS 走 /chat/completions + audio 对象，探针要能解析出 base64 音频；
// 非 200 时给出可读结论。
func TestProbeMimoTTSReadsAudioPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"audio":{"data":"UklGRg=="}}}]}`))
	}))
	defer srv.Close()

	ok, summary := probeMimoTTS(Candidate{
		BaseURL: srv.URL, APIKey: "sk-test", Model: "mimo-v2.5-tts", Modality: ModalityTTS,
	})
	if !ok || !strings.Contains(summary, "MiMo TTS") {
		t.Fatalf("应识别出音频数据: ok=%v summary=%s", ok, summary)
	}

	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"invalid key"}`))
	}))
	defer failSrv.Close()
	if ok, summary := probeMimoTTS(Candidate{
		BaseURL: failSrv.URL, APIKey: "sk-bad", Model: "mimo-v2.5-tts", Modality: ModalityTTS,
	}); ok {
		t.Fatalf("401 应判定失败: %s", summary)
	}

	// 响应体被读取上限截断时 JSON 解析必然失败，但音频键名已出现 → 仍应判成功。
	truncSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"audio":{"data":"AAAA`))
	}))
	defer truncSrv.Close()
	if ok, summary := probeMimoTTS(Candidate{
		BaseURL: truncSrv.URL, APIKey: "sk-test", Model: "mimo-v2.5-tts-voicedesign", Modality: ModalityTTS,
	}); !ok {
		t.Fatalf("截断但含音频字段应判成功: %s", summary)
	}
}

func TestClassifyFailureMatchesTS(t *testing.T) {
	now := time.Date(2026, 12, 3, 22, 0, 0, 0, time.Local)
	cases := []struct {
		status int
		body   string
		kind   string
		msgHas string
	}{
		{401, "{}", "invalid", "Key 无效"},
		{402, "{}", "quota", "余额不足"},
		{403, `{"error":{"message":"insufficient quota"}}`, "quota", "额度"},
		{403, `{"error":{"message":"no permission"}}`, "model", "权限"},
		{404, "{}", "model", "不可用"},
		{400, `{"error":{"message":"model not found"}}`, "model", "模型名"},
		{400, `{"error":{"message":"bad param"}}`, "client", "请求参数"},
		{429, `{"error":{"message":"当前并发数超过限制"}}`, "rate", "并发超限"},
		{429, `{"error":{"message":"免费额度已用尽"}}`, "quota", "额度已用尽"},
		{500, "{}", "transient", "平台服务异常"},
		{0, "", "transient", "响应超时或无法连接"},
	}
	for _, tc := range cases {
		got := ClassifyFailure(tc.status, tc.body, now)
		if got.Kind != tc.kind || !strings.Contains(got.Message, tc.msgHas) {
			t.Errorf("status=%d body=%q: got %s/%q, want %s/…%s", tc.status, tc.body, got.Kind, got.Message, tc.kind, tc.msgHas)
		}
	}
	// quota 类冷却到本地午夜，最少 60s
	got := ClassifyFailure(402, "{}", now)
	if got.CooldownMs < 60000 {
		t.Fatalf("quota 冷却不应短于 60s: %d", got.CooldownMs)
	}
}

func TestProjectAuthAndPersistenceAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{DataDir: dir}

	m, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, token, err := m.IssueProject("waiyu-baodian")
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := m.AuthenticateProject(token); !ok || got != "waiyu-baodian" {
		t.Fatalf("项目令牌校验失败: %q %v", got, ok)
	}
	if _, ok := m.AuthenticateProject("wrong"); ok {
		t.Fatal("错误令牌不应通过")
	}
	now := time.Now()
	if _, err := m.AddLine(AddLineInput{Label: "智谱学习-1", ProviderID: "zhipu", BaseURL: "https://open.bigmodel.cn/api/paas/v4", Model: "glm-4.5-air", APIKey: "sk-persist-test", Priority: 60}); err != nil {
		t.Fatal(err)
	}
	until := now.Add(10 * time.Minute)
	if err := m.mutate(func(s *stateFile) {
		s.Lines[0].Status = StatusCooling
		s.Lines[0].CooldownUntil = &until
	}); err != nil {
		t.Fatal(err)
	}

	// 重新加载 = 重启
	m2, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := m2.AuthenticateProject(token); !ok || got != "waiyu-baodian" {
		t.Fatal("重启后项目令牌应保持")
	}
	lines := m2.ListLineViews()
	if len(lines) != 1 || lines[0].Status != StatusCooling {
		t.Fatalf("重启后线路与冷却状态应保持: %+v", lines)
	}
	if lines[0].KeyCipher != "" {
		t.Fatal("视图不应泄露密文")
	}
	cand, err := m2.ResolveLine(lines[0].ID)
	if err != nil || cand.APIKey != "sk-persist-test" {
		t.Fatalf("重启后 Key 应可解密: %+v %v", cand, err)
	}
}

// 治理台项目级开关：关闭后令牌仍可识别为「同一个项目」，但不再放行任何池接口；
// 重新打开即可恢复，不需要重新签发令牌。
func TestProjectAllowDispatchGate(t *testing.T) {
	m := newTestModule(t)
	_, token, err := m.IssueProject("languageTV")
	if err != nil {
		t.Fatal(err)
	}
	if id, ok := m.AuthenticateProject(token); !ok || id != "languageTV" {
		t.Fatalf("新项目默认应允许调用: %q %v", id, ok)
	}
	if err := m.SetProjectAllowDispatch("languageTV", false); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.AuthenticateProject(token); ok {
		t.Fatal("停用后不应再通过项目鉴权")
	}
	if project, ok := m.ProjectByToken(token); !ok || project.AllowDispatch {
		t.Fatalf("停用后令牌仍应能识别出项目本身: %+v %v", project, ok)
	}
	if err := m.SetProjectAllowDispatch("nope", true); err == nil {
		t.Fatal("不存在的项目应 404")
	}

	// 重启后开关状态保持
	m2, err := New(config.Config{DataDir: m.cfg.DataDir})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m2.AuthenticateProject(token); ok {
		t.Fatal("重启后停用状态应保持")
	}
	if err := m2.SetProjectAllowDispatch("languageTV", true); err != nil {
		t.Fatal(err)
	}
	if id, ok := m2.AuthenticateProject(token); !ok || id != "languageTV" {
		t.Fatalf("重新打开后应立即恢复: %q %v", id, ok)
	}
}

// HTTP 层验证：项目开关关闭后 dispatch 返回 403 且错误码可辨识，打开后恢复 200。
func TestProjectDispatchGateHTTP(t *testing.T) {
	m := newTestModule(t)
	_, token, err := m.IssueProject("languageTV")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	m.state.Lines = []Line{{
		ID: "L1", ProviderID: "zhipu", Model: "glm-a", KeyCipher: Seal(m.key, "sk-1"),
		Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now,
	}}
	api := NewAPI(m, "", nil)

	call := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/pool/dispatch?project=languageTV&profile=balanced", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		return rec
	}
	if rec := call(); rec.Code != http.StatusOK {
		t.Fatalf("允许调用时应 200, got %d %s", rec.Code, rec.Body.String())
	}
	if err := m.SetProjectAllowDispatch("languageTV", false); err != nil {
		t.Fatal(err)
	}
	rec := call()
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "pool_project_disabled") {
		t.Fatalf("停用后应 403/pool_project_disabled, got %d %s", rec.Code, rec.Body.String())
	}
}

// languageTV R-005: usage/failure 上报的 leaseId 必须被治理台接收并落进账本。
func TestUsageAndFailureAcceptLeaseID(t *testing.T) {
	m := newTestModule(t)
	_, token, err := m.IssueProject("languageTV")
	if err != nil {
		t.Fatal(err)
	}
	api := NewAPI(m, "", nil)
	m.state.Lines = []Line{{
		ID: "L1", ProviderID: "zhipu", Model: "glm-a", Modality: ModalityLLM,
		KeyCipher: Seal(m.key, "sk-1"), Enabled: true, Status: StatusReady, CreatedAt: time.Now(),
	}}

	post := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path+"?project=languageTV", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		return rec
	}

	usageBody := `{"keyId":"L1","providerId":"zhipu","model":"glm-a","promptTokens":10,"completionTokens":5,"latencyMs":12,"ok":true,"leaseId":"lease-abc"}`
	if rec := post("/api/pool/usage", usageBody); rec.Code != http.StatusOK {
		t.Fatalf("usage 应 200, got %d %s", rec.Code, rec.Body.String())
	}
	m.usage.mu.Lock()
	all := append([]UsageRecord(nil), m.usage.all...)
	m.usage.mu.Unlock()
	if len(all) == 0 || all[len(all)-1].LeaseID != "lease-abc" {
		t.Fatalf("usage 记录应带上 leaseId: %+v", all)
	}

	failureBody := `{"keyId":"L1","providerId":"zhipu","model":"glm-a","status":429,"message":"rate limited","leaseId":"lease-abc"}`
	if rec := post("/api/pool/failure", failureBody); rec.Code != http.StatusOK {
		t.Fatalf("failure 应 200, got %d %s", rec.Code, rec.Body.String())
	}
	var failure failureRequest
	if err := json.Unmarshal([]byte(failureBody), &failure); err != nil || failure.LeaseID != "lease-abc" {
		t.Fatalf("failure 请求应解析出 leaseId: %+v %v", failure, err)
	}
}

// R-009: 删除不是不可逆操作 —— 快照进回收站，恢复保留原 id 与封存的令牌。
func TestSoftDeleteTrashAndRestore(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{{
		ID: "L1", Label: "测试线", ProviderID: "zhipu", Model: "glm-a",
		Enabled: true, Status: StatusReady, CreatedAt: now, UpdatedAt: now,
	}}
	if err := m.DeleteLine("L1"); err != nil {
		t.Fatal(err)
	}
	if m.state.lineOf("L1") != nil {
		t.Fatal("软删除后线路不应还在活动列表")
	}
	trash := m.ListTrash()
	if len(trash) != 1 || trash[0].Kind != KindLine || trash[0].ID != "L1" {
		t.Fatalf("回收站应有一条线路快照: %+v", trash)
	}
	if !strings.Contains(string(trash[0].Data), "测试线") {
		t.Fatalf("快照应保留原始内容: %s", trash[0].Data)
	}
	if err := m.RestoreAsset(KindLine, "L1"); err != nil {
		t.Fatal(err)
	}
	line := m.state.lineOf("L1")
	if line == nil || line.Label != "测试线" {
		t.Fatalf("恢复后应拿回原线路: %+v", line)
	}
	if len(m.ListTrash()) != 0 {
		t.Fatal("恢复后回收站应清空")
	}
	audit := m.ListAudit(10)
	if len(audit) < 2 || audit[0].Action != "restore" {
		t.Fatalf("审计应记录恢复动作: %+v", audit)
	}
	if audit[1].Action != "delete" || audit[1].Snapshot == nil {
		t.Fatalf("删除审计应保留删除前快照: %+v", audit[1])
	}
}

// R-009: 白名单限制可见线路；沙箱项目与生产项目互不可见。
func TestDispatchProjectIsolation(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	makeLine := func(id, model string, sandbox bool) Line {
		return Line{
			ID: id, Label: id, ProviderID: "zhipu", Model: model,
			Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-"+id), Modality: ModalityLLM,
			Enabled: true, Status: StatusReady, Sandbox: sandbox,
			CreatedAt: now, UpdatedAt: now,
		}
	}
	m.state.Lines = []Line{makeLine("P1", "glm-prod", false), makeLine("S1", "glm-sand", true)}

	prod, _, _ := m.DispatchForProject(Project{ID: "prod", AllowDispatch: true}, ProfileBalanced, nil, ModalityLLM)
	if len(prod) != 1 || prod[0].KeyID != "P1" {
		t.Fatalf("生产项目只能拿生产线: %+v", prod)
	}
	sand, _, _ := m.DispatchForProject(Project{ID: "sand", AllowDispatch: true, Sandbox: true}, ProfileBalanced, nil, ModalityLLM)
	if len(sand) != 1 || sand[0].KeyID != "S1" {
		t.Fatalf("沙箱项目只能拿沙箱线: %+v", sand)
	}
	white, _, _ := m.DispatchForProject(Project{ID: "white", AllowDispatch: true, AllowedLineIDs: []string{"P1"}}, ProfileBalanced, nil, ModalityLLM)
	if len(white) != 1 || white[0].KeyID != "P1" {
		t.Fatalf("白名单应只放行指定线路: %+v", white)
	}
	none, _, _ := m.DispatchForProject(Project{ID: "none", AllowDispatch: true, AllowedLineIDs: []string{"S1"}}, ProfileBalanced, nil, ModalityLLM)
	if len(none) != 0 {
		t.Fatalf("白名单指向沙箱线时生产项目应拿不到线路: %+v", none)
	}
}

// R-009: 沙箱失败不能给生产线路挂冷却。
func TestSandboxFailureDoesNotCoolProduction(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{{
		ID: "L1", Label: "L1", ProviderID: "zhipu", Model: "glm-a",
		KeyCipher: Seal(m.key, "sk-1"), Modality: ModalityLLM,
		Enabled: true, Status: StatusReady, CreatedAt: now, UpdatedAt: now,
	}}
	_, token, err := m.IssueProject("sandbox")
	if err != nil {
		t.Fatal(err)
	}
	sandbox := true
	if err := m.SetProjectPolicy("sandbox", ProjectPolicy{Sandbox: &sandbox}); err != nil {
		t.Fatal(err)
	}
	api := NewAPI(m, "", nil)
	body := `{"keyId":"L1","providerId":"zhipu","model":"glm-a","status":429,"message":"rate limited","leaseId":"lease-1"}`
	req := httptest.NewRequest(http.MethodPost, "/api/pool/failure?project=sandbox", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	// 沙箱项目看不到生产线路：新授权规则下直接 403，比“收下但不生效”更明确。
	if rec.Code != http.StatusForbidden {
		t.Fatalf("沙箱上报生产线路应 403, got %d %s", rec.Code, rec.Body.String())
	}
	if m.state.lineOf("L1").Status != StatusReady || m.state.lineOf("L1").CooldownUntil != nil {
		t.Fatalf("沙箱失败不应让生产线路冷却: %+v", m.state.lineOf("L1"))
	}
}

// R-009: 只读沙箱模式冻结所有池写端点，但读接口仍可用。
func TestPoolReadOnlyGateHTTP(t *testing.T) {
	m := newTestModule(t)
	m.cfg.PoolReadOnly = true
	api := NewAPI(m, "", nil)

	write := httptest.NewRecorder()
	api.ServeHTTP(write, httptest.NewRequest(http.MethodPost, "/api/pool/lines", strings.NewReader("{}")))
	if write.Code != http.StatusForbidden || !strings.Contains(write.Body.String(), "pool_read_only") {
		t.Fatalf("只读模式写操作应 403, got %d %s", write.Code, write.Body.String())
	}
	read := httptest.NewRecorder()
	api.ServeHTTP(read, httptest.NewRequest(http.MethodGet, "/api/pool/lines", nil))
	if read.Code != http.StatusOK {
		t.Fatalf("只读模式读操作应 200, got %d", read.Code)
	}
}

// R-010: 聚合口径把沙箱账与生产账分开，并给出项目/用途/画像维度。
func TestStatsDetailedSummary(t *testing.T) {
	m := newTestModule(t)
	if err := m.RecordUsage(UsageRecord{
		Ts: time.Now(), Project: "languageTV", ProviderID: "zhipu", Model: "glm-4.7-flash",
		KeyID: "L1", PromptTokens: 100, CompletionTokens: 50, OK: true, Kind: "read", LatencyMs: 120,
	}); err != nil {
		t.Fatal(err)
	}
	if err := m.RecordUsage(UsageRecord{
		Ts: time.Now(), Project: "sandbox", ProviderID: "zhipu", Model: "glm-sand",
		PromptTokens: 900, CompletionTokens: 99, OK: true, Kind: "test", Sandbox: true,
	}); err != nil {
		t.Fatal(err)
	}
	stats := m.StatsDetailed(7)
	summary := stats.Summary
	if summary.TotalTokens != 150 || summary.SandboxTokens != 999 {
		t.Fatalf("生产/沙箱账应分开: %+v", summary)
	}
	if summary.SuccessRate != 1 || summary.ByProject["languageTV"] != 150 || summary.ByKind["read"] != 150 {
		t.Fatalf("项目与用途聚合错误: %+v", summary)
	}
	if summary.ByProjectKind["languageTV"]["read"] != 150 || summary.ByTier[string(TierFlash)] != 150 {
		t.Fatalf("交叉与画像聚合错误: %+v", summary)
	}
	if summary.Latency.P95Ms != 120 || summary.Latency.Samples != 1 {
		t.Fatalf("延迟分位错误: %+v", summary.Latency)
	}
	if len(stats.Days) != 1 {
		t.Fatalf("原有 days 结构必须保留: %+v", stats.Days)
	}
}

func TestPackCRUDAndResnapshot(t *testing.T) {
	m := newTestModule(t)
	// 到期日取「当前时间 + 10 天」而非硬编码日期：写死日期一旦越过就永久失败
	expiry := time.Now().AddDate(0, 0, 10).Format("2006-01-02")
	pack, err := m.AddPack(PackInput{
		Label: "新用户礼包", ProviderID: "zhipu", Model: "glm-5.3-flash",
		InitialTokens: 5000000, ExpiresAt: expiry, Note: "测试",
	})
	if err != nil {
		t.Fatal(err)
	}
	if pack.DaysLeft < 1 {
		t.Fatalf("日期补全应算出剩余天数: %d", pack.DaysLeft)
	}
	if !pack.Urgent {
		t.Fatal("14 天内到期且有余量的包应判定为紧迫")
	}

	// 改总额重置快照
	newTotal := pack.InitialTokens + 1
	if err := m.PatchPack(pack.ID, PackPatch{InitialTokens: &newTotal}); err != nil {
		t.Fatal(err)
	}
	after, err := m.PackView(pack.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !after.SnapshotAt.After(pack.SnapshotAt) {
		t.Fatal("改总额应重置快照基点")
	}
	if after.UsedTokens != 0 {
		t.Fatalf("快照重置后已消耗应清零: %d", after.UsedTokens)
	}
}

func TestMasterKeyFileGeneratedAndReused(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{DataDir: dir}
	m1, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m1.AddLine(AddLineInput{Label: "L", ProviderID: "zhipu", BaseURL: "https://x.example", Model: "m", APIKey: "sk-file-key"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pool", ".masterkey")); err != nil {
		t.Fatalf("主密钥文件应自动生成: %v", err)
	}
	if info, err := os.Stat(filepath.Join(dir, "pool", ".masterkey")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("主密钥文件权限应为 600: %v", info.Mode().Perm())
	}
	m2, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	cand, err := m2.ResolveLine(m1.ListLineViews()[0].ID)
	if err != nil || cand.APIKey != "sk-file-key" {
		t.Fatalf("重启后应能用落盘主密钥解开旧密文: %v", err)
	}
}

// ---- P4 多平台 ----------------------------------------------------------------

func TestProviderDefaultSeedAndV2Migration(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{DataDir: dir}

	// v1 状态文件（无 providers）→ 载入时应种下 4 个默认平台并升级 v2
	v1 := map[string]any{
		"version": 1,
		"projects": []map[string]any{
			{"id": "legacy", "tokenCipher": "v1:x:y:z", "createdAt": time.Now().Format(time.RFC3339)},
		},
		"lines": []map[string]any{},
		"packs": []map[string]any{},
	}
	raw, _ := json.Marshal(v1)
	if err := os.MkdirAll(filepath.Join(dir, "pool"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pool", "pool-state.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	providers := m.ListProviderViews()
	if len(providers) != 4 {
		t.Fatalf("v1 迁移应种下 4 个平台, got %d", len(providers))
	}
	if providers[0].ID != "zhipu" || providers[1].ID != "volcano-ark" || providers[2].ID != "aliyun-bailian" || providers[3].ID != "tencent-tokenhub" {
		t.Fatalf("平台种子不对: %v", providerIDs(providers))
	}
	for _, view := range providers {
		if view.KeyCipher != "" || view.HasKey {
			t.Fatalf("平台视图不应泄露密文: %+v", view)
		}
	}
	// 落盘应为 v2，且线路/包的 modality/unit 已补默认值
	m.AddLine(AddLineInput{Label: "L", ProviderID: "zhipu", BaseURL: "https://x", Model: "m", APIKey: "sk"})
	_, err = m.AddPack(PackInput{Label: "包", ProviderID: "zhipu", Model: "m", InitialTokens: 1000, ExpiresAt: "2027-06-03"})
	if err != nil {
		t.Fatal(err)
	}
	disk, err := os.ReadFile(filepath.Join(dir, "pool", "pool-state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(disk), `"version": 3`) {
		t.Fatal("迁移后落盘应为 version 3")
	}
	// v2 → v3：存量项目默认放行，升级不会误伤已在跑的项目
	projects := m.ListProjects()
	if len(projects) != 1 || !projects[0].AllowDispatch {
		t.Fatalf("存量项目迁移后应默认允许调用: %+v", projects)
	}
	if !strings.Contains(string(disk), `"modality": "llm"`) || !strings.Contains(string(disk), `"unit": "token"`) {
		t.Fatal("v2 状态应显式带 modality/unit")
	}
}

func TestProviderKeyFallbackAndOverride(t *testing.T) {
	m := newTestModule(t)
	if _, err := m.AddProvider(AddProviderInput{ID: "volcano-ark", Name: "火山方舟", Protocol: "ark", BaseURL: "https://ark.example/api/v3"}); err != nil {
		t.Fatal(err)
	}
	// 未配置平台 Key 时也允许登记线路（先录清单后补 Key），但标记缺 Key、不参与调度
	keyless, err := m.AddLine(AddLineInput{Label: "方舟先登记", ProviderID: "volcano-ark", BaseURL: "https://ark.example/api/v3", Model: "Doubao-Seed-TTS-3.0", Modality: ModalityTTS})
	if err != nil {
		t.Fatalf("无 Key 线路应允许登记: %v", err)
	}
	if keyless.HasKey || keyless.KeySource != "none" {
		t.Fatalf("无 Key 线路应标缺 Key: hasKey=%v source=%s", keyless.HasKey, keyless.KeySource)
	}
	if q, _, _ := m.Dispatch(ProfileBalanced, nil); len(q) != 0 {
		t.Fatalf("缺 Key 线路不应参与调度: %v", keyIDs(q))
	}
	if err := m.SetProviderKey("volcano-ark", "ark-key-plain-123"); err != nil {
		t.Fatal(err)
	}
	line, err := m.AddLine(AddLineInput{Label: "方舟 glm", ProviderID: "volcano-ark", BaseURL: "https://ark.example/api/v3", Model: "glm-5-4-261123"})
	if err != nil {
		t.Fatal(err)
	}
	if line.HasKey != true || line.KeySource != "provider" {
		t.Fatalf("无线路 Key 时应回落平台 Key: hasKey=%v source=%s", line.HasKey, line.KeySource)
	}
	cand, err := m.ResolveLine(line.ID)
	if err != nil || cand.APIKey != "ark-key-plain-123" || cand.Protocol != "ark" {
		t.Fatalf("应解密平台统一 Key 且带协议: %+v %v", cand, err)
	}
	// 线路自带 Key 覆盖平台 Key
	if err := m.PatchLine(line.ID, PatchLineInput{APIKey: "line-override-key"}); err != nil {
		t.Fatal(err)
	}
	if cand, err = m.ResolveLine(line.ID); err != nil || cand.APIKey != "line-override-key" {
		t.Fatalf("线路 Key 应覆盖平台 Key: %+v %v", cand, err)
	}
	view, _ := m.LineView(line.ID)
	if view.KeySource != "line" {
		t.Fatalf("覆盖后 KeySource 应为 line, got %s", view.KeySource)
	}
	// 平台 Key 清除后，无自有 Key 的线路失去 Key（这里先清掉线路覆盖再验证）
	if _, err := m.AddLine(AddLineInput{Label: "方舟 embed", ProviderID: "volcano-ark", BaseURL: "https://ark.example/api/v3", Model: "Doubao-embedding", Modality: ModalityEmbedding}); err != nil {
		t.Fatal(err)
	}
	dir := m.cfg.DataDir
	m2, err := New(config.Config{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	reloaded := m2.ListLineViews()
	for _, view := range reloaded {
		if view.Model == "Doubao-embedding" {
			if !view.HasKey || view.KeySource != "provider" {
				t.Fatalf("重启后平台统一 Key 应保持: hasKey=%v source=%s", view.HasKey, view.KeySource)
			}
			if cand, err := m2.ResolveLine(view.ID); err != nil || cand.APIKey != "ark-key-plain-123" {
				t.Fatalf("重启后应仍能解密平台 Key: %+v %v", cand, err)
			}
		}
	}
}

func TestProviderDeleteGuardAndCRUD(t *testing.T) {
	m := newTestModule(t)
	if _, err := m.AddProvider(AddProviderInput{ID: "aliyun-bailian", Name: "阿里云百炼", Protocol: "openai", BaseURL: "https://b.example/v1"}); err != nil {
		t.Fatal(err)
	}
	if err := m.SetProviderKey("aliyun-bailian", "bk-1"); err != nil {
		t.Fatal(err)
	}
	if err := m.PatchProvider("aliyun-bailian", PatchProviderInput{Name: "百炼", BaseURL: "https://b2.example/v1"}); err != nil {
		t.Fatal(err)
	}
	line, err := m.AddLine(AddLineInput{Label: "qwen", ProviderID: "aliyun-bailian", BaseURL: "https://b2.example/v1", Model: "qwen3.8-max"})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteProvider("aliyun-bailian"); err == nil {
		t.Fatal("有关联线路时删除平台应被拒绝")
	}
	if err := m.DeleteLine(line.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteProvider("aliyun-bailian"); err != nil {
		t.Fatalf("无引用后应可删除平台: %v", err)
	}
	if err := m.SetProviderKey("aliyun-bailian", "x"); err == nil {
		t.Fatal("对不存在平台设 Key 应 404")
	}
}

func TestNonLLMLinesExcludedFromDispatch(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{
		{ID: "chat", ProviderID: "zhipu", Model: "glm-a", Modality: ModalityLLM, Billing: testFreeProof(), KeyCipher: Seal(m.key, "k1"), Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "embed", ProviderID: "zhipu", Model: "Doubao-embedding", Modality: ModalityEmbedding, Billing: testFreeProof(), KeyCipher: Seal(m.key, "k2"), Priority: 20, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "tts", ProviderID: "volcano-ark", Model: "Doubao-Seed-TTS-3.0", Modality: ModalityTTS, Billing: testFreeProof(), KeyCipher: Seal(m.key, "k3"), Priority: 30, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "legacy", ProviderID: "zhipu", Model: "glm-b", Billing: testFreeProof(), KeyCipher: Seal(m.key, "k4"), Priority: 40, Enabled: true, Status: StatusReady, CreatedAt: now}, // 无 modality = llm
	}
	q, _, _ := m.Dispatch(ProfileBalanced, nil)
	if len(q) != 2 || q[0].KeyID != "chat" || q[1].KeyID != "legacy" {
		t.Fatalf("非 llm 线路不应进入 chat dispatch: %v", keyIDs(q))
	}
}

func TestNonTokenPackIsObservationOnly(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	soon := now.Add(3 * 24 * time.Hour)
	far := now.Add(90 * 24 * time.Hour)
	m.state.Lines = []Line{
		{ID: "tts", ProviderID: "volcano-ark", Model: "Doubao-Seed-TTS-3.0", Modality: ModalityTTS, KeyCipher: Seal(m.key, "k1"), Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "A", ProviderID: "zhipu", Model: "glm-a", KeyCipher: Seal(m.key, "k2"), Priority: 20, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "B", ProviderID: "zhipu", Model: "glm-b", KeyCipher: Seal(m.key, "k3"), Priority: 30, Enabled: true, Status: StatusReady, CreatedAt: now},
	}
	m.state.Packs = []Pack{
		// TTS 字符包 3 天后到期：非 token → 不紧迫、不停线
		{ID: "tts-char", ProviderID: "volcano-ark", Model: "Doubao-Seed-TTS-3.0", Unit: "char", Modality: ModalityTTS, InitialTokens: 5000, SnapshotAt: now.Add(-time.Hour), ExpiresAt: soon, Enabled: true},
		// glm-a token 包 3 天后到期：紧迫 → 排前
		{ID: "glm-a-token", ProviderID: "zhipu", Model: "glm-a", Unit: "token", InitialTokens: 1000, SnapshotAt: now.Add(-time.Hour), ExpiresAt: soon, Enabled: true},
		{ID: "glm-b-token", ProviderID: "zhipu", Model: "glm-b", Unit: "token", InitialTokens: 1000, SnapshotAt: now.Add(-time.Hour), ExpiresAt: far, Enabled: true},
	}
	q, stopped, _ := m.Dispatch(ProfileBalanced, nil)
	if q[0].KeyID != "A" || q[1].KeyID != "B" {
		t.Fatalf("token 紧迫包应置顶: %v", keyIDs(q))
	}
	if len(stopped) != 0 {
		t.Fatalf("字符包不应触发停线: %v", stopped)
	}
	packs := m.ListPackViews()
	for _, view := range packs {
		if view.ID == "tts-char" && view.Urgent {
			t.Fatal("非 token 包不应标紧迫")
		}
		if view.ID == "glm-a-token" && !view.Urgent {
			t.Fatal("token 紧迫包判定不应回归")
		}
	}
	// 字符包耗尽也不停 TTS 线（虽然 TTS 线本就不进 chat dispatch——这里验证 modelStopped 标记）
	views := m.ListLineViews()
	for _, view := range views {
		if view.ID == "tts" && view.PackStopped {
			t.Fatal("字符包不应导致包尽停线标记")
		}
	}
}

// ---- 探针（httptest 本地回环） ------------------------------------------------

func TestProbesAgainstLocalServer(t *testing.T) {
	var gotPath, gotAuth, gotModel string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		if m, ok := payload["model"].(string); ok {
			gotModel = m
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/chat/completions"):
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"pong"}}]}`))
		case strings.HasSuffix(r.URL.Path, "/embeddings"):
			_, _ = w.Write([]byte(`{"data":[{"embedding":[0.1]}]}`))
		case strings.HasSuffix(r.URL.Path, "/models"):
			_, _ = w.Write([]byte(`{"data":[{"id":"m1"},{"id":"m2"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"nope"}`))
		}
	}))
	defer server.Close()

	c := Candidate{KeyID: "t", ProviderID: "zhipu", BaseURL: server.URL, APIKey: "sk-probe", Model: "glm-x", Protocol: ProtocolOpenAI}

	res := runProbe(withModality(c, ModalityLLM), false, time.Now())
	if !res.OK || gotPath != "/chat/completions" || gotAuth != "Bearer sk-probe" || gotModel != "glm-x" {
		t.Fatalf("llm 探针不对: ok=%v path=%s auth=%s model=%s summary=%s", res.OK, gotPath, gotAuth, gotModel, res.Summary)
	}
	if res.LatencyMs < 0 {
		t.Fatal("延迟应被记录")
	}

	res = runProbe(withModality(c, ModalityEmbedding), false, time.Now())
	if !res.OK || gotPath != "/embeddings" {
		t.Fatalf("embedding 探针不对: ok=%v path=%s", res.OK, gotPath)
	}

	res = runProbe(withModality(c, ModalityImage), false, time.Now())
	if !res.OK || !strings.Contains(res.Summary, "不真调用") {
		t.Fatalf("image 默认只验 Key: ok=%v %s", res.OK, res.Summary)
	}

	res = runProbe(withModality(c, Modality3D), false, time.Now())
	if !res.OK || !strings.Contains(res.Summary, "模型列表") {
		t.Fatalf("3d 探针应走 /models: %s", res.Summary)
	}

	// 401 → Key 无效
	bad := Candidate{KeyID: "t", BaseURL: server.URL, APIKey: "wrong", Model: "m", Protocol: ProtocolOpenAI, Modality: ModalityLLM}
	reject := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
	}))
	defer reject.Close()
	bad.BaseURL = reject.URL
	res = runProbe(bad, false, time.Now())
	if res.OK || !strings.Contains(res.Summary, "401") {
		t.Fatalf("401 应判失败: ok=%v %s", res.OK, res.Summary)
	}
}

func TestProbeASRSilenceWavShape(t *testing.T) {
	wav := silenceWav(16000, 1)
	if len(wav) != 44+32000 {
		t.Fatalf("1s 16k mono 16bit wav 应为 44+32000 字节, got %d", len(wav))
	}
	if string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		t.Fatal("wav 头不对")
	}
}

func withModality(c Candidate, modality string) Candidate {
	c.Modality = modality
	return c
}

func providerIDs(views []ProviderView) []string {
	out := make([]string, 0, len(views))
	for _, view := range views {
		out = append(out, view.ID)
	}
	return out
}

// 空回收站必须序列化成 []，不能是 null。
// 前端把 entries 直接 .map，null 会让整个「模型池」页面在渲染期崩掉
// 并被 ErrorBoundary 接住，表现为「这个视图渲染失败了」。
func TestListTrashEmptySerialisesAsArray(t *testing.T) {
	m := newTestModule(t)

	raw, err := json.Marshal(m.ListTrash())
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(raw) != "[]" {
		t.Fatalf("空回收站应序列化成 []，实际 %s", raw)
	}

	// 有内容时也要保持数组语义，且按删除时间倒序
	now := time.Now()
	m.state.Lines = []Line{{
		ID: "L1", Label: "测试线", ProviderID: "zhipu", Model: "glm-a",
		Enabled: true, Status: StatusReady, CreatedAt: now, UpdatedAt: now,
	}}
	if err := m.DeleteLine("L1"); err != nil {
		t.Fatal(err)
	}
	entries := m.ListTrash()
	if len(entries) != 1 || entries[0].ID != "L1" {
		t.Fatalf("删除后回收站应有一条记录，实际 %+v", entries)
	}
}

func TestDispatchImageModality(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{
		{ID: "IMG", ProviderID: "ark", Model: "doubao-seedream-5-0-flash-260915", Modality: ModalityImage,
			Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-img"), Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now,
			Params: map[string]any{"protocol": "ark", "sizeMode": "tier"}},
		{ID: "L1", ProviderID: "zhipu", Model: "glm-a", Billing: testFreeProof(), KeyCipher: Seal(m.key, "sk-1"), Priority: 20, Enabled: true, Status: StatusReady, CreatedAt: now},
	}

	lines, _, _ := m.DispatchForProject(Project{ID: "p", AllowDispatch: true}, ProfileBalanced, nil, ModalityImage)
	if len(lines) != 1 || lines[0].KeyID != "IMG" {
		t.Fatalf("image dispatch 只应返回图像线路: %+v", lines)
	}
	if lines[0].Params["protocol"] != "ark" || lines[0].Params["sizeMode"] != "tier" {
		t.Fatalf("Params 应原样下发: %+v", lines[0].Params)
	}

	ll, _, _ := m.DispatchForProject(Project{ID: "p", AllowDispatch: true}, ProfileBalanced, nil, ModalityLLM)
	if len(ll) != 1 || ll[0].KeyID != "L1" {
		t.Fatalf("llm dispatch 不应混入图像线路: %+v", ll)
	}
}

func TestImagePackExhaustedStopsLine(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{
		{ID: "IMG", ProviderID: "ark", Model: "seedream", Modality: ModalityImage,
			KeyCipher: Seal(m.key, "sk-img"), Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now},
	}
	m.state.Packs = []Pack{
		{ID: "p1", ProviderID: "ark", Model: "seedream", Unit: "image", InitialTokens: 10,
			SnapshotAt: now.Add(-time.Hour), ExpiresAt: now.Add(24 * time.Hour), Enabled: true},
	}

	if lines, _, _ := m.DispatchForProject(Project{ID: "p", AllowDispatch: true}, ProfileBalanced, nil, ModalityImage); len(lines) != 1 {
		t.Fatalf("图像包有余量时应可派发: %+v", lines)
	}

	// 上报用满 10 张（unit=image 扣包）→ 线路停发
	if err := m.usage.Append(UsageRecord{Ts: now.Add(time.Minute), OK: true, ProviderID: "ark", Model: "seedream", Unit: "image", Amount: 10}); err != nil {
		t.Fatal(err)
	}
	lines, stopped, _ := m.DispatchForProject(Project{ID: "p", AllowDispatch: true}, ProfileBalanced, nil, ModalityImage)
	if len(lines) != 0 {
		t.Fatalf("图像包耗尽应停发: %+v", lines)
	}
	if len(stopped) != 1 || stopped[0] != "seedream" {
		t.Fatalf("stoppedModels 应报告 seedream: %v", stopped)
	}
}

func TestImagePackUniversalCoversModel(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{
		{ID: "IMG", ProviderID: "ark", Model: "seedream-a", Modality: ModalityImage,
			KeyCipher: Seal(m.key, "sk-a"), Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now},
	}
	// 治理台只登记一张 '*' 通用图像包：所有图像模型共享这份额度
	m.state.Packs = []Pack{
		{ID: "p1", ProviderID: "ark", Model: "*", Unit: "image", InitialTokens: 5,
			SnapshotAt: now.Add(-time.Hour), ExpiresAt: now.Add(24 * time.Hour), Enabled: true},
	}
	if err := m.usage.Append(UsageRecord{Ts: now.Add(time.Minute), OK: true, ProviderID: "ark", Model: "seedream-a", Unit: "image", Amount: 5}); err != nil {
		t.Fatal(err)
	}
	lines, stopped, _ := m.DispatchForProject(Project{ID: "p", AllowDispatch: true}, ProfileBalanced, nil, ModalityImage)
	if len(lines) != 0 {
		t.Fatalf("通用图像包耗尽也应停发: %+v", lines)
	}
	if len(stopped) != 1 || stopped[0] != "seedream-a" {
		t.Fatalf("stoppedModels 应报告 seedream-a: %v", stopped)
	}
}

// 治理台全局默认关思考：balanced 等不指定思考的画像下，所有「思考可开关」模型
// 都下发 off（无需逐线配 params）；params.thinkingDefault=on 可单线豁免开启；
// 始终思考的模型（glm-5 系）保持空不标 off；deep 画像仍显式 on。
func TestWithThinkingDefaultOff(t *testing.T) {
	lines := []Candidate{
		{Model: "glm-4.7-flash"},
		{Model: "glm-4.7-flash", Params: map[string]any{"thinkingDefault": "on"}},
		{Model: "glm-5.4"},
	}
	got := withThinking(append([]Candidate(nil), lines...), ProfileBalanced)
	if got[0].Thinking != "off" {
		t.Fatalf("balanced 可开关模型默认应 off: %+v", got[0].Thinking)
	}
	if got[1].Thinking != "on" {
		t.Fatalf("线路参数 thinkingDefault=on 应豁免为 on: %+v", got[1].Thinking)
	}
	if got[2].Thinking != "" {
		t.Fatalf("始终思考线路不能标 off（上游 400）: %+v", got[2].Thinking)
	}
	deep := withThinking([]Candidate{{Model: "glm-4.7-flash"}}, ProfileDeep)
	if deep[0].Thinking != "on" {
		t.Fatalf("deep 画像应显式开启思考: %+v", deep[0].Thinking)
	}
}

// 探针默认关思考只在确认支持 thinking:{type} 的平台下发；其它平台不乱发避免 400。
func TestProbeChatThinkingPayloadByProvider(t *testing.T) {
	bodies := make(chan map[string]any, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		bodies <- m
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"pong"}}]}`))
	}))
	defer srv.Close()

	cases := []Candidate{
		{ProviderID: "zai-intl", Model: "glm-4.7-flash"},
		{ProviderID: "zhipu", Model: "glm-4.7-flash"},
		{ProviderID: "openai", Model: "gpt-4.1"},
	}
	for _, c := range cases {
		c.BaseURL = srv.URL
		c.APIKey = "sk-test"
		c.TimeoutMs = 5000
		if ok, summary := probeChat(c); !ok {
			t.Fatalf("probeChat(%s) failed: %s", c.ProviderID, summary)
		}
	}
	for _, tc := range []struct{ provider, want string }{
		{"zai-intl", "disabled"}, {"zhipu", "disabled"}, {"openai", ""},
	} {
		body := <-bodies
		th, has := body["thinking"].(map[string]any)
		if tc.want == "" {
			if has {
				t.Fatalf("provider=%s 不应发送 thinking 字段: %v", tc.provider, body)
			}
			continue
		}
		if !has || th["type"] != tc.want {
			t.Fatalf("provider=%s 应发送 thinking=%s，实际 %v", tc.provider, tc.want, body)
		}
	}
}
