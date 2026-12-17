// Cost engine for the 【LanguTV 成本管理】 panel.
//
// It always reports three numbers side by side (decision D-005):
//   - EquivalentCost: 按官方按量单价折算的金额，面板默认列，用来横向比较；
//   - QuotaTokens/QuotaUnits: 资源包内实际消耗的额度（不是当期现金）；
//   - CashOut: 包外溢出的那部分才折算成现金 —— 图像套餐耗尽后按决策停图，
//     所以这一列正常情况下应当一直是 0。
//
// Missing prices are never silently treated as zero: the row is counted into
// UnpricedCalls and the panel shows 「待录入」.
package pool

import (
	"math"
	"sort"
	"strings"
	"time"
)

// CostQuery is the GET /api/pool/cost request.
type CostQuery struct {
	Project string
	Days    int
	GroupBy string // node | lang | model | modality
}

// CostTotals is the three-column money view plus its quota counterpart.
type CostTotals struct {
	EquivalentCost  float64          `json:"equivalentCost"`
	CashOut         float64          `json:"cashOut"`
	QuotaTokens     int64            `json:"quotaTokens"`
	QuotaUnits      map[string]int64 `json:"quotaUnits"`
	Calls           int64            `json:"calls"`
	UnpricedCalls   int64            `json:"unpricedCalls"`
	PlaceholderCost float64          `json:"placeholderCost"`
}

// CostRow is one line of the breakdown (a node / language / model / modality).
type CostRow struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	CostTotals
}

// CostDay is the daily trend point.
type CostDay struct {
	Date           string  `json:"date"`
	EquivalentCost float64 `json:"equivalentCost"`
	QuotaTokens    int64   `json:"quotaTokens"`
	Calls          int64   `json:"calls"`
}

// ImageWatermark answers "现在的出图速度，套餐哪天用完".
type ImageWatermark struct {
	Model             string  `json:"model"`
	Used              int64   `json:"used"`
	Capacity          int64   `json:"capacity"`
	Remaining         int64   `json:"remaining"`
	DailyAvg          float64 `json:"dailyAvg"`
	ProjectedStopDate string  `json:"projectedStopDate"`
}

// CostReport is the whole panel payload.
type CostReport struct {
	Project     string           `json:"project"`
	Aliases     []string         `json:"aliases"`
	Days        int              `json:"days"`
	GroupBy     string           `json:"groupBy"`
	GeneratedAt time.Time        `json:"generatedAt"`
	Summary     CostTotals       `json:"summary"`
	Rows        []CostRow        `json:"rows"`
	DaysTrend   []CostDay        `json:"daysTrend"`
	Image       []ImageWatermark `json:"image"`
	Prices      []PriceEntry     `json:"prices"`
	Missing     []string         `json:"missingPrices"`
}

// canonicalProject merges the two ids the same project registered under
// (`languageTV` before the rebrand, `langutv` after) so历史账不会凭空少一半。
func canonicalProject(id string) string {
	lower := strings.ToLower(strings.TrimSpace(id))
	if lower == "languagetv" || lower == "language-tv" || lower == "langutv" {
		return "langutv"
	}
	return lower
}

var nodeLabels = map[string]string{
	"concept": "创意", "script": "剧本", "storyboard": "分镜",
	"voice": "配音", "video": "成片", "translate": "翻译", "keyframe": "关键帧",
}

func labelFor(groupBy, key string) string {
	switch groupBy {
	case "node":
		if label, ok := nodeLabels[key]; ok {
			return label
		}
	case "lang":
		if label, ok := map[string]string{"ja": "日语", "ko": "韩语", "en": "英语"}[key]; ok {
			return label
		}
	}
	return key
}

type unitBucket struct {
	used            int64
	cost            float64
	placeholderCost float64
}

