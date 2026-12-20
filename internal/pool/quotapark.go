package pool

import (
	"regexp"
	"strings"
)

// 额度停用标记：标签尾部的一段【…】，说的是「额度没了，等续额度 / 换模型」。
//
// 这段标记以前是人手写在标签里的，写完就成了静态文字——额度早就恢复了，
// 标签还挂着「已耗尽」，线路还被人为停着，面板与事实对不上。
// 现在它归治理台维护：额度类失败时挂上，线路真的出过内容时摘掉并恢复启用。
const quotaParkMark = "【额度已耗尽，待续额度/换模型】"

// quotaMarkPattern 认「额度类」标记：只认明确在说额度没了的词。
// 「用尽」也要认——人工写过的「免费额度已耗尽，待续额度/换模型」得能被摘掉。
var quotaMarkPattern = regexp.MustCompile(`(?i)(额度|耗尽|用尽|配额|欠费|余额|quota|credit)`)

// restoreQuotaLabel 摘掉标签尾部的额度类标记，返回 (新标签, 是否摘掉)。
//
// 只认末尾的【…】：标签中段的括号是名字的一部分（如「qwen3.5-ocr · 热备」）。
// 认不出来就原样返回——不动人写的标签是底线。
func restoreQuotaLabel(label string) (string, bool) {
	trimmed := strings.TrimSpace(label)
	if !strings.HasSuffix(trimmed, "】") {
		return label, false
	}
	open := strings.LastIndex(trimmed, "【")
	if open < 0 {
		return label, false
	}
	if !quotaMarkPattern.MatchString(trimmed[open+1 : len(trimmed)-1]) {
		return label, false
	}
	return strings.TrimSpace(trimmed[:open]), true
}

// markQuotaParked 给标签挂上额度停用标记（已经有额度标记就不重复挂）。
func markQuotaParked(label string) string {
	trimmed := strings.TrimSpace(label)
	if _, ok := restoreQuotaLabel(trimmed); ok {
		return trimmed
	}
	if trimmed == "" {
		return quotaParkMark
	}
	return trimmed + " " + quotaParkMark
}

// restoreQuotaParkLocked 恢复「额度停用」：标签上的额度标记摘掉，线路重新启用。
//
// 依据是「这条线真的出了一次内容」：额度（或账号）此刻是通的，标签与启用状态
// 都是当时的判断，留着就是过期信息——面板上挂着一句假话，还占着一条本可用的路。
//
// 热备线路（standby）不动：它们本来就该待命，被误拉成主力才是事故。
// 调用方必须持有 m.mu。
func (m *Module) restoreQuotaParkLocked(line *Line) bool {
	label, restored := restoreQuotaLabel(line.Label)
	if !restored {
		return false
	}
	line.Label = label
	if !line.Standby {
		line.Enabled = true
	}
	m.auditLocked("restore-quota-park", KindLine, line.ID, line.Label, map[string]any{
		"label": label, "enabled": line.Enabled,
	})
	return true
}
