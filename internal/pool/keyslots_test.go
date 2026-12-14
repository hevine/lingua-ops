package pool

import (
	"testing"
)

func TestApplyKeySlotsByModalityAndStandby(t *testing.T) {
	m := newTestModule(t)
	if _, err := m.AddProvider(AddProviderInput{
		ID: "aliyun-bailian", Name: "阿里云百炼", Protocol: "openai",
		BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1",
	}); err != nil {
		t.Fatal(err)
	}
	models := map[string]string{
		ModalityLLM: "qwen3.7-max", ModalityOmni: "qwen3.5-omni-plus",
		ModalityImage: "qwen-image-3.0", ModalityVideo: "videoretalk",
		ModalityTTS: "qwen3-tts-flash", ModalityASR: "fun-asr",
		ModalityEmbedding: "text-embedding-v4", ModalityReranker: "qwen3-rerank",
	}
	ids := map[string]string{}
	for mod, model := range models {
		line, err := m.AddLine(AddLineInput{
			Label: model, ProviderID: "aliyun-bailian",
			BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1",
			Model:   model, Modality: mod,
		})
		if err != nil {
			t.Fatal(err)
		}
		ids[mod] = line.ID
	}

	keys := map[string]string{
		KeySlotMain: "sk-key-1", KeySlotOmni: "sk-key-2", KeySlotGen: "sk-key-3",
		KeySlotVoice: "sk-key-4", KeySlotStandby: "sk-key-5",
	}
	views, err := m.ApplyKeySlots("aliyun-bailian", keys, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 5 {
		t.Fatalf("槽位数应为 5，实际 %d", len(views))
	}
	for _, view := range views {
		if !view.Configured || view.Fingerprint == "" {
			t.Fatalf("槽位 %s 未落位: %+v", view.Slot, view)
		}
	}

	// 每个用途解析到自己的 Key；向量/重排用 Key-5。
	want := map[string]string{
		ModalityLLM: "sk-key-1", ModalityOmni: "sk-key-2", ModalityImage: "sk-key-3",
		ModalityVideo: "sk-key-3", ModalityTTS: "sk-key-4", ModalityASR: "sk-key-4",
		ModalityEmbedding: "sk-key-5", ModalityReranker: "sk-key-5",
	}
	for mod, id := range ids {
		cand, err := m.ResolveLine(id)
		if err != nil || cand.APIKey != want[mod] {
			t.Fatalf("%s 应解析到 %s，实际 %v / %v", mod, want[mod], cand.APIKey, err)
		}
	}

	// 除 embedding/reranker 外各自派生一条 Key-5 热备线路（6 条）。
	standby := 0
	for _, view := range m.ListLineViews() {
		if !view.Standby {
			continue
		}
		standby++
		cand, err := m.ResolveLine(view.ID)
		if err != nil || cand.APIKey != "sk-key-5" {
			t.Fatalf("热备线路应解析到 Key-5: %+v %v", cand, err)
		}
		if view.StandbyFor == "" || view.Priority < 10000 {
			t.Fatalf("热备线路缺少源线路或优先级不够低: %+v", view)
		}
	}
	if standby != 6 {
		t.Fatalf("热备线路应为 6 条，实际 %d", standby)
	}

	// 重新提交只剩 Key-1 变更：幂等更新，不重复派生热备。
	if _, err := m.ApplyKeySlots("aliyun-bailian", map[string]string{
		KeySlotMain: "sk-key-1-rotated",
	}, true); err != nil {
		t.Fatal(err)
	}
	if cand, err := m.ResolveLine(ids[ModalityLLM]); err != nil || cand.APIKey != "sk-key-1-rotated" {
		t.Fatalf("Key-1 轮换失败: %+v %v", cand, err)
	}
	if cand, err := m.ResolveLine(ids[ModalityEmbedding]); err != nil || cand.APIKey != "sk-key-5" {
		t.Fatalf("留空槽位不应改动: %+v %v", cand, err)
	}
	standbyCount := 0
	for _, view := range m.ListLineViews() {
		if view.Standby {
			standbyCount++
		}
	}
	if standbyCount != 6 {
		t.Fatalf("重复提交不应新建热备线路，实际 %d 条", standbyCount)
	}

	// 不同用途落在不同分桶：一路冷却不连坐其他用途。
	m.mu.RLock()
	buckets := map[string]bool{}
	for _, line := range m.state.Lines {
		if line.Standby {
			continue
		}
		buckets[m.state.bucketOf(line)] = true
	}
	m.mu.RUnlock()
	if len(buckets) != 5 {
		t.Fatalf("应有 5 个独立分桶，实际 %d: %v", len(buckets), buckets)
	}
}
