# 模型资源池盘点与 langTV 精准调度方案（v3）

> 快照：2026-12-15 · 数据源：治理台 `GET /api/pool/lines` + `/api/pool/packs` + **全量 `POST /api/pool/lines/{id}/test` 实测探活**
> 口径：`internal/pool/scheduler.go` 的 `CapabilitiesOf`（能力画像）+ `routeStatus`（可用性），本文与治理台同一套规则。
> v3 变化：v2 的 P0/P1 已全部落地执行；本版在实测探活后重写可用性口径，历史明细表保留在下方作参考。

## 0. 执行状态与当前快照（2026-12-15）

**当前全池 169 条启用线路，除 `glm-5.4` 一条间歇超时保留观察外，其余全部实测可用。**

### 0.1 已执行的动作

| 动作 | 对象 | 条数 | 状态 |
|---|---|---|---|
| P0 停用假可用 | 火山方舟「安心体验用尽」+ 404/403/400 | 16 | ✅ |
| P0 热备去重（llm） | qwen-ai/aliyun 同 model 重复线 | 33 | ✅ |
| P0 停用七牛无 key | 七牛 11 条（暂不充值） | 11 | ✅ |
| 热备去重（非 llm） | tts/asr/omni/image/video 同 model 重复线 | 50 | ✅ |
| 假可用续停 | 实测失败：403 额度耗尽 / 404 模型不存在 / 429 超限 / 400 缺参 | 21 | ✅ |
| P1 ④ vision 收编 omni | 治理台 scheduler `isVisionCapableOmni` | — | ✅ 已上线 |
| P1 ⑤ tts 池化 | langTV 配音回落 `dispatch?modality=tts`（豆包 seed-tts-2.0） | — | ✅ 已上线 |
| P1 ⑥ asr 逐词对齐 | langTV 桥接音色走 `dispatch?modality=asr`（通义） | — | ✅ 已上线 |

### 0.2 当前可用性（169 条启用，实测口径）

| 模态 | 可用 | 说明 |
|---|---|---|
| llm | 61 | 文本对话；6 探活失败已摘 + `glm-5.4` 间歇超时观察 |
| tts | 16 | 全可用（豆包池化 P1⑤） |
| asr | 14 | 全可用（通义逐词对齐 P1⑥） |
| image | 26 | 全可用 |
| omni | 9 | 视觉类入 vision 画像；音频/实时/翻译类已摘 |
| embedding | 9 | 8 条 404 已摘 |
| reranker | 4 | 全可用 |
| video | 3 | 2 条 429 已摘 |
| 3d | 26 | 全可用 |
| **合计** | **169** | — |

### 0.3 仍未做（P2 / 后续，不阻塞）

- **七牛 11 条无 key**：用户已定暂不充值，保持停用。
- **embedding + reranker 接 RAG 考点检索**（P2 观察）。
- **omni 实时翻译 / video / 3d**：产品形态未覆盖，登记测通不进调度。

---

## 0. 一句话结论（v2 历史，已按上方 0.1 执行）

> 以下 v2 明细表为 2026-12-14 快照，保留作历史参考；**以 0.1/0.2 的实测结果为准**。

## 1. 全模态总览

| 模态 | 线路数 | 可用 | 治理台语义 | langTV 是否已接入 |
|---|---|---|---|---|
| llm（文本对话） | 132 | 114 | 对话/生成，带能力画像 | ✅ 已接（concept/script/storyboard/精修） |
| image（图像） | 41 | 41 | 图像生成/OCR | ✅ 已接（分镜封面/图） |
| tts（语音合成） | 25 | 24 | 语音合成 | ⚠️ 半接（走 doubao/edge 引擎，池内线路未用） |
| omni（多模态） | 25 | 25 | 音/视/图理解 + 实时翻译 | ❌ 未接 |
| asr（语音转写） | 27 | 27 | 语音识别 | ❌ 未接 |
| video（视频生成） | 8 | 8 | 视频生成 | ❌ 未接（langTV 视频是本地合成） |
| embedding（向量） | 17 | 17 | 向量化 | ❌ 未接（无 RAG 检索） |
| reranker（重排序） | 4 | 4 | 检索重排 | ❌ 未接 |
| 3d（三维生成） | 26 | 26 | 3D 资产生成 | ❌ 未接 |
| **合计** | **305** | — | — | — |

