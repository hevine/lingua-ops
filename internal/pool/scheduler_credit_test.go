package pool

import (
	"testing"
	"time"
)

// 免费额度「用完即停」的模态覆盖：
//   - 3D / video / image：积分（credit）包耗尽即停发（腾讯 tokenHub 3D 免费额度口径）
//   - omni / embedding：按 token 计量，token 包耗尽即停发
//
// 回归背景：原先 credit 只在 validUnits 里、未纳入任何 modalityUnits，
// 积分包耗尽后线路仍会被派发，转按量计费；omni/embedding 的 token 包同理。
func TestPackStopCoversCreditAndTokenModalities(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.Local)
	exp := now.Add(30 * 24 * time.Hour)

	view := func(model, unit, modality string, remaining int64) PackView {
		return PackView{
			Pack: Pack{
				ProviderID: "tencent-tokenhub", Model: model,
				Unit: unit, Modality: modality, Enabled: true, ExpiresAt: exp,
			},
			RemainingTokens: remaining,
		}
	}
	line := func(model, modality string) Line {
		return Line{ProviderID: "tencent-tokenhub", Model: model, Modality: modality}
	}

	cases := []struct {
		name     string
		line     Line
		packs    []PackView
		wantStop bool
	}{
		{"3d 积分耗尽应停", line("hy-3d-texture-3.6", Modality3D),
			[]PackView{view("hy-3d-texture-3.6", "credit", Modality3D, 0)}, true},
		{"3d 积分有余不停", line("hy-3d-texture-3.6", Modality3D),
			[]PackView{view("hy-3d-texture-3.6", "credit", Modality3D, 50)}, false},
		{"video 积分耗尽应停", line("yt-video-humanactor", ModalityVideo),
			[]PackView{view("yt-video-humanactor", "credit", ModalityVideo, 0)}, true},
		{"image 积分耗尽应停", line("hy-3d-polygen-image-3.0", ModalityImage),
			[]PackView{view("hy-3d-polygen-image-3.0", "credit", ModalityImage, 0)}, true},
		{"omni token 耗尽应停", line("hy-vision-2.0-instruct", ModalityOmni),
			[]PackView{view("hy-vision-2.0-instruct", "token", ModalityOmni, 0)}, true},
		{"embedding token 耗尽应停", line("kinfra-text-embedding-4b", ModalityEmbedding),
			[]PackView{view("kinfra-text-embedding-4b", "token", ModalityEmbedding, 0)}, true},
		{"embedding token 有余不停", line("kinfra-text-embedding-4b", ModalityEmbedding),
			[]PackView{view("kinfra-text-embedding-4b", "token", ModalityEmbedding, 1000)}, false},
	}
	for _, tc := range cases {
		got := packStopForModality(tc.packs, tc.line, tc.line.Modality, now)
		if got != tc.wantStop {
			t.Fatalf("%s: 停线判定 = %v, 期望 %v", tc.name, got, tc.wantStop)
		}
	}
}

// 同一模型名挂在两个平台（如旧 TokenHub 与新账号 TokenHub-2，或 TokenHub 与智谱）
// 时，资源包停线只认本平台的包，不能因另一账号同名模型包有余量而继续派发。
func TestPackStopScopedByProvider(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.Local)
	exp := now.Add(365 * 24 * time.Hour)

	packFor := func(provider, model, unit, modality string, remaining int64) PackView {
		return PackView{
			Pack: Pack{
				ProviderID: provider, Model: model,
				Unit: unit, Modality: modality, Enabled: true, ExpiresAt: exp,
			},
			RemainingTokens: remaining,
		}
	}
	for _, tc := range []struct {
		name     string
		provider string
		model    string
		modality string
		unit     string
		ownLeft  int64
		otherLeft int64
		wantStop bool
	}{
		{"llm 本账号包尽·他账号同名包有余→停", "tencent-tokenhub-2", "glm-5.3", ModalityLLM, "token", 0, 900000, true},
		{"llm 本账号包有余→不停", "tencent-tokenhub-2", "glm-5.3", ModalityLLM, "token", 500000, 0, false},
		{"3d credit 本账号包尽·他账号有余→停", "tencent-tokenhub-2", "hy-3d-3.6", Modality3D, "credit", 0, 100, true},
		{"video credit 本账号包尽·他账号有余→停", "tencent-tokenhub-2", "yt-video-humanactor", ModalityVideo, "credit", 0, 50, true},
		{"本平台无包·他平台同名包尽→不误停", "zhipu", "glm-5.3", ModalityLLM, "token", 0, 0, false},
	} {
		packs := []PackView{
			packFor(tc.provider, tc.model, tc.unit, tc.modality, tc.ownLeft),
			packFor("tencent-tokenhub", tc.model, tc.unit, tc.modality, tc.otherLeft),
		}
		if tc.provider == "zhipu" {
			packs = packs[1:] // zhipu 自己没有包，只有 tencent-tokenhub 的包耗尽
		}
		line := Line{ProviderID: tc.provider, Model: tc.model, Modality: tc.modality}
		if got := packStopForModality(packs, line, line.Modality, now); got != tc.wantStop {
			t.Fatalf("%s: got %v, want %v", tc.name, got, tc.wantStop)
		}
	}
}
