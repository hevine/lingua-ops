// Usage ledger for the model pool: one record per upstream call, appended to
// data/pool/usage-<date>.jsonl (one file per day, matching the console's
// metrics style). All records are kept in memory for remainder estimation and
// the stats endpoint; at this scale (single operator, a few projects) the file
// stays small and a full boot-time scan is cheap.
package pool

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
)

// UsageRecord is one billable (or failed) upstream call.
type UsageRecord struct {
	Ts               time.Time `json:"ts"`
	Project          string    `json:"project"`
	ProviderID       string    `json:"providerId"`
	Model            string    `json:"model"`
	KeyID            string    `json:"keyId"`
	PromptTokens     int64     `json:"promptTokens"`
	CompletionTokens int64     `json:"completionTokens"`
	// CacheHitTokens 是 prompt 中命中缓存的 token 数（OpenAI:
	// prompt_tokens_details.cached_tokens）。缺省 0 表示未上报，按未命中价计。
	CacheHitTokens int64 `json:"cacheHitTokens,omitempty"`
	LatencyMs      int64 `json:"latencyMs"`
	OK             bool  `json:"ok"`
	// LeaseID is the dispatch snapshot this call belongs to; lets callers
	// reconcile usage/failure reports with the exact candidate list they saw.
	LeaseID string `json:"leaseId,omitempty"`
	// ReportID is the caller-side idempotency key; repeated reports are ignored.
	ReportID string `json:"reportId,omitempty"`
	// Sandbox records are kept for observability but must be excluded from
	// production consumption charts and must never drive pack/cooldown state.
	Sandbox bool `json:"sandbox,omitempty"`
	// Kind is the feature that burned the tokens (read/listen/grammar/…), so
	// the panel can answer "which feature is expensive" next to "which project".
	Kind string `json:"kind,omitempty"`
	// Node is the pipeline node that produced the call (concept/script/
	// storyboard/voice/video). It is coarser than Kind for LLM calls but stays
	// the same across modalities, so 「哪个环节最贵」 can be answered in one axis.
	Node string `json:"node,omitempty"`
	// Lang is the target language (ja/ko/en). Korean scripts are consistently
	// the most expensive per project; without this field that is a guess.
	Lang string `json:"lang,omitempty"`
	// Unit + Amount are the P5 reservation for non-token usage (char/second/
	// minute/image/request). P4 only records them; deduction comes with the
	// voice integration.
	Unit   string `json:"unit,omitempty"`
	Amount int64  `json:"amount,omitempty"`
}

func (r UsageRecord) totalTokens() int64 { return r.PromptTokens + r.CompletionTokens }

type usageLog struct {
	dir string

	mu    sync.Mutex
	all   []UsageRecord
	byDay map[string]*dayTotal
}

type dayTotal struct {
	Prompt     int64            `json:"promptTokens"`
	Completion int64            `json:"completionTokens"`
	Calls      int64            `json:"calls"`
	OkCalls    int64            `json:"okCalls"`
	ByProject  map[string]int64 `json:"byProject"`
	ByModel    map[string]int64 `json:"byModel"`
	ByKind     map[string]int64 `json:"byKind"`
}

// usageRetentionDays 控制启动时载入内存的用量窗口。成本报表最多看 180 天，
// 这里留 200 天余量；更早的 jsonl 留在磁盘上，不再全量进内存。
const usageRetentionDays = 200

func newUsageLog(dir string) (*usageLog, error) {
	ul := &usageLog{dir: dir, byDay: map[string]*dayTotal{}}
	paths, err := filepath.Glob(filepath.Join(dir, "usage-*.jsonl"))
	if err != nil {
		return nil, apperr.Wrap("pool_usage", "无法扫描用量目录", err)
	}
	sort.Strings(paths)
	cutoff := time.Now().AddDate(0, 0, -usageRetentionDays)
	for _, path := range paths {
		if day, err := time.ParseInLocation("2006-01-02", strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "usage-"), ".jsonl"), time.Local); err == nil && day.Before(cutoff) {
			continue
		}
		if err := ul.loadFile(path); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(ul.all, func(i, j int) bool {
		return ul.all[i].Ts.Before(ul.all[j].Ts)
	})
	return ul, nil
}

func (ul *usageLog) loadFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return apperr.Wrap("pool_usage", "无法读取用量文件", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var record UsageRecord
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			continue // 跳过残行，不因单条损坏丢掉整天的账
		}
		ul.add(record)
	}
	return scanner.Err()
}

