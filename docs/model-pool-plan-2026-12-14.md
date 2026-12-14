# 模型池线路盘点与调度方案

> 快照：2026-12-14 20:00 · 数据源：治理台 `GET /api/pool/lines` + `GET /api/pool/packs`（落地 `data/pool/pool-state.json`）
> 口径：`internal/pool/scheduler.go` 的 `CapabilitiesOf`（能力画像）+ `routeStatus`（可用性）。除第 0 节列出的 6 条调整外，其余只做盘点、不改线路。

## 0. 本次已执行的调整（2026-12-14 20:30）

误挂成文本的 6 条线路已处理，`modality=llm` 从 54 → **50**，`image` 从 14 → **18**：

| 线路 | 模型 | 处理 | 原因 |
|---|---|---|---|
| qwen-image-3.0-pro | `qwen-image-3.0-pro` | `modality: image` | 图像生成模型 |
| qwen-mt-image-2.0 | `qwen-mt-image-2.0` | `modality: image` | 图像生成模型 |
| wanx-style-repaint-v1 | `wanx-style-repaint-v1` | `modality: image` | 图像重绘模型 |
| wanx-sketch-to-image-lite | `wanx-sketch-to-image-lite` | `modality: image` | 草图生图模型 |
| 百炼 qwen3.5-ocr | `qwen3.5-ocr` | `enabled: false` | OCR，应用里没有 OCR 消费方；且额度已耗尽 |
| DeepSeek-OCR | `deepseek-ai/DeepSeek-OCR` | `enabled: false` | OCR，同上（没有消费方） |

> 后续口径：`image` 模态在这套池子里的语义是「图像服务」（现有 18 条里本来就含 `paddleocr-vl-1.6`、`deepSeek-ocr`、`HunyuanOCR`）。如果希望把这两条 OCR 也归到 `image` 而不是停用，一条 `PATCH` 即可。


## 1. 一句话结论

`modality=llm` 共 **50 条**，能立刻调用的 **11 条**（其中能跑创意/剧本的 5 条、只能跑精修的 4 条、视觉 2 条、误挂的图像/OCR 0 条）。

剩下 39 条：**额度耗尽 24 条**（百炼 21 + 星火 3）、**没填 key 11 条**（全部是七牛）、**人工停用 4 条**（小米 MiMo ×2 + 本次停用的 2 条 OCR）。

最刺眼的一条：**七牛 11 条线路状态是 ready，但一条 key 都没有**——补一次 key，可用池就能从 11 跳到 22。

## 2. 总览

| 维度 | 分布 |
|---|---|
| 总数（`modality=llm`） | 50 条 |
| 可用性 | 可用 11 / 额度耗尽 24 / 无凭证 11 / 停用 4 |
| 能力类型 | 文本 47 / 视觉专用 3 |
| 思考开关 | 可关 44 / 不可关 6 |
| 档位 | flash 16 / standard 25 / pro 9 |
| 按供应商 | aliyun-bailian 22 / qiniu 11 / zhipu 4 / tencent-tokenhub 4 / xfyun-xinghuo 4 / xiaomi-mimo 2 / siliconflow 2 / volcano-ark 1 |
| 耗尽集中在 | aliyun-bailian 21 / xfyun-xinghuo 3 |

## 3. 场景 → 画像 → 线路

节点到画像的映射（`server/src/domain/pool.ts` 的 `NODE_LLM_PROFILE`）：

| 节点 | 画像 | 规则（scheduler.go `profileRules`） |
|---|---|---|
| `concept` 创意 | `interactive` | 文本线路 + 思考可关（短预算下思考不可关的正文必空） |
| `script` 剧本、`storyboard` 分镜 | `long-output` | 同上，且必须吐得出长 JSON（思考不可关会吃满 max_tokens、正文 0 字） |
| 精修 / 重写 | `deep` | 文本线路全参与，开思维链，旗舰优先 |
| 图片理解 / 视觉 | `vision` | 只选视觉专用线路 |
| 其余杂项 | `balanced` | 不筛选，按号池优先级直排 |

### 3.1 interactive（创意）+ long-output（剧本 / 分镜）——共用「文本 + 思考可关」池

可用 **5 条**，按「快到期的先烧」排序：

