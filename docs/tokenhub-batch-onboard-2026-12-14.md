# 腾讯 tokenHub 免费模型批量接入清单与并发方案

> 快照：2026-12-14 21:35 · 数据源：治理台 `GET /api/pool/lines` + `GET /api/pool/packs`，
> 模型名与状态由 `GET https://tokenhub.tencentmaas.com/v1/models` 实时拉取（168 个模型）核对。
> 本次新增 **44 条线路 + 44 个免费额度包**，全部挂 `tencent-tokenhub` 厂商、继承平台统一 Key。

---

## 0. 一句话结论

按官网真实 model ID 精准接入 44 个模型：LLM 19、多模态理解 3、向量 4、视觉/3D 18；
每条线路配一个"用完即停"的额度包（token 类 100 万、积分类 100/500）；
并修复了调度层三处会让"即停"失效的问题（credit 不拦截、omni/embedding 不看 token 包、
dispatch 不放行非 LLM 模态）。**四类线路已逐条真实测通、dispatch 已能交付。**

## 1. 接入概览

| 口径 | 数量 |
|---|---|
| tokenhub 线路（接入前） | 10 |
| 本次新增 | 44 |
| tokenhub 线路（接入后） | 54 |
| 全池线路（接入后） | 279 |
| 本次额度包 | 44（token 26 / credit 18） |

按模态归口：**llm 19 / omni 3 / embedding 4 / 3d 17 / video 1**。
（用户清单里的 YT-Video-HumanActor 按官网能力归 `video` 而非 `image`；其余 Hy3D/Miora 归 `3d`。）

## 2. 模型名以官网为准：本次修正的 ID

用户给的是展示名，官网 `model` 字段与之多处不一致。**一律用官网 ID 接入**，否则 400/404。
去重口径：用户清单 45 项里 `DeepSeek-V4-Pro 0813 正式版` 出现两次 → 合并为 1 条；
官网同时存在 `deepseek-v4-pro-0813` 与 `deepseek-v4-pro-202606` 两个同名 ID，取前者。

| 用户给的展示名 | 实际接入的官网 ID |
|---|---|
| Kimi K3.1 Pro | `kimi-k3.1-pro` |
| Kimi K2.6 | `kimi-k2.6` |
| MiniMax-M3.1-Flash | `minimax-m3.1-flash` |
| DeepSeek-V4-Pro 0813 正式版 | `deepseek-v4-pro-0813` |
| Kimi K3.1 Pro HighSpeed | `kimi-k3.1-pro-highspeed` |
| Kimi K3 | `kimi-k3` |
| GLM-5.2 | `glm-5.2` |
| DeepSeek-V4-Pro | `deepseek-v4-pro` |
| Kimi K2.7 Code HighSpeed / Code | `kimi-k2.7-code-highspeed` / `kimi-k2.7-code` |
| MiMo-V2.6-Pro / Flash | `mimo-v2.6-pro` / `mimo-v2.6-flash` |
| **Hy-MT3-Pro / Plus / Lite** | `hy-mt2-pro` / `hy-mt2-plus` / `hy-mt2-lite`（ID 是 mt2，名是 MT3） |
| Hy-Role / Hy-Role-Latest | `hy-role` / `hunyuan-role-latest` |
| Kimi K2.8 Preview | `kimi-k2.8-preview` |
| **DeepSeek V4.1 Flash 经济版** | `deepseek-v4.1-flash-economy` |
| **HY-Vision-2.0-Instruct** | `hy-vision-2.0-instruct` |
| **HY-Vision-1.5-Thinking** | `hunyuan-t1-vision-20250916` |
| **HY-Vision-Video** | `hunyuan-turbos-vision-video-20250728` |
| Kinfra-Vl/Text-Embedding 系列 | `kinfra-vl-embedding-8b` 等 4 个（官网同名 ID） |
| Hy3D 系列 / Miora-3D 系列 | `hy-3d-*` / `miora-3d-*`（官网同名 ID） |
| YT-Video-HumanActor | `yt-video-humanactor` |

## 3. 大语言模型 · `llm`（19 条，每条 100 万 token）

