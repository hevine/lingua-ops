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

// isVisionCapableOmni 识别「视觉多模态」的 omni 线路（qwen3.5-omni-plus、
// hy-vision-2.0-instruct、hunyuan-t1-vision 等）。它们不是 vision-only（能读
// 文本也能读图），但能承担视觉理解，所以只进视觉画像、不污染文本画像。
// omni 桶里还混着音频（qwen-audio-*）、实时（-realtime）与实时翻译
// （livetranslate）线路，这些不能当视觉模型用，按命名排除。
func isVisionCapableOmni(model string) bool {
	m := strings.ToLower(model)
	if strings.Contains(m, "realtime") || strings.Contains(m, "audio") ||
		strings.Contains(m, "livetranslate") || strings.Contains(m, "live") {
		return false
	}
	return strings.Contains(m, "omni") || strings.Contains(m, "vision")
}

// ---- request profiles (PROFILE_RULES) --------------------------------------

type RunProfile string

const (
	ProfileBalanced    RunProfile = "balanced"
	ProfileInteractive RunProfile = "interactive"
	ProfileLongOutput  RunProfile = "long-output"
	ProfileDeep        RunProfile = "deep"
	ProfileVision      RunProfile = "vision"
)

type profileRule struct {
	accept        func(Caps) bool
	thinking      string // auto | off | on
	preferQuality bool
	desc          string
}