func (ul *usageLog) add(record UsageRecord) {
	ul.all = append(ul.all, record)
	day := record.Ts.Local().Format("2006-01-02")
	total, ok := ul.byDay[day]
	if !ok {
		total = &dayTotal{
			ByProject: map[string]int64{},
			ByModel:   map[string]int64{},
			ByKind:    map[string]int64{},
		}
		ul.byDay[day] = total
	}
	tokens := record.totalTokens()
	total.Prompt += record.PromptTokens
	total.Completion += record.CompletionTokens
	total.Calls++
	if record.OK {
		total.OkCalls++
	}
	total.ByProject[record.Project] += tokens
	total.ByModel[record.ProviderID+"/"+record.Model] += tokens
	if record.Kind != "" {
		total.ByKind[record.Kind] += tokens
	}
}

// Append persists one record to today's file, then indexes it.
func (ul *usageLog) Append(record UsageRecord) error {
	if record.Ts.IsZero() {
		record.Ts = time.Now()
	}
	line, err := json.Marshal(record)
	if err != nil {
		return apperr.Wrap("pool_usage", "序列化用量失败", err)
	}

	ul.mu.Lock()
	defer ul.mu.Unlock()

	name := filepath.Join(ul.dir, "usage-"+record.Ts.Local().Format("2006-01-02")+".jsonl")
	file, err := os.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return apperr.Wrap("pool_usage", "无法打开用量文件", err)
	}
	if _, err := file.Write(append(line, '\n')); err != nil {
		file.Close()
		return apperr.Wrap("pool_usage", "写入用量失败", err)
	}
	if err := file.Close(); err != nil {
		return apperr.Wrap("pool_usage", "关闭用量文件失败", err)
	}
	ul.add(record)
	return nil
}

func (ul *usageLog) snapshot() []UsageRecord {
	ul.mu.Lock()
	defer ul.mu.Unlock()
	out := make([]UsageRecord, len(ul.all))
	copy(out, ul.all)
	return out
}

// ---- read models for the API layer -----------------------------------------

func (m *Module) RecordUsage(record UsageRecord) error {
	return m.usage.Append(record)
}

// StatsResponse feeds the panel; the ECharts observation page arrives in P2
// and will consume exactly this shape.
type StatsResponse struct {
	Days    []StatsDay   `json:"days"`
	Summary StatsSummary `json:"summary"`
}

// StatsSummary is the cross-sectional view consumed by the ECharts page.
// Sandbox usage is counted separately and excluded from production totals.
type StatsSummary struct {
	TotalTokens      int64                       `json:"totalTokens"`
	PromptTokens     int64                       `json:"promptTokens"`
	CompletionTokens int64                       `json:"completionTokens"`
	SandboxTokens    int64                       `json:"sandboxTokens"`
	Calls            int64                       `json:"calls"`
	OkCalls          int64                       `json:"okCalls"`
	SuccessRate      float64                     `json:"successRate"`
	ByProject        map[string]int64            `json:"byProject"`
	ByModel          map[string]int64            `json:"byModel"`
	ByLine           map[string]int64            `json:"byLine"`
	ByProvider       map[string]int64            `json:"byProvider"`
	ByModality       map[string]int64            `json:"byModality"`
	ByTier           map[string]int64            `json:"byTier"`
	ByModelKind      map[string]int64            `json:"byModelKind"`
	ByKind           map[string]int64            `json:"byKind"`
	ByProjectKind    map[string]map[string]int64 `json:"byProjectKind"`
	Latency          StatsLatency                `json:"latency"`
}

type StatsLatency struct {
	AvgMs   float64 `json:"avgMs"`
	P50Ms   float64 `json:"p50Ms"`
	P95Ms   float64 `json:"p95Ms"`
	MaxMs   float64 `json:"maxMs"`
	Samples int     `json:"samples"`
}

type StatsDay struct {
	Date       string           `json:"date"`
	Prompt     int64            `json:"promptTokens"`
	Completion int64            `json:"completionTokens"`
	Total      int64            `json:"totalTokens"`
	Calls      int64            `json:"calls"`
	OkCalls    int64            `json:"okCalls"`
	ByProject  map[string]int64 `json:"byProject"`
	ByModel    map[string]int64 `json:"byModel"`
	ByKind     map[string]int64 `json:"byKind"`
}

// Stats keeps the original day-by-day shape for existing callers.
func (m *Module) Stats(days int) StatsResponse {
	return m.StatsDetailed(days)
}