供应商分布：**qwen-ai（通义）166 条一家独大（占 54%）**，覆盖全部 9 种模态；其次 tencent-tokenhub 54、volcano-ark 39、qiniu 11、zhipu 8、xfyun 9、aliyun-bailian 7、xiaomi-mimo 6、siliconflow 5。

## 2. LLM 线路能力画像（核心）

LLM 132 条：可用 114、额度耗尽 2、无 key 11、停用 5。

能力画像（只统计可用）：
- **文本 + 思考可关**（interactive/long-output 可用）：98 条，去重后 66 个独立模型
- **思考不可关**（仅 deep 精修可用）：12 条，去重后 8 个
- **视觉专用**（仅 vision 可用）：4 条，去重后 2 个
- 档位：flash 40 / standard 63 / pro 29

### 2.1 可用 · interactive / long-output（创意、剧本、分镜）

共 98 条（去重 66 个）。**有资源包、快到期的排前**（这些是真正会烧到的）：

| 线路 | 模型 | 供应商 | 档 | 剩余token | 到期天 | 体检 |
|---|---|---|---|---|---|---|
| qwen4-max | `qwen4-max` | aliyun-bailian | pro | 1,000,000 | 19 | OK |
| qwen4-max · 热备 | `qwen4-max` | aliyun-bailian | pro | 1,000,000 | 19 | OK |
| 星辰 spark-x2.6 | `spark-x2.6` | xfyun-xinghuo | standard | 992,857,657 | 22 | OK |
| 百炼 qwen3.7-plus · 热备 | `qwen3.7-plus` | aliyun-bailian | standard | 374,435 | 53 | OK |
| qwen3.8-flash · 热备 | `qwen3.8-flash` | aliyun-bailian | flash | 1,000,000 | 170 | OK |
| 方舟 · DeepSeek-V4.1-Flash经济版 [额度已停·安心体验用尽] | `deepseek-v4-1-flash-economy-261017` | volcano-ark | flash | 67,646 | 172 | ⚠️ |
| 方舟 · DeepSeek-V4-Pro正式版 [额度已停·安心体验用尽] | `deepseek-v4-pro-ga-260813` | volcano-ark | pro | 135,677 | 172 | ⚠️ |
| 方舟 · DeepSeek-V4-Flash正式版 [额度已停·安心体验用尽] | `deepseek-v4-flash-ga-260731` | volcano-ark | flash | 44,569 | 172 | ⚠️ |
| 方舟 · Kimi-K3.1-Pro | `kimi-k3-1-pro-261024` | volcano-ark | pro | 470,260 | 173 | OK |
| 方舟 · Doubao-Seed-2.1-lite [额度已停·安心体验用尽] | `doubao-seed-2-1-lite-260915` | volcano-ark | flash | 298,463 | 173 | ⚠️ |
| 方舟 · DeepSeek-V4.1-Flash [额度已停·安心体验用尽] | `deepseek-v4-1-flash-261017` | volcano-ark | flash | 0 | 173 | ⚠️ |
| tokenHub Kimi K3.1 Pro | `kimi-k3.1-pro` | tencent-tokenhub | pro | 1,000,000 | 366 | OK |
| tokenHub Kimi K2.6 [pre-offline] | `kimi-k2.6` | tencent-tokenhub | standard | 1,000,000 | 366 | OK |
| tokenHub MiniMax-M3.1-Flash | `minimax-m3.1-flash` | tencent-tokenhub | flash | 1,000,000 | 366 | OK |
| tokenHub DeepSeek-V4-Pro 0813 正式版 | `deepseek-v4-pro-0813` | tencent-tokenhub | pro | 1,000,000 | 366 | OK |
| tokenHub Kimi K3.1 Pro HighSpeed | `kimi-k3.1-pro-highspeed` | tencent-tokenhub | pro | 1,000,000 | 366 | OK |
| tokenHub Kimi K3 | `kimi-k3` | tencent-tokenhub | standard | 1,000,000 | 366 | OK |
| tokenHub DeepSeek-V4-Pro | `deepseek-v4-pro` | tencent-tokenhub | pro | 1,000,000 | 366 | OK |
| tokenHub Kimi K2.7 Code HighSpeed [pre-offline] | `kimi-k2.7-code-highspeed` | tencent-tokenhub | standard | 1,000,000 | 366 | OK |
| tokenHub Kimi K2.7 Code [pre-offline] | `kimi-k2.7-code` | tencent-tokenhub | standard | 1,000,000 | 366 | OK |
| tokenHub MiMo-V2.6-Pro | `mimo-v2.6-pro` | tencent-tokenhub | pro | 1,000,000 | 366 | OK |
| tokenHub MiMo-V2.6-Flash | `mimo-v2.6-flash` | tencent-tokenhub | flash | 1,000,000 | 366 | OK |
| tokenHub Hy-MT3-Pro | `hy-mt2-pro` | tencent-tokenhub | pro | 1,000,000 | 366 | OK |
| tokenHub Hy-MT3-Plus | `hy-mt2-plus` | tencent-tokenhub | standard | 1,000,000 | 366 | OK |
| tokenHub Hy-MT3-Lite | `hy-mt2-lite` | tencent-tokenhub | flash | 1,000,000 | 366 | OK |
| tokenHub Hy-Role [pre-offline] | `hy-role` | tencent-tokenhub | standard | 1,000,000 | 366 | OK |
| tokenHub Hy-Role-Latest [pre-offline] | `hunyuan-role-latest` | tencent-tokenhub | standard | 1,000,000 | 366 | OK |
| tokenHub Kimi K2.8 Preview | `kimi-k2.8-preview` | tencent-tokenhub | standard | 1,000,000 | 366 | OK |
| tokenHub DeepSeek V4.1 Flash 经济版 | `deepseek-v4.1-flash-economy` | tencent-tokenhub | flash | 1,000,000 | 366 | OK |
| 方舟 · Doubao-Seed-2.1-pro | `doubao-seed-2-1-pro-260915` | volcano-ark | pro | 500,000 | 366 | OK |
| 方舟 · Doubao-Seed-2.1-pro (256K) | `doubao-seed-2-1-pro-260628` | volcano-ark | pro | 500,000 | 366 | OK |
| 方舟 · Doubao-Seed-2.1-turbo | `doubao-seed-2-1-turbo-260628` | volcano-ark | flash | 500,000 | 366 | OK |
| 方舟 · Doubao-Seed-2.0-pro [即将下线] [测通404·即将下线无权限] | `doubao-seed-2-0-pro-260215` | volcano-ark | pro | 500,000 | 366 | ⚠️ |
| 方舟 · Doubao-Seed-2.0-lite (LTS) | `doubao-seed-2-0-lite-260428` | volcano-ark | flash | 500,000 | 366 | OK |
| 方舟 · Doubao-Seed-2.0-mini (LTS) | `doubao-seed-2-0-mini-260428` | volcano-ark | flash | 500,000 | 366 | OK |
| 方舟 · Doubao-Seed-2.0-Code [测通404·邀测无权限] | `doubao-seed-2-0-code-preview-260215` | volcano-ark | standard | 500,000 | 366 | ⚠️ |
| 方舟 · Doubao-Seed-Character | `doubao-seed-character-260628` | volcano-ark | standard | 500,000 | 366 | OK |
| 方舟 · Doubao-Seed-Translation [测通400·走翻译专用端点] | `doubao-seed-translation-250915` | volcano-ark | standard | 500,000 | 366 | ⚠️ |
| 方舟 · Doubao-Smart-Router [测通404·需接入点调用] | `doubao-smart-router-250928` | volcano-ark | standard | 500,000 | 366 | ⚠️ |
| 方舟 · DeepSeek-V4.1-Flash (旧版) [额度已停·安心体验用尽] | `deepseek-v4-1-flash-260910` | volcano-ark | flash | 500,000 | 366 | ⚠️ |
| 方舟 · DeepSeek-V4-pro [官网未列ID] [测通404·账号无权限/需接入点] | `deepseek-v4-pro-260425` | volcano-ark | pro | 500,000 | 366 | ⚠️ |

