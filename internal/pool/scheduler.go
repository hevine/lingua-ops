// Scheduling algorithms, ported 1:1 from waiyu-baodian's TS implementation
// (server/src/services/keyPool.ts, llmPacks.ts, lineCaps.ts, llm.ts).
// Behavioural parity is a P0 acceptance criterion: same input → same order.
//
// Pipeline (candidatesFor + poolCandidates in TS):
//
//	enabled + has key + not cooling + not pack-stopped + not excluded
//	  → stable sort by (urgent pack expiry, original priority order)
//	  → profile filter (hard-exclude only "guaranteed to fail" combos)
//	  → deferred-to-tail (always-thinking, interactive) / quality reorder (deep)
package pool

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---- capability profile (lineCaps.ts) --------------------------------------

type LineKind string

const (
	KindText   LineKind = "text"
	KindVision LineKind = "vision"
)

type ThinkingControl string

const (
	ThinkingToggleable ThinkingControl = "toggleable"
	ThinkingAlways     ThinkingControl = "always"
)

type LineTier string

const (
	TierFlash    LineTier = "flash"
	TierStandard LineTier = "standard"
	TierPro      LineTier = "pro"
)

// Caps is the derived capability picture of a line. Never persisted: it is a
// pure function of model name + failure evidence, so rule changes take effect
// immediately (red line #2 in lineCaps.ts).
type Caps struct {
	Kind     LineKind        `json:"kind"`
	Thinking ThinkingControl `json:"thinking"`
	Tier     LineTier        `json:"tier"`
	Reason   string          `json:"reason"`
}

type nameRule struct {
	pattern *regexp.Regexp
	reason  string
}

// Vision-only models: a text request is guaranteed to be rejected with 400.
// Multi-modal models with full text support (e.g. gpt-4o) must NOT be listed.
var visionOnly = []nameRule{
	{regexp.MustCompile(`[0-9]v([-_]|$)`), "模型名带 Nv 后缀（如 glm-4v / glm-4.6v），视觉专用"},
	{regexp.MustCompile(`[-_]vl([-_]|$)`), "模型名带 -vl 后缀（如 qwen-vl），视觉专用"},
	{regexp.MustCompile(`(?i)vision`), "模型名含 vision，视觉专用"},
}

// Thinking that cannot be switched off. GLM-5 rejects thinking:{type:"disabled"}
// with a 400; those lines must downgrade via reasoning_effort instead.
var alwaysThinking = []nameRule{
	{regexp.MustCompile(`^glm-5`), "GLM-5 系始终思考，无法关闭"},
	{regexp.MustCompile(`(?i)reasoner`), "reasoner 系专为推理设计，思考不可关"},
	{regexp.MustCompile(`(?i)[-_]thinking`), "thinking 变体，思考不可关"},
	{regexp.MustCompile(`^o[13]([-_]|$)`), "o1/o3 系为推理模型"},
	{regexp.MustCompile(`(?i)qwq`), "QwQ 为推理模型"},
}

var flashTier = []nameRule{
	{regexp.MustCompile(`(?i)flash`), "flash 档"},
	{regexp.MustCompile(`(?i)lite`), "lite 档"},
	{regexp.MustCompile(`(?i)turbo`), "turbo 档"},
	{regexp.MustCompile(`(?i)[-_]mini([-_]|$)`), "mini 档"},
	{regexp.MustCompile(`(?i)[-_]air([-_]|$)`), "air 档"},
	{regexp.MustCompile(`(?i)instant`), "instant 档"},
}

var proTier = []nameRule{
	{regexp.MustCompile(`(?i)-pro([-_]|$)`), "pro 档"},
	{regexp.MustCompile(`(?i)-max([-_]|$)`), "max 档"},
	{regexp.MustCompile(`(?i)opus`), "opus 档"},
	{regexp.MustCompile(`(?i)[-_]ultra([-_]|$)`), "ultra 档"},
}

