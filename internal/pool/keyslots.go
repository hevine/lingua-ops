package pool

// 用途隔离 Key 槽位（百炼 5-Key 方案）。
//
// 百炼（DashScope）按「主账号 + 模型」合并限流，多 Key 不增加额度，但治理台
// 按 <provider>#<key 指纹> 分桶冷却：把不同用途放到不同 Key 上，可以让一路
// 429/失效只冷却对应用途的线路，其余用途继续调度。这是故障域隔离，不是扩容。

import (
	"strings"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
)

const (
	KeySlotMain    = "main"       // Key-1：文本与代码（对话/精修，最高频）
	KeySlotOmni    = "omni"       // Key-2：多模态 + 实时翻译
	KeySlotGen     = "generation" // Key-3：图像 + 视频（并发敏感，低 QPS）
	KeySlotVoice   = "voice"      // Key-4：语音 tts + asr
	KeySlotStandby = "standby"    // Key-5：向量/重排 + 其余用途的热备
)

// KeySlotDef 是面板看到的槽位状态：只有掩码和指纹，无任何明文。
type KeySlotDef struct {
	Slot         string   `json:"slot"`
	Name         string   `json:"name"`
	Purpose      string   `json:"purpose"`
	Modalities   []string `json:"modalities"`
	Configured   bool     `json:"configured"`
	Source       string   `json:"source,omitempty"` // line | provider | none：当前生效的 Key 来源
	Masked       string   `json:"masked,omitempty"`
	Fingerprint  string   `json:"fingerprint,omitempty"`
	Lines        int      `json:"lines"`
	StandbyLines int      `json:"standbyLines"`
}

var keySlotDefs = []KeySlotDef{
	{Slot: KeySlotMain, Name: "Key-1 · 主力", Purpose: "文本与代码（llm）：对话/精修，最高频", Modalities: []string{ModalityLLM}},
	{Slot: KeySlotOmni, Name: "Key-2 · 多模态", Purpose: "omni + 实时翻译", Modalities: []string{ModalityOmni}},
	{Slot: KeySlotGen, Name: "Key-3 · 生成类", Purpose: "image + video：并发敏感，低 QPS", Modalities: []string{ModalityImage, ModalityVideo, Modality3D}},
	{Slot: KeySlotVoice, Name: "Key-4 · 语音", Purpose: "tts + asr", Modalities: []string{ModalityTTS, ModalityASR}},
	{Slot: KeySlotStandby, Name: "Key-5 · 检索/热备", Purpose: "embedding + reranker，并为其他用途派生热备线路", Modalities: []string{ModalityEmbedding, ModalityReranker}},
}

// keySlotOf 把系统模态归到 5 个用途槽位。未知模态（历史遗留）归到生成类，
// 避免它们继承平台统一 Key 而脱离 5-Key 隔离。
func keySlotOf(modality string) string {
	switch modality {
	case ModalityLLM:
		return KeySlotMain
	case ModalityOmni:
		return KeySlotOmni
	case ModalityTTS, ModalityASR:
		return KeySlotVoice
	case ModalityEmbedding, ModalityReranker:
		return KeySlotStandby
	default:
		return KeySlotGen // image / video / 3d / 未知
	}
}

func validKeySlot(slot string) bool {
	for _, def := range keySlotDefs {
		if def.Slot == slot {
			return true
		}
	}
	return false
}

func (m *Module) keySlotViewsLocked(providerID string) []KeySlotDef {
	views := make([]KeySlotDef, len(keySlotDefs))
	copy(views, keySlotDefs)
	index := map[string]int{}
	for i, view := range views {
		view.Modalities = append([]string(nil), view.Modalities...)
		views[i] = view
		index[view.Slot] = i
	}
	for _, line := range m.state.Lines {
		if line.ProviderID != providerID {
			continue
		}
		slot := keySlotOf(line.Modality)
		i, ok := index[slot]
		if !ok {
			continue
		}
		if line.Standby {
			views[i].StandbyLines++
			continue
		}
		views[i].Lines++
		if !views[i].Configured && line.KeyCipher != "" {
			views[i].Configured = true
			views[i].Source = "line"
			views[i].Masked = line.KeyMasked
			views[i].Fingerprint = line.KeyFingerprint
		}
	}
	// 尚未逐线路落位时，平台统一 Key 仍在这些线路上生效；面板要如实展示，
	// 否则用户会误以为 5 个用途都没配 Key。
	if provider := m.state.providerOf(providerID); provider != nil && provider.KeyCipher != "" {
		for i := range views {
			if !views[i].Configured {
				views[i].Configured = true
				views[i].Source = "provider"
				views[i].Masked = provider.KeyMasked
				views[i].Fingerprint = provider.KeyFingerprint
			}
		}
	}
	return views
}