| 官网 model ID | 模态 | 官网状态 | 额度 | 优先级 |
|---|---|---|---|---|
| `kimi-k3.1-pro` | llm | online | 100 万 token | 200 |
| `kimi-k2.6` | llm | pre-offline | 100 万 token | 210 |
| `minimax-m3.1-flash` | llm | online | 100 万 token | 220 |
| `deepseek-v4-pro-0813` | llm | online | 100 万 token | 230 |
| `kimi-k3.1-pro-highspeed` | llm | online | 100 万 token | 240 |
| `kimi-k3` | llm | online | 100 万 token | 250 |
| `glm-5.2` | llm | online | 100 万 token | 260 |
| `deepseek-v4-pro` | llm | online | 100 万 token | 270 |
| `kimi-k2.7-code-highspeed` | llm | pre-offline | 100 万 token | 280 |
| `kimi-k2.7-code` | llm | pre-offline | 100 万 token | 290 |
| `mimo-v2.6-pro` | llm | online | 100 万 token | 300 |
| `mimo-v2.6-flash` | llm | online | 100 万 token | 310 |
| `hy-mt2-pro` | llm | online | 100 万 token | 320 |
| `hy-mt2-plus` | llm | online | 100 万 token | 330 |
| `hy-mt2-lite` | llm | online | 100 万 token | 340 |
| `hy-role` | llm | pre-offline | 100 万 token | 350 |
| `hunyuan-role-latest` | llm | pre-offline | 100 万 token | 360 |
| `kimi-k2.8-preview` | llm | online | 100 万 token | 370 |
| `deepseek-v4.1-flash-economy` | llm | online | 100 万 token | 380 |

## 4. 多模态理解 · `omni`（3 条，每条 100 万 token）

| 官网 model ID | 模态 | 官网状态 | 额度 | 优先级 |
|---|---|---|---|---|
| `hy-vision-2.0-instruct` | omni | pre-offline | 100 万 token | 600 |
| `hunyuan-t1-vision-20250916` | omni | pre-offline | 100 万 token | 610 |
| `hunyuan-turbos-vision-video-20250728` | omni | online | 100 万 token | 620 |

## 5. 向量 · `embedding`（4 条，每条 100 万 token）

| 官网 model ID | 模态 | 官网状态 | 额度 | 优先级 |
|---|---|---|---|---|
| `kinfra-vl-embedding-8b` | embedding | online | 100 万 token | 700 |
| `kinfra-text-embedding-0.6b` | embedding | online | 100 万 token | 710 |
| `kinfra-text-embedding-4b` | embedding | online | 100 万 token | 720 |
| `kinfra-vl-embedding-2b` | embedding | online | 100 万 token | 730 |

## 6. 视觉 / 3D（18 条；4 条 500 积分，其余 100）

| 官网 model ID | 模态 | 官网状态 | 额度 | 优先级 |
|---|---|---|---|---|
| `yt-video-humanactor` | video | online | 100 积分 | 900 |
| `hy-3d-texture-3.6` | 3d | online | **500 积分** | 910 |
| `hy-3d-polygen-mesh-3.0` | 3d | online | **500 积分** | 920 |
| `hy-3d-uv-3.0` | 3d | online | 100 积分 | 930 |
| `hy-3d-polygen-flash-mesh-3.0` | 3d | online | **500 积分** | 940 |
| `hy-3d-polygen-mesh` | 3d | pre-offline | 100 积分 | 950 |
| `hy-3d-retopology` | 3d | pre-offline | 100 积分 | 960 |
| `hy-3d-texture` | 3d | pre-offline | 100 积分 | 970 |
| `hy-3d-uv` | 3d | pre-offline | 100 积分 | 980 |
| `hy-3d-rigging` | 3d | online | 100 积分 | 990 |
| `hy-3d-motion` | 3d | online | 100 积分 | 1000 |
| `hy-3d-format` | 3d | online | 100 积分 | 1010 |
| `hy-3d-component` | 3d | online | 100 积分 | 1020 |
| `hy-3d-express` | 3d | online | 100 积分 | 1030 |
| `miora-3d-t1` | 3d | online | 100 积分 | 1040 |
| `miora-3d-1.2` | 3d | online | 100 积分 | 1050 |
| `miora-3d` | 3d | pre-offline | 100 积分 | 1060 |
| `hy-3d-3.6-flash` | 3d | online | **500 积分** | 1070 |

> pre-offline 共 12 条（LLM 5 / omni 2 / 3D 5），官网标记"即将下线、当前仍可调用"。
> 已按确认全部纳入，label 与包 note 均带 `[pre-offline]` / "（官网 pre-offline）" 标注，便于日后清理。
> 500 积分特例严格按用户给的 4 个模型；额度包到期日统一 2027-12-14（一年，避免临近到期被判 urgent 抢跑）。

## 7. 为"用完即停"做的代码修复

接入前发现三处会让"即停"形同虚设的问题，已改代码 + 补测试 + 重建重启：

| 问题 | 影响 | 修复 |
|---|---|---|
| `credit` 只在 `validUnits` 里，未纳入任何 `modalityUnits` | 3D/视频积分包耗尽后线路仍被派发，转按量计费 | 3d/video 的停线单位加入 `credit`；`imagePackStopped` 同时认 `image`/`credit` |
| `packStopForModality` 只对 `llm` 看 token 包 | omni/embedding 的 100 万 token 包不会触发停线 | llm/omni/embedding 统一走 token 包停线 |
| `dispatch` 只放行 `llm/image/tts` | omni/embedding/3d/video 线路入库后调用方拿不到候选，等于没接 | 放行所有已登记 modality（纯开放能力，不改既有调用行为） |