// Runtime evidence beats name guessing: a line recorded as "thinking ate the
// whole max_tokens budget" is treated as always-thinking whatever its name.
var reasoningEvidence = regexp.MustCompile(`(?i)思考占满|只有思考|reasoning_content`)

func firstMatch(rules []nameRule, model string) string {
	for _, rule := range rules {
		if rule.pattern.MatchString(model) {
			return rule.reason
		}
	}
	return ""
}

// CapabilitiesOf derives the profile. Same input → same output, so it is
// trivially testable against the TS reference.
func CapabilitiesOf(model string, evidence string) Caps {
	name := strings.TrimSpace(model)
	var reasons []string

	visionReason := firstMatch(visionOnly, name)
	kind := KindText
	if visionReason != "" {
		kind = KindVision
		reasons = append(reasons, visionReason)
	}

	thinkReason := firstMatch(alwaysThinking, name)
	saysReasoning := reasoningEvidence.MatchString(strings.TrimSpace(evidence))
	thinking := ThinkingToggleable
	switch {
	case thinkReason != "":
		thinking = ThinkingAlways
		reasons = append(reasons, thinkReason)
	case saysReasoning:
		thinking = ThinkingAlways
		reasons = append(reasons, "历史失败记录显示思考吃满预算，按思考不可关处理")
	}

	tier := TierStandard
	flashReason := firstMatch(flashTier, name)
	proReason := ""
	if flashReason == "" {
		proReason = firstMatch(proTier, name)
	}
	switch {
	case flashReason != "":
		tier = TierFlash
		reasons = append(reasons, flashReason)
	case proReason != "":
		tier = TierPro
		reasons = append(reasons, proReason)
	}

	reason := "通用文本线路，无特殊约束"
	if len(reasons) > 0 {
		reason = strings.Join(reasons, "；")
	}
	return Caps{Kind: kind, Thinking: thinking, Tier: tier, Reason: reason}
}

// ---- request profiles (PROFILE_RULES) --------------------------------------

type RunProfile string

const (
	ProfileBalanced     RunProfile = "balanced"
	ProfileInteractive  RunProfile = "interactive"
	ProfileLongOutput   RunProfile = "long-output"
	ProfileDeep         RunProfile = "deep"
	ProfileVision       RunProfile = "vision"
)

type profileRule struct {
	accept              func(Caps) bool
	thinking            string // auto | off | on
	preferQuality       bool
	deferAlwaysThinking bool
	desc                string
}

var profileRules = map[RunProfile]profileRule{
	ProfileBalanced: {
		accept:   func(Caps) bool { return true },
		thinking: "auto",
		desc:     "不筛选，按号池优先级直排",
	},
	ProfileInteractive: {
		accept:              func(c Caps) bool { return c.Kind == KindText },
		thinking:            "off",
		deferAlwaysThinking: true,
		desc:                "低延迟交互：排除视觉专用线路，关闭思维链，思考不可关的垫后",
	},
	ProfileLongOutput: {
		accept:   func(c Caps) bool { return c.Kind == KindText && c.Thinking == ThinkingToggleable },
		thinking: "off",
		desc:     "长输出：排除视觉专用与思考不可关的线路，避免正文为空",
	},
	ProfileDeep: {
		accept:        func(c Caps) bool { return c.Kind == KindText },
		thinking:      "on",
		preferQuality: true,
		desc:          "深评：文本线路全参与，开启思维链，旗舰优先",
	},
	ProfileVision: {
		accept:   func(c Caps) bool { return c.Kind == KindVision },
		thinking: "auto",
		desc:     "视觉任务：只选视觉专用线路",
	},
}

var qualityOrder = map[LineTier]int{TierPro: 0, TierStandard: 1, TierFlash: 2}

func ValidProfile(raw string) (RunProfile, bool) {
	if raw == "" {
		return ProfileBalanced, true
	}
	profile := RunProfile(raw)
	_, ok := profileRules[profile]
	return profile, ok
}

// ---- packs: coverage / allocation / stopped rules (llmPacks.ts) -------------

