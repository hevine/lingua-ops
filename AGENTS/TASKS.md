# TASKS.md — 任务看板

> 唯一目的：让四个工具不撞车。**开工前必须在这里能查到自己的任务。**
> 每行一个任务，粒度控制在"一个人能在半天到两天内做完并验证"。

---

## 状态定义

| 状态 | 含义 | 谁改 |
|---|---|---|
| 待认领 | 已写清验收标准，等分配 | 豆包（拆任务时写入） |
| 进行中 | 已分配，正在做 | 认领者（开工时改） |
| 待验收 | 已交付并附证据 | 执行者（交付时改） |
| 已验收 | 通过验收，可合并 | 人（review 后改） |
| 阻塞 | 卡住了，写清卡在哪 | 执行者（立即改） |

**规则：一个任务同一时刻只能有一个「进行中」的负责人。** 需要两人协作，拆成两个任务并标明依赖。

---

## 看板

| ID | 任务 | 负责人（工具） | 状态 | 验收标准 | 产出位置 | 依赖 |
|---|---|---|---|---|---|---|
| R-005 | 服务台一键全部启动 / 全部停止 | Trae | 已验收 | 新增 POST /api/services/start-all 与 stop-all，返回逐服务结果（started/stopped/skipped/failed）；managed 服务按依赖序启动、逆序停止；observed 服务跳过不报错；单服务启停回归正常；前端服务页提供「全部启动 / 全部停止」按钮；go test 全绿；curl 实测通过 | `feat/R-005-batch-start-stop` @ `d48ce12`（已合入 main） | — |
| R-006 | 模型池模块 P0：internal/pool（store/crypto/scheduler/api）+ 池管理页 + 从 waiyu-baodian 迁移线路与资源包 | Trae | 已验收 | ①治理台面板可见 7 条线路 + 4 个资源包，数据与 waiyu-baodian .data/app.db 一致（迁移脚本 Key 重加密，明文不落盘）；②curl 实测 dispatch 返回正确排序（14 天内到期且有余量的包优先）；③停线规则与余量分摊对拍 TS 输出一致；④治理台重启后状态保持；⑤go test 全绿 | `feat/R-006-pool-governance`（已合入 main @ `9907a7b`）；迁移脚本 waiyu-baodian `feat/R-006-pool-migrate` @ `4d0d088`（已合入其 main） | SPEC：waiyu-baodian `docs/POOL-GOVERNANCE-DESIGN.md`（D-005） |
| R-007 | 修复：dispatch 不按优先级排序（面板改序后调度顺序不变）+ urgentExpiryMs 实参反传 | Trae | 待验收 | ①面板 reorder/patch 后 dispatch 顺序立即跟随新 priority（对齐 TS ORDER BY priority ASC, created_at ASC）；②面板线路「紧迫到期」字段恢复非 0；③go vet/test 全绿。证据：TestDispatchFollowsReorder 回归（切片序与优先级相反仍按 priority 输出）；线上实测 balanced 顺序变为「glm-5.3-flash 包→flashx 包→4.7-flash→4.5-air→ocr→hy3→hy4（混元垫底）」；版本 0.2.1 已上线 | `feat/P0-dispatch-priority-sort` @ `dceea4a` | R-006 |
| R-008 | 模型池：厂商 tab 下新增「模型分类」筛选行 + 项目级「允许调用」治理开关 | Trae | 待验收 | ①池管理页在厂商 tab 下多一行模态筛选（全部/对话/向量/…），同时过滤线路与资源包；②项目注册每个调用方有「允许调用」开关，关闭后 dispatch/usage/failure 返回 403 且令牌保留，打开即恢复；③v2→v3 迁移对存量项目默认放行；④go vet/test 全绿、web 构建通过 | `feat/R-008-pool-caller-gate` | — |
| R-009 | 新增七牛云厂商 + 10 条主力模型线路；500 万 tokens 共享包 + 额度耗尽整平台停线 | Trae | 待验收 | ①厂商 tab 出现七牛云（`https://api.qnaigc.com/v1`），10 条 LLM 线路 p30–p39；②平台统一 Key 未填时线路不参与调度；③共享包本地按 490 万封顶（2% 安全余量）、2027-12-04 到期，耗尽后 `providerUniversalStopped` 使七牛云全部线路停线，不转按量计费；④`go vet/test` 全绿，r11 已上线 | `feat/R-009-qiniu-quota-stop` @ `c7f5e2c` | — |
| LT-R005-LEASE | 配合 languageTV R-005：usage/failure 接口接收并落账 dispatch 的 leaseId | WorkBuddy | 待验收 | ①`usageRequest` / `failureRequest` 增加 `leaseId` 字段；②`UsageRecord` 增加 `LeaseID` 并随 usage 写入 `data/pool/usage-<日>.jsonl`；③新增 `TestUsageAndFailureAcceptLeaseID`；证据：Go 1.27.4 已装至 `~/sdk/go/bin`，`gofmt -d` 对本次改动无差异（仅历史行有差异，未改），`go vet ./internal/pool/` 无告警，`go test ./... -count=1` 全 ok，`go build -o /tmp/lingua-ops-r005 ./cmd/lingua-ops` 成功；待 Trae review 后合入并用新二进制重启 :8787 | 治理台工作区（未提交，待 review） | languageTV R-005 |
| R-011 | 模型池沙箱：写操作防护 + 调用方资产隔离 + 测试隔离区 | WorkBuddy | 待验收 | ①线路/资源包/项目/厂商 DELETE 改软删除，新增回收站列表/恢复/永久删除与写前快照审计 `data/pool/audit.jsonl`；②`POOL_READ_ONLY=true` 或 `APP_READ_ONLY=true` 时所有池写端点 403，前端显示只读横幅；③项目支持 `allowedLineIds` 白名单（空=不限制）与 `sandbox` 标记，线路支持 `sandbox` 标记；dispatch 按项目过滤：普通项目绝不拿沙箱线，沙箱项目只拿沙箱线；④沙箱项目的 usage/failure 不挂生产线路冷却、不清生产成功计数；⑤Go 单测覆盖软删除/恢复/白名单/沙箱过滤，`go vet` + `go test ./...` 全绿。证据：`go vet ./...` 无告警、`go test ./... -count=1` 全 ok、新增 5 个回归用例；隔离 :8791 实测生产 dispatch 只出生产线、沙箱项目只出沙箱线、白名单生效、删除进回收站并可恢复、审计 4 条；:8792 实测 `POOL_READ_ONLY=true` 下 POST 返回 403/pool_read_only | 治理台工作区（未提交，待 review） | LT-R005-LEASE |
| R-012 | 左侧「模型池」二级菜单 + ECharts 消耗分析页 | WorkBuddy | 待验收 | ①左侧「模型池」可展开，子项为「线路与资源包」`/pool` 与「消耗分析」`/pool/usage`；②安装 `echarts`，页面含每日 token 趋势、按项目/用途/模型/模型类型消耗、成功率、延迟 P95、项目×用途热力图，支持 7/14/30 天；③后端 `/api/pool/stats` 扩展 byLine/byProvider/byModality/byTier/projectKind/successRate/latency 且保留原 `days` 结构；④`npm run build` + `go test ./...` 通过，启动后 curl 验证 stats 新字段、浏览器实测菜单与图表可见。证据：前端 build 通过，按需引入后主包 402.74kB（gzip 124.54kB）、ECharts 单独懒加载 chunk 621.10kB（gzip 211.91kB），首屏 `index.html` 不 preload 图表包；:8791 curl `/api/pool/stats?days=7` 返回 summary（totalTokens=150、byProject/byKind/byTier/latency 齐全）且 `days` 保留；无头 Chrome 点「消耗分析」实测 11 个 canvas / 9 张图全部绘制、控制台 0 报错 | 治理台工作区（未提交，待 review） | R-011 |
| LT-R030-FELLBACK | dispatch 响应透出 fellBack（画像筛空回落标记） | WorkBuddy | 待验收（已上线，待 review） | ①`GET /api/pool/dispatch` 响应体新增 `fellBack: boolean`（此前只在日志里）；vision 无视觉线路回落文本线路时 true，正常命中/非画像回落时 false；②新增 `TestDispatchHTTPExposesFellBack` 断言两种取值；③`go vet ./...`、`go test ./... -count=1` 全绿、`go build` 成功。证据：go test 全 ok；r15 二进制已重启 :8787（PID 95624），真实 dispatch 用项目令牌实测 vision→fellBack=true/23 条文本线、balanced→fellBack=false/24 条，字段已在线生效；languageTV 已手动拉起（PID 96162, health ok） | 治理台工作区（未提交，待 review）；r15 已上线 | — |
| C-003 | 接入小米 MiMo（厂商 + 2 条推理线路 + 4 条免费 TTS）+ dispatch 放行 tts + MiMo TTS 探针 + 价格表补录 + 配额失败按模态隔离；消费方 thinking 开关识别 xiaomi-mimo | Trae | 待验收（TTS 已真实 Key 验证通过；付费 LLM 402 待充值，已停用） | ①厂商 tab 顺序在七牛云之后，用户填统一 Key 后 6 条线路参与调度；②`dispatch?modality=tts` 返回 TTS 线路，默认 modality 仍只出 LLM；③MiMo TTS 探针走 `/chat/completions` 并解析 `choices[0].message.audio.data`；④价格表含 MiMo 2 条 token 价 + 4 条 0 元 TTS；⑤`go vet` / `go test ./...` 全绿，隔离 :8799 实测 tts/llm 两条链路；⑥宝典与 LanguTV 的 thinkingPatch 识别 `xiaomi-mimo`，两仓 `tsc --noEmit` 通过；⑦`rate`/`quota`/`transient` 只冷却同模态，`invalid` 整账号，回归用例覆盖。证据：提交 `b5a3ad7`（lingua-ops）/ `15cefb8`（宝典），详见 HANDOFF `[C-003]` | lingua-ops `feat/C-003-mimo-tts-c002`；消费方工作区见 HANDOFF | — |
| C-004 | 模型池 P0 鉴权 + P1 上报租约校验 | Trae | 待验收（0.2.7 线上验证通过，已合入 main） | ①`APP_ADDR` 默认回环；监听非回环且 `APP_API_TOKEN` 为空或 <16 位时启动失败；②管理令牌常量时间比较；③dispatch 记录项目-线路租约（TTL 15m），usage/failure 上报的 keyId 必须在租约内，租约缺失/过期按项目可见性兜底；④跨项目租约、沙箱项目报生产线、租约外线路统一 403 `report_not_authorized`；⑤未知失败 kind 由服务端重新分类，cooldownMs 截断 24h；⑥宝典 candidate→RotationLine→usage/failure 透传 leaseId；⑦`go vet ./...` + `go test ./...` 全绿，宝典 `tsc --noEmit` 通过。证据：详见 HANDOFF `[C-004]` | lingua-ops `fix/C-004-console-auth-lease`（已合入 main）；宝典 `fix/C-004-lease-report`（已合入 main） | C-003 |
| C-005 | 模型池 P1/P2 全量收口 | Trae | 已合入 main（0.3.0 线上验证通过） | ①403 单线路 model；②换 Key 清冷却；③thinking 指令下发；④reportId 幂等；⑤用量 200 天保留 + 包扣减降复杂度；⑥Provider.Enabled 生效；⑦面板状态实时重算；⑧NextReadyAt 按项目+模态；⑨TTS/ASR/3D 单位包停线；⑩交错保留紧急/旗舰优先；⑪400 关键词收紧；⑫非 token amount 不虚构；⑬缓存命中价 + cacheHitTokens；⑭测通互斥。证据见 HANDOFF `[C-005]` | lingua-ops `fix/C-005-pool-p1p2`；宝典 `fix/C-005-pool-p1p2`；LanguTV 原工作区（均未提交） | C-004 |

