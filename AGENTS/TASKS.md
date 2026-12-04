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

---

## 任务写法要求

一个合格的任务行必须能被**第三方独立验证**。反例与正例：

| ❌ 不合格 | ✅ 合格 |
|---|---|
| 优化导出性能 | 10 万行导出耗时从 12s 降到 5s 以内，附压测报告 |
| 重构订单模块 | 拆出 `OrderExportService`，`order/` 下文件数从 23 降到 12，测试全绿 |
| 看看有没有 bug | 修复：空购物车下单会 500，附复现步骤 + 回归用例 |

**写不出验收标准，就说明任务还没想清楚，先回豆包补 SPEC。**

---

## 认领流程

1. 在读 `TASKS.md`，找到状态为「待认领」且依赖已满足的任务
2. 把自己的工具名填进「负责人」，状态改为「进行中」
3. 确认工作区隔离（分支 / worktree），见 `HANDOFF.md` 的隔离约定
4. 完成后状态改「待验收」，并在 `HANDOFF.md` 写一张交接卡