无资源包（按量 / 免费额度，垫底，但量大）关键独立模型：
`glm-4.7-flash`、`glm-4-flash`、`qwen4-35b-a3b`、`spark-x2.6-4b`、`XingChenAGI/Xing4.1-Preview`、`qwen3.8-2.4t-a95b`、`deepseek-v4.1-flash`、`gui-plus`、`kimi-k3`、`qwen-mt-lite`、`qwen3.8-max-0902`、`tongyi-intent-detect-v3`、`decision-model`、`qwen-mt-flash`、`kimi-k3.1-pro`、`MiniMax-M2.5`、`deepseek-v4-flash-0731`、`deepseek-v4.1-flash-1017`、`qwen3.8-27b`、`qwen3.5-35b-a3b`、`qwen3.7-max`、`qwen3.7-flash`、`deepseek-v4-pro`、`qwen-mt-plus`、`qwen-mt-uni`、`qwen-flash-character`、`qwen-plus-character`、`tongyi-xiaomi-analysis-flash`、`tongyi-xiaomi-analysis-pro`、`deepseek-v4-pro-0813`

### 2.2 可用 · deep（精修，思考不可关旗舰）

| 线路 | 模型 | 供应商 | 档 | 剩余token | 到期天 | 体检 |
|---|---|---|---|---|---|---|
| tokenHub glm-5.3 | `glm-5.3` | tencent-tokenhub | standard | 759,417 | 355 | OK |
| tokenHub GLM-5.2 | `glm-5.2` | tencent-tokenhub | standard | 1,000,000 | 366 | OK |
| glm-5.4 | `glm-5.4` | tencent-tokenhub | standard | 907,368 | 356 | OK |
| glm-5.3-flashx | `glm-5.3-flashx` | tencent-tokenhub | flash | 72,951 | 357 | OK |
| glm-5.3-flash | `glm-5.3-flash` | tencent-tokenhub | flash | 1,000,000 | 356 | OK |
| glm-5.4 | `glm-5.4` | qwen-ai | standard | 按量 | — | OK |
| glm-5.3 | `glm-5.3` | qwen-ai | standard | 按量 | — | OK |
| 方舟 · GLM-5.4 [额度已停·安心体验用尽] | `glm-5-4-261123` | volcano-ark | standard | 91,266 | 172 | ⚠️ |
| 方舟 · GLM-5.3-Flash [额度已停·安心体验用尽] | `glm-5-3-flash-260828` | volcano-ark | flash | 33,701 | 173 | ⚠️ |
| 方舟 · GLM-5.2 | `glm-5-2-260617` | volcano-ark | standard | 500,000 | 366 | OK |
| glm-5.4 · 热备 | `glm-5.4` | qwen-ai | standard | 按量 | — | OK |
| glm-5.3 · 热备 | `glm-5.3` | qwen-ai | standard | 按量 | — | OK |