// KeySlots 返回某平台 5 个槽位的当前落位（掩码视角）。
func (m *Module) KeySlots(providerID string) ([]KeySlotDef, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.state.providerOf(providerID) == nil {
		return nil, apperr.NotFound("provider_not_found", "平台不存在: "+providerID)
	}
	return m.keySlotViewsLocked(providerID), nil
}

// ApplyKeySlots 把输入的 Key 按用途写到线路级，并按需派生 Key-5 热备线路。
// 空字符串槽位 = 保持现状（便于只轮换一把 Key）；明文只存在于进程内，落盘
// 立即密封。热备线路是完整 Line：独立 ID / 状态 / 分桶，优先级 +10000，主力
// 冷却后自然落到下一批候选，调用方exclude失败线路即可切换到热备。
func (m *Module) ApplyKeySlots(providerID string, input map[string]string, withStandby bool) ([]KeySlotDef, error) {
	type sealedKey struct{ cipher, masked, fingerprint string }
	sealed := map[string]sealedKey{}
	changed := false
	for slot, plain := range input {
		if !validKeySlot(slot) {
			return nil, apperr.Invalid("invalid_key_slot", "未知 Key 槽位: "+slot)
		}
		plain = strings.TrimSpace(plain)
		if plain == "" {
			continue
		}
		sealed[slot] = sealedKey{Seal(m.key, plain), MaskSecret(plain), FingerprintSecret(plain)}
		changed = true
	}
	if !changed {
		return nil, apperr.Invalid("invalid_key_slot", "至少填写一个 Key 后再保存")
	}

	err := m.mutateErr(func(s *stateFile) error {
		provider := s.providerOf(providerID)
		if provider == nil {
			return apperr.NotFound("provider_not_found", "平台不存在: "+providerID)
		}
		now := time.Now()
		standbyKey := sealed[KeySlotStandby]

		// 先建索引，避免边遍历边 append 造成的范围不确定。
		standbyFor := map[string]int{}
		for i := range s.Lines {
			if s.Lines[i].StandbyFor != "" {
				standbyFor[s.Lines[i].StandbyFor] = i
			}
		}

		for i := 0; i < len(s.Lines); i++ {
			line := &s.Lines[i]
			if line.ProviderID != providerID || line.Standby {
				continue
			}
			slot := keySlotOf(line.Modality)
			if k, ok := sealed[slot]; ok && line.KeyFingerprint != k.fingerprint {
				if protected(*line) {
					line.Billing = &BillingFunding{Mode: "payg-or-unknown"}
				}
				line.KeyCipher, line.KeyMasked, line.KeyFingerprint = k.cipher, k.masked, k.fingerprint
				line.Status, line.CooldownUntil, line.FailCount = StatusReady, nil, 0
				line.LastError, line.LastErrorAt = "", nil
				line.UpdatedAt = now
			}

			// 检索/重排自身就用 Key-5，无需再派生热备；其余用途各派生一条。
			if !withStandby || standbyKey.cipher == "" || slot == KeySlotStandby {
				continue
			}
			params := map[string]any{}
			for k, v := range line.Params {
				params[k] = v
			}
			if idx, ok := standbyFor[line.ID]; ok {
				clone := &s.Lines[idx]
				if clone.KeyFingerprint != standbyKey.fingerprint {
					if protected(*clone) {
						clone.Billing = &BillingFunding{Mode: "payg-or-unknown"}
					}
					clone.KeyCipher, clone.KeyMasked, clone.KeyFingerprint = standbyKey.cipher, standbyKey.masked, standbyKey.fingerprint
					clone.Status, clone.CooldownUntil, clone.FailCount = StatusReady, nil, 0
					clone.LastError, clone.LastErrorAt = "", nil
				}
				clone.Enabled, clone.Priority, clone.UpdatedAt = line.Enabled, line.Priority+10000, now
				continue
			}
			clone := Line{
				ID: newID(), Label: line.Label + " · 热备", ProviderID: line.ProviderID,
				BaseURL: line.BaseURL, Model: line.Model, Modality: line.Modality,
				Params: params, Sandbox: line.Sandbox, JSONMode: line.JSONMode,
				TimeoutMs: line.TimeoutMs, Priority: line.Priority + 10000, Enabled: line.Enabled,
				Standby: true, StandbyFor: line.ID,
				KeyCipher: standbyKey.cipher, KeyMasked: standbyKey.masked,
				KeyFingerprint: standbyKey.fingerprint,
				Status:         StatusReady, CreatedAt: now, UpdatedAt: now,
			}
			s.Lines = append(s.Lines, clone)
			standbyFor[line.ID] = len(s.Lines) - 1
		}
		// 审计只记槽位名与线路数，绝不落明文。
		updated := make([]string, 0, len(sealed))
		for slot := range sealed {
			updated = append(updated, slot)
		}
		m.auditLocked("patch", KindProvider, provider.ID, provider.Name,
			map[string]any{"keySlots": updated, "standby": withStandby})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return m.KeySlots(providerID)
}
