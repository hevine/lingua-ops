package pool

import (
	"net/url"
	"regexp"
	"strings"
	"time"
)

type BillingFunding struct {
	PackUnit          string     `json:"packUnit,omitempty"`
	Mode              string     `json:"mode"`
	Proof             string     `json:"proof,omitempty"`
	ConfirmedAt       *time.Time `json:"confirmedAt,omitempty"`
	PackExpiresAt     *time.Time `json:"packExpiresAt,omitempty"`
	PackRemainingEst  int64      `json:"packRemainingEst,omitempty"`
	PackIDs           []string   `json:"packIds,omitempty"`
	UpstreamAutoPause string     `json:"upstreamAutoPause,omitempty"`
	Note              string     `json:"note,omitempty"`
}

var specialist = regexp.MustCompile(`(?i)ocr|qwen-mt|decision-model|qwen-audio|embedding|rerank|wan.*video|wanx-style-repaint|wanx-sketch|guardrail|moderation|xing4\.1-preview`)

func isTranslationLine(l Line) bool {
	if l.ProviderID != "qwen-ai" || lineModality(l) != "llm" {
		return false
	}
	switch l.Model {
	case "qwen-mt-lite", "qwen-mt-flash", "qwen-mt-plus":
		return true
	}
	return false
}
func protected(l Line) bool {
	switch lineModality(l) {
	case "llm", "image", "video", "omni":
		return true
	}
	return false
}

// Bind static exemptions to the provider and endpoint, never a model name alone.
func officialFree(l Line) bool {
	u, err := url.Parse(l.BaseURL)
	if err != nil || u.Scheme != "https" || u.User != nil || lineModality(l) != "llm" {
		return false
	}
	switch l.ProviderID {
	case "openrouter":
		return u.Host == "openrouter.ai" && (strings.HasSuffix(l.Model, ":free") || l.Model == "openrouter/free")
	case "zhipu":
		return u.Host == "open.bigmodel.cn" && (l.Model == "glm-4-flash" || l.Model == "glm-4v-flash")
	case "zai-intl":
		return u.Host == "api.z.ai" && (l.Model == "glm-4.7-flash" || l.Model == "glm-4.5-flash" || l.Model == "glm-4.6v-flash")
	}
	return false
}
func funding(l Line, packs []PackView, now time.Time) *BillingFunding {
	b := l.Billing
	mode := ""
	if b != nil {
		mode = b.Mode
		switch mode {
		case "free-model":
			if b.Proof == "official-free-list" {
				return b
			}
			return nil
		case "free-tier-only":
			if b.ConfirmedAt != nil && !b.ConfirmedAt.After(now) && (b.PackExpiresAt == nil || b.PackExpiresAt.After(now) && b.PackRemainingEst > 0) {
				return b
			}
			return nil
		case "trial-pack", "free-credit", "subscription":
		default:
			return nil
		}
	}
	if b == nil && officialFree(l) {
		return &BillingFunding{Mode: "free-model", Proof: "official-free-list"}
	}
	if l.ProviderID == "qwen-ai" && mode == "" {
		return nil
	}
	for _, p := range packs {
		if !p.Enabled || p.RemainingTokens <= 0 || !p.ExpiresAt.After(now) || p.SnapshotAt.After(now) || !packCovers(p.Pack, l.ProviderID, l.Model) {
			continue
		}
		if p.Modality != "" && p.Modality != lineModality(l) {
			continue
		}
		unit := p.Unit
		if unit == "" {
			unit = "token"
		}
		valid := unit == "token" || unit == "credit"
		switch lineModality(l) {
		case "image":
			valid = unit == "image" || unit == "credit" || (unit == "token" && p.Modality == "image" && l.ProviderID == "volcano-ark" && strings.HasPrefix(l.Model, "doubao-seedream-"))
		case "video":
			valid = modalityUnits("video")[unit] || (unit == "token" && p.Modality == "video" && l.ProviderID == "volcano-ark" && strings.HasPrefix(l.Model, "doubao-seedance-"))
		}
		if !valid {
			continue
		}
		if mode == "" {
			mode = "trial-pack"
			if unit == "credit" {
				mode = "free-credit"
			}
		}
		return &BillingFunding{PackUnit: unit, Mode: mode, Proof: "pack-ledger", PackIDs: []string{p.ID}, PackExpiresAt: &p.ExpiresAt, PackRemainingEst: p.RemainingTokens}
	}
	return nil
}
func PassesNoAutoPayg(l Line, p []PackView, now time.Time) bool {
	return !packStopForModality(p, l, lineModality(l), now) && (!protected(l) || funding(l, p, now) != nil)
}
func freeExhausted(status int, body string) bool {
	s := strings.ToLower(body)
	return status == 403 && (strings.Contains(s, "freetieronly") || strings.Contains(s, "free quota exhausted"))
}
