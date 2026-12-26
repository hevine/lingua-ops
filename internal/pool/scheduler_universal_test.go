package pool

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// 只有通用包（'*'）的平台：包全灭时整平台停线，避免转按量计费。
// 同时有显式包的平台保持旧语义（通用包只参与展示/紧迫排序）。
func TestProviderUniversalPackStopsLines(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)
	view := func(provider, model string, enabled bool, expired bool, remaining int64) PackView {
		expires := now.Add(24 * time.Hour)
		if expired {
			expires = now.Add(-time.Hour)
		}
		return PackView{
			Pack:            Pack{ID: provider + "-" + model, ProviderID: provider, Model: model, Enabled: enabled, ExpiresAt: expires},
			RemainingTokens: remaining,
			Expired:         expired,
		}
	}

	alive := []PackView{view("qiniu", "*", true, false, 100)}
	if providerUniversalStopped(alive, "qiniu", now) {
		t.Fatal("通用包还有余量不应停线")
	}
	dead := []PackView{view("qiniu", "*", true, false, 0)}
	if !providerUniversalStopped(dead, "qiniu", now) {
		t.Fatal("唯一通用包耗尽应停整个平台")
	}
	disabled := []PackView{view("qiniu", "*", false, false, 100)}
	if !providerUniversalStopped(disabled, "qiniu", now) {
		t.Fatal("唯一通用包被停用应停整个平台")
	}
	withExplicit := []PackView{
		view("qiniu", "*", true, false, 0),
		view("qiniu", "qwen-flash", true, false, 100),
	}
	if providerUniversalStopped(withExplicit, "qiniu", now) {
		t.Fatal("有显式包时保持旧的按模型判定，不应因通用包耗尽停线")
	}
	if providerUniversalStopped(nil, "qiniu", now) || providerUniversalStopped(alive, "", now) {
		t.Fatal("没有包或没有平台 ID 不应停线")
	}
}

// ---- 配额桶：同账号一条 429 只该挨打一次 ------------------------------------

// 七牛把 10 个模型挂在同一个账号下，治理台把它们拆成 10 条线路。按线路逐条冷却
// 会让一次 429 变成 10 次上游请求（每次还要重发整段 prompt），所以同桶必须一起挂。
func TestMarkFailureCoolsWholeBucket(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	line := func(id, model string) Line {
		// 不写 KeyCipher：走平台统一 Key，也就是同一个账号
		return Line{ID: id, ProviderID: "qiniu", Billing: testFreeProof(), Model: model, BaseURL: "https://api.qnaigc.com/v1",
			Priority: 30, Enabled: true, Status: StatusReady, CreatedAt: now}
	}
	m.state.Providers = []Provider{{ID: "qiniu", Name: "七牛", BaseURL: "https://api.qnaigc.com/v1",
		KeyCipher: Seal(m.key, "qn-shared"), KeyFingerprint: "fp-shared", Enabled: true}}
	m.state.Lines = []Line{line("L1", "deepseek/deepseek-v4.1-flash"), line("L2", "qwen/qwen3.8-flash-next"), line("L3", "z-ai/glm-5.4")}

	if err := m.MarkFailure("L1", FailureInfo{Kind: "rate", CooldownMs: 40_000, Message: "触发限流（429·RPM）"}); err != nil {
		t.Fatal(err)
	}
	m.mu.RLock()
	statuses := []string{m.state.Lines[0].Status, m.state.Lines[1].Status, m.state.Lines[2].Status}
	fails := []int{m.state.Lines[0].FailCount, m.state.Lines[1].FailCount, m.state.Lines[2].FailCount}
	m.mu.RUnlock()
	for i, status := range statuses {
		if status != StatusCooling {
			t.Fatalf("同桶线路 %d 应一起冷却, got %s", i, status)
		}
	}
	if fails[0] != 1 || fails[1] != 0 || fails[2] != 0 {
		t.Fatalf("只有真正失败的线路记 failCount: %v", fails)
	}
	// 一条候选都不剩，但要告诉调用方多久后恢复
	if lines, _, _ := m.Dispatch(ProfileBalanced, nil); len(lines) != 0 {
		t.Fatalf("整桶冷却时不应再派发: %v", keyIDs(lines))
	}
	if readyAt, ok := m.NextReadyAt(Project{ID: "test", AllowDispatch: true}, ModalityLLM, now); !ok || readyAt.Before(now.Add(30*time.Second)) {
		t.Fatalf("NextReadyAt 应给出接近 40s 后的恢复时间, got %v %v", readyAt, ok)
	}
}