### 2.3 可用 · vision（图片理解）

| 线路 | 模型 | 供应商 | 档 | 剩余token | 到期天 | 体检 |
|---|---|---|---|---|---|---|
| 智谱图片识别ocr | `glm-4v-flash` | zhipu | flash | 按量 | — | OK |
| GLM-4V-Flash | `glm-4v-flash` | zhipu | flash | 按量 | — | OK |
| qwen3-vl-plus | `qwen3-vl-plus` | qwen-ai | standard | 按量 | — | OK |
| qwen3-vl-plus · 热备 | `qwen3-vl-plus` | qwen-ai | standard | 按量 | — | OK |

### 2.4 不可用清单

- **额度耗尽（2）**：`spark-x2.6-1.7b`、`spark-x2.5-4b`
- **无 key（11，全部七牛）**：`deepseek/deepseek-v4.1-flash`、`qwen/qwen3.8-flash-next`、`z-ai/glm-5.3-flash`、`minimax/minimax-m2.5`、`moonshotai/kimi-k3`、`z-ai/glm-5.4`、`qwen/qwen4-max`、`deepseek/deepseek-v4-pro`、`bytedance/doubao-seed-2-1-pro`、`stepfun/step-5`、`qiniu/conatus-free`
- **停用（5）**：`qwen3.5-ocr`、`mimo-v2.6-flash`、`mimo-v2.6-pro`、`deepseek-ai/DeepSeek-OCR`、`qwen3.5-ocr`

### 2.5 假可用（ready 但实测必失败）—— 重点

16 条（去重 16 个模型）状态是 ready、会被调度器选中，但 lastTest 已失败：

