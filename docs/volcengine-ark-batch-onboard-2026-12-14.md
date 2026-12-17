# 火山方舟（Volcengine Ark）安心体验模型批量接入清单

> 快照：2026-12-14 22:00 · 数据源：治理台 `GET /api/pool/lines` + `GET /api/pool/packs`
> 模型名与「安心体验」规则核对自火山方舟官网（`ark.volcengine.com` 的 `models.json`、
> 《安心体验模式细则说明》《免费推理额度》《模型列表》，2026-12-14 实时拉取）。
> 原始清单 34 个模型 → 按官网 ID 校准 → **新增 29 条线路 + 26 个安心体验额度包**，
> 5 条历史线路按官网 ID 原地修正，全部挂 `volcano-ark` 厂商、继承平台统一 Key。

---

## 0. 一句话结论

按官网真实 model ID 精准接入 34 个模型，按类型分到 6 个 modality（llm 21 / image 4 /
3d 4 / embedding 3 / video 1 / tts-audio 1）；每条线路配一个「用完即停」的
**50 万 token 安心体验包**；并把 token 包耗尽停线提升为所有模态通用规则（此前生成类
模态不认 token 包，额度包形同虚设）。**逐条真实测通：8 条可用、8 条平台已因额度用尽
自动暂停（正是安心体验生效）、1 条译文经专用 Response API 已可用、4 条待控制台创建
`ep-` 接入点、1 条即将下线无权限。**（2026-12-15 补：专用端点接入见 §9）

## 1. 接入概览

| 口径 | 数量 |
|---|---|
| 火山线路（接入前） | 10 |
| 本次新增 | 29 |
| 历史线路按官网 ID 修正 | 5 |
| 火山线路（接入后） | 39 |
| 全池线路（接入后） | 305 |
| 本次新增安心体验包 | 26（token 26） |
| 火山包（接入后） | 46 |

按 modality 归口（清单全量 34）：**llm 21 / image 4 / 3d 4 / embedding 3 / video 1 / tts 1**。
（`Doubao-Seed-Audio-1.5` 按音频生成归 `tts`；`Doubao-Seed3D-*`/Hyper3D/Hitem3D 归 `3d`；
`Doubao-Seedance` 归 `video`；Seedream 归 `image`。）

## 2. 「安心体验」规则（官网核对）

- **机制**：账号级模式，未开通过模型服务的新用户可开启。开启后在线推理**只消耗赠送的
  50 万 token 免费额度**，接近用尽即自动暂停，不产生费用；关闭后不可再次开启。
- **暂停信号**：HTTP 429 / `type=TooManyRequests` / `code=SetLimitExceeded`。
- **额度口径**：每个模型 50 万 token，一次性、不刷新、按模型独立计算、主账号下共享；
  只抵扣按 token 后付费的在线推理，不抵扣插件/知识库/批量推理/缓存存储。
- **不支持安心体验的模型**：多模态向量化、同声传译、影眸 Hyper3D-Gen2、数美万物
  Hitem3D-2.0。→ 本次对 embedding-vision / Hyper3D / Hitem3D 已在标签注明。
- **有效期**：官方细则未明示，控制台「开通管理」为准；治理台按一年（2027-12-14）
  登记，避免临近到期被判 urgent 抢跑。

> 注：真正的「自动暂停」由火山平台在 50w token 用尽时执行（平台侧），治理台侧的额度包
> 是本地台账 + 调度约束：额度耗尽后调度器不再派发该线路，避免落到按量计费。

## 3. 模型名以官网为准：本次校准

用户清单里的 ID 多为官网完整版 ID，准确；本次按 `models.json` 核对后直接使用，未按展示名接入。
需注意的写法铁律（官网）：点号一律写成连字符（`2-1`、`4-1`、`5-4`、`3-1`）、正式版带
`-ga` 后缀、`seed3d` 无连字符、`kimi-k3-1-pro` 不带点号。