// 模型名类错误是线路自己的事：404 不能把同账号的兄弟一起拉黑，否则换条模型就能好。
func TestMarkFailureModelErrorStaysOnLine(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Providers = []Provider{{ID: "qiniu", KeyCipher: Seal(m.key, "qn-shared"), KeyFingerprint: "fp-shared", Enabled: true}}
	m.state.Lines = []Line{
		{ID: "L1", ProviderID: "qiniu", Billing: testFreeProof(), Model: "ghost-model", Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "L2", ProviderID: "qiniu", Billing: testFreeProof(), Model: "qwen/qwen3.8-flash-next", Enabled: true, Status: StatusReady, CreatedAt: now},
	}
	if err := m.MarkFailure("L1", FailureInfo{Kind: "model", CooldownMs: 60_000, Message: "模型不存在（404）"}); err != nil {
		t.Fatal(err)
	}
	if lines, _, _ := m.Dispatch(ProfileBalanced, nil); len(lines) != 1 || lines[0].KeyID != "L2" {
		t.Fatalf("404 只应挂住该线路, got %v", keyIDs(lines))
	}
}

// 线路自带 Key 时是另一个账号，不能被平台的统一 Key 连坐。
func TestMarkFailureDoesNotCrossKeys(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Providers = []Provider{{ID: "kimi", KeyCipher: Seal(m.key, "shared"), KeyFingerprint: "fp-shared", Enabled: true}}
	m.state.Lines = []Line{
		{ID: "L1", ProviderID: "kimi", Billing: testFreeProof(), Model: "kimi-k3", KeyCipher: Seal(m.key, "own-a"), KeyFingerprint: "fp-a", Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "L2", ProviderID: "kimi", Billing: testFreeProof(), Model: "kimi-k3-pro", KeyCipher: Seal(m.key, "own-b"), KeyFingerprint: "fp-b", Enabled: true, Status: StatusReady, CreatedAt: now},
	}
	if err := m.MarkFailure("L1", FailureInfo{Kind: "rate", CooldownMs: 40_000, Message: "限流"}); err != nil {
		t.Fatal(err)
	}
	if lines, _, _ := m.Dispatch(ProfileBalanced, nil); len(lines) != 1 || lines[0].KeyID != "L2" {
		t.Fatalf("不同 Key 的线路不应被连坐, got %v", keyIDs(lines))
	}
}

// 429 的冷却必须覆盖限流窗口：固定 20s 会让客户端在同一个分钟窗里反复醒来再撞。
func TestClassify429AlignsToRateWindow(t *testing.T) {
	now := time.Date(2026, 12, 4, 21, 38, 20, 0, time.Local)
	cases := []struct {
		name string
		body string
		min  int64
		max  int64
		kind string
	}{
		{"RPM 对齐到下一个整分", `{"error":{"message":"UID rate limit reached for RPM"}}`, 40_000, 61_000, "rate"},
		{"并发超限也走分钟窗", `{"error":{"message":"当前并发数超过限制"}}`, 1_500, 61_000, "rate"},
		{"TPM 至少等满一个窗口", `{"error":{"message":"rate limit reached for TPM"}}`, 60_000, 62_000, "rate"},
		{"TPD 到次日 0 点", `{"error":{"message":"rate limit reached for TPD (oversea) for UID"}}`, 60_000, 24*3600_000 + 1, "quota"},
	}
	for _, tc := range cases {
		got := ClassifyFailure(429, tc.body, now)
		if got.Kind != tc.kind {
			t.Fatalf("%s: kind 应为 %s, got %s", tc.name, tc.kind, got.Kind)
		}
		if got.CooldownMs < tc.min || got.CooldownMs > tc.max {
			t.Fatalf("%s: 冷却 %dms 不在 [%d, %d]", tc.name, got.CooldownMs, tc.min, tc.max)
		}
		if got.Message == "" || !strings.Contains(got.Message, "429") {
			t.Fatalf("%s: 提示应保留 429 可检索性, got %q", tc.name, got.Message)
		}
	}
}

// 交付顺序要跨平台交错：十家七牛连排时，「换线路」换的还是同一个配额。
func TestDispatchInterleavesProviders(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	var lines []Line
	for i := 0; i < 10; i++ {
		lines = append(lines, Line{ID: "Q" + strconv.Itoa(i), ProviderID: "qiniu", Billing: testFreeProof(), Model: "qwen/qwen3.8-flash-" + strconv.Itoa(i),
			KeyCipher: Seal(m.key, "qn"), Priority: 30 + i, Enabled: true, Status: StatusReady, CreatedAt: now})
	}
	lines = append(lines, Line{ID: "V1", ProviderID: "volcano-ark", Billing: testFreeProof(), Model: "deepseek-v4-pro", KeyCipher: Seal(m.key, "ark"),
		Priority: 160, Enabled: true, Status: StatusReady, CreatedAt: now})
	m.state.Lines = lines

	got, _, _ := m.Dispatch(ProfileBalanced, nil)
	if len(got) != 11 {
		t.Fatalf("候选数不对: %d", len(got))
	}
	if got[0].ProviderID == got[1].ProviderID {
		t.Fatalf("前两条应来自不同平台, got %s %s", got[0].ProviderID, got[1].ProviderID)
	}
	if got[1].KeyID != "V1" {
		t.Fatalf("第二条应是另一家的线路, got %s", got[1].KeyID)
	}
	// 同平台内部顺序不变
	if got[2].KeyID != "Q1" || got[3].KeyID != "Q2" {
		t.Fatalf("同平台内应保持原顺序, got %v", keyIDs(got))
	}
}