// CostReport aggregates the usage ledger into money. It reads only; nothing
// here mutates pack state or line cooldown.
func (m *Module) CostReport(q CostQuery) CostReport {
	days := q.Days
	if days <= 0 {
		days = 30
	}
	if days > 180 {
		days = 180
	}
	groupBy := q.GroupBy
	if groupBy != "lang" && groupBy != "model" && groupBy != "modality" {
		groupBy = "node"
	}
	now := time.Now()
	startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	cutoff := startOfToday.AddDate(0, 0, -days+1)

	records := m.usage.snapshot()

	m.mu.RLock()
	modalityByLine := make(map[string]string, len(m.state.Lines))
	for _, line := range m.state.Lines {
		modalityByLine[line.ID] = line.Modality
	}
	packs := append([]Pack(nil), m.state.Packs...)
	m.mu.RUnlock()

	summary := CostTotals{QuotaUnits: map[string]int64{}}
	rowTotals := map[string]*CostTotals{}
	dayTotals := map[string]*CostDay{}
	unitBuckets := map[string]*unitBucket{}
	missing := map[string]bool{}

	wantProject := canonicalProject(q.Project)
	for _, record := range records {
		if record.Sandbox || record.Ts.Before(cutoff) {
			continue
		}
		if wantProject != "" && canonicalProject(record.Project) != wantProject {
			continue
		}
		unit := record.Unit
		if unit == "" {
			unit = "token"
		}
		cost, placeholder, priced := m.recordCost(record, unit)
		if !priced {
			missing[record.Model+"|"+unit] = true
		}

		// 分组键
		var key string
		switch groupBy {
		case "lang":
			key = record.Lang
			if key == "" {
				key = "(未标注)"
			}
		case "model":
			key = record.Model
			if key == "" {
				key = "(unknown)"
			}
		case "modality":
			key = modalityByLine[record.KeyID]
			if key == "" {
				key = inferModality(unit, record.Kind)
			}
		default:
			key = record.Node
			if key == "" {
				key = record.Kind
			}
			if key == "" {
				key = "unspecified"
			}
		}
		row, ok := rowTotals[key]
		if !ok {
			row = &CostTotals{QuotaUnits: map[string]int64{}}
			rowTotals[key] = row
		}
		day := record.Ts.Local().Format("2006-01-02")
		trend, ok := dayTotals[day]
		if !ok {
			trend = &CostDay{Date: day}
			dayTotals[day] = trend
		}

		amount := record.Amount
		if unit == "token" {
			amount = record.PromptTokens + record.CompletionTokens
		}
		// 非 token 用量未上报（amount=0）就按 0 计，不再虚构 1 个单位：
		// 免费模型无所谓，收费模型会因此少算真实消耗。

		bucketKey := record.Model + "|" + unit
		bucket, ok := unitBuckets[bucketKey]
		if !ok {
			bucket = &unitBucket{}
			unitBuckets[bucketKey] = bucket
		}
		bucket.used += amount

		if !priced {
			summary.UnpricedCalls++
			row.UnpricedCalls++
		} else {
			summary.EquivalentCost += cost
			row.EquivalentCost += cost
			trend.EquivalentCost += cost
			bucket.cost += cost
			if placeholder {
				summary.PlaceholderCost += cost
				row.PlaceholderCost += cost
				bucket.placeholderCost += cost
			}
		}
		summary.Calls++
		row.Calls++
		trend.Calls++
		if unit == "token" {
			summary.QuotaTokens += amount
			row.QuotaTokens += amount
			trend.QuotaTokens += amount
		} else {
			summary.QuotaUnits[unit] += amount
			row.QuotaUnits[unit] += amount
		}
	}

	// 包外现金：只有「同一模型同一单位的用量超过已登记资源包总量」时才可能产生。
	// 图像按决策停图，这一列常态应为 0；LLM token 包打空后才会出现。
	capacityByBucket := packCapacity(packs)
	for key, bucket := range unitBuckets {
		capacity := capacityFor(capacityByBucket, key)
		if capacity <= 0 || bucket.used <= capacity {
			continue
		}
		overflow := float64(bucket.used-capacity) / float64(bucket.used)
		summary.CashOut += bucket.cost * overflow
	}

	report := CostReport{
		Project:     q.Project,
		Aliases:     []string{"languageTV", "langutv"},
		Days:        days,
		GroupBy:     groupBy,
		GeneratedAt: now,
		Summary:     summary,
		Prices:      m.prices.List(),
	}
	report.Rows = make([]CostRow, 0, len(rowTotals))
	for key, totals := range rowTotals {
		report.Rows = append(report.Rows, CostRow{Key: key, Label: labelFor(groupBy, key), CostTotals: *totals})
	}
	sort.SliceStable(report.Rows, func(i, j int) bool {
		if report.Rows[i].EquivalentCost != report.Rows[j].EquivalentCost {
			return report.Rows[i].EquivalentCost > report.Rows[j].EquivalentCost
		}
		return report.Rows[i].Calls > report.Rows[j].Calls
	})
	for _, trend := range dayTotals {
		report.DaysTrend = append(report.DaysTrend, *trend)
	}
	sort.SliceStable(report.DaysTrend, func(i, j int) bool {
		return report.DaysTrend[i].Date < report.DaysTrend[j].Date
	})
	report.Missing = make([]string, 0, len(missing))
	for key := range missing {
		report.Missing = append(report.Missing, key)
	}
	sort.Strings(report.Missing)
	report.Image = imageWatermarks(packs, unitBuckets, cutoff, days, now)
	// 数值精度：前端显示两位小数，后端先收敛，避免 0.30000000000000004 这类噪声
	report.Summary.EquivalentCost = round4(report.Summary.EquivalentCost)
	report.Summary.CashOut = round4(report.Summary.CashOut)
	for i := range report.Rows {
		report.Rows[i].EquivalentCost = round4(report.Rows[i].EquivalentCost)
	}
	for i := range report.DaysTrend {
		report.DaysTrend[i].EquivalentCost = round4(report.DaysTrend[i].EquivalentCost)
	}
	return report
}

