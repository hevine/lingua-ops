package pool

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pcxx/lingua-ops/internal/config"
)

// newVideoQuotaModule 造一个最小环境：registry 指向临时目录里的 LanguTV 项目，
// quota 不为 nil 时把它写成 .data/video-quota.json（nil = 文件不存在）。
func newVideoQuotaModule(t *testing.T, quota map[string]any) *Module {
	t.Helper()
	root := t.TempDir()
	projectDir := filepath.Join(root, "waiyu-dialogue-studio")
	if err := os.MkdirAll(filepath.Join(projectDir, ".data"), 0o755); err != nil {
		t.Fatalf("建 LanguTV 目录失败: %v", err)
	}
	if quota != nil {
		raw, err := json.Marshal(quota)
		if err != nil {
			t.Fatalf("序列化账本失败: %v", err)
		}
		if err := os.WriteFile(filepath.Join(projectDir, ".data", "video-quota.json"), raw, 0o644); err != nil {
			t.Fatalf("写账本失败: %v", err)
		}
	}
	registryPath := filepath.Join(root, "config", "registry.json")
	if err := os.MkdirAll(filepath.Dir(registryPath), 0o755); err != nil {
		t.Fatalf("建 config 目录失败: %v", err)
	}
	registry := map[string]any{
		"services": []map[string]any{{"id": "languageTV", "cwd": "../waiyu-dialogue-studio"}},
	}
	raw, err := json.Marshal(registry)
	if err != nil {
		t.Fatalf("序列化 registry 失败: %v", err)
	}
	if err := os.WriteFile(registryPath, raw, 0o644); err != nil {
		t.Fatalf("写 registry 失败: %v", err)
	}

	usageDir := filepath.Join(root, "pool")
	if err := os.MkdirAll(usageDir, 0o755); err != nil {
		t.Fatalf("建用量目录失败: %v", err)
	}
	ul, err := newUsageLog(usageDir)
	if err != nil {
		t.Fatalf("初始化用量台账失败: %v", err)
	}
	return &Module{cfg: config.Config{RegistryPath: registryPath}, usage: ul}
}

func TestVideoQuotaV1OnlySeedance(t *testing.T) {
	m := newVideoQuotaModule(t, map[string]any{
		"version": 1, "limitAfp": 30000, "usedAfp": 1200, "month": "2026-12",
	})
	report := m.VideoQuota()
	if !report.Configured {
		t.Fatalf("v1 账本应视为已配置，reason=%s", report.Reason)
	}
	if report.Seedance == nil || report.Seedance.Limit != 30000 || report.Seedance.Used != 1200 || report.Seedance.Unit != "AFP" {
		t.Fatalf("v1 应映射成 Seedance AFP 账本: %+v", report.Seedance)
	}
	if report.Qwen != nil {
		t.Fatalf("v1 没有千问账本，qwen 应为 nil: %+v", report.Qwen)
	}
	if report.Month != "2026-12" {
		t.Fatalf("账期应为 2026-12，实际 %s", report.Month)
	}
}

func TestVideoQuotaV2DualLedger(t *testing.T) {
	m := newVideoQuotaModule(t, map[string]any{
		"version": 2,
		"seedance": map[string]any{"limit": 30000, "used": 900, "month": "2026-12"},
		"qwen":     map[string]any{"limit": 45000, "used": 6000, "month": "2026-12"},
		"updatedAt": "2026-12-17T10:00:00.000Z",
	})
	report := m.VideoQuota()
	if report.Seedance == nil || report.Seedance.Used != 900 || report.Seedance.Unit != "AFP" {
		t.Fatalf("Seedance 账本解析错误: %+v", report.Seedance)
	}
	if report.Qwen == nil || report.Qwen.Used != 6000 || report.Qwen.Limit != 45000 || report.Qwen.Unit != "Credits" {
		t.Fatalf("千问账本解析错误: %+v", report.Qwen)
	}
	if report.UpdatedAt == "" || report.Month != "2026-12" {
		t.Fatalf("账期/更新时间缺失: month=%s updatedAt=%s", report.Month, report.UpdatedAt)
	}
}

func TestVideoQuotaMissingFile(t *testing.T) {
	m := newVideoQuotaModule(t, nil)
	report := m.VideoQuota()
	if report.Configured {
		t.Fatal("没有账本文件时不应标记已配置")
	}
	if report.Reason == "" {
		t.Fatal("应给出「还没有视频生成记录」的原因")
	}
}

func TestVideoQuotaAggregatesMonthlyUsage(t *testing.T) {
	m := newVideoQuotaModule(t, map[string]any{"version": 1, "limitAfp": 30000, "usedAfp": 0, "month": "2026-12"})
	now := time.Now()
	lastMonth := now.AddDate(0, -1, 0)
	records := []UsageRecord{
		{Ts: now, Project: "langutv", Model: "wan3.0-video", Kind: "video", Node: "video", Unit: "second", Amount: 5, OK: true},
		{Ts: now, Project: "langutv", Model: "wan3.0-video", Kind: "video", Node: "video", Unit: "second", Amount: 5, OK: true},
		{Ts: now, Project: "langutv", Model: "doubao-seedance-2.0-mini", Kind: "video", Node: "video", Unit: "second", Amount: 10, OK: true},
		// 以下都不该计入：沙箱、上个月、非视频
		{Ts: now, Project: "langutv", Model: "wan3.0-video", Kind: "video", Unit: "second", Amount: 5, Sandbox: true},
		{Ts: lastMonth, Project: "langutv", Model: "wan3.0-video", Kind: "video", Unit: "second", Amount: 5},
		{Ts: now, Project: "langutv", Model: "wan2.7-image", Kind: "keyframe", Unit: "image", Amount: 1},
	}
	for _, record := range records {
		if err := m.usage.Append(record); err != nil {
			t.Fatalf("写入用量失败: %v", err)
		}
	}
	report := m.VideoQuota()
	if report.Calls != 3 {
		t.Fatalf("本月视频调用应为 3 次，实际 %d", report.Calls)
	}
	if report.Seconds != 20 {
		t.Fatalf("本月计费秒数应为 20，实际 %d", report.Seconds)
	}
	if len(report.ByModel) != 2 {
		t.Fatalf("应按模型聚成 2 行，实际 %+v", report.ByModel)
	}
	if report.ByModel[0].Model != "doubao-seedance-2.0-mini" || report.ByModel[0].Seconds != 10 {
		t.Fatalf("按秒数倒序应把 Seedance 排前面: %+v", report.ByModel)
	}
}

func TestInferModalityKeepsVideoOutOfTTS(t *testing.T) {
	if got := inferModality("second", "video"); got != ModalityVideo {
		t.Fatalf("kind=video 应归视频模态，实际 %s", got)
	}
	if got := inferModality("second", "tts"); got != ModalityTTS {
		t.Fatalf("TTS 秒数仍应归 TTS，实际 %s", got)
	}
	if got := inferModality("image", "keyframe"); got != ModalityImage {
		t.Fatalf("图像单位应归图像模态，实际 %s", got)
	}
}