// 长输出必须硬排除「思考不可关」的线路：它们不是慢，是永远出不来。
//
// 实测（2026-12-04，glm-5.3-flash）：max_tokens=16000 时上游返回
// completion_tokens=16000 / reasoning_tokens=16000 / 正文 0 字符 / finish_reason=length，
// 单次耗时 271s。这类线路当兜底等于把节点变成必失败节点。
func TestLongOutputExcludesAlwaysThinking(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{
		{ID: "T1", ProviderID: "zhipu", Billing: testFreeProof(), Model: "glm-5.3-flash", KeyCipher: Seal(m.key, "z"), Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "N1", ProviderID: "qiniu", Billing: testFreeProof(), Model: "qwen/qwen3.8-flash-next", KeyCipher: Seal(m.key, "q"), Priority: 30, Enabled: true, Status: StatusReady, CreatedAt: now},
	}
	got, _, _ := m.Dispatch(ProfileLongOutput, nil)
	if len(got) != 1 || got[0].KeyID != "N1" {
		t.Fatalf("思考不可关的线路应被排除, got %v", keyIDs(got))
	}
}

// 只剩思考线路时返回空候选（让客户端等额度恢复），而不是回落全池空跑 4 分钟。
func TestLongOutputReturnsEmptyWhenOnlyThinkingLines(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{
		{ID: "T1", ProviderID: "zhipu", Model: "glm-5.3-flash", KeyCipher: Seal(m.key, "z"), Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "T2", ProviderID: "zhipu", Model: "glm-5.3-flashx", KeyCipher: Seal(m.key, "z"), Priority: 20, Enabled: true, Status: StatusReady, CreatedAt: now},
	}
	got, _, fellBack := m.Dispatch(ProfileLongOutput, nil)
	if len(got) != 0 {
		t.Fatalf("只剩思考线路时不应派发, got %v", keyIDs(got))
	}
	if fellBack {
		t.Fatal("严格画像不应标记为「回落到全池」")
	}
}

// 交互画像同理：concept 只有 1200 tokens 预算，思考线路必然正文为空。
func TestInteractiveExcludesAlwaysThinking(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	m.state.Lines = []Line{
		{ID: "T1", ProviderID: "zhipu", Billing: testFreeProof(), Model: "glm-5.3-flash", KeyCipher: Seal(m.key, "z"), Priority: 10, Enabled: true, Status: StatusReady, CreatedAt: now},
		{ID: "F1", ProviderID: "zhipu", Billing: testFreeProof(), Model: "glm-4-flash", KeyCipher: Seal(m.key, "z"), Priority: 90, Enabled: true, Status: StatusReady, CreatedAt: now},
	}
	got, _, _ := m.Dispatch(ProfileInteractive, nil)
	if len(got) != 1 || got[0].KeyID != "F1" {
		t.Fatalf("交互画像应排除思考线路, got %v", keyIDs(got))
	}
}

// 火山方舟的「账号用量上限已封顶、服务已暂停」是 quota，不是 rate。
// 归错类的代价很具体：每条线路一分钟后又变成「可用」，每次生成都先白打两条 429。
func TestClassifySetLimitExceededIsQuota(t *testing.T) {
	now := time.Date(2026, 12, 4, 23, 10, 0, 0, time.Local)
	body := `{"error":{"code":"SetLimitExceeded","message":"Your account [2135233634] has reached the set usage limit for the [deepseek-v4-flash-ga] model, and the model service has been paused."}}`
	got := ClassifyFailure(429, body, now)
	if got.Kind != "quota" {
		t.Fatalf("应判为 quota, got %s（%s）", got.Kind, got.Message)
	}
	if got.CooldownMs < 30*60_000 {
		t.Fatalf("额度封顶应冷却到次日而不是分钟级, got %dms", got.CooldownMs)
	}
}

// 反向护栏：RPM/TPM 的报文里也含 "limit"，不能被上面的规则误判成封一整天。
func TestClassifyRateLimitStillRate(t *testing.T) {
	now := time.Date(2026, 12, 4, 23, 10, 0, 0, time.Local)
	for _, body := range []string{
		`{"error":{"message":"UID rate limit reached for RPM"}}`,
		`{"error":{"message":"rate limit exceeded, please retry later"}}`,
	} {
		if got := ClassifyFailure(429, body, now); got.Kind != "rate" {
			t.Fatalf("%s 应判为 rate, got %s", body, got.Kind)
		}
	}
}