---

## 任务写法要求

一个合格的任务行必须能被**第三方独立验证**。反例与正例：

| ❌ 不合格 | ✅ 合格 |
|---|---|
| 优化导出性能 | 10 万行导出耗时从 12s 降到 5s 以内，附压测报告 |
| 重构订单模块 | 拆出 `OrderExportService`，`order/` 下文件数从 23 降到 12，测试全绿 |
| 看看有没有 bug | 修复：空购物车下单会 500，附复现步骤 + 回归用例 |
| C-008 | 额度停用标记自动跟随线路状态（成功 / 探针即恢复标签与启用） | MCode | 待验收 | ①额度类失败自动给报错线挂「额度已耗尽」标记，同桶兄弟不挂；②真实调用成功或探针通过 → 摘掉标记并恢复 `enabled=true`（热备线除外）；③`go vet ./...` 干净、`go test ./...` 全绿（新增 7 条）；④线上实测 qwen4-35b-a3b / qwen3.5-ocr 探针通过后标签与启用状态自动恢复，且重新出现在 `GET /api/pool/dispatch?profile=balanced` 候选里 | `main`（未提交，叠加既有未提交改动）；详见 HANDOFF C-008；DECISIONS D-008 | — |

**写不出验收标准，就说明任务还没想清楚，先回豆包补 SPEC。**

---

## 认领流程

1. 在读 `TASKS.md`，找到状态为「待认领」且依赖已满足的任务
2. 把自己的工具名填进「负责人」，状态改为「进行中」
3. 确认工作区隔离（分支 / worktree），见 `HANDOFF.md` 的隔离约定
4. 完成后状态改「待验收」，并在 `HANDOFF.md` 写一张交接卡
