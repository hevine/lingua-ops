package pool

import (
	"testing"
	"time"
)

// 只有通用包（'*'）的平台：包全灭时整平台停线，避免转按量计费。
// 同时有显式包的平台保持旧语义（通用包只参与展示/紧迫排序）。
func TestProviderUniversalPackStopsLines(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)
	view := func(provider, model string, enabled bool, expired bool, remaining int64) PackView {
		expires := now.Add(24 * time.Hour)
		if expired {
			expires = now.Add(-time.Hour)
		}
		return PackView{
			Pack:            Pack{ID: provider + "-" + model, ProviderID: provider, Model: model, Enabled: enabled, ExpiresAt: expires},
			RemainingTokens: remaining,
			Expired:         expired,
		}
	}

	alive := []PackView{view("qiniu", "*", true, false, 100)}
	if providerUniversalStopped(alive, "qiniu", now) {
		t.Fatal("通用包还有余量不应停线")
	}
	dead := []PackView{view("qiniu", "*", true, false, 0)}
	if !providerUniversalStopped(dead, "qiniu", now) {
		t.Fatal("唯一通用包耗尽应停整个平台")
	}
	disabled := []PackView{view("qiniu", "*", false, false, 100)}
	if !providerUniversalStopped(disabled, "qiniu", now) {
		t.Fatal("唯一通用包被停用应停整个平台")
	}
	withExplicit := []PackView{
		view("qiniu", "*", true, false, 0),
		view("qiniu", "qwen-flash", true, false, 100),
	}
	if providerUniversalStopped(withExplicit, "qiniu", now) {
		t.Fatal("有显式包时保持旧的按模型判定，不应因通用包耗尽停线")
	}
	if providerUniversalStopped(nil, "qiniu", now) || providerUniversalStopped(alive, "", now) {
		t.Fatal("没有包或没有平台 ID 不应停线")
	}
}
