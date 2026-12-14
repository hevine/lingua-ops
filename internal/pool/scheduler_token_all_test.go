package pool

import (
	"testing"
	"time"
)

// 安心体验把免费额度统一成「每模型 50w token」（火山方舟口径）。生成类模型
// （image/3d/video/tts）的 token 包必须像 llm 一样触发用完即停，否则额度耗尽后
// 仍会被派发、落到按量计费。回归背景：原先只有 llm/omni/embedding 看 token 包，
// 生成类模态只看各自单位（image/credit/request/char/second），token 包形同虚设。
func TestTokenPackStopsAllModalities(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.Local)
	exp := now.Add(30 * 24 * time.Hour)

	view := func(model, unit, modality string, remaining int64) PackView {
		return PackView{
			Pack: Pack{
				ProviderID: "volcano-ark", Model: model,
				Unit: unit, Modality: modality, Enabled: true, ExpiresAt: exp,
			},
			RemainingTokens: remaining,
		}
	}
	line := func(model, modality string) Line {
		return Line{ProviderID: "volcano-ark", Model: model, Modality: modality}
	}

	cases := []struct {
		name     string
		line     Line
		packs    []PackView
		wantStop bool
	}{
		// 生成类模态：显式 token 包耗尽即停
		{"image token 耗尽应停", line("doubao-seedream-5-5-261028", ModalityImage),
			[]PackView{view("doubao-seedream-5-5-261028", "token", ModalityImage, 0)}, true},
		{"3d token 耗尽应停", line("doubao-seed3d-3-0", Modality3D),
			[]PackView{view("doubao-seed3d-3-0", "token", Modality3D, 0)}, true},
		{"video token 耗尽应停", line("doubao-seedance-1-0-pro-fast-251015", ModalityVideo),
			[]PackView{view("doubao-seedance-1-0-pro-fast-251015", "token", ModalityVideo, 0)}, true},
		{"tts token 耗尽应停", line("doubao-seed-audio-1-5-261128", ModalityTTS),
			[]PackView{view("doubao-seed-audio-1-5-261128", "token", ModalityTTS, 0)}, true},
		// token 有余不停
		{"image token 有余不停", line("doubao-seedream-5-5-261028", ModalityImage),
			[]PackView{view("doubao-seedream-5-5-261028", "token", ModalityImage, 1000)}, false},
		{"3d token 有余不停", line("doubao-seed3d-3-0", Modality3D),
			[]PackView{view("doubao-seed3d-3-0", "token", Modality3D, 999999)}, false},
		// 向后兼容：无 token 包时各模态维持原单位判定
		{"3d 无token包·credit耗尽仍停", line("hy-3d-texture-3.6", Modality3D),
			[]PackView{view("hy-3d-texture-3.6", "credit", Modality3D, 0)}, true},
		{"3d 无token包·credit有余不停", line("hy-3d-texture-3.6", Modality3D),
			[]PackView{view("hy-3d-texture-3.6", "credit", Modality3D, 50)}, false},
		{"tts 无token包·char耗尽仍停", line("Doubao-Seed-TTS-3.0", ModalityTTS),
			[]PackView{view("Doubao-Seed-TTS-3.0", "char", ModalityTTS, 0)}, true},
		// 不同模型不串台
		{"异模型token耗尽不误停", line("doubao-seed3d-3-0", Modality3D),
			[]PackView{view("doubao-seedream-4-0-260415", "token", ModalityImage, 0)}, false},
	}
	for _, tc := range cases {
		got := packStopForModality(tc.packs, tc.line, tc.line.Modality, now)
		if got != tc.wantStop {
			t.Fatalf("%s: 停线判定 = %v, 期望 %v", tc.name, got, tc.wantStop)
		}
	}
}
