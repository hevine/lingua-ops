package pool

import (
	"fmt"
	"testing"
)

func TestLockKeyTwoAndThreeDimensions(t *testing.T) {
	if got := LockKey("openai", "llm", ""); got != "openai:llm" {
		t.Fatalf("二维锁键: got %q", got)
	}
	if got := LockKey("openai", "image", "gpt-image-1"); got != "openai:image:gpt-image-1" {
		t.Fatalf("三维锁键: got %q", got)
	}
}

func TestResourceLimiterIsolatesVendorAndModality(t *testing.T) {
	var l ResourceLimiter
	// A 占着 openai:image，B 的 openai:llm / deepseek:llm 完全不受影响。
	releaseImage, ok := l.TryAcquire("openai", ModalityImage, "gpt-image-1")
	if !ok {
		t.Fatal("openai:image 首次申请应成功")
	}
	defer releaseImage()

	for _, tc := range []struct{ vendor, modality, model string }{
		{"openai", ModalityLLM, "gpt-4.1"},
		{"openai", ModalityTTS, "tts-1"},
		{"openai", ModalityVideo, "sora-2"},
		{"deepseek", ModalityLLM, "deepseek-chat"},
	} {
		rel, ok := l.TryAcquire(tc.vendor, tc.modality, tc.model)
		if !ok {
			t.Fatalf("%s:%s 不应被 openai:image 阻塞", tc.vendor, tc.modality)
		}
		rel()
	}

	// image 快桶容量 2：第二个能进，第三个被快速拒绝。
	rel2, ok := l.TryAcquire("openai", ModalityImage, "gpt-image-1")
	if !ok {
		t.Fatal("openai:image 第二个许可应成功")
	}
	if _, ok := l.TryAcquire("openai", ModalityImage, "gpt-image-1"); ok {
		t.Fatal("openai:image 第三个许可应被快速拒绝")
	}
	rel2()
}

func TestResourceLimiterFastSlowSeparation(t *testing.T) {
	var l ResourceLimiter
	if TierForModel(ModalityLLM, "gemini-4-hydrogen") != TierSlow {
		t.Fatal("hydrogen 应判为慢模型")
	}
	if TierForModel(ModalityLLM, "glm-4-flash") != TierFast {
		t.Fatal("glm-4-flash 应判为快模型")
	}

	// 慢桶容量 1：占满后慢模型互斥。
	relSlow, ok := l.TryAcquire("google-ai-studio", ModalityLLM, "gemini-4-hydrogen")
	if !ok {
		t.Fatal("慢桶首次申请应成功")
	}
	if _, ok := l.TryAcquire("google-ai-studio", ModalityLLM, "gemini-helium"); ok {
		t.Fatal("同厂商慢桶应只有 1 个并发名额")
	}
	// 快桶完全独立：慢模型占满不影响快模型。
	for i := 0; i < resourceCapacityFor(ModalityLLM, TierFast); i++ {
		rel, ok := l.TryAcquire("google-ai-studio", ModalityLLM, "gemini-3.5-flash-lite")
		if !ok {
			t.Fatalf("快桶第 %d 个许可应成功", i+1)
		}
		defer rel()
	}
	relSlow()
	if _, ok := l.TryAcquire("google-ai-studio", ModalityLLM, "gemini-helium"); !ok {
		t.Fatal("慢桶释放后应可再申请")
	}
}

func TestResourceLimiterSubmitReleasesImmediately(t *testing.T) {
	var l ResourceLimiter
	// 异步视频：提交许可容量 1，拿到 task_id 释放后，轮询期间不持锁。
	releaseSubmit := l.AcquireSubmit("dashscope", ModalityVideo, "wan3.0-video")
	if _, ok := l.TryAcquire("dashscope", ModalityVideo, "wan3.0-video"); ok {
		t.Fatal("提交中视频资源域应已满")
	}
	// 释放表示「提交完成」，之后轮询状态表不占任何调度许可。
	releaseSubmit()
	rel, ok := l.TryAcquire("dashscope", ModalityVideo, "wan3.0-video")
	if !ok {
		t.Fatal("提交释放后应可立即接下一个提交")
	}
	rel()
}

func TestGateInfoReportsWatermark(t *testing.T) {
	var l ResourceLimiter
	if got := l.GateInfo(); len(got) != 0 {
		t.Fatalf("初始水位应为空，got %v", got)
	}
	rel, ok := l.TryAcquire("google-ai-studio", ModalityLLM, "gemini-3.5-flash-lite")
	if !ok {
		t.Fatal("应先拿到快桶许可")
	}
	info := l.GateInfo()
	if len(info) != 1 {
		t.Fatalf("应有 1 个资源域，got %d", len(info))
	}
	if info[0]["key"] != "google-ai-studio:llm:fast" || info[0]["inUse"] != 1 || info[0]["capacity"] != 4 {
		t.Fatalf("水位不匹配: %v", info[0])
	}
	rel()
	if got := l.GateInfo(); len(got) != 1 || got[0]["inUse"] != 0 {
		t.Fatalf("释放后 inUse 应归零: %v", got)
	}
}

func TestGateInfoSortedAndIndependent(t *testing.T) {
	var l ResourceLimiter
	relA, _ := l.TryAcquire("qwen-ai", ModalityImage, "qwen-image")
	relB, _ := l.TryAcquire("qwen-ai", ModalityLLM, "qwen-plus")
	defer relA()
	defer relB()
	info := l.GateInfo()
	if len(info) != 2 {
		t.Fatalf("应有 2 个资源域，got %d", len(info))
	}
	if !(fmt.Sprint(info[0]["key"]) < fmt.Sprint(info[1]["key"])) {
		t.Fatalf("GateInfo 应按 key 排序: %v %v", info[0]["key"], info[1]["key"])
	}
}
