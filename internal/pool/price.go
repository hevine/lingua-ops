// Versioned price table for the cost panel.
//
// Money is never inferred from the model name: a price row is keyed by
// (model, unit) and carries an effectiveFrom timestamp, so re-pricing a model
// does not rewrite history. Rows marked Placeholder are the "上线先用占位价"
// ones from decision D-005 — the panel must label them so nobody mistakes them
// for official billing numbers.
package pool

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
)

// PriceEntry is one versioned unit price. For unit=token InputPerM/OutputPerM
// are yuan per million tokens; for every other unit PerUnit is yuan per unit
// (one image, one char, one second).
type PriceEntry struct {
	ID         string  `json:"id"`
	Model      string  `json:"model"` // 模型名；"*" 为该单位的兜底价
	ProviderID string  `json:"providerId,omitempty"`
	Unit       string  `json:"unit"` // token | char | image | second | request
	InputPerM  float64 `json:"inputPerM"`
	// InputCacheHitPerM 是缓存命中输入价（元/百万 token）；0 表示未单独定价，
	// 按 InputPerM 计。MiMo 等平台的命中价只有未命中的 1/5，不建模会明显高估。
	InputCacheHitPerM float64   `json:"inputCacheHitPerM,omitempty"`
	OutputPerM        float64   `json:"outputPerM"`
	PerUnit           float64   `json:"perUnit"`
	Currency          string    `json:"currency"`
	EffectiveFrom     time.Time `json:"effectiveFrom"`
	Placeholder       bool      `json:"placeholder"`
	Note              string    `json:"note,omitempty"`
}

type priceStore struct {
	path string

	mu      sync.RWMutex
	entries []PriceEntry
}

// defaultPrices are placeholders, not vendor quotes: enough to make the cost
// panel numeric on day one. Replacing them is a PUT /api/pool/prices away.
func defaultPrices(now time.Time) []PriceEntry {
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	return []PriceEntry{
		{
			ID: "price-llm-default", Model: "*", Unit: "token", InputPerM: 0.5, OutputPerM: 2,
			Currency: "CNY", EffectiveFrom: from, Placeholder: true,
			Note: "占位价：0.5 / 2 元每百万输入输出 token，拿到官方报价后补录",
		},
		{
			ID: "price-image-seedream", Model: "doubao-seedream-5.0-flash", Unit: "image",
			PerUnit: 0.12, Currency: "CNY", EffectiveFrom: from, Placeholder: false,
			Note: "方舟按量单价 0.12 元/张（Agent Plan 60 AFP/张：首月 49.9 元 ≈ 0.03 元，续费 200 元/92,000 AFP ≈ 0.13 元）",
		},
		{
			ID: "price-image-wan", Model: "wan2.7-image", Unit: "image",
			PerUnit: 0.053, Currency: "CNY", EffectiveFrom: from, Placeholder: false,
			Note: "千问 Essential 实测：45,000 Credits 用掉 60.01 出两张 ≈ 30 Credits/张；续费 79 元/月 ÷ 45,000 × 30 ≈ 0.053 元/张（首月 39.5 元 ≈ 0.026；按量口径约 0.20）",
		},
		{
			ID: "price-image-default", Model: "*", Unit: "image",
			PerUnit: 0.12, Currency: "CNY", EffectiveFrom: from, Placeholder: true,
			Note: "占位价：未知生图模型一律按 0.12 元/张估",
		},
		{
			ID: "price-tts-doubao", Model: "doubao-seed-tts-2.0", Unit: "char",
			PerUnit: 0.00006, Currency: "CNY", EffectiveFrom: from, Placeholder: false,
			Note: "豆包 Seed-TTS 2.0：60 元/百万字符",
		},
		{
			ID: "price-tts-bridge", Model: "baodian-voice-bridge", Unit: "char",
			PerUnit: 0.00006, Currency: "CNY", EffectiveFrom: from, Placeholder: true,
			Note: "占位价：宝典桥接音色按豆包同价估，实际由宝典侧账单决定",
		},
		// 小米 MiMo：2026-12 定价，Pro/Flash 沿用 V2.5 官方价（≤256K、未命中缓存）；
		// TTS 系列限时免费，按 0 元登记，账单页会显示为免费。
		{
			ID: "price-llm-mimo-flash", Model: "mimo-v2.6-flash", Unit: "token",
			InputPerM: 0.7, InputCacheHitPerM: 0.14, OutputPerM: 2.1, Currency: "CNY", EffectiveFrom: from,
			Note: "MiMo 官方价：输入 0.7（命中缓存 0.14）/ 输出 2.1 元每百万 tokens（≤256K）",
		},
		{
			ID: "price-llm-mimo-pro", Model: "mimo-v2.6-pro", Unit: "token",
			InputPerM: 7, InputCacheHitPerM: 1.4, OutputPerM: 21, Currency: "CNY", EffectiveFrom: from,
			Note: "MiMo 官方价：输入 7（命中缓存 1.4）/ 输出 21 元每百万 tokens（≤256K）",
		},
		{
			ID: "price-tts-mimo-v25", Model: "mimo-v2.5-tts", Unit: "char",
			PerUnit: 0, Currency: "CNY", EffectiveFrom: from,
			Note: "小米 MiMo TTS 限时免费",
		},
		{
			ID: "price-tts-mimo-v25-design", Model: "mimo-v2.5-tts-voicedesign", Unit: "char",
			PerUnit: 0, Currency: "CNY", EffectiveFrom: from,
			Note: "小米 MiMo TTS 音色设计限时免费",
		},
		{
			ID: "price-tts-mimo-v25-clone", Model: "mimo-v2.5-tts-voiceclone", Unit: "char",
			PerUnit: 0, Currency: "CNY", EffectiveFrom: from,
			Note: "小米 MiMo TTS 音色克隆限时免费",
		},
		{
			ID: "price-tts-mimo-v2", Model: "mimo-v2-tts", Unit: "char",
			PerUnit: 0, Currency: "CNY", EffectiveFrom: from,
			Note: "小米 MiMo TTS 限时免费",
		},
	}
}