// StatsDetailed adds cross-sectional aggregations for the ECharts page while
// keeping the original `days` payload byte-compatible for older clients.
func (m *Module) StatsDetailed(days int) StatsResponse {
	ul := m.usage
	ul.mu.Lock()
	dates := make([]string, 0, len(ul.byDay))
	for date := range ul.byDay {
		dates = append(dates, date)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dates)))
	if days > 0 && len(dates) > days {
		dates = dates[:days]
	}
	out := StatsResponse{Days: make([]StatsDay, 0, len(dates))}
	for _, date := range dates {
		total := ul.byDay[date]
		tokens := total.Prompt + total.Completion
		out.Days = append(out.Days, StatsDay{
			Date: date, Prompt: total.Prompt, Completion: total.Completion,
			Total: tokens, Calls: total.Calls, OkCalls: total.OkCalls,
			ByProject: total.ByProject, ByModel: total.ByModel, ByKind: total.ByKind,
		})
	}

	var cutoff time.Time
	if days > 0 {
		now := time.Now()
		cutoff = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -days+1)
	}
	records := make([]UsageRecord, 0, len(ul.all))
	for _, record := range ul.all {
		if cutoff.IsZero() || !record.Ts.Before(cutoff) {
			records = append(records, record)
		}
	}
	ul.mu.Unlock()

	// Resolve line metadata for modality / capability grouping. A deleted line
	// may be absent here; fall back to the model name carried by the record.
	m.mu.RLock()
	lineByKey := make(map[string]Line, len(m.state.Lines))
	for _, line := range m.state.Lines {
		lineByKey[line.ID] = line
	}
	m.mu.RUnlock()

	summary := StatsSummary{
		ByProject: map[string]int64{}, ByModel: map[string]int64{},
		ByLine: map[string]int64{}, ByProvider: map[string]int64{},
		ByModality: map[string]int64{}, ByTier: map[string]int64{},
		ByModelKind: map[string]int64{}, ByKind: map[string]int64{},
		ByProjectKind: map[string]map[string]int64{},
	}
	latencies := make([]float64, 0, len(records))
	for _, record := range records {
		tokens := record.PromptTokens + record.CompletionTokens
		if record.Sandbox {
			summary.SandboxTokens += tokens
			continue
		}
		summary.TotalTokens += tokens
		summary.PromptTokens += record.PromptTokens
		summary.CompletionTokens += record.CompletionTokens
		summary.Calls++
		if record.OK {
			summary.OkCalls++
		}
		project := record.Project
		if project == "" {
			project = "(unknown)"
		}
		kind := record.Kind
		if kind == "" {
			kind = "unspecified"
		}
		model := record.Model
		provider := record.ProviderID
		if provider == "" {
			provider = "(unknown)"
		}
		lineID := record.KeyID
		if lineID == "" {
			lineID = "(direct)"
		}
		summary.ByProject[project] += tokens
		summary.ByModel[model] += tokens
		summary.ByLine[lineID] += tokens
		summary.ByProvider[provider] += tokens
		summary.ByKind[kind] += tokens
		if summary.ByProjectKind[project] == nil {
			summary.ByProjectKind[project] = map[string]int64{}
		}
		summary.ByProjectKind[project][kind] += tokens

		line, found := lineByKey[record.KeyID]
		modality, evidence := ModalityLLM, ""
		if found {
			modality = line.Modality
			if modality == "" {
				modality = ModalityLLM
			}
			evidence = line.LastError
		}
		caps := CapabilitiesOf(model, evidence)
		summary.ByModality[modality] += tokens
		summary.ByTier[string(caps.Tier)] += tokens
		summary.ByModelKind[string(caps.Kind)] += tokens
		if record.LatencyMs > 0 {
			latencies = append(latencies, float64(record.LatencyMs))
		}
	}
	if summary.Calls > 0 {
		summary.SuccessRate = float64(summary.OkCalls) / float64(summary.Calls)
	}
	summary.Latency = latencyStats(latencies)
	out.Summary = summary
	return out
}

func latencyStats(values []float64) StatsLatency {
	if len(values) == 0 {
		return StatsLatency{}
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	total := 0.0
	for _, value := range sorted {
		total += value
	}
	percentile := func(p float64) float64 {
		index := int(float64(len(sorted)-1) * p)
		if index < 0 {
			index = 0
		}
		if index >= len(sorted) {
			index = len(sorted) - 1
		}
		return sorted[index]
	}
	return StatsLatency{
		AvgMs: total / float64(len(sorted)),
		P50Ms: percentile(0.5), P95Ms: percentile(0.95),
		MaxMs: sorted[len(sorted)-1], Samples: len(sorted),
	}
}