| 线路 | 模型 | 供应商 | 档位 | 剩余 token | 到期天数 | 状态 | 最近报错 |
|---|---|---|---|---|---|---|---|
| 星辰 spark-x2.6 | `spark-x2.6` | xfyun-xinghuo | standard | 992,857,657 | 22 | 可用 | — |
| kimi-k3-1-pro-261024 | `kimi-k3-1-pro-261024` | volcano-ark | pro | 470,260 | 173 | 可用 | — |
| GLM-4.7 | `glm-4.7-flash` | zhipu | flash | 按量 | — | 可用 | — |
| GLM-4-Flash | `glm-4-flash` | zhipu | flash | 按量 | — | 可用 | — |
| XingChenAGI/Xing4.1-Preview | `XingChenAGI/Xing4.1-Preview` | siliconflow | standard | 按量 | — | 可用 | — |

> 「按量」= 没有资源包（走账户余额），不参与到期排序、排在包后面。

### 3.2 deep（精修）——「思考不可关」的旗舰线

可用 **4 条**，全部在腾讯 tokenhub，且都是 ~355 天的长周期包：

| 线路 | 模型 | 供应商 | 档位 | 剩余 token | 到期天数 | 状态 | 最近报错 |
|---|---|---|---|---|---|---|---|
| tokenHub glm-5.3 | `glm-5.3` | tencent-tokenhub | standard | 759,417 | 355 | 可用 | — |
| glm-5.4 | `glm-5.4` | tencent-tokenhub | standard | 907,368 | 356 | 可用 | 响应超时（90000ms） |
| glm-5.3-flash | `glm-5.3-flash` | tencent-tokenhub | flash | 1,000,000 | 356 | 可用 | — |
| glm-5.3-flashx | `glm-5.3-flashx` | tencent-tokenhub | flash | 72,951 | 357 | 可用 | — |

> `interactive` / `long-output` **硬排除**这批线路：实测 `glm-5.3-flash` 给到 16000 max_tokens 时 `completion_tokens=16000 / reasoning_tokens=16000 / 正文 0 字符`，单次烧 4.5 分钟还出不来。

### 3.3 vision（图片理解）

可用 **2 条**，都是免费额度：

| 线路 | 模型 | 供应商 | 档位 | 剩余 token | 到期天数 | 状态 | 最近报错 |
|---|---|---|---|---|---|---|---|
| 智谱图片识别ocr | `glm-4v-flash` | zhipu | flash | 按量 | — | 可用 | — |
| GLM-4V-Flash | `glm-4v-flash` | zhipu | flash | 按量 | — | 可用 | — |

### 3.4 误挂在 `llm` 模态下的非对话模型

`llm` 里共有 2 条：`qwen3.5-ocr`、`deepseek-ai/DeepSeek-OCR`（其中 0 条属可用状态）。

图像生成 / OCR / 重绘模型，被按文本线路排进去就是 400。它们现在混在 `interactive` / `balanced` 候选里，是数据卫生问题。

## 4. 不可用清单（39 条）

### 4.1 额度耗尽（24 条）