| 用户清单项 | 处理 |
|---|---|
| `doubao-seed-audio-1-5-261128` | 官网 ID 即此（列表展示名 Doubao-Seed-Audio-1.5）✓ |
| `doubao-seed3d-3-0` | 官网 ID 无日期后缀，就用 `doubao-seed3d-3-0` ✓ |
| `doubao-seed3d-2-0-260328` | 历史线路曾用展示名 `Doubao-Seed3D-2.0`，本次原地修正 |
| `hyper3d-gen2-260112` / `hitem3d-2-0-251223` | 历史线路曾用展示名，本次原地修正；官网标不支持安心体验 |
| `kimi-k3-1-pro-261024` | 历史线路已存在，保留（补全额度包） |
| `deepseek-v4-pro-260425` | 官网 `models.json` 未列出该 ID（正式版是 `-ga-260813`）；按用户清单登记，测通 404，已标注 |
| `doubao-smart-router-250928` / `doubao-seed-2-0-code-preview-260215` | 官网模型目录未列出；按清单登记，测通 404，已标注 |

## 4. 按类型归口的接入明细

### 大语言模型 · `llm`（21 条，每条 50 万 token）

`doubao-seed-2-1-pro-260915`、`doubao-seed-2-1-pro-260628`、`doubao-seed-2-1-lite-260915`、
`doubao-seed-2-1-turbo-260628`、`doubao-seed-2-0-pro-260215`（即将下线）、
`doubao-seed-2-0-lite-260428`(LTS)、`doubao-seed-2-0-mini-260428`(LTS)、
`doubao-seed-2-0-code-preview-260215`、`doubao-seed-character-260628`、
`doubao-seed-translation-250915`、`doubao-smart-router-250928`、`glm-5-4-261123`、
`glm-5-3-flash-260828`、`glm-5-2-260617`、`kimi-k3-1-pro-261024`、
`deepseek-v4-1-flash-261017`、`deepseek-v4-1-flash-260910`、
`deepseek-v4-1-flash-economy-261017`、`deepseek-v4-pro-ga-260813`、
`deepseek-v4-flash-ga-260731`、`deepseek-v4-pro-260425`。

### 图像 · `image`（4 条）

`doubao-seedream-5-5-261028`、`doubao-seedream-5-0-pro-260628`、
`doubao-seedream-5-0-flash-260915`、`doubao-seedream-4-0-260415`。
线路携带 `params={protocol:ark, path:/images/generations, sizeMode:tier}`。

### 视频 · `video`（1 条）

`doubao-seedance-1-0-pro-fast-251015`，`params.path=/contents/generations/tasks`（异步任务）。

### 3D · `3d`（4 条）

`doubao-seed3d-2-0-260328`、`doubao-seed3d-3-0`、`hyper3d-gen2-260112`（不支持安心体验）、
`hitem3d-2-0-251223`（不支持安心体验）。`params.path=/contents/generations/tasks`。

### 音频生成 · `tts`（1 条新增 + 历史 3 条）

新增 `doubao-seed-audio-1-5-261128`（历史展示名 `Doubao-Seed-Audio-1.5` 原地修正）。
`params.path=/contents/generations/tasks`（异步任务）。

### 向量 · `embedding`（3 条）

`doubao-embedding-vision-251215`（官网标「多模态向量化，不支持安心体验」）、
`doubao-embedding-text-240715`（即将下线）、`doubao-embedding-large-text-250515`（即将下线）。

## 5. 为「用完即停」做的代码修复

接入前发现：调度器 `packStopForModality` 只对 llm/omni/embedding 看 token 包，
image 只看 image/credit 包，3d/video/tts 只看 request/char/second 包——按官网统一口径
给生成类模型配的 50w token 额度包**不会触发停线**，与「安心体验用完即停」诉求不符。

- **修复**：显式 token 包耗尽停线提升为**所有模态通用**规则；无 token 包的线路行为完全
  不变，因此 credit（tokenHub 积分类）等既有语义不受影响。