// packCovers extends the TS covers() with the provider dimension: the '*'
// universal pack is platform-scoped, so a hunyuan pack never pays zhipu usage.
func packCovers(pack Pack, providerID, model string) bool {
	return pack.ProviderID == providerID && (pack.Model == "*" || pack.Model == model)
}

// allocateUsed spreads post-snapshot consumption across TOKEN packs, earliest
// expiry first (先到期先扣). One usage record drains one pack at a time; overflow
// spills to the next covering pack. Records must be in chronological order.
// Non-token packs (char/minute/hour/…) are observation-only: they never take
// usage until P5 wires unit reporting.
func allocateUsed(packs []Pack, records []UsageRecord, now time.Time) map[string]int64 {
	used := make(map[string]int64, len(packs))
	for _, pack := range packs {
		used[pack.ID] = 0
	}
	if len(packs) == 0 || len(records) == 0 {
		return used
	}

	for _, record := range records {
		if !record.OK || record.Ts.Before(earliestSnapshot(packs)) {
			continue
		}
		var candidates []Pack
		for _, pack := range packs {
			if !isTokenUnit(pack) {
				continue
			}
			if pack.Enabled &&
				!record.Ts.Before(pack.SnapshotAt) &&
				pack.ExpiresAt.After(record.Ts) &&
				packCovers(pack, record.ProviderID, record.Model) {
				candidates = append(candidates, pack)
			}
		}
		sort.SliceStable(candidates, func(i, j int) bool {
			return candidates[i].ExpiresAt.Before(candidates[j].ExpiresAt)
		})
		left := record.PromptTokens + record.CompletionTokens
		for _, pack := range candidates {
			if left <= 0 {
				break
			}
			has := used[pack.ID]
			room := pack.InitialTokens - has
			if room < 0 {
				room = 0
			}
			take := left
			if room < take {
				take = room
			}
			if take > 0 {
				used[pack.ID] = has + take
				left -= take
			}
		}
	}
	return used
}

func earliestSnapshot(packs []Pack) time.Time {
	earliest := time.Time{}
	for i, pack := range packs {
		if i == 0 || pack.SnapshotAt.Before(earliest) {
			earliest = pack.SnapshotAt
		}
	}
	return earliest
}

// urgentExpiryMs: the earliest expiry among urgent token packs (enabled, not
// expired, remainder > 0, within 14 days) covering this model on this provider.
// Zero means "no urgency" — those lines keep the operator's priority order.
// Non-token packs never create urgency (observation-only).
func urgentExpiryMs(packs []PackView, providerID, model string, now time.Time) int64 {
	var earliest int64
	for _, view := range packs {
		if !view.Urgent || !isTokenUnit(view.Pack) {
			continue
		}
		if !packCovers(view.Pack, providerID, model) {
			continue
		}
		if ms := view.ExpiresAt.UnixMilli(); earliest == 0 || ms < earliest {
			earliest = ms
		}
	}
	return earliest
}

// modelPackStopped: when every EXPLICIT token pack of a model (no '*') is
// expired / drained / disabled, that model's lines stop being dispatched —
// continuing would fall into pay-as-you-go billing. The universal pack ('*')
// cannot prove platform ownership, so it only participates in display and
// urgency ordering. Non-token packs are observation-only and never stop lines.
// providerUniversalStopped covers the shared-grant case: a provider whose token
// budget is expressed ONLY as universal ('*') packs has no per-model
// granularity, so the whole platform must stop once every universal pack is
// dead. Providers that also have explicit packs keep the existing per-model
// semantics (universal stays display/urgency-only).
func providerUniversalStopped(packs []PackView, providerID string, now time.Time) bool {
	if providerID == "" {
		return false
	}
	hasUniversal, hasExplicit, alive := false, false, false
	for _, view := range packs {
		if view.ProviderID != providerID || !isTokenUnit(view.Pack) {
			continue
		}
		if view.Model == "*" {
			hasUniversal = true
			if view.Enabled && !view.Expired && view.RemainingTokens > 0 {
				alive = true
			}
		} else {
			hasExplicit = true
		}
	}
	return hasUniversal && !hasExplicit && !alive
}