| 线路 | 模型 | 供应商 | 档位 | 剩余 token | 到期天数 | 状态 | 最近报错 |
|---|---|---|---|---|---|---|---|
| 百炼 Deepseek-v4-pro-0813 | `deepseek-v4-pro-0813` | aliyun-bailian | pro | 按量 | — | 额度耗尽 | 额度用尽或账号被限制（403） |
| 百炼 qwen3.7-plus | `qwen3.7-plus` | aliyun-bailian | standard | 374,435 | 53 | 额度耗尽 | 额度用尽或账号被限制（403） |
| qwen4-35b-a3b | `qwen4-35b-a3b` | aliyun-bailian | standard | 100,000 | 20 | 额度耗尽 | — |
| qwen4-max | `qwen4-max` | aliyun-bailian | pro | 1,000,000 | 19 | 额度耗尽 | — |
| 星辰 Spark-X2.6-4B | `spark-x2.6-4b` | xfyun-xinghuo | standard | 按量 | — | 额度耗尽 | 额度用尽或账号被限制（403） |
| 星辰 Spark-X2.6-1.7B | `spark-x2.6-1.7b` | xfyun-xinghuo | standard | 按量 | — | 额度耗尽 | 额度用尽或账号被限制（403） |
| 星辰 Spark-X2.5-4B | `spark-x2.5-4b` | xfyun-xinghuo | standard | 按量 | — | 额度耗尽 | — |
| qwen3.8-flash | `qwen3.8-flash` | aliyun-bailian | flash | 1,000,000 | 170 | 额度耗尽 | — |
| qwen3.8-2.4t-a95b | `qwen3.8-2.4t-a95b` | aliyun-bailian | standard | 1,000,000 | 172 | 额度耗尽 | — |
| deepseek-v4.1-flash | `deepseek-v4.1-flash` | aliyun-bailian | flash | 1,000,000 | 172 | 额度耗尽 | — |
| gui-plus | `gui-plus` | aliyun-bailian | standard | 按量 | — | 额度耗尽 | — |
| kimi-k3 | `kimi-k3` | aliyun-bailian | standard | 按量 | — | 额度耗尽 | — |
| qwen-mt-lite | `qwen-mt-lite` | aliyun-bailian | flash | 按量 | — | 额度耗尽 | — |
| qwen3.8-max-0902 | `qwen3.8-max-0902` | aliyun-bailian | pro | 按量 | — | 额度耗尽 | — |
| tongyi-intent-detect-v3 | `tongyi-intent-detect-v3` | aliyun-bailian | standard | 按量 | — | 额度耗尽 | — |
| decision-model | `decision-model` | aliyun-bailian | standard | 按量 | — | 额度耗尽 | — |
| qwen3-vl-plus | `qwen3-vl-plus` | aliyun-bailian | standard | 按量 | — | 额度耗尽 | — |
| qwen-mt-flash | `qwen-mt-flash` | aliyun-bailian | flash | 按量 | — | 额度耗尽 | — |
| glm-5.4 | `glm-5.4` | aliyun-bailian | standard | 按量 | — | 额度耗尽 | — |
| kimi-k3.1-pro | `kimi-k3.1-pro` | aliyun-bailian | pro | 按量 | — | 额度耗尽 | — |
| glm-5.3 | `glm-5.3` | aliyun-bailian | standard | 按量 | — | 额度耗尽 | — |
| MiniMax-M2.5 | `MiniMax-M2.5` | aliyun-bailian | standard | 按量 | — | 额度耗尽 | — |
| deepseek-v4-flash-0731 | `deepseek-v4-flash-0731` | aliyun-bailian | flash | 按量 | — | 额度耗尽 | — |
| deepseek-v4.1-flash-1017 | `deepseek-v4.1-flash-1017` | aliyun-bailian | flash | 按量 | — | 额度耗尽 | — |

### 4.2 没填 key（11 条，全部七牛）

| 线路 | 模型 | 供应商 | 档位 | 剩余 token | 到期天数 | 状态 | 最近报错 |
|---|---|---|---|---|---|---|---|
| 七牛 · deepseek/deepseek-v4.1-flash | `deepseek/deepseek-v4.1-flash` | qiniu | flash | 按量 | — | 无凭证 | — |
| 七牛 · qwen/qwen3.8-flash-next | `qwen/qwen3.8-flash-next` | qiniu | flash | 按量 | — | 无凭证 | — |
| 七牛 · z-ai/glm-5.3-flash | `z-ai/glm-5.3-flash` | qiniu | flash | 按量 | — | 无凭证 | — |
| 七牛 · minimax/minimax-m2.5 | `minimax/minimax-m2.5` | qiniu | standard | 按量 | — | 无凭证 | — |
| 七牛 · moonshotai/kimi-k3 | `moonshotai/kimi-k3` | qiniu | standard | 按量 | — | 无凭证 | — |
| 七牛 · z-ai/glm-5.4 | `z-ai/glm-5.4` | qiniu | standard | 按量 | — | 无凭证 | — |
| 七牛 · qwen/qwen4-max | `qwen/qwen4-max` | qiniu | pro | 按量 | — | 无凭证 | — |
| 七牛 · deepseek/deepseek-v4-pro | `deepseek/deepseek-v4-pro` | qiniu | pro | 按量 | — | 无凭证 | — |
| 七牛 · bytedance/doubao-seed-2-1-pro | `bytedance/doubao-seed-2-1-pro` | qiniu | pro | 按量 | — | 无凭证 | — |
| 七牛 · stepfun/step-5 | `stepfun/step-5` | qiniu | standard | 按量 | — | 无凭证 | — |
| qiniu/conatus-free | `qiniu/conatus-free` | qiniu | standard | 895,359 | 18 | 无凭证 | — |