| 线路 | 模型 | 供应商 | 档 | 剩余token | 到期天 | 体检 |
|---|---|---|---|---|---|---|
| GLM-4.7 | `glm-4.7-flash` | zhipu | flash | 按量 | — | ⚠️ |
| 星辰 Spark-X2.6-4B | `spark-x2.6-4b` | xfyun-xinghuo | standard | 按量 | — | ⚠️ |
| decision-model | `decision-model` | qwen-ai | standard | 按量 | — | ⚠️ |
| 方舟 · Doubao-Seed-2.1-lite [额度已停·安心体验用尽] | `doubao-seed-2-1-lite-260915` | volcano-ark | flash | 298,463 | 173 | ⚠️ |
| 方舟 · Doubao-Seed-2.0-pro [即将下线] [测通404·即将下线无权限] | `doubao-seed-2-0-pro-260215` | volcano-ark | pro | 500,000 | 366 | ⚠️ |
| 方舟 · Doubao-Seed-2.0-Code [测通404·邀测无权限] | `doubao-seed-2-0-code-preview-260215` | volcano-ark | standard | 500,000 | 366 | ⚠️ |
| 方舟 · Doubao-Seed-Translation [测通400·走翻译专用端点] | `doubao-seed-translation-250915` | volcano-ark | standard | 500,000 | 366 | ⚠️ |
| 方舟 · Doubao-Smart-Router [测通404·需接入点调用] | `doubao-smart-router-250928` | volcano-ark | standard | 500,000 | 366 | ⚠️ |
| 方舟 · GLM-5.4 [额度已停·安心体验用尽] | `glm-5-4-261123` | volcano-ark | standard | 91,266 | 172 | ⚠️ |
| 方舟 · GLM-5.3-Flash [额度已停·安心体验用尽] | `glm-5-3-flash-260828` | volcano-ark | flash | 33,701 | 173 | ⚠️ |
| 方舟 · DeepSeek-V4.1-Flash [额度已停·安心体验用尽] | `deepseek-v4-1-flash-261017` | volcano-ark | flash | 0 | 173 | ⚠️ |
| 方舟 · DeepSeek-V4.1-Flash (旧版) [额度已停·安心体验用尽] | `deepseek-v4-1-flash-260910` | volcano-ark | flash | 500,000 | 366 | ⚠️ |
| 方舟 · DeepSeek-V4.1-Flash经济版 [额度已停·安心体验用尽] | `deepseek-v4-1-flash-economy-261017` | volcano-ark | flash | 67,646 | 172 | ⚠️ |
| 方舟 · DeepSeek-V4-Pro正式版 [额度已停·安心体验用尽] | `deepseek-v4-pro-ga-260813` | volcano-ark | pro | 135,677 | 172 | ⚠️ |
| 方舟 · DeepSeek-V4-Flash正式版 [额度已停·安心体验用尽] | `deepseek-v4-flash-ga-260731` | volcano-ark | flash | 44,569 | 172 | ⚠️ |
| 方舟 · DeepSeek-V4-pro [官网未列ID] [测通404·账号无权限/需接入点] | `deepseek-v4-pro-260425` | volcano-ark | pro | 500,000 | 366 | ⚠️ |

失败原因归类：
- **免费额度已停（429 SetLimitExceeded）**：火山方舟 9 条——`GLM-5.4`、`GLM-5.3-Flash`、`DeepSeek-V4/4.1 全系`、`Doubao-Seed-2.1-lite`，label 都带「安心体验用尽」
- **无权限 / 需接入点（404）**：火山 `Doubao-Seed-2.0-pro/code`、`Smart-Router`、`DeepSeek-V4-pro`、`Doubao-Seed-Translation`（400）
- **访问量过大（429）**：智谱 `glm-4.7-flash`
- **额度无（403）**：星辰 `spark-x2.6-4b`
- **端点错误（400）**：qwen-ai `decision-model`

## 3. langTV 场景映射

节点 → 画像 → 模态（`server/src/domain/pool.ts` + `services/poolRemote.ts`）：

| langTV 节点/功能 | 治理台画像/模态 | 当前候选 |
|---|---|---|
| concept 创意方向 | profile=interactive | 文本+思考可关（66 个模型） |
| script 剧本 | profile=long-output | 同上 |
| storyboard 分镜 | profile=long-output | 同上 |
| 精修 / 重写 | profile=deep | 文本全参与，思考不可关旗舰优先（8 个） |
| 图片理解（若有） | profile=vision | 视觉专用（2 个） |
| 分镜封面 / 图像 | modality=image | 图像线路（41 条） |
| 配音 | 引擎映射（doubao/edge/bridge），不走 dispatch | 池内 24 条 tts 未接 |

## 4. 五个问题