var profileRules = map[RunProfile]profileRule{
	ProfileBalanced: {
		accept:   func(Caps) bool { return true },
		thinking: "auto",
		desc:     "不筛选，按号池优先级直排",
	},
	ProfileInteractive: {
		// 思考不可关的线路在短预算下必然正文为空（concept 只给 1200 tokens），
		// 拿它兜底等于把「交互节点」变成「必失败节点」，所以硬排除。
		accept:   func(c Caps) bool { return c.Kind == KindText && c.Thinking != ThinkingAlways },
		thinking: "off",
		desc:     "低延迟交互：排除视觉专用与思考不可关的线路（短预算下正文必空）",
	},
	ProfileLongOutput: {
		// 这里原先「垫后兜底」，实测被证伪：glm-5.3-flash 给到 16000 max_tokens，
		// 上游返回 completion_tokens=16000 / reasoning_tokens=16000 / 正文 0 字符 /
		// finish_reason=length，单次烧 4.5 分钟。思考不可关的线路在长输出上不是「慢」，
		// 是「永远出不来」，所以回到硬排除；筛空就让客户端等额度恢复，别空跑。
		accept:   func(c Caps) bool { return c.Kind == KindText && c.Thinking != ThinkingAlways },
		thinking: "off",
		desc:     "长输出：排除视觉专用与思考不可关的线路（思考吃满预算、正文为空）",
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

// allocateUsed spreads post-snapshot consumption across packs, earliest expiry
// first (先到期先扣). One usage record drains one pack at a time; overflow
// spills to the next covering pack. Records must be in chronological order.
// Token records (no Unit) drain token packs; records carrying a non-token Unit
// (image/char/…) drain packs of the SAME unit by Amount — this is what lets
// image grants gate image dispatch (imagePackStopped).
func allocateUsed(packs []Pack, records []UsageRecord, now time.Time) map[string]int64 {
	used := make(map[string]int64, len(packs))
	for _, pack := range packs {
		used[pack.ID] = 0
	}
	if len(packs) == 0 || len(records) == 0 {
		return used
	}

	// 包按单位分组、按到期时间排序一次；每条记录只做线性扫描。
	// 之前是「每条记录重新挑候选并排序」，调用量大时是 O(记录数×包数 log 包数)。
	byUnit := map[string][]Pack{}
	for _, pack := range packs {
		if !pack.Enabled {
			continue
		}
		unit := pack.Unit
		if unit == "" {
			unit = "token"
		}
		byUnit[unit] = append(byUnit[unit], pack)
	}
	for unit := range byUnit {
		sort.SliceStable(byUnit[unit], func(i, j int) bool {
			return byUnit[unit][i].ExpiresAt.Before(byUnit[unit][j].ExpiresAt)
		})
	}
	earliest := earliestSnapshot(packs)

	for _, record := range records {
		if !record.OK || record.Ts.Before(earliest) {
			continue
		}
		unit := record.Unit
		if unit == "" {
			unit = "token"
		}
		var amount int64
		if unit == "token" {
			amount = record.PromptTokens + record.CompletionTokens
		} else {
			// 非 token 用量未上报就按 0 计，不虚构 1 个单位。
			amount = record.Amount
		}
		for _, pack := range byUnit[unit] {
			if amount <= 0 {
				break
			}
			if record.Ts.Before(pack.SnapshotAt) || !pack.ExpiresAt.After(record.Ts) {
				continue
			}
			if unit == "token" && pack.Modality != "" {
				modality := "llm"
				switch record.Kind {
				case "keyframe", "image":
					modality = "image"
				case "video":
					modality = "video"
				}
				if (modality != "llm" || pack.Modality == "image" || pack.Modality == "video") && modality != pack.Modality {
					continue
				}
			}
			if !packCovers(pack, record.ProviderID, record.Model) {
				continue
			}
			has := used[pack.ID]
			room := pack.InitialTokens - has
			if room < 0 {
				room = 0
			}
			take := amount
			if room < take {
				take = room
			}
			if take > 0 {
				used[pack.ID] = has + take
				amount -= take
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

func modelPackStopped(packs []PackView, model, providerID string, now time.Time) bool {
	if model == "" || model == "*" {
		return false
	}
	alive := false
	seen := false
	for _, view := range packs {
		if view.ProviderID != providerID || view.Model != model || !isTokenUnit(view.Pack) {
			continue
		}
		seen = true
		if view.Enabled && !view.Expired && view.RemainingTokens > 0 {
			alive = true
		}
	}
	return seen && !alive
}

// imagePackStopped: 当某模型的图像资源包（unit=image 或 credit，含 '*' 通用包）
// 全部过期 / 停用 / 耗尽时，该模型的图像线路停发 —— 与 token 包不同，这里没有
// 「担心误停按量计费」的问题：这类包就是治理台约束出图额度的唯一手段，
// 没登记任何包的模型不受额度约束（观测不到就不拦）。
// credit（平台积分，如腾讯 tokenHub）与 image 一样是「次/张」口径的硬额度，
// 因此一并纳入停线判定，避免积分耗尽后仍往下发、转按量计费。
func imagePackStopped(packs []PackView, model, providerID string, now time.Time) bool {
	if model == "" {
		return false
	}
	alive := false
	seen := false
	for _, view := range packs {
		if view.ProviderID != providerID {
			continue
		}
		if view.Pack.Unit != "image" && view.Pack.Unit != "credit" {
			continue
		}
		if view.Model != model && view.Model != "*" {
			continue
		}
		seen = true
		if view.Enabled && !view.Expired && view.RemainingTokens > 0 {
			alive = true
		}
	}
	return seen && !alive
}

// modalityUnits: 生成类模态按哪种计量单位挂包。TTS 可能按字符或秒计费，
// ASR 按秒/分钟，3D/视频按次；没有对应单位就不做停发（保持可观测即可）。
//
// credit（平台积分）与 request 同为「一次调用扣一份」的硬额度口径：腾讯
// tokenHub 的 3D/视觉模型免费额度以积分发放，耗尽即转按量计费，因此 credit
// 必须与 request 一起触发停线，否则积分包形同虚设（只观测、不停发）。
func modalityUnits(modality string) map[string]bool {
	switch modality {
	case ModalityTTS:
		return map[string]bool{"char": true, "second": true}
	case ModalityASR:
		return map[string]bool{"second": true, "minute": true}
	case Modality3D:
		return map[string]bool{"request": true, "credit": true}
	case ModalityVideo:
		return map[string]bool{"request": true, "second": true, "credit": true}
	case ModalityOmni:
		return map[string]bool{"char": true, "second": true, "request": true}
	}
	return nil
}

// nonTokenPackStopped: 指定模型的非 token 资源包（含 '*' 通用包）全部失效/耗尽。
func nonTokenPackStopped(packs []PackView, model, providerID string, units map[string]bool, now time.Time) bool {
	if model == "" || len(units) == 0 {
		return false
	}
	alive := false
	seen := false
	for _, view := range packs {
		if view.ProviderID != providerID {
			continue
		}
		if !units[view.Pack.Unit] {
			continue
		}
		if view.Model != model && view.Model != "*" {
			continue
		}
		seen = true
		if view.Enabled && !view.Expired && view.RemainingTokens > 0 {
			alive = true
		}
	}
	return seen && !alive
}

// packStopForModality: 按模态选择停发规则。
//
// 显式 token 包是所有模态通用的硬额度：安心体验按「每模型 50w token」统一
// 发放，生成类模型（3d/video/image/tts）的免费额度同样以 token 计量登记。
// 因此无论什么模态，只要该模型登记了显式 token 包且已耗尽/过期/停用，就停线，
// 避免落到按量计费。没有显式 token 包的线路行为完全不变——仍按下面各模态的
// 单位判定，因此 credit（tokenHub 积分类）等既有语义不受影响。
func packStopForModality(packs []PackView, line Line, modality string, now time.Time) bool {
	matched := make([]PackView, 0)
	for _, p := range packs {
		if p.ProviderID == line.ProviderID && (p.Modality == "" || p.Modality == lineModality(line)) {
			matched = append(matched, p)
		}
	}
	packs = matched
	if modelPackStopped(packs, line.Model, line.ProviderID, now) {
		return true
	}
	switch modality {
	// llm / omni / embedding 都按 token 计费（多模态理解与向量同样以 token
	// 计量免费额度），除显式包外再走厂商通用包停线。
	case ModalityLLM, ModalityOmni, ModalityEmbedding:
		return providerUniversalStopped(packs, line.ProviderID, now)
	case ModalityImage:
		return imagePackStopped(packs, line.Model, line.ProviderID, now)
	}
	return nonTokenPackStopped(packs, line.Model, line.ProviderID, modalityUnits(modality), now)
}

// ---- dispatch ---------------------------------------------------------------

type dispatchLine struct {
	candidate Candidate
	// provider 用来做交付顺序的「交错」：同一家的线路不要连排，
	// 否则「换一条线路」其实还在同一个配额里打转。
	provider  string
	stopped   bool
	urgent    bool
	priority  int
	createdAt time.Time
}

// Dispatch produces the ordered candidate list with no project restrictions.
// Kept for internal callers and tests; HTTP always goes through DispatchForProject.
func (m *Module) Dispatch(profile RunProfile, exclude map[string]bool) ([]Candidate, []string, bool) {
	return m.dispatch(profile, exclude, nil, false, ModalityLLM, false)
}

// DispatchForProject applies per-project isolation: an allowlist limits which
// lines the project may draw from, and sandbox projects see ONLY sandbox lines
// (while production projects never see them).
func (m *Module) DispatchForProject(project Project, profile RunProfile, exclude map[string]bool, modality string) ([]Candidate, []string, bool) {
	return m.dispatchGroup(project, profile, exclude, modality, false)
}
func (m *Module) dispatchGroup(project Project, profile RunProfile, exclude map[string]bool, modality string, mt bool) ([]Candidate, []string, bool) {
	var allowed map[string]bool
	if len(project.AllowedLineIDs) > 0 {
		allowed = make(map[string]bool, len(project.AllowedLineIDs))
		for _, id := range project.AllowedLineIDs {
			allowed[id] = true
		}
	}
	return m.dispatch(profile, exclude, allowed, project.Sandbox, modality, mt)
}

func lineVisible(line Line, allowed map[string]bool, sandbox bool) bool {
	if allowed != nil && !allowed[line.ID] {
		return false
	}
	return line.Sandbox == sandbox
}

// dispatch 按 modality 交付候选线路：llm（默认，含 capability 画像）之外，
// image 已接入 —— 生成类模态没有画像概念，按 priority 排序即可；额度由
// unit=image 的资源包约束（显式包全灭 → 线路停发，宁可回落不烧钱包计费）。
func (m *Module) dispatch(profile RunProfile, exclude map[string]bool, allowed map[string]bool, sandbox bool, modality string, mt bool) (lines []Candidate, stoppedModels []string, fellBack bool) {
	if modality == "" {
		modality = ModalityLLM
	}
	isLLM := modality == ModalityLLM
	// 模态筛选：llm 兼容未记录 modality 的老线路；其余按模态精确匹配
	matchModality := func(line Line) bool {
		if isLLM {
			if line.Modality == ModalityLLM || line.Modality == "" {
				return true
			}
			// 视觉画像额外把「视觉多模态」的 omni 线路纳入候选：能看图、但
			// 独立走 omni 模态桶，不进文本画像（balanced/interactive/deep）。
			return profile == ProfileVision && line.Modality == ModalityOmni && isVisionCapableOmni(line.Model)
		}
		return line.Modality == modality
	}
	now := time.Now()

	m.mu.RLock()
	packs := m.packViewsLocked(now)

	// stoppedModels: every model of an enabled line whose explicit packs are dead.
	seenModel := map[string]bool{}
	liveModel := map[string]bool{}
	for _, line := range m.state.Lines {
		if !line.Enabled || !matchModality(line) || !lineVisible(line, allowed, sandbox) {
			continue
		}
		if !m.state.providerEnabled(line.ProviderID) {
			continue
		}
		if PassesNoAutoPayg(line, packs, now) {
			liveModel[line.Model] = true
		} else if !seenModel[line.Model] {
			seenModel[line.Model] = true
			stoppedModels = append(stoppedModels, line.Model)
		}
	}

	blocked := stoppedModels[:0]
	for _, model := range stoppedModels {
		if !liveModel[model] {
			blocked = append(blocked, model)
		}
	}
	stoppedModels = blocked
	// Base order: priority asc, createdAt asc (the operator's ordering).
	// Chat dispatch only sees LLM lines (P4): other modalities (embedding /
	// tts / asr / image / 3d / omni) are managed + probed from the panel and
	// will be wired into voice scheduling in P5. Legacy lines with no
	// modality recorded default to llm.
	base := make([]dispatchLine, 0, len(m.state.Lines))
	for _, line := range m.state.Lines {
		if !line.Enabled || !matchModality(line) {
			continue
		}
		if !lineVisible(line, allowed, sandbox) {
			continue
		}
		if !m.state.providerEnabled(line.ProviderID) {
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
		// 额度停发：llm 看 token 包，image 看 unit=image，tts/asr/3d 看各自
		// 计量单位（char/second/minute/request）的显式包；包打空即停，不落入
		// 上游按量计费。
		stopped := !PassesNoAutoPayg(line, packs, now)
		if mt {
			if !isTranslationLine(line) {
				continue
			}
		} else if protected(line) && lineModality(line) != ModalityVideo && specialist.MatchString(line.Model) {
			continue
		}
		line.Billing = funding(line, packs, now)
		base = append(base, dispatchLine{
			candidate: withBucket(candidateOf(line, plain, m.providerProtocol(line.ProviderID)), m.state.bucketOf(line)),
			provider:  line.ProviderID,
			stopped:   stopped,
			urgent:    urgentExpiryMs(packs, line.ProviderID, line.Model, now) > 0,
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
		ui := math.MaxInt64
		if live[i].urgent {
			ui = 0
		}
		uj := math.MaxInt64
		if live[j].urgent {
			uj = 0
		}
		return ui < uj
	})

	// 画像是 LLM 能力概念，生成类模态没有：直接按 priority/紧急度交付
	if !isLLM {
		lines = interleaveByClass(live, urgencyClass)
		return lines, stoppedModels, false
	}

	rule, ok := profileRules[profile]
	if !ok || profile == ProfileBalanced {
		lines = withThinking(interleaveByClass(live, urgencyClass), profile)
		return lines, stoppedModels, false
	}

	accepted := make([]dispatchLine, 0, len(live))
	for _, item := range live {
		caps := CapabilitiesOf(item.candidate.Model, item.candidate.LastError)
		if rule.accept(caps) || (profile == ProfileVision && isVisionCapableOmni(item.candidate.Model)) {
			accepted = append(accepted, item)
		}
	}
	// 画像筛选后一条不剩：标签配错顶多慢一点，不能拒绝服务 —— 但回落也要挑对象。
	// 视觉专用线路被文本请求打回是 400，秒失败、错误明确，可以回；思考不可关的线路是
	// 「4 分钟 + 烧光预算 + 正文 0 字符」，回它等于把一次干净的等待换成一次空跑。
	if len(accepted) == 0 {
		fallback := make([]dispatchLine, 0, len(live))
		for _, item := range live {
			if CapabilitiesOf(item.candidate.Model, item.candidate.LastError).Thinking != ThinkingAlways {
				fallback = append(fallback, item)
			}
		}
		if len(fallback) == 0 {
			return nil, stoppedModels, false
		}
		return withThinking(interleaveByClass(fallback, urgencyClass), profile), stoppedModels, true
	}

	if rule.preferQuality {
		sort.SliceStable(accepted, func(i, j int) bool {
			ti := qualityOrder[CapabilitiesOf(accepted[i].candidate.Model, accepted[i].candidate.LastError).Tier]
			tj := qualityOrder[CapabilitiesOf(accepted[j].candidate.Model, accepted[j].candidate.LastError).Tier]
			return ti < tj
		})
		// 旗舰优先不能被跨厂商轮转抵消：按档位分组，组内再轮转。
		return withThinking(interleaveByClass(accepted, func(item dispatchLine) int {
			return qualityOrder[CapabilitiesOf(item.candidate.Model, item.candidate.LastError).Tier]
		}), profile), stoppedModels, false
	}
	return withThinking(interleaveByClass(accepted, urgencyClass), profile), stoppedModels, false
}

// lineThinkingParam 读取线路参数里显式声明的默认思考模式（params.thinkingDefault: off|on），
// 空串表示未声明。用于单条线路覆盖治理台「默认关思考」的全局策略。
func lineThinkingParam(c Candidate) string {
	if c.Params == nil {
		return ""
	}
	v, _ := c.Params["thinkingDefault"].(string)
	switch v = strings.ToLower(strings.TrimSpace(v)); v {
	case "on", "off":
		return v
	}
	return ""
}

// defaultThinkingOff 治理台全局默认：凡「思考可开关」的模型默认关思考 ——
// 治理台主要负责测通与模型资源维护，常规调度默认不烧思考预算、也不让思考吃满
// max_tokens 导致正文为空；需要思考的调用方按场景（如 deep 画像）显式开启。
// 线路参数 params.thinkingDefault=on 可单线豁免；始终思考的模型保持空（auto），
// 由上游默认处理（对 glm-5 系下发 disabled 会 400）。
func defaultThinkingOff(c Candidate) bool {
	if lineThinkingParam(c) == "on" {
		return false
	}
	return CapabilitiesOf(c.Model, c.LastError).Thinking == ThinkingToggleable
}

// withThinking 把画像的思考策略（以及治理台/线路级默认）翻译成候选上的显式指令。
// 只有「可开关」的线路才下发 off；始终思考的线路下发 off 会被上游 400。
func withThinking(lines []Candidate, profile RunProfile) []Candidate {
	rule, ok := profileRules[profile]
	if !ok || rule.thinking == "" || rule.thinking == "auto" {
		// 画像不指定思考时：默认对可开关模型关思考（线路参数 thinkingDefault=on 可豁免）。
		for i := range lines {
			caps := CapabilitiesOf(lines[i].Model, lines[i].LastError)
			switch {
			case lineThinkingParam(lines[i]) == "on" && caps.Thinking == ThinkingToggleable:
				lines[i].Thinking = "on"
			case defaultThinkingOff(lines[i]):
				lines[i].Thinking = "off"
			}
		}
		return lines
	}
	for i := range lines {
		caps := CapabilitiesOf(lines[i].Model, lines[i].LastError)
		switch rule.thinking {
		case "off":
			if caps.Thinking == ThinkingToggleable {
				lines[i].Thinking = "off"
			}
		case "on":
			lines[i].Thinking = "on"
		}
	}
	return lines
}

func candidatesOf(items []dispatchLine) []Candidate {
	out := make([]Candidate, 0, len(items))
	for _, item := range items {
		out = append(out, item.candidate)
	}
	return out
}

// interleaveProviders 按平台轮转交付候选：A1 B1 C1 A2 B2 …
//
// 单个平台内部仍保持原有顺序（优先级 / 到期紧急度），所以「同平台多条线路」的
// 相对次序不变；变化只发生在跨平台之间。没有这一步时，七牛的 10 条线路会连排
// 在列表最前面，客户端「换线路」换到的还是同一个账号，一次 429 会被放大成 10 次。
// interleaveByClass: 先按「类别」整体排序（紧急包 0 / 普通 1，或旗舰 0 /
// 标准 1 / 轻量 2），类别内再做跨厂商轮转。这样既避免同账号连排，又不会让
// 另一个平台的普通线路插到「明天就过期」的包前面，也不会让 deep 画像的
// 旗舰线路被别家的轻量线路顶掉。
func interleaveByClass(items []dispatchLine, classOf func(dispatchLine) int) []Candidate {
	if len(items) < 2 {
		return candidatesOf(items)
	}
	order := make([]int, 0, 4)
	groups := map[int][]dispatchLine{}
	for _, item := range items {
		class := classOf(item)
		if _, ok := groups[class]; !ok {
			order = append(order, class)
		}
		groups[class] = append(groups[class], item)
	}
	sort.Ints(order)
	out := make([]Candidate, 0, len(items))
	for _, class := range order {
		out = append(out, interleaveProviders(groups[class])...)
	}
	return out
}

func urgencyClass(item dispatchLine) int {
	if item.urgent {
		return 0
	}
	return 1
}

func interleaveProviders(items []dispatchLine) []Candidate {
	if len(items) < 2 {
		return candidatesOf(items)
	}
	groups := make([]*providerGroup, 0, 4)
	index := map[string]*providerGroup{}
	for _, item := range items {
		group := index[item.provider]
		if group == nil {
			group = &providerGroup{provider: item.provider}
			index[item.provider] = group
			groups = append(groups, group)
		}
		group.items = append(group.items, item)
	}
	if len(groups) == 1 {
		return candidatesOf(items)
	}
	out := make([]Candidate, 0, len(items))
	for len(out) < len(items) {
		for _, group := range groups {
			if len(group.items) == 0 {
				continue
			}
			out = append(out, group.items[0].candidate)
			group.items = group.items[1:]
		}
	}
	return out
}

type providerGroup struct {
	provider string
	items    []dispatchLine
}

func withBucket(candidate Candidate, bucket string) Candidate {
	candidate.Bucket = bucket
	return candidate
}

// bucketOf 返回一条线路所属的上游配额桶。
//
// 七牛、Kimi 这类聚合网关按「账号（UID）」计 RPM/TPM/TPD，与 Key 的条数无关，
// 所以同一平台 + 同一把 Key 的所有线路是一个桶：一条 429 就代表整桶都在限流窗口里。
// 线路自带独立 Key（覆盖平台统一 Key）时才拆成单独的桶。
func (s *stateFile) bucketOf(line Line) string {
	fingerprint := line.KeyFingerprint
	if line.KeyCipher == "" {
		if provider := s.providerOf(line.ProviderID); provider != nil {
			fingerprint = provider.KeyFingerprint
		}
	}
	if fingerprint == "" {
		fingerprint = "unkeyed"
	}
	return line.ProviderID + "#" + fingerprint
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
			// 出过内容 = 额度现在是通的：标签上的额度标记与人工停用一起恢复
			m.restoreQuotaParkLocked(line)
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
	// Raw 是上游原始响应（已脱敏、已截断）。分类结果给界面看，原文给排障看：
	// 429 到底是 RPM 打满还是 TPD 用完，只有原文里的关键词说得清。
	Raw string `json:"raw,omitempty"`
}

// bucketWide reports whether a failure condemns the whole quota bucket rather
// than one line. A rate limit, a drained balance or a dead key is a property of
// the account; a bad model name (400) or a missing model (404) is per line.
func bucketWide(kind string) bool {
	switch kind {
	case "rate", "quota", "invalid", "transient":
		return true
	}
	return false
}

// modalityScoped：余额 / 限流 / 上游抖动只牵连同模态线路，不跨模态连坐。
// 起因（2026-12-12 实测）：小米 MiMo 的付费 LLM 余额为 0（402），同一 Key 下
// 的免费 TTS 明明可用，却因为按桶扩散被一起判成 exhausted，白丢一天额度。
// 凭证失效（invalid）仍然整账号扩散——Key 死了，哪个模态都跑不了。
func modalityScoped(kind string) bool {
	switch kind {
	case "rate", "quota", "transient":
		return true
	}
	return false
}

// lineModality：存量线路可能没写 modality，按默认 LLM 处理，避免空串被当成新模态。
func lineModality(l Line) string {
	if l.Modality == "" {
		return ModalityLLM
	}
	return l.Modality
}

// MarkFailure mirrors markPoolFailure: invalid→invalid, quota→exhausted,
// everything else→cooling, with an absolute cooldown deadline.
//
// 同一配额桶的线路一起冷却：七牛这类网关按账号限流，逐条上报会把「一次 429」
// 放大成「十次 429」，而且每多试一条就把限流窗口再打满一点。只有真正按线路
// 归属的错误（模型名 / 参数）才不牵连同桶兄弟。
// 但余额 / 限流 / 抖动按模态隔离：LLM 的 402 不该连坐同 Key 的免费 TTS。
// 凭证失效（invalid）例外，仍然整桶扩散。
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
	info.Message = trimRunes(info.Message, 300)
	info.Raw = trimRunes(info.Raw, 300)
	return m.mutate(func(s *stateFile) {
		now := time.Now()
		until := now.Add(time.Duration(info.CooldownMs) * time.Millisecond)
		var bucket, failedModality string
		for i := range s.Lines {
			if s.Lines[i].ID == keyID {
				if info.Kind == "free-exhausted" || info.Kind == "missing-meter" {
					s.Lines[i].Billing = &BillingFunding{Mode: "payg-or-unknown"}
				}
				bucket = s.bucketOf(s.Lines[i])
				failedModality = lineModality(s.Lines[i])
				break
			}
		}
		spread := bucket != "" && bucketWide(info.Kind) && !strings.Contains(info.Raw, "SetLimitExceeded")
		scopeByModality := modalityScoped(info.Kind)
		for i := range s.Lines {
			line := &s.Lines[i]
			sameLine := line.ID == keyID
			if !sameLine {
				if !(spread && s.bucketOf(*line) == bucket) {
					continue
				}
				if scopeByModality && lineModality(*line) != failedModality {
					continue
				}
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
			// 只有真正失败的那条线记一次失败；同桶兄弟只是被带着冷却，
			// 否则一次 429 会让十条线的 failCount 一起跳，成功率报表就失真了。
			if sameLine {
				line.FailCount++
				line.LastError = info.Message
				line.LastErrorAt = &now
				if info.Raw != "" {
					line.LastRawError = info.Raw
				}
				// 额度用尽：标签挂上停用标记，面板上一眼看出这条线为什么不出货。
				// 只标真正失败的那条：同桶兄弟虽然被带着冷却，但它们没报过错。
				if info.Kind == "quota" {
					line.Label = markQuotaParked(line.Label)
					m.auditLocked("mark-quota-park", KindLine, line.ID, line.Label, map[string]any{"label": line.Label})
				}
			}
			line.UpdatedAt = now
		}
	})
}

func trimRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// NextReadyAt 返回「池子里最快哪一刻会有线路恢复」。
//
// 只在 dispatch 一条候选都给不出时用得上：以前这种时候客户端只能报「所有模型线路
// 都不可用」，其实再等十几秒就恢复了。有了这个时间点，调用方可以等一小会儿再试，
// 而不是把一个本来能成的节点判死。
//
// 只统计该项目、该模态真正可能拿到的线路：不能拿没权限/沙箱不可见的线路去算
// retryAfterMs，也不该让 TTS 请求等 LLM 的冷却。
func (m *Module) NextReadyAt(project Project, modality string, now time.Time) (time.Time, bool) {
	if modality == "" {
		modality = ModalityLLM
	}
	allowed := allowedLineSet(project)
	isLLM := modality == ModalityLLM
	m.mu.RLock()
	defer m.mu.RUnlock()
	packs := m.packViewsLocked(now)
	var soonest time.Time
	found := false
	for _, line := range m.state.Lines {
		if !line.Enabled || !m.state.providerEnabled(line.ProviderID) {
			continue
		}
		if isLLM {
			if line.Modality != ModalityLLM && line.Modality != "" {
				continue
			}
		} else if line.Modality != modality {
			continue
		}
		if !lineVisible(line, allowed, project.Sandbox) {
			continue
		}
		if keySource(line, m.state.Providers) == "none" {
			continue
		}
		if !PassesNoAutoPayg(line, packs, now) || line.Status != StatusCooling || line.CooldownUntil == nil {
			continue
		}
		until := *line.CooldownUntil
		if !until.After(now) {
			continue
		}
		if !found || until.Before(soonest) {
			soonest = until
			found = true
		}
	}
	return soonest, found
}

// ---- failure classification (classifyLlmFailure) ----------------------------

// quotaPattern 只认「额度本身没了」这类词。
//
// "usage limit" / "has been paused" 是火山方舟额度封顶的说法，例如
//
//	{"code":"SetLimitExceeded","message":"Your account [..] has reached the set usage limit
//	 for the [deepseek-v4-flash-ga] model, and the model service has been paused."}
//
// 它必须归为 quota（冷却到次日、需要人去提额），而不是 rate（一分钟后重试）——否则每次
// 生成都会先白打两条必然 429 的线路。注意不要顺手加 "exceeded"：RPM/TPM 的报文里也有
// "rate limit exceeded"，那会把一分钟的限流误判成封一整天。
var quotaPattern = regexp.MustCompile(`(?i)quota|insufficient|billing|arrears|credit|usage limit|has been paused|service has been paused|额度|余额|配额|欠费|用尽`)

// modelPattern 只认「模型名/模型能力不被接受」的明确说法。
// 不能用裸 model：普通 400（如 "model produced invalid content"）会被误判成
// 模型级故障，白冷却一条本来只是参数错误的线路一小时。
var modelPattern = regexp.MustCompile(`(?i)(unknown|invalid|unsupported|no such)\s+(model|模型)|(model|模型)[^.\n]{0,40}(does not exist|not found|unsupported|不存在|不支持|未找到)|model_not_found|模型不存在|不支持的模型`)

// ClassifyFailure translates an upstream status + body into "switch line? how
// long to cool down?". Only words about quota itself count as quota —
// "并发数超过限制" is rate limiting, not a drained account.
func ClassifyFailure(status int, body string, now time.Time) FailureInfo {
	if strings.Contains(strings.ToLower(body), "location is not supported") {
		return FailureInfo{Kind: "region", Switchable: true, CooldownMs: 6 * 3600000, Message: "出口地区不受支持"}
	}
	if strings.Contains(body, "SetLimitExceeded") {
		return FailureInfo{Kind: "quota", Switchable: true, CooldownMs: 365 * 86400000, Message: "免费额度已耗尽", Raw: body}
	}
	if freeExhausted(status, body) {
		return FailureInfo{Kind: "free-exhausted", Switchable: true, CooldownMs: 86400000, Message: "免费额度耗尽", Raw: body}
	}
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
		return FailureInfo{Kind: "quota", Switchable: true, CooldownMs: 7 * 86400000, Message: "账户余额不足（402）"}
	case status == 403:
		if quotaish {
			return FailureInfo{Kind: "quota", Switchable: true, CooldownMs: toMidnight(), Message: "额度用尽或账号被限制（403）"}
		}
		// 403 多是「这个 Key 没有该模型的权限」，属于单线路问题：
		// 归 invalid 会按账号桶把所有模态一起拉黑 6 小时，代价过大。
		return FailureInfo{Kind: "model", Switchable: true, CooldownMs: 2 * 3600_000, Message: "该 Key 没有此模型的权限（403）"}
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
		// 429 的冷却必须对齐限流窗口。原来的固定 20s 是按「并发撞车」估的，
		// 但七牛（UID 级）、Kimi 这类网关给的是 RPM/TPM 分钟窗，20s 之后配额
		// 往往还在同一个窗口里没恢复 —— 冷却一结束就再撞一次，形成越试越限的循环。
		concurrent := regexp.MustCompile(`(?i)concurren|并发|parallel`).MatchString(text)
		frequent := regexp.MustCompile(`(?i)频繁|frequent|too many|throttl|qps`).MatchString(text)
		busy := regexp.MustCompile(`(?i)访问量|繁忙|busy|overload|too\s+many\s+visitors|1305`).MatchString(text)
		daily := regexp.MustCompile(`(?i)\bTPD\b|daily|per\s*day|每日|当天`).MatchString(text)
		perMinute := regexp.MustCompile(`(?i)\bRPM\b|\bTPM\b|per\s*minute|rated?\s*limit|UID`).MatchString(text)
		tokensPerMinute := regexp.MustCompile(`(?i)\bTPM\b|每分钟.{0,6}token|token.{0,6}每分钟`).MatchString(text)

		// 下一个整分 + 1.5s 抖动：窗口从上游的整分开始计，对齐到边界才不会
		// 在「第 59 秒」醒过来又立刻撞上同一分钟。
		nextWindow := func() int64 {
			return now.Truncate(time.Minute).Add(time.Minute).Add(1500 * time.Millisecond).Sub(now).Milliseconds()
		}
		windowSeconds := func(ms int64) string {
			return strconv.FormatInt((ms+999)/1000, 10)
		}

		if daily {
			ms := toMidnight()
			return FailureInfo{
				Kind: "quota", Switchable: true, CooldownMs: ms,
				Message: "触发限流（429·TPD）：该账号当日 Token 额度已用完，明天 0 点恢复",
			}
		}
		ms := nextWindow()
		if tokensPerMinute {
			// TPM 窗口偏 60s 整，宁可比 RPM 多等半个窗口
			ms = maxInt64(ms, 60_000)
		}
		message := "触发限流（429·RPM）：该账号每分钟请求数已满，约 " + windowSeconds(ms) + " 秒后自动恢复"
		switch {
		case concurrent:
			message = "并发超限（429）：同一账号同时请求太多，约 " + windowSeconds(ms) + " 秒后自动恢复"
		case busy:
			message = "平台当前繁忙（429）：该模型排队的人多，约 " + windowSeconds(ms) + " 秒后自动恢复"
		case frequent && !perMinute:
			message = "请求过于频繁（429）：该账号有频率限制，约 " + windowSeconds(ms) + " 秒后自动恢复"
		}
		return FailureInfo{Kind: "rate", Switchable: true, CooldownMs: ms, Message: message}
	case status >= 500:
		return FailureInfo{Kind: "transient", Switchable: true, CooldownMs: 60_000, Message: "平台服务异常（" + strconv.Itoa(status) + "）"}
	case status == 0:
		// Timeout / unreachable, decided in llm.ts: transient, 30s.
		return FailureInfo{Kind: "transient", Switchable: true, CooldownMs: 30_000, Message: "响应超时或无法连接"}
	default:
		return FailureInfo{Kind: "client", Switchable: true, CooldownMs: 30_000, Message: "接口返回 " + strconv.Itoa(status)}
	}
}