- 改动：`internal/pool/scheduler.go` 的 `packStopForModality`；新增测试
  `internal/pool/scheduler_token_all_test.go`（生成类 token 停线、异模型不串台、无 token 包兼容）。
- `go test ./...`、`go vet ./internal/pool/` 全绿；已重建并重启治理台，新二进制生效。

## 6. 真实测通结果（逐条）

| 状态 | 数量 | 模型 |
|---|---|---|
| ✅ 200 可用 | 9 | 原 8 条 + `doubao-seed-translation-250915`（2026-12-15 改走专用 Response API 后测通） |
| ⏸ 429 额度已停（安心体验生效） | 8 | `glm-5-4-261123`、`glm-5-3-flash-260828`、`doubao-seed-2-1-lite-260915`、`deepseek-v4-1-flash-261017`、`deepseek-v4-1-flash-260910`、`deepseek-v4-1-flash-economy-261017`、`deepseek-v4-pro-ga-260813`、`deepseek-v4-flash-ga-260731` |
| ⚠ 待接入点 `ep-` | 4 | `doubao-seed-2-0-code-preview-260215`、`doubao-seed-2-0-pro-260215`、`doubao-smart-router-250928`、`deepseek-v4-pro-260425`（见 §9） |
| ✅ 生成类 Key 校验通过 | 5 | 4 条 Seedream/Seedance/Seed3D + embedding-vision（探针不真生成，不烧额度） |

> - **429 这批正是「免费用量自动暂停」的证据**：账号 2135233634 的这些模型免费额度已用尽，
>   平台已自动暂停。治理台已给线路打 `[额度已停·安心体验用尽]` 标签；如需继续调用，须在
>   火山控制台关闭安心体验模式（关闭后不可再开）转按量计费，或换未耗尽模型。
> - **404/400 这批不是接入失败**：模型在平台存在但当前账号无权限 / 需通过推理接入点
>   (`ep-xxxx`) 或专用端点调用。已在标签标注原因，调用方按 dispatch 下发的 `params` 适配。
> - 生成类（image/video/3d）默认只做 Key 校验，勾选「真生成」才烧额度；本次未真生成。

## 7. 并发与运维要点

1. **一个账号、一个配额池**：39 条线路共用平台统一 Key，429/额度是账号维度的。安心体验
   模式下额度耗尽会暂停对应模型；调度器的 `modalityScoped` 让 rate/quota 按模态隔离，
   一条模型暂停不会连坐其他模态。
2. **额度扣减依赖 usage 上报**：治理台侧额度包余额靠调用方逐笔 `POST /api/pool/usage`
   扣减。若不上报，本地包余额永远满，"本地停线"不触发——但平台侧 429 仍会兜底暂停。
3. **429/SetLimitExceeded 已被识别**：`ClassifyFailure` 的 `quotaPattern` 含
   `usage limit|has been paused`，此类失败会归为 `quota` 并冷却线路，不会反复重试。
4. **到期/下线观察**：`doubao-seed-2-0-pro`、`embedding-text/large`、`code-preview` 官网标
   即将下线；建议两周后统一测通一轮，404/model 类失败由 `MarkFailure` 自动冷却。

## 8. 回滚

接入前状态已备份：`data/pool/pool-state.json.bak-before-volc-ark-batch-20261214-214810`；
旧二进制备份：`bin/lingua-ops-prev-volc-batch-*`。如需回滚调度改动，恢复
`internal/pool/scheduler.go` 并删 `scheduler_token_all_test.go` 后重建即可（线路/包数据可独立保留）。

## 9. 专用端点接入（2026-12-15 补）

之前 5 条测通失败的模型分两类「专用端点」，本次按专用端点处理：

### 9.1 专用 API 端点：`doubao-seed-translation-250915`（已接入可用）