func modelPackStopped(packs []PackView, model string, now time.Time) bool {
	if model == "" || model == "*" {
		return false
	}
	alive := false
	seen := false
	for _, view := range packs {
		if view.Model != model || !isTokenUnit(view.Pack) {
			continue
		}
		seen = true
		if view.Enabled && !view.Expired && view.RemainingTokens > 0 {
			alive = true
		}
	}
	return seen && !alive
}

// ---- dispatch ---------------------------------------------------------------

type dispatchLine struct {
	candidate Candidate
	stopped   bool
	priority  int
	createdAt time.Time
}

// Dispatch produces the ordered candidate list for one project request.
func (m *Module) Dispatch(profile RunProfile, exclude map[string]bool) (lines []Candidate, stoppedModels []string, fellBack bool) {
	now := time.Now()

	m.mu.RLock()
	packs := m.packViewsLocked(now)

	// stoppedModels: every model of an enabled line whose explicit packs are dead.
	seenModel := map[string]bool{}
	for _, line := range m.state.Lines {
		if !line.Enabled || seenModel[line.Model] {
			continue
		}
		seenModel[line.Model] = true
		if modelPackStopped(packs, line.Model, now) || providerUniversalStopped(packs, line.ProviderID, now) {
			stoppedModels = append(stoppedModels, line.Model)
		}
	}

	// Base order: priority asc, createdAt asc (the operator's ordering).
	// Chat dispatch only sees LLM lines (P4): other modalities (embedding /
	// tts / asr / image / 3d / omni) are managed + probed from the panel and
	// will be wired into voice scheduling in P5. Legacy lines with no
	// modality recorded default to llm.
	base := make([]dispatchLine, 0, len(m.state.Lines))
	for _, line := range m.state.Lines {
		if !line.Enabled || line.Modality != ModalityLLM && line.Modality != "" {
			continue
		}
		if exclude[line.ID] {
			continue
		}
		// Key resolution: line key first, then the provider-unified key.
		plain, err := m.resolveLineKey(line)
		if err != nil || plain == "" {
			continue
		}
		if effectiveStatus(line, true, now) != StatusReady {
			continue
		}
		base = append(base, dispatchLine{
			candidate: candidateOf(line, plain, m.providerProtocol(line.ProviderID)),
			stopped:   modelPackStopped(packs, line.Model, now) || providerUniversalStopped(packs, line.ProviderID, now),
			priority:  line.Priority,
			createdAt: line.CreatedAt,
		})
	}
	m.mu.RUnlock()

	// 切片顺序 ≠ 优先级顺序：面板改序（reorder / patch）只改 Priority 字段、不动切片位置，
	// 这里必须显式排序，对齐 TS 侧 SQL 的 ORDER BY priority ASC, created_at ASC。
	sort.SliceStable(base, func(i, j int) bool {
		if base[i].priority != base[j].priority {
			return base[i].priority < base[j].priority
		}
		return base[i].createdAt.Before(base[j].createdAt)
	})

	// Pack-stopped lines are dropped entirely (宁可回落其他额度，不走钱包计费).
	live := make([]dispatchLine, 0, len(base))
	for _, item := range base {
		if !item.stopped {
			live = append(live, item)
		}
	}

	// Urgency-first stable sort: burn grants that expire within 14 days before
	// they expire unused; everything else keeps the operator's order.
	// No urgent pack = +Inf (sentinel math.MaxInt64), so it sorts last.
	sort.SliceStable(live, func(i, j int) bool {
		ui := urgentExpiryMs(packs, live[i].candidate.ProviderID, live[i].candidate.Model, now)
		if ui == 0 {
			ui = math.MaxInt64
		}
		uj := urgentExpiryMs(packs, live[j].candidate.ProviderID, live[j].candidate.Model, now)
		if uj == 0 {
			uj = math.MaxInt64
		}
		return ui < uj
	})

	rule, ok := profileRules[profile]
	if !ok || profile == ProfileBalanced {
		lines = candidatesOf(live)
		return lines, stoppedModels, false
	}

	accepted := make([]dispatchLine, 0, len(live))
	for _, item := range live {
		caps := CapabilitiesOf(item.candidate.Model, item.candidate.LastError)
		if rule.accept(caps) {
			accepted = append(accepted, item)
		}
	}
	// 画像筛选后一条不剩：回落全池。标签配错顶多慢一点，不能拒绝服务。
	if len(accepted) == 0 {
		return candidatesOf(live), stoppedModels, true
	}

	if rule.deferAlwaysThinking {
		soft := make([]dispatchLine, 0, len(accepted))
		hard := make([]dispatchLine, 0, len(accepted))
		for _, item := range accepted {
			caps := CapabilitiesOf(item.candidate.Model, item.candidate.LastError)
			if caps.Thinking == ThinkingAlways {
				hard = append(hard, item)
			} else {
				soft = append(soft, item)
			}
		}
		accepted = append(soft, hard...)
	}
	if rule.preferQuality {
		sort.SliceStable(accepted, func(i, j int) bool {
			ti := qualityOrder[CapabilitiesOf(accepted[i].candidate.Model, accepted[i].candidate.LastError).Tier]
			tj := qualityOrder[CapabilitiesOf(accepted[j].candidate.Model, accepted[j].candidate.LastError).Tier]
			return ti < tj
		})
	}
	return candidatesOf(accepted), stoppedModels, false
}