新增测试 `internal/pool/scheduler_credit_test.go` 覆盖 credit/token 在各模态的停线判定；
`go vet ./...` 与 `go test ./...` 全绿。

**验收**：四类线路逐条真实测通均通过（chat/embedding/key-only）；
dispatch 各模态均能交付 tokenhub 新线路（llm 23 / omni 3 / embedding 4 / 3d 22 / video 1）；
44 条线路全部有对应额度包，`packStopped` 初始全为 false。

## 8. 并发调用：风险与接入方案调整

### 8.1 最关键的约束：54 条线路共用一把 Key、一个配额桶

当前 tokenhub 平台统一 Key 被全部 54 条线路继承，`bucketOf` 算出的桶只有一个
（`tencent-tokenhub#0b71c7940c`）。调度器的冷却语义是：

- `rate`（429 限流）/ `quota`（额度耗尽）/ `transient`（上游抖动）是 **bucket-wide** 的，
  一条线路失败会把**同桶**线路一起冷却；
- 但 `modalityScoped` 让 rate/quota/transient **按模态隔离**——LLM 的 402 不会连坐同 Key 的 3D 线路；
- `invalid`（401 Key 失效）仍整桶扩散，且跨模态。

**后果**：并发调用时，同一模态内任意一条 tokenhub 线路撞 429，会把该模态所有 tokenhub 线路一起冷却；
如果此刻该模态没有其他供应商线路兜底，dispatch 就会空窗（返回 `retryAfterMs` 让调用方等待）。

### 8.2 建议的接入调整（按收益排序）

1. **P0 · 用 Key 槽位做故障域隔离（最有效）**
   治理台已内置 5 用途 Key 槽位（`PUT /api/pool/providers/tencent-tokenhub/key-slots`），
   按模态把 Key 拆到不同指纹：Key-1=llm、Key-2=omni、Key-3=image/video/3d、Key-5=embedding。
   这样一条用途的 Key 限流/失效只冷却该用途，其他模态继续调度。**前提**：tokenhub 允许申请多把 Key
   （不同子账号/应用）。若只有一把 Key，则此项无效——见下条。

2. **P0 · 若只有一把 Key：靠"多供应商交错"而非"同家多模型"扛并发**
   `interleaveProviders` 会把不同 provider 的线路轮转交付（A1 B1 C1 A2 B2…），
   这是专为"换线别换到同一个配额"设计的。当前 LLM 池有 93 条候选、跨 9 家供应商，
   并发时调用方按顺序 try、失败就 exclude 换下一条，天然会分散到别家。
   **要点**：调用方不要只在 tokenhub 内部换线——19 条 tokenhub LLM 是同一个桶，
   换 19 次还是在同一个配额里打转；要利用 dispatch 返回的有序候选跨家回落。

3. **P1 · 控制单模型并发，别把免费额度瞬时打光**
   token/积分额度是"总量"而非"速率"，但并发过高会先触发 RPM/TPM 限流（429）而非额度耗尽，
   白白进入冷却。建议按 tier 给并发上限：flash/lite（kimi-k3.1-pro-highspeed、mimo-flash、
   deepseek-v4.1-flash-economy、glm-5.2 等）可高并发；pro/旗舰（k3.1-pro、deepseek-v4-pro）适度限流。

4. **P1 · 用 `exclude` + `retryAfterMs` 做优雅降级**
   dispatch 已返回 `retryAfterMs`（池空时最快恢复时间）与 `stoppedModels`（额度停发模型）。
   调用方在整桶冷却时应按 `retryAfterMs` 等待重试，而不是把节点判失败；
   额度耗尽的模型会被 `packStopForModality` 自动从候选里摘掉，不会落到按量计费。

5. **P2 · pre-offline 线路设观察期**
   12 条 pre-offline 当前可用但官网随时下线。建议 2 周后统一测通一轮，
   404/model 类失败会用 `MarkFailure` 自动冷却 2 小时，不会反复重试；确认下线后从池里移除。

### 8.3 一条务必遵守的运维纪律

额度扣减依赖调用方**逐笔上报 `POST /api/pool/usage`**（prompt/completion token 或积分 amount）。
若调用方不发 usage，额度包余额永远是满的，"用完即停"就不会触发。接入后请确认
waiyu-baodian / LanguageTV 的 usage 上报链路是通的（`GET /api/pool/stats` 可看上报量）。

## 9. 回滚

接入前状态已备份：`data/pool/pool-state.json.bak-before-tokenhub-batch-20261214-213417`。
代码改动集中在 `internal/pool/{scheduler.go,api.go}` 与新增测试 `scheduler_credit_test.go`；
如需回滚调度改动，恢复这两个文件并重构建即可（线路/包数据可独立保留）。
