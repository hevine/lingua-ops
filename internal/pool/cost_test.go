package pool

import (
	"math"
	"testing"
	"time"
)

func almostEqual(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestPriceResolveIsVersioned(t *testing.T) {
	p, err := newPriceStore(t.TempDir())
	if err != nil {
		t.Fatalf("newPriceStore: %v", err)
	}
	jan := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	jun := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	if err := p.Replace([]PriceEntry{
		{ID: "old", Model: "m1", Unit: "token", InputPerM: 1, OutputPerM: 2, EffectiveFrom: jan, Placeholder: true},
		{ID: "new", Model: "m1", Unit: "token", InputPerM: 3, OutputPerM: 6, EffectiveFrom: jun},
	}); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	// 补录新价不能改写历史：2 月的调用仍按 1 月的价算
	old, ok := p.resolveAt("m1", "", "token", jan.Add(24*time.Hour))
	if !ok || old.InputPerM != 1 || !old.Placeholder {
		t.Fatalf("历史价解析错误: %+v ok=%v", old, ok)
	}
	newer, ok := p.resolveAt("m1", "", "token", jun.Add(time.Hour))
	if !ok || newer.InputPerM != 3 || newer.Placeholder {
		t.Fatalf("新价解析错误: %+v ok=%v", newer, ok)
	}
	// 没有录入的单位必须报「没价」，不能静默按 0 处理
	if _, ok := p.resolveAt("m1", "", "image", jun); ok {
		t.Fatal("未录入 image 单价时不应返回价格")
	}
}

func TestCostReportThreeColumnsAndAliasMerge(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	from := now.Add(-24 * time.Hour)
	if err := m.prices.Replace([]PriceEntry{
		{ID: "tok", Model: "*", Unit: "token", InputPerM: 1, OutputPerM: 2, EffectiveFrom: from},
		{ID: "img", Model: "seedream", Unit: "image", PerUnit: 0.1, EffectiveFrom: from},
	}); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	// 两条记录来自改名前的 languageTV 与改名后的 langutv，必须合并统计
	m.usage.Append(UsageRecord{
		Ts: now, Project: "languageTV", ProviderID: "p", Model: "tok-model",
		PromptTokens: 1_000_000, CompletionTokens: 500_000, OK: true,
		Kind: "script", Node: "script", Lang: "ja",
	})
	m.usage.Append(UsageRecord{
		Ts: now, Project: "langutv", ProviderID: "p", Model: "seedream",
		Unit: "image", Amount: 3, OK: true, Kind: "keyframe", Node: "storyboard", Lang: "ko",
	})
	// 没录单价的模型：只计数，不进合计
	m.usage.Append(UsageRecord{
		Ts: now, Project: "langutv", ProviderID: "p", Model: "unknown-model",
		Unit: "second", Amount: 2, OK: true, Node: "video", Lang: "en",
	})

	report := m.CostReport(CostQuery{Project: "langutv", Days: 30, GroupBy: "node"})

	// 1*1 + 0.5*2 + 3*0.1 = 2.3
	if !almostEqual(report.Summary.EquivalentCost, 2.3) {
		t.Fatalf("等价成本 = %v，期望 2.3", report.Summary.EquivalentCost)
	}
	if report.Summary.QuotaTokens != 1_500_000 {
		t.Fatalf("额度 token = %d，期望 1500000", report.Summary.QuotaTokens)
	}
	if report.Summary.QuotaUnits["image"] != 3 {
		t.Fatalf("图像额度 = %d，期望 3", report.Summary.QuotaUnits["image"])
	}
	if report.Summary.UnpricedCalls != 1 {
		t.Fatalf("未录入单价的调用 = %d，期望 1", report.Summary.UnpricedCalls)
	}
	if len(report.Missing) != 1 || report.Missing[0] != "unknown-model|second" {
		t.Fatalf("待录入清单 = %v", report.Missing)
	}
	if report.Summary.Calls != 3 {
		t.Fatalf("调用数 = %d，期望 3", report.Summary.Calls)
	}
	// 别名合并后 languageTV 的那条记录必须出现在行里
	byKey := map[string]CostRow{}
	for _, row := range report.Rows {
		byKey[row.Key] = row
	}
	if !almostEqual(byKey["script"].EquivalentCost, 2.0) {
		t.Fatalf("script 行 = %v，期望 2.0", byKey["script"].EquivalentCost)
	}
	if !almostEqual(byKey["storyboard"].EquivalentCost, 0.3) {
		t.Fatalf("storyboard 行 = %v，期望 0.3", byKey["storyboard"].EquivalentCost)
	}
	// 没有资源包时不应凭空产生包外现金
	if report.Summary.CashOut != 0 {
		t.Fatalf("包外现金 = %v，期望 0", report.Summary.CashOut)
	}
}

func TestCostReportCashOutAndImageWatermark(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	from := now.Add(-24 * time.Hour)
	if err := m.prices.Replace([]PriceEntry{
		{ID: "img", Model: "seedream", Unit: "image", PerUnit: 0.1, EffectiveFrom: from},
	}); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	// 登记 1 份 2 张的图像资源包：用 5 张 → 3 张溢出才是现金
	if err := m.mutate(func(s *stateFile) {
		s.Packs = append(s.Packs, Pack{
			ID: "pack-img", Label: "测试图像包", ProviderID: "p", Model: "seedream",
			Unit: "image", InitialTokens: 2, Enabled: true,
			SnapshotAt: now.Add(-48 * time.Hour), ExpiresAt: now.Add(240 * time.Hour),
		})
	}); err != nil {
		t.Fatalf("mutate: %v", err)
	}
	for i := 0; i < 5; i++ {
		m.usage.Append(UsageRecord{
			Ts: now.Add(-time.Duration(i) * time.Minute), Project: "langutv", ProviderID: "p",
			Model: "seedream", Unit: "image", Amount: 1, OK: true, Node: "storyboard",
		})
	}

	report := m.CostReport(CostQuery{Project: "langutv", Days: 30, GroupBy: "node"})
	// 等价成本 5*0.1=0.5；溢出 3/5 → 0.3
	if !almostEqual(report.Summary.EquivalentCost, 0.5) {
		t.Fatalf("等价成本 = %v，期望 0.5", report.Summary.EquivalentCost)
	}
	if !almostEqual(report.Summary.CashOut, 0.3) {
		t.Fatalf("包外现金 = %v，期望 0.3", report.Summary.CashOut)
	}
	if len(report.Image) != 1 {
		t.Fatalf("图像水位条数 = %d，期望 1", len(report.Image))
	}
	watermark := report.Image[0]
	if watermark.Capacity != 2 || watermark.Used != 5 || watermark.Remaining != 0 {
		t.Fatalf("水位 = %+v", watermark)
	}
	// 额度已耗尽 → 预计停图日就是今天
	if watermark.ProjectedStopDate != now.Format("2006-01-02") {
		t.Fatalf("预计停图日 = %q", watermark.ProjectedStopDate)
	}
}

func TestCostReportGroupByLang(t *testing.T) {
	m := newTestModule(t)
	now := time.Now()
	if err := m.prices.Replace([]PriceEntry{
		{ID: "tok", Model: "*", Unit: "token", InputPerM: 1, OutputPerM: 1, EffectiveFrom: now.Add(-time.Hour)},
	}); err != nil {
		t.Fatalf("Replace: %v", err)
	}
	m.usage.Append(UsageRecord{Ts: now, Project: "langutv", Model: "m", ProviderID: "p", PromptTokens: 1_000_000, OK: true, Lang: "ko", Node: "script"})
	m.usage.Append(UsageRecord{Ts: now, Project: "langutv", Model: "m", ProviderID: "p", PromptTokens: 1_000_000, OK: true, Lang: "ja", Node: "script"})
	report := m.CostReport(CostQuery{Project: "langutv", Days: 7, GroupBy: "lang"})
	if len(report.Rows) != 2 {
		t.Fatalf("语种行数 = %d，期望 2", len(report.Rows))
	}
	labels := map[string]string{}
	for _, row := range report.Rows {
		labels[row.Key] = row.Label
	}
	if labels["ko"] != "韩语" || labels["ja"] != "日语" {
		t.Fatalf("语种标签 = %v", labels)
	}
}
