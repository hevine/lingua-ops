# 调度隔离设计：厂商 × 模型类型 二维资源域（2026-12-26）

三项目统一约定：**lingua-ops（治理台 / 模型池）· waiyu-dialogue-studio（languageTV / LangGo TV）· waiyu-baodian（外语考证宝典）**。

## 1. 核心原则

锁与限流的粒度必须对齐**真正争抢的资源池**，而不是厂商标签。同一个厂商下可能同时有 LLM、生图、TTS、ASR、视频，它们的耗时特征、并发模型、瓶颈资源完全不同：

| 类型 | 典型耗时 | 并发特征 | 瓶颈资源 |
|---|---|---|---|
| `llm` | 秒级～几十秒 | 流式长连接 | 上下文 / 输出 token、RPM/TPM |
| `image` | 秒级～分钟级 | 单次请求重，可批量，常异步提交+轮询 | GPU 显存 / 队列深度 |
| `tts` / `asr` | 亚秒～秒级 | 短请求高并发 | 音频链路 / 并发路数 |
| `video` | 分钟级～很长 | 极重异步任务 | 算力、存储、轮询窗口 |

因此按厂商加锁或限流会让慢速生图/视频占住资源，把同厂商的 LLM 请求堵住；反过来 LLM 的高频短请求也不该占满视频/生图调度窗口。Node/Agent Plan 等共用同一资源池的场景另当别论，判断标准是**是否争抢同一资源池**。

## 2. 锁键约定

```
lockKey = "${vendor}:${modelType}"                 // 二维，类型层必选
lockKey = "${vendor}:${modelType}:${modelId}"      // 同类型内性能差异大时细化
```

示例：`openai:llm`、`openai:image`、`openai:tts`、`openai:video`、`deepseek:llm`、`google-ai-studio:llm:gemini-4-hydrogen`。

- **类型层是必须的**：LLM / image / tts / asr / video 调用方式完全不同，绝不共享锁。
- **模型层按需独立**：同一类型下快慢模型性能差异大时细化到 `modelId`。

## 3. 类型内快慢分离

同一 `vendor:modelType` 下再分两个独立信号量：

| 档位 | 判定 | 并发上限 |
|---|---|---|
| `fast` | 默认（含 `glm-4-flash`、`gemini-3.5-flash-lite` 等） | `llm/omni=4`，`tts/asr/embedding/reranker=8`，`image=2` |
| `slow` | 显式慢模型名单（hydrogen / helium / o1 / o3 / deepseek-r1）、`-thinking`/`-reasoner`/`-r1`/`-max` 后缀，以及 `video`/`3d` 天然慢任务 | `1`（`image` 提交=2） |

慢模型只占慢桶的小信号量，占满也不饿死快桶；快桶高频请求不会挤占视频/生图窗口。

## 4. 异步任务不长期持锁

生图与视频常为「提交任务 → 轮询结果」模式：

- **提交阶段**：拿 `vendor:modelType` 的提交许可，HTTP 提交返回 `task_id` 后**立即释放**。
- **轮询阶段**：只查状态表，**不持有任何调度锁**。
- 锁保护的是**提交这一刻的并发配额**，不是整个任务生命周期；否则一个视频轮询 5 分钟会堵死同厂商其他任务。

## 5. 对接方隔离

调度层按 `vendor:modelType` 路由 + 异步任务不长期持锁：
- 对接方 A 占着 `openai:image` 的一条线，对接方 B 调 `openai:llm` 或 `deepseek:llm` 完全不会互相阻塞。
- 治理台 dispatch 租约（`internal/pool/lease.go`）是快照鉴权，不是线路独占锁；冷却机制已按模态隔离（`scheduler.go: modalityScoped`，rate/quota/transient 只牵连同模态线路）。

## 6. 三项目落地对照

| 项目 | 文件 | 接入点 |
|---|---|---|
| lingua-ops | `internal/pool/gate.go`、`api.go`、`gate_test.go` | `testLine` 用 `vendor:modality:model` 故障域 + `vendor:modality:tier` 资源域，连接建立即释放 |
| languageTV | `server/src/services/resourceGate.ts`、`llm.ts`、`qwenImage.ts`、`videoLoop.ts`、`tests/resource-gate.test.ts` | LLM 走 `withPermit(vendor,'llm')` + 线路串行；生图/视频提交走 `withSubmitPermit`，轮询无锁 |
| 外语宝典 | `server/src/services/resourceGate.ts`、`llm.ts`、`resourceGate.test.ts` | `chat()` 的 `callOnce` 统一走 `withPermit(vendor,'llm')` + 线路串行；与 TTS/ASR/视频隔离 |

## 7. 验证

- lingua-ops：`make test`（go vet + 全量单测，含 `gate_test.go` 二维隔离/快慢分离/提交即释放）
- languageTV：`npm test`（797 项含新增 5 项）、`npm run typecheck`
- 外语宝典：`PATH=/usr/local/bin:$PATH npm test`（124 项含新增 5 项）、`npm run typecheck`

## 8. 运行期水位可观测（只读）

- 接口：`GET /api/pool/gates`（admin 令牌，只读快照），返回
  - `resources[]`：`vendor:modelType:tier` 的 `capacity` / `inUse`（按 key 排序）
  - `probes[]`：测通故障域 `vendor:modelType:modelId` 的 `capacity` / `inUse` / `inflight` 线路 ID
  - `limits{}`：各类型默认并发上限常量（llm 快 4/慢 1、tts·asr 8、image 2、video 1、probePerModel 1）
- 治理台「模型池」页新增「资源域水位（厂商 × 模型类型）」面板，每 5s 静默刷新，水位 ≥60% 变黄、满 100% 变红，测通故障域有探测在跑时标橙并可悬停看线路 ID。
- 实测：慢探针 `gemini-4-hydrogen` 进行中，`google-ai-studio:llm:slow` 0/1（连接建立即释放）、probes 里该故障域 `inUse=1 inflight=1`，国内 `glm-4-flash` 同步 200（约 3.5s），互不阻塞；探针结束后全部归零。