// recordCost prices one record; priced=false means「价格表还没录入」。
func (m *Module) recordCost(record UsageRecord, unit string) (cost float64, placeholder bool, priced bool) {
	entry, ok := m.prices.resolveAt(record.Model, record.ProviderID, unit, record.Ts)
	if !ok {
		return 0, false, false
	}
	if unit == "token" {
		hit := record.CacheHitTokens
		if hit < 0 {
			hit = 0
		}
		if hit > record.PromptTokens {
			hit = record.PromptTokens
		}
		miss := record.PromptTokens - hit
		hitPrice := entry.InputCacheHitPerM
		if hitPrice <= 0 {
			hitPrice = entry.InputPerM
		}
		cost = float64(miss)/1e6*entry.InputPerM +
			float64(hit)/1e6*hitPrice +
			float64(record.CompletionTokens)/1e6*entry.OutputPerM
	} else {
		amount := record.Amount
		if amount < 0 {
			amount = 0
		}
		cost = float64(amount) * entry.PerUnit
	}
	return cost, entry.Placeholder, true
}

// packCapacity sums the registered grant per (model|unit) bucket.
func packCapacity(packs []Pack) map[string]int64 {
	out := map[string]int64{}
	for _, pack := range packs {
		if !pack.Enabled {
			continue
		}
		unit := pack.Unit
		if unit == "" {
			unit = "token"
		}
		if pack.Model == "*" {
			// 通配包不归属具体模型：按单位记一个「通用容量」，拼接时补上
			out["*|"+unit] += pack.InitialTokens
			continue
		}
		out[pack.Model+"|"+unit] += pack.InitialTokens
	}
	return out
}

// capacityFor 取具体模型的容量，加上按单位登记的通配包。
func capacityFor(capacity map[string]int64, bucketKey string) int64 {
	parts := strings.SplitN(bucketKey, "|", 2)
	if len(parts) != 2 {
		return 0
	}
	return capacity[bucketKey] + capacity["*|"+parts[1]]
}

func imageWatermarks(
	packs []Pack,
	buckets map[string]*unitBucket,
	cutoff time.Time,
	days int,
	now time.Time,
) []ImageWatermark {
	capacity := packCapacity(packs)
	models := map[string]int64{}
	for key, bucket := range buckets {
		parts := strings.SplitN(key, "|", 2)
		if len(parts) == 2 && parts[1] == "image" {
			models[parts[0]] += bucket.used
		}
	}
	// 日均按窗口内「已过去的天数」摊，不到一天算一天，避免首日把日均吹成天文数字
	elapsedDays := math.Ceil(now.Sub(cutoff).Hours() / 24)
	if elapsedDays < 1 {
		elapsedDays = 1
	}
	if float64(days) < elapsedDays {
		elapsedDays = float64(days)
	}
	// 没有出图就不返回水位，避免面板出现空盘子
	out := make([]ImageWatermark, 0, len(models))
	for model, used := range models {
		cap := capacityFor(capacity, model+"|image")
		dailyAvg := float64(used) / elapsedDays
		remaining := cap - used
		if remaining < 0 {
			remaining = 0
		}
		stopDate := ""
		if cap > 0 {
			if remaining == 0 {
				stopDate = now.Format("2006-01-02")
			} else if dailyAvg > 0 {
				stopDate = now.AddDate(0, 0, int(math.Ceil(float64(remaining)/dailyAvg))).Format("2006-01-02")
			}
		}
		out = append(out, ImageWatermark{
			Model: model, Used: used, Capacity: cap, Remaining: remaining,
			DailyAvg: math.Round(dailyAvg*10) / 10, ProjectedStopDate: stopDate,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Used > out[j].Used })
	return out
}

// inferModality 先看调用方标注的 Kind：视频和 TTS 都用 unit=second，
// 只按单位推断会把视频算进 TTS（按类型分组时尤其明显）。
func inferModality(unit, kind string) string {
	if kind == "video" {
		return ModalityVideo
	}
	switch unit {
	case "image":
		return ModalityImage
	case "char", "second", "minute":
		return ModalityTTS
	default:
		return ModalityLLM
	}
}

func round4(value float64) float64 { return math.Round(value*10000) / 10000 }