- **为什么不行**：官方对该模型的报错是 `HTTP 400 InvalidParameter: the requested model
  doubao-seed-translation-250915 does not support this api`——它不接受
  `/chat/completions`，走的是 **Response API** `POST {baseUrl}/responses`。
- **请求形态**：`input` 必须是对象数组，且每段带 `translation_options`
  （纯字符串会被 400 拒绝，实测确认）：
  ```json
  {"model":"doubao-seed-translation-250915",
   "input":[{"role":"user","content":[{"type":"input_text","text":"你好",
     "translation_options":{"source_language":"zh","target_language":"en"}}]}]}
  ```
- **落库**：线路 `params={protocol:ark, api:"responses", path:"/responses", kind:"translation"}`，
  标签 `方舟 · Doubao-Seed-Translation [专用端点·Responses API]`，已启用。
- **探针支持**：`internal/pool/probe.go` 新增 `isResponsesAPI`（`params.api="responses"`
  或 `params.path="/responses"` 命中）与 `probeResponses`（翻译模型发 `translation_options`，
  其他走通用 `input:"ping"`）；`runProbe` llm 分支按此分流。新增测试
  `internal/pool/probe_responses_test.go`（路径/负载/译文解析/404 失败），`go test ./...`
  与 `go vet` 全绿，已重建并重启服务。
- **实测**：`POST /api/pool/lines/{id}/test` → `200 · responses 探针通过（Hello）`。
- **调用方约定**：dispatch 下发的 `candidate.params.api == "responses"`（或
  `params.path == "/responses"`）时，请求地址改为 `{baseUrl}/responses` 并按上表组包，
  不要发 `/chat/completions`。

### 9.2 推理接入点：其余 4 条（待控制台创建 `ep-`）

以下模型无法用模型 ID 直调（`/chat/completions` 与 `/responses` 均实测
`HTTP 404 InvalidEndpointOrModel.NotFound: does not exist or you do not have access`），
必须在火山方舟控制台创建**推理接入点**，拿 `ep-xxxx` 作为 `model` 调用：

| 模型 ID | 当前状态 | 控制台怎么建 | 备注 |
|---|---|---|---|
| `doubao-smart-router-250928` | 待接入点 | 「智能模型路由」→ 创建智能路由接入点（选一个基线模型+路由策略） | 官方文档 82379/1828788：调用时 `model` 填路由接入点 ID，平台返回实际命中模型 |
| `doubao-seed-2-0-code-preview-260215` | 待接入点 | 在线推理 → 创建推理接入点；若列表无该模型需先申请邀测/开通权限 | 预览版，邀测权限 |
| `doubao-seed-2-0-pro-260215` | 待接入点（即将下线） | 同上；若控制台已下线该版本则无法新建 | 建议改用 Seed-2.1-pro |
| `deepseek-v4-pro-260425` | 待接入点 | 同上；官网模型目录未列出该 ID | 正式版是 `deepseek-v4-pro-ga-260813`（当前账号已 429 额度用尽） |

- **现状**：4 条线路保持禁用，标签 `[待接入点·需控制台创建ep-接入点]`，不参与调度。
- **绑定工具**：`scripts/volc-bind-endpoint.py`（幂等，支持 `--dry-run`）：
  ```bash
  python3 scripts/volc-bind-endpoint.py \
      doubao-smart-router-250928=ep-20261215xxxx-abcde \
      doubao-seed-2-0-code-preview-260215=ep-20261215xxxx-fghij
  ```
  它会：把 `model` 改为 `ep-` ID、在 `params` 记 `{modelId, endpointId}`（保留其他参数）、
  标签改为 `[专用端点·接入点调用]`、启用并立即真实测通。绑定后 dispatch 下发的
  `candidate.model` 即 `ep-` ID，调用方无需改代码；若仍 FAIL（无权限/邀测未开），
  控制台开通后重跑即可。
- **验证**：脚本 `--dry-run` 已对 `smart-router` / `code-preview` 命中对应线路，输出预期补丁。
