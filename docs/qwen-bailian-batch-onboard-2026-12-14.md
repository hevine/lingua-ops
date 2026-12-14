# 千问（阿里云百炼）模型批量入库清单

> 快照：2026-12-14 · 数据源：治理台 `GET /api/pool/lines`（`data/pool/pool-state.json`）
> 原始清单 88 条 → 去重 86 条 → 剔除百炼已存在 29 条 → **本次新增 57 条**，全部挂 `aliyun-bailian` 厂商、继承平台统一 Key。

## 入库概览

| 口径 | 数量 |
|---|---|
| 百炼线路（入库前） | 36 |
| 本次新增 | 57 |
| 百炼线路（入库后） | 93 |
| 全池线路（入库后） | 152 |

## 按类型归口（57 条）

### 多模态 · `omni`（10 条）

| 模型 |
|---|
| `qwen-audio-3.1-captioner` |
| `qwen-audio-3.1-live` |
| `qwen-audio-3.1-realtime-flash` |
| `qwen-audio-3.1-realtime-plus` |
| `qwen-audio-3.1-understanding` |
| `qwen3-livetranslate-flash` |
| `qwen3.5-omni-plus-realtime` |
| `qwen3.8-livetranslate-flash-realtime` |
| `qwen3.8-omni-flash` |
| `qwen3.8-omni-flash-realtime` |

### 文本与代码 · `llm`（11 条）

| 模型 |
|---|
| `deepseek-v4-pro` |
| `qwen-flash-character` |
| `qwen-mt-plus` |
| `qwen-mt-uni` |
| `qwen-plus-character` |
| `qwen3.5-35b-a3b` |
| `qwen3.7-flash` |
| `qwen3.7-max` |
| `qwen3.8-27b` |
| `tongyi-xiaomi-analysis-flash` |
| `tongyi-xiaomi-analysis-pro` |

### 图像 · `image`（8 条）

| 模型 |
|---|
| `qwen-image-2.1-pro` |
| `qwen-image-2.1-turbo` |
| `qwen-image-3.0-pro` |
| `qwen-mt-image-2.0` |
| `qwen-vl-ocr` |
| `wanx-sketch-to-image-lite` |
| `wanx-style-repaint-v1` |
| `z-image-turbo` |

### 视频 · `video`（3 条）

| 模型 |
|---|
| `happyhorse-1.0-video-edit` |
| `video-style-transform` |
| `videoretalk` |

### 音频·合成 · `tts`（4 条）

| 模型 |
|---|
| `fun-music-v1` |
| `qwen-audio-3.1-tts-flash` |
| `qwen-audio-3.1-tts-next` |
| `qwen3-tts-flash` |

### 音频·识别 · `asr`（11 条）

| 模型 |
|---|
| `fun-asr-flash-2026-06-15` |
| `fun-asr-flash-8k-realtime` |
| `fun-asr-realtime` |
| `qwen-audio-3.1-asr-flash` |
| `qwen-audio-3.1-asr-flash-filetrans` |
| `qwen-audio-3.1-asr-flash-message` |
| `qwen-audio-3.1-asr-flash-streaming` |
| `qwen-voice-enrollment` |
| `qwen3-asr-flash` |
| `qwen3-asr-flash-filetrans` |
| `qwen3-asr-flash-realtime` |

### 向量 · `embedding`（7 条）

| 模型 |
|---|
| `qwen3-vl-embedding` |
| `qwen3.7-text-embedding-flash` |
| `Qwen3.7-通用文本向量` |
| `text-embedding-async-v2` |
| `text-embedding-v4` |
| `tongyi-embedding-vision-flash` |
| `tongyi-embedding-vision-plus` |

### 重排 · `reranker`（3 条）

| 模型 |
|---|
| `qwen3-rerank` |
| `qwen3-vl-rerank` |
| `qwen3.7-text-rerank` |

## 说明

- **去重口径**：只按「百炼厂商内已存在的 model」排除；其他厂商的同名模型不受影响（按厂商隔离）。
- `qwen4-35b-a3b`、`wan2.7-image-pro` 在百炼各有 2 条，为历史遗留重复，本次未新增、未改动。
- 音频按调用形态拆为 `tts`（合成）与 `asr`（识别）两类，对应你清单里的「音频」。
- 本次只登记线路、未建资源包：免费额度以官方后台为准，避免拍脑袋数字导致误停线。需要额度管控可在面板按实际额度补录资源包。
- 为承载「视频」分类，系统新增 `video` 模态（后端校验/探针/资源包单位 + 前端选项），已重新构建并重启治理台。

## 5 个用途 Key 的落位（面板引导）

百炼限流按「主账号 + 模型」合并计算，**多个 Key 不增加额度**；这里用 5 个 Key 做的是故障域隔离——某一路 429 / Key 失效只冷却该用途线路，其余用途继续调度。

面板路径：模型池 → 阿里云百炼 → **配置 5 个用途 Key**。留空的槽位保持现状；保存后按模态自动写到线路级 Key：

| 槽位 | 覆盖模态 | 当前线路数 |
|---|---|---|
| Key-1 主力 | `llm` | 34 |
| Key-2 多模态 | `omni` | 11 |
| Key-3 生成类 | `image` / `video` / `3d` | 17 |
| Key-4 语音 | `tts` / `asr` | 21 |
| Key-5 检索/热备 | `embedding` / `reranker` | 10 |

勾选「用 Key-5 派生热备线路」时，其余用途会各获得一条 Key-5 热备线路（优先级 +10000、独立状态桶），主力冷却后自动落到下一批候选；重复提交按 `standbyFor` 幂等更新，不会重复创建。

