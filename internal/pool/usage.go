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
	LatencyMs        int64     `json:"latencyMs"`
	OK               bool      `json:"ok"`
	// Kind is the feature that burned the tokens (read/listen/grammar/…), so
	// the panel can answer "which feature is expensive" next to "which project".
	Kind string `json:"kind,omitempty"`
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

func newUsageLog(dir string) (*usageLog, error) {
	ul := &usageLog{dir: dir, byDay: map[string]*dayTotal{}}
	paths, err := filepath.Glob(filepath.Join(dir, "usage-*.jsonl"))
	if err != nil {
		return nil, apperr.Wrap("pool_usage", "无法扫描用量目录", err)
	}
	sort.Strings(paths)
	for _, path := range paths {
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
	total.ByModel[record.ProviderID + "/" + record.Model] += tokens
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
	Days []StatsDay `json:"days"`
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

func (m *Module) Stats(days int) StatsResponse {
	ul := m.usage
	ul.mu.Lock()
	defer ul.mu.Unlock()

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
			Date:       date,
			Prompt:     total.Prompt,
			Completion: total.Completion,
			Total:      tokens,
			Calls:      total.Calls,
			OkCalls:    total.OkCalls,
			ByProject:  total.ByProject,
			ByModel:    total.ByModel,
			ByKind:     total.ByKind,
		})
	}
	return out
}