### 4.3 人工停用（4 条）

| 线路 | 模型 | 供应商 | 档位 | 剩余 token | 到期天数 | 状态 | 最近报错 |
|---|---|---|---|---|---|---|---|
| 百炼 qwen3.5-ocr | `qwen3.5-ocr` | aliyun-bailian | standard | 901,831 | 53 | 已停用 | — |
| MiMo V2.6 Flash | `mimo-v2.6-flash` | xiaomi-mimo | flash | 按量 | — | 已停用 | — |
| MiMo V2.6 Pro | `mimo-v2.6-pro` | xiaomi-mimo | pro | 按量 | — | 已停用 | — |
| deepseek-ai/DeepSeek-OCR | `deepseek-ai/DeepSeek-OCR` | siliconflow | standard | 按量 | — | 已停用 | — |

## 5. 五个判断

1. **百炼整包塌了**：21 条 `exhausted`，占全池 42%。活着的「文本 + 思考可关」pro 档只剩 `kimi-k3-1-pro` 一条，长输出没有高质量备胎。
2. **七牛的 11 条是「假可用」**：状态 ready 但没凭证，调度器会选中再失败，白烧一次重试。补 key 是当前性价比最高的动作。
3. **deep 只有一家供应商**：4 条全在腾讯 tokenhub，同家断供就整体没有精修线；好在包到 2027-12，不急。
4. **免费线在扛主力**：`glm-4-flash` / `glm-4.7-flash` 是 `concept` 的实际主力，实测长 prompt 下会连续吐非法 JSON（E-012 排查记录），失败率明显高于付费线。
5. **视觉只有 2 条免费线**（`glm-4v-flash`），做「看图写脚本」这类需求会很脆。

## 6. 建议方案

**P0 · 立刻做（成本低、收益直接）**

1. **补七牛 key**：11 条 ready 线路一次回血，可用池 11 → 22；七牛里有 `glm-5.4`、`qwen4-max`、`deepseek-v4-pro`、`kimi-k3`、`doubao-seed-2-1-pro` 这批 pro/flagship，正好补上百炼塌掉的高质量空档。
2. **把 2 条图像/OCR 线路的 `modality` 改成 `image`**（或停用），别让它们继续污染 `interactive` / `balanced` 候选池。
3. **给 `concept` 的 `interactive` 画像加白名单**：只放行当前这 5 条（`glm-4.7-flash`、`glm-4-flash`、`kimi-k3-1-pro-261024`、`spark-x2.6`、`XingChenAGI/Xing4.1-Preview`），避免免费 flash 线在长 prompt 上反复失败后拖慢整条流水线。

**P1 · 两周内**

4. **清短周期包**：`spark-x2.6` 22 天到期、额度还有 9.9 亿——到期优先策略会把它排在最前面猛烧，建议**主动降优先级**，别把额度烧在低价值节点上；`qiniu/conatus-free` 18 天、89 万 token 同理。
5. **给 `deep` 加跨供应商备胎**：从火山（`kimi-k3` / `glm-5-4`）或七牛接一条思考不可关的旗舰进来，别让精修绑死在 tokenhub。

**P2 · 观察**

6. 视觉线只有免费 `glm-4v-flash`，建议接一条付费视觉线路（百炼 `qwen-vl-max` 或智谱 `glm-4.6v`），否则「看图写脚本」会卡在免费额度。
7. 失败证据要持续回写治理台（`POST /api/pool/failure`），否则 `exhausted` 判断会滞后；本次快照里 25 条 `exhausted` 全部有 `lastTest` 失败记录，说明回写链路是通的。

## 附：判定规则摘要

- **可用** = 已启用 + 有凭证（line 自有 key 或 provider 共享 key）+ 未冷却 + 资源包未停 + 未过期 + 额度未用尽（`routeStatus`）
- **能力画像**只由模型名 + 失败证据推导、不落库：改名或补证据后立即生效（`CapabilitiesOf`）
- **调度顺序**：`expiry` 策略 = 快到期的先烧 → 同日到期能力强的先 → 手排优先级；无包（按量）垫底
- 本表未改任何线路数据，仅作盘点；改动请走治理台 `PATCH /api/pool/lines/{id}`、`PUT /api/pool/providers/{id}/key`
