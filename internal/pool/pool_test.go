package pool

import (
	"encoding/base64"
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
		{"glm-5.3-flash", "", KindText, ThinkingAlways, TierFlash},    // GLM-5 系始终思考 + flash 档
		{"glm-5.3-flashx", "", KindText, ThinkingAlways, TierFlash},
		{"glm-4.7-flash", "", KindText, ThinkingToggleable, TierFlash},
		{"glm-4.5-air", "", KindText, ThinkingToggleable, TierFlash},  // air 档
		{"glm-4v-flash", "", KindVision, ThinkingToggleable, TierFlash},
		{"glm-4.5-turbo", "", KindText, ThinkingToggleable, TierFlash},
		{"hy3", "", KindText, ThinkingToggleable, TierStandard},       // 别名认不出，放行 standard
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

	if modelPackStopped(nil, "glm-a", now) {
		t.Fatal("没有显式包的模型不应停线")
	}
	dead := []PackView{view("1", "glm-a", true, true, 0), view("2", "glm-a", true, false, 0)}
	if !modelPackStopped(dead, "glm-a", now) {
		t.Fatal("显式包全过期/耗尽应停线")
	}
	alive := []PackView{view("1", "glm-a", true, false, 100)}
	if modelPackStopped(alive, "glm-a", now) {
		t.Fatal("还有余量的显式包不应停线")
	}
	disabled := []PackView{view("1", "glm-a", false, false, 100)}
	if !modelPackStopped(disabled, "glm-a", now) {
		t.Fatal("唯一显式包被停用应停线（对齐 TS enabled 检查）")
	}
	universal := []PackView{view("1", "*", true, false, 100)}
	if modelPackStopped(universal, "glm-a", now) {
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
		{ID: "L1", ProviderID: "zhipu", Model: "glm-5.3-flash", KeyCipher: Seal(m.key, "sk-1"), Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "L2", ProviderID: "zhipu", Model: "glm-normal", KeyCipher: Seal(m.key, "sk-2"), Priority: 20, Enabled: true, Status: StatusReady, CreatedAt: now},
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
		{ID: "L1", ProviderID: "zhipu", Model: "glm-a", KeyCipher: Seal(m.key, "sk-1"), Priority: 10, Enabled: true, Status: StatusCooling, CooldownUntil: &cooling, CreatedAt: now},
		{ID: "L2", ProviderID: "zhipu", Model: "glm-b", KeyCipher: Seal(m.key, "sk-2"), Priority: 20, Enabled: true, Status: StatusReady, CreatedAt: now},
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

// 回归（P0 缺陷）：面板改序只写 Priority 字段、不动 state 切片位置，
// Dispatch 必须按 priority 显式排序（对齐 TS 的 ORDER BY priority ASC, created_at ASC），
// 而不是沿切片物理顺序遍历——否则「重排后调度顺序不变」。
func TestDispatchFollowsReorder(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	line := func(id string, priority int) Line {
		return Line{ID: id, ProviderID: "zhipu", Model: "glm-" + strings.ToLower(id), KeyCipher: Seal(m.key, "sk-"+id), Priority: priority, Enabled: true, Status: StatusReady, CreatedAt: now}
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
		return Line{ID: id, ProviderID: "zhipu", Model: model, KeyCipher: Seal(m.key, "sk-" + id), Priority: priority, Enabled: true, Status: StatusReady, CreatedAt: now}
	}
	// 优先级顺序：vision < always-thinking < flash 正常 < pro
	m.state.Lines = []Line{
		line("V", "glm-4v-flash", 10),
		line("T", "glm-5.3-flash", 20),  // always thinking + flash tier
		line("F", "glm-4.7-flash", 30),  // toggleable + flash tier
		line("P", "glm-4.7-pro", 40),    // toggleable + pro tier
	}

	if q, _, _ := m.Dispatch(ProfileInteractive, nil); q[0].KeyID != "F" || q[1].KeyID != "P" || q[2].KeyID != "T" {
		t.Fatalf("interactive: 视觉排除、思考不可关垫后: %v", keyIDs(q))
	}
	if q, _, _ := m.Dispatch(ProfileLongOutput, nil); len(q) != 2 || q[0].KeyID != "F" || q[1].KeyID != "P" {
		t.Fatalf("long-output: 思考不可关应硬排除: %v", keyIDs(q))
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

func keyIDs(lines []Candidate) []string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.KeyID)
	}
	return out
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
		{403, `{"error":{"message":"no permission"}}`, "invalid", "权限"},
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

func TestPackCRUDAndResnapshot(t *testing.T) {
	m := newTestModule(t)
	pack, err := m.AddPack(PackInput{
		Label: "新用户礼包", ProviderID: "zhipu", Model: "glm-5.3-flash",
		InitialTokens: 5000000, ExpiresAt: "2026-12-05", Note: "测试",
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
