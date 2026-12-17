// 视频套餐水位：LanguTV 侧 .data/video-quota.json 是唯一的月度账本
// （D-020 / D-024：Seedance 记 AFP、千问记 Credits），治理台只读展示、
// 不参与扣减 —— 闸门在 LanguTV 里闭环，这里只回答「这个月还剩多少」。
//
// 读文件而不是让 LanguTV 反向推送：账本就是那份 JSON，读盘没有同步延迟，
// 也不需要再发明一套上报协议；registry 里 languageTV 的 cwd 已经能定位项目。
package pool

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// VideoQuotaAccount 是一个厂商的月度额度水位。Limit=0 表示不设闸门。
type VideoQuotaAccount struct {
	Used  int64  `json:"used"`
	Limit int64  `json:"limit"`
	Unit  string `json:"unit"`
}

// VideoModelUsage 是治理台台账里本月的视频调用量（按模型）。
type VideoModelUsage struct {
	Model   string `json:"model"`
	Calls   int64  `json:"calls"`
	Seconds int64  `json:"seconds"`
}

// VideoQuotaReport 是 GET /api/pool/video-quota 的响应。
type VideoQuotaReport struct {
	Configured bool               `json:"configured"`
	Reason     string             `json:"reason,omitempty"`
	Source     string             `json:"source,omitempty"`
	Month      string             `json:"month,omitempty"`
	UpdatedAt  string             `json:"updatedAt,omitempty"`
	Seedance   *VideoQuotaAccount `json:"seedance"`
	Qwen       *VideoQuotaAccount `json:"qwen"`
	Calls      int64              `json:"calls"`
	Seconds    int64              `json:"seconds"`
	ByModel    []VideoModelUsage  `json:"byModel"`
}

// videoQuotaFile 同时兼容 v1（平铺 AFP）与 v2（seedance / qwen 双账本）：
// LanguTV 只有在写入时才会把 v1 迁移成 v2，磁盘上两种都可能读到。
type videoQuotaFile struct {
	Version   int    `json:"version"`
	LimitAfp  int64  `json:"limitAfp"`
	UsedAfp   int64  `json:"usedAfp"`
	Month     string `json:"month"`
	UpdatedAt string `json:"updatedAt"`
	Seedance  *struct {
		Limit int64  `json:"limit"`
		Used  int64  `json:"used"`
		Month string `json:"month"`
	} `json:"seedance"`
	Qwen *struct {
		Limit int64  `json:"limit"`
		Used  int64  `json:"used"`
		Month string `json:"month"`
	} `json:"qwen"`
}

// VideoQuota 读取 LanguTV 的月度账本，并叠加治理台台账里本月的视频调用量。
func (m *Module) VideoQuota() VideoQuotaReport {
	now := time.Now()
	report := VideoQuotaReport{ByModel: []VideoModelUsage{}}
	path, err := m.langutvVideoQuotaPath()
	if err != nil {
		report.Reason = err.Error()
		m.attachVideoUsage(&report, now.Format("2006-01"))
		return report
	}
	report.Source = path
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			report.Reason = "还没有视频生成记录：LanguTV 生成第一段片段后才会有 video-quota.json"
		} else {
			report.Reason = "无法读取 LanguTV 的 video-quota.json: " + err.Error()
		}
		m.attachVideoUsage(&report, now.Format("2006-01"))
		return report
	}
	var file videoQuotaFile
	if err := json.Unmarshal(raw, &file); err != nil {
		report.Reason = "video-quota.json 不是合法 JSON: " + err.Error()
		m.attachVideoUsage(&report, now.Format("2006-01"))
		return report
	}

	report.Configured = true
	report.Month = strings.TrimSpace(file.Month)
	report.UpdatedAt = file.UpdatedAt
	if file.Seedance != nil {
		report.Seedance = &VideoQuotaAccount{Used: file.Seedance.Used, Limit: file.Seedance.Limit, Unit: "AFP"}
		if report.Month == "" {
			report.Month = file.Seedance.Month
		}
	} else {
		// v1：只有 Seedance 一本账
		report.Seedance = &VideoQuotaAccount{Used: file.UsedAfp, Limit: file.LimitAfp, Unit: "AFP"}
	}
	if file.Qwen != nil {
		report.Qwen = &VideoQuotaAccount{Used: file.Qwen.Used, Limit: file.Qwen.Limit, Unit: "Credits"}
		if report.Month == "" {
			report.Month = file.Qwen.Month
		}
	}
	if report.Month == "" {
		report.Month = now.Format("2006-01")
	}
	m.attachVideoUsage(&report, report.Month)
	return report
}

// attachVideoUsage 汇总本月台账里的视频调用（kind=video）。
// 只有 unit=second 的记录计入秒数；早期 video-token 记录只计次数、不虚构秒数。
func (m *Module) attachVideoUsage(report *VideoQuotaReport, month string) {
	if m.usage == nil {
		return
	}
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	byModel := map[string]*VideoModelUsage{}
	for _, record := range m.usage.snapshot() {
		if record.Sandbox || record.Kind != "video" {
			continue
		}
		if record.Ts.Local().Format("2006-01") != month {
			continue
		}
		var amount int64
		if record.Unit == "second" {
			amount = record.Amount
		}
		report.Calls++
		report.Seconds += amount
		row, ok := byModel[record.Model]
		if !ok {
			row = &VideoModelUsage{Model: record.Model}
			byModel[record.Model] = row
		}
		row.Calls++
		row.Seconds += amount
	}
	for _, row := range byModel {
		report.ByModel = append(report.ByModel, *row)
	}
	sort.SliceStable(report.ByModel, func(i, j int) bool {
		if report.ByModel[i].Seconds != report.ByModel[j].Seconds {
			return report.ByModel[i].Seconds > report.ByModel[j].Seconds
		}
		return report.ByModel[i].Model < report.ByModel[j].Model
	})
}

// langutvVideoQuotaPath 通过 registry 里 languageTV 的 cwd 定位 LanguTV 数据目录。
// 服务搬了目录但 registry 还没改时，用 LANGUTV_DATA_DIR 直接覆盖 .data 路径。
func (m *Module) langutvVideoQuotaPath() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("LANGUTV_DATA_DIR")); dir != "" {
		return filepath.Join(dir, "video-quota.json"), nil
	}
	raw, err := os.ReadFile(m.cfg.RegistryPath)
	if err != nil {
		return "", fmt.Errorf("读不到服务清单 %s: %w", m.cfg.RegistryPath, err)
	}
	var registry struct {
		Services []struct {
			ID  string `json:"id"`
			Cwd string `json:"cwd"`
		} `json:"services"`
	}
	if err := json.Unmarshal(raw, &registry); err != nil {
		return "", fmt.Errorf("服务清单不是合法 JSON: %w", err)
	}
	base := filepath.Dir(m.cfg.RegistryPath)
	for _, svc := range registry.Services {
		switch strings.ToLower(strings.TrimSpace(svc.ID)) {
		case "languagetv", "langutv", "language-tv":
			cwd := strings.TrimSpace(svc.Cwd)
			if cwd == "" {
				return "", fmt.Errorf("服务清单里 %s 没有配置 cwd，无法定位视频账本", svc.ID)
			}
			if !filepath.IsAbs(cwd) {
				cwd = filepath.Join(base, cwd)
			}
			return filepath.Join(filepath.Clean(cwd), ".data", "video-quota.json"), nil
		}
	}
	return "", fmt.Errorf("服务清单里没有 LanguTV（languageTV）条目，无法定位视频账本")
}