func candidatesOf(items []dispatchLine) []Candidate {
	out := make([]Candidate, 0, len(items))
	for _, item := range items {
		out = append(out, item.candidate)
	}
	return out
}

// ---- cooldown / success bookkeeping (keyPool.ts) ----------------------------

// MarkSuccess mirrors markPoolSuccess: clears cooldown, bumps success counter,
// records lastUsedAt and forgets the last error (evidence is only meaningful
// for the latest failure).
func (m *Module) MarkSuccess(keyID string) error {
	if keyID == "" {
		return nil
	}
	return m.mutate(func(s *stateFile) {
		now := time.Now()
		for i := range s.Lines {
			line := &s.Lines[i]
			if line.ID != keyID {
				continue
			}
			line.Status, line.CooldownUntil, line.FailCount = StatusReady, nil, 0
			line.SuccessCount++
			line.LastUsedAt = &now
			line.LastError, line.LastErrorAt = "", nil
			line.UpdatedAt = now
		}
	})
}

// FailureInfo is the classification result, shipped from the TS caller or
// recomputed server-side by ClassifyFailure.
type FailureInfo struct {
	Kind       string `json:"kind"` // invalid | quota | rate | transient | model | client
	Switchable bool   `json:"switchable"`
	CooldownMs int64  `json:"cooldownMs"`
	Message    string `json:"message"`
}

// MarkFailure mirrors markPoolFailure: invalid→invalid, quota→exhausted,
// everything else→cooling, with an absolute cooldown deadline.
func (m *Module) MarkFailure(keyID string, info FailureInfo) error {
	if keyID == "" {
		return nil
	}
	if info.CooldownMs <= 0 {
		info.CooldownMs = 30000
	}
	if info.Message == "" {
		info.Message = "上游调用失败"
	}
	if len(info.Message) > 300 {
		runes := []rune(info.Message)
		if len(runes) > 300 {
			runes = runes[:300]
		}
		info.Message = string(runes)
	}
	return m.mutate(func(s *stateFile) {
		now := time.Now()
		until := now.Add(time.Duration(info.CooldownMs) * time.Millisecond)
		for i := range s.Lines {
			line := &s.Lines[i]
			if line.ID != keyID {
				continue
			}
			switch info.Kind {
			case "invalid":
				line.Status = StatusInvalid
			case "quota":
				line.Status = StatusExhausted
			default:
				line.Status = StatusCooling
			}
			line.CooldownUntil = &until
			line.FailCount++
			line.LastError = info.Message
			line.LastErrorAt = &now
			line.UpdatedAt = now
		}
	})
}