1. **假可用线路污染候选池**：16 条 ready 但 lastTest 失败，其中火山方舟 9 条是「安心体验免费额度已停」还挂着 ready。调度器按 expiry 策略会把它们排在前面猛选，每次 429 再重试，白烧时间。
2. **热备冗余失效**：qwen-ai 的 60 条 llm 里约一半是「主线 + 热备」重复挂载（qwen3.7/qwen3.8/qwen4-35b/deepseek-v4/kimi-k3 等各两条），dispatch 按 `seenModel` 去重后热备永不生效。去重后独立模型只有 66 个，比 98 条少 32 个。
3. **六类模态空转**：tts/asr/omni/embedding/reranker/video/3d 共 173 条免费额度，langTV 一个没接——尤其是 qwen-ai 的 asr 27 条、omni 25 条（含 qwen3.5-omni-plus 视觉理解）完全闲置。
4. **vision 候选太薄**：只有 2 个视觉模型（glm-4v-flash、qwen3-vl-plus），而 omni 模态里有 qwen3.5-omni-plus、hy-vision-2.0 等更强的视觉理解线，但它们在 modality=omni 池子里，vision 画像够不到。
5. **七牛 11 条 pro/旗舰线无 key**：`qwen4-max`、`deepseek-v4-pro`、`glm-5.4`、`kimi-k3`、`doubao-seed-2-1-pro` 等全在，但一条 key 都没有，等于没接。

## 5. 精准调度方案

### P0 · 立刻做（治理台改配置，不改代码）

1. **摘掉 16 条假可用线路**：`enabled: false` 或修 lastError。至少火山方舟 9 条「安心体验用尽」必须停，否则 interactive 池每次调度都在它们身上浪费重试。
2. **删/停 qwen-ai 的「热备」重复线**：同一 model 保留一条（保留带 key 且 priority 高的那条），其余 `enabled: false`。这样 interactive 候选池干净，调度器不必遍历无效重复。
3. **补七牛 key**：11 条 pro/旗舰线一次回血，直接补上「高质量 + 长输出」空档；七牛的 `qwen4-max` / `deepseek-v4-pro` / `glm-5.4` 是精修和剧本的主力候选。

### P1 · 一周内（治理台 + langTV 小改）

4. **vision 画像接上 omni 的多模态理解线**：把 `qwen3.5-omni-plus`、`hy-vision-2.0-instruct` 等视觉理解模型从 omni 池挪进 vision 画像可识别的范围（或应用侧 vision 节点改走 modality=omni），让「看图写脚本」不再只有 2 个免费模型。
5. **tts 池接进配音**：现在配音引擎映射写死 doubao/edge/bridge，池内 24 条 tts（含 `mimo-v2.5-tts`、`Doubao-Seed-TTS-3.0`、`qwen-audio-3.1-tts-plus`）没用上。让配音走 `dispatch?modality=tts`，免费额度先烧。
6. **asr 接字幕/逐词对齐**：qwen-ai 的 27 条 asr（fun-asr、qwen-audio-3.1-asr 系）可做语音转写和逐词时间戳，比现在的估算对齐更准。

### P2 · 观察（有价值但非紧迫）

7. **embedding + reranker 接 RAG 考点检索**：17 条向量 + 4 条重排，可做「考点库语义检索」，让考点标注从规则匹配升级到语义召回。
8. **omni 的实时翻译线**（qwen3.8-livetranslate、qwen-audio-3.1-realtime）可用于「同传式」教学场景，当前产品形态未覆盖，先观察。
9. **视频/3d 暂不接**：langTV 的视频是本地 ffmpeg 合成，3d 与产品形态无关，这两类 34 条只登记测通、不进调度，属于正常。

## 6. 落地清单（供治理台操作）

| 动作 | 对象 | 条数 | 命令口径 |
|---|---|---|---|
| 停用假可用 | 火山方舟「安心体验用尽」+ 404/403/400 线路 | 16 | `PATCH /api/pool/lines/{id} {"enabled":false}` |
| 停用热备 | qwen-ai 同 model 重复线 | ~32 | 同上（按 model 去重保留一条） |
| 补 key | 七牛 11 条 | 11 | `PUT /api/pool/providers/qiniu/key` |
| 接 tts/asr | langTV 配音/转写改走 dispatch | — | `poolRemote.ts` 增 modality=tts/asr 分支 |

> 注：治理台配置改动我未执行，仅按数据给出清单；是否执行请确认。上一轮的 6 条图像/OCR 模态修正（llm 54→50）已包含在本次快照中。