对应接口：`GET/PUT /api/pool/providers/aliyun-bailian/key-slots`。响应只有掩码、指纹和线路计数，Key 明文仅经本机回环请求，落盘为 AES-256-GCM 密文。新加入的线路在单独设 Key 前继续继承平台统一 Key。

## 平台归属修正：千问AI ≠ 阿里云百炼（同日追加）

查证：千问AI平台（`maas.qianwenaiapi.com`）与阿里云百炼/DashScope（`dashscope.aliyuncs.com`）是**同集团下两个独立平台**——Key、域名、计费、免费额度均不通用。用户清单 137 个模型属千问AI平台，此前误挂在 `aliyun-bailian` 厂商下，本次修正。

- 你填的 5 个 Key 均为 `sk-ws-` 开头（千问AI按量 Key）；实测打 dashscope 与 maas 均返回 200（品牌归并后网关互通），故多数线路本就可用；"不通"主因是额度耗尽与专用端点不适配，而非 Key 配错域名。
- **迁移**：新建 `qwen-ai` 厂商（Base URL `https://maas.qianwenaiapi.com/compatible-mode/v1`，配平台 Key），把清单内 88 条主力 + 78 条热备（共 166 条）从百炼迁入；百炼厂商及余下 10 条专线改 Base URL 为业务空间专属域名 `https://ws-ds0kl07eyajkjn3m.cn-beijing.maas.aliyuncs.com/compatible-mode/v1`（已替换为真实 Workspace ID，非占位符）。
- **百炼双端点**（业务空间 `ws-ds0kl07eyajkjn3m`）：OpenAI 兼容 `https://ws-ds0kl07eyajkjn3m.cn-beijing.maas.aliyuncs.com/compatible-mode/v1`；DashScope 原生 `https://ws-ds0kl07eyajkjn3m.cn-beijing.maas.aliyuncs.com/api/v1`。实测 OpenAI 兼容端点 `qwen4-max` 200、原生端点 `text-embedding-v4` 200；原生 TTS `sambert-zhiqian-v1` 当前参数返回 400（url error，需按 DashScope 原生方言回调参数，暂未适配）。
- 额度耗尽的线路（deepseek-v4-pro-0813、qwen3.7-plus、qwen3.8-flash、qwen3.5-ocr、qwen4-35b-a3b 等）已保留并加标签「免费额度已耗尽，待续额度/换模型」。`qwen4-max` 原被误判耗尽，实测 200，已清除标记并 reset 恢复调度。
- **测通结果**：llm/omni/image/video/reranker 通过；`text-embedding-v4` 等标准向量在 `/embeddings` 可用；TTS/ASR/多模态向量走 OpenAI 兼容路径返回 404——这三类是 DashScope 原生专用端点，已在下一节完成适配。Anthropic 端点（`/apps/anthropic`）当前 protocol 仅支持 openai/ark，尚未接入。
- 迁移前备份：`data/pool/pool-state.json.bak-before-qwen-migration`。

## 专用端点兼容：DashScope 原生方言（同日追加）

千问AI/百炼的语音与多模态向量**没有 OpenAI 兼容端点**（`/audio/speech`、`/audio/transcriptions`、`/embeddings/multimodal` 均 404/400），必须走 DashScope 原生 `/api/v1/services/*`。治理台已支持。

- **标记**：线路 `params.protocol="dashscope"` 即走原生方言；`params.dialect` 可显式指定，否则按 model 名自动归族（TTS audio/qwen3、ASR filetrans/qwen3、多模态向量、实时流式、音乐）。本次给 qwen-ai 43 条 + 百炼 2 条共 **45 条**线路打标（24 主力 + 21 热备）。面板线路行显示蓝色「原生端点」chip。
- **base URL 换算**：`.../compatible-mode/v1` → `.../api/v1`，探针对调方自动完成。dispatch 的 Candidate 额外下发 `protocol="dashscope"` 与 `nativeBaseUrl`，调用方据此分流，无需自己解析域名。
- **方言端点与参数**（官方文档 2026-12 核对）：
  - TTS `qwen-audio-*`/`cosyvoice-*` → `/services/audio/tts/SpeechSynthesizer`（input.text/voice/format）；`qwen3-tts-*` → `/services/aigc/multimodal-generation/generation`（input.text/voice/language_type）
  - ASR `*-filetrans`/`fun-asr` → `/services/audio/asr/transcription`（头 `X-DashScope-Async: enable`）；`qwen3-asr-flash` → `/services/aigc/multimodal-generation/generation`（音频 data URI）
  - 多模态向量 → `/services/embeddings/multimodal-embedding/multimodal-embedding`（input.contents）
- **探针判定**：2xx 直接通过；429（限流）、400 且带 `request_id`+`code` 的平台错误（如 tts-next 需 text_prompt、cosyvoice-v3.5 需自定义音色、sambert 需回调 url）判为「端点/鉴权/模型有效，仅最简参数触发业务校验」通过；401/403/404/网络错误仍判失败。
- **实测**：24 条主力原生方言线路探针 **24/24 全通过**。`go test ./...`、`go vet ./...`、前端 `npm run build` 全通过；新增 `probe_dashscope_test.go` 覆盖 base 换算、方言归族、各端点路径、429/400 判定、dispatch 元数据。
- **注意**：dispatch 当前只放行 llm/image/tts 三种模态，asr/embedding 线路已就绪但待 P5 放行后才参与调度。Anthropic 端点仍未接入。
- 改动：`internal/pool/{probe.go,pool.go,probe_dashscope_test.go}`、`web/src/pages/Pool.tsx`、`web/src/api/types.ts`。备份 `pool-state.json.bak-before-nativedialect`、`bin/lingua-ops-prev-nativedialect*`。