// ---- failure classification (classifyLlmFailure) ----------------------------

var quotaPattern = regexp.MustCompile(`(?i)quota|insufficient|billing|arrears|credit|额度|余额|配额|欠费|用尽`)
var modelPattern = regexp.MustCompile(`(?i)model|模型`)

// ClassifyFailure translates an upstream status + body into "switch line? how
// long to cool down?". Only words about quota itself count as quota —
// "并发数超过限制" is rate limiting, not a drained account.
func ClassifyFailure(status int, body string, now time.Time) FailureInfo {
	text := body
	if len(text) > 2000 {
		text = text[:2000]
	}
	quotaish := quotaPattern.MatchString(text)
	modelish := modelPattern.MatchString(text)

	toMidnight := func() int64 {
		tomorrow := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, 1)
		ms := tomorrow.Sub(now).Milliseconds()
		if ms < 60000 {
			return 60000
		}
		return ms
	}

	switch {
	case status == 401:
		return FailureInfo{Kind: "invalid", Switchable: true, CooldownMs: 24 * 3600_000, Message: "Key 无效或已被删除（401）"}
	case status == 402:
		return FailureInfo{Kind: "quota", Switchable: true, CooldownMs: toMidnight(), Message: "账户余额不足（402）"}
	case status == 403:
		if quotaish {
			return FailureInfo{Kind: "quota", Switchable: true, CooldownMs: toMidnight(), Message: "额度用尽或账号被限制（403）"}
		}
		return FailureInfo{Kind: "invalid", Switchable: true, CooldownMs: 6 * 3600_000, Message: "Key 没有该模型的权限（403）"}
	case status == 404:
		return FailureInfo{Kind: "model", Switchable: true, CooldownMs: 2 * 3600_000, Message: "该线路的模型名或地址不可用（404）"}
	case status == 400:
		if modelish {
			return FailureInfo{Kind: "model", Switchable: true, CooldownMs: 3600_000, Message: "模型名不被这个平台接受（400）"}
		}
		return FailureInfo{Kind: "client", Switchable: false, CooldownMs: 60_000, Message: "请求参数被平台拒绝（400）"}
	case status == 429:
		if quotaish {
			return FailureInfo{Kind: "quota", Switchable: true, CooldownMs: toMidnight(), Message: "免费额度已用尽（429）"}
		}
		concurrent := regexp.MustCompile(`(?i)concurren|并发|parallel`).MatchString(text)
		frequent := regexp.MustCompile(`(?i)频繁|frequent|too many|throttl|qps|rpm|tpm`).MatchString(text)
		busy := regexp.MustCompile(`(?i)访问量|繁忙|busy|overload|too\s+many\s+visitors`).MatchString(text)
		message := "触发限流（429）：稍等几秒再试"
		switch {
		case concurrent:
			message = "并发超限（429）：同一 Key 同时请求太多，稍等几秒"
		case frequent:
			message = "请求过于频繁（429）：免费档有频率限制，稍等几秒"
		case busy:
			message = "平台当前繁忙（429）：该模型排队的人多，稍后或换一条线路"
		}
		return FailureInfo{Kind: "rate", Switchable: true, CooldownMs: 20_000, Message: message}
	case status >= 500:
		return FailureInfo{Kind: "transient", Switchable: true, CooldownMs: 60_000, Message: "平台服务异常（" + strconv.Itoa(status) + "）"}
	case status == 0:
		// Timeout / unreachable, decided in llm.ts: transient, 30s.
		return FailureInfo{Kind: "transient", Switchable: true, CooldownMs: 30_000, Message: "响应超时或无法连接"}
	default:
		return FailureInfo{Kind: "client", Switchable: true, CooldownMs: 30_000, Message: "接口返回 " + strconv.Itoa(status)}
	}
}