func newPriceStore(dir string) (*priceStore, error) {
	p := &priceStore{path: filepath.Join(dir, "prices.json")}
	raw, err := os.ReadFile(p.path)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, apperr.Wrap("pool_price_read", "无法读取价格表", err)
		}
		p.entries = defaultPrices(time.Now())
		if err := writeJSONAtomic(p.path, p.entries); err != nil {
			return nil, err
		}
		return p, nil
	}
	if err := json.Unmarshal(raw, &p.entries); err != nil {
		// 手工改坏价格表不能把治理台整体拖住：记一条空表，面板显示「待录入」
		p.entries = nil
	}
	return p, nil
}

// List returns a copy sorted by unit then model, so the panel renders stably.
func (p *priceStore) List() []PriceEntry {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]PriceEntry, len(p.entries))
	copy(out, p.entries)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Unit != out[j].Unit {
			return out[i].Unit < out[j].Unit
		}
		return out[i].Model < out[j].Model
	})
	return out
}

// Replace swaps the whole table (the panel PUTs the full list — no partial
// patch, because a half-updated price table is worse than a rejected one).
func (p *priceStore) Replace(entries []PriceEntry) error {
	clean := make([]PriceEntry, 0, len(entries))
	for _, entry := range entries {
		entry.Model = strings.TrimSpace(entry.Model)
		entry.Unit = strings.TrimSpace(entry.Unit)
		entry.ProviderID = strings.TrimSpace(entry.ProviderID)
		entry.Note = strings.TrimSpace(entry.Note)
		if entry.Model == "" {
			return apperr.Invalid("invalid_price", "价格行必须填模型名（通配用 *）")
		}
		if entry.Unit == "" {
			entry.Unit = "token"
		}
		if !validUnits[entry.Unit] {
			return apperr.Invalid("invalid_price", "unit 只支持 token/char/second/minute/image/request/credit")
		}
		if entry.Currency == "" {
			entry.Currency = "CNY"
		}
		if entry.EffectiveFrom.IsZero() {
			entry.EffectiveFrom = time.Now()
		}
		if entry.ID == "" {
			entry.ID = "price-" + entry.Unit + "-" + entry.Model + "-" + entry.EffectiveFrom.Format("20060102")
		}
		clean = append(clean, entry)
	}
	if err := writeJSONAtomic(p.path, clean); err != nil {
		return err
	}
	p.mu.Lock()
	p.entries = clean
	p.mu.Unlock()
	return nil
}

// resolveAt picks the newest row that is already effective at `at`.
// Exact model beats provider match beats "*"; a future-dated row is ignored
// until its effectiveFrom arrives, so补录新价不会改写历史。
func (p *priceStore) resolveAt(model, providerID, unit string, at time.Time) (PriceEntry, bool) {
	if unit == "" {
		unit = "token"
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	var best PriceEntry
	bestScore := -1
	found := false
	for _, entry := range p.entries {
		if entry.Unit != unit || entry.EffectiveFrom.After(at) {
			continue
		}
		score := -1
		switch {
		case entry.Model == model && (entry.ProviderID == "" || entry.ProviderID == providerID):
			score = 3
		case entry.Model == model:
			score = 2
		case entry.Model == "*" && (entry.ProviderID == "" || entry.ProviderID == providerID):
			score = 1
		case entry.Model == "*":
			score = 0
		}
		if score < 0 {
			continue
		}
		if !found || score > bestScore || (score == bestScore && entry.EffectiveFrom.After(best.EffectiveFrom)) {
			best = entry
			bestScore = score
			found = true
		}
	}
	return best, found
}

// ---- module surface ---------------------------------------------------------

// ListPrices feeds GET /api/pool/prices.
func (m *Module) ListPrices() []PriceEntry { return m.prices.List() }

// ReplacePrices feeds PUT /api/pool/prices.
func (m *Module) ReplacePrices(entries []PriceEntry) error { return m.prices.Replace(entries) }
