# HANDOFF.md — 交接记录

> 唯一目的：让工具之间不靠"口头转述"交接。**上游交契约，下游交证据。**
> 每完成一次跨工具交付，就在本文件追加一张交接卡。倒序排列，最新的在最上面。

---

## 交接卡模板

复制下面这段，填完贴到本文件顶部。

```
### [任务 ID] 一句话标题
- 状态：待接手 / 进行中 / 已交付 / 已验收
- 上游：工具名 → 下游：工具名
- 分支 / 工作区：
- 契约
  - 范围：必须做什么（3 条以内）
  - 边界：明确不做什么
  - 接口 / 数据口径：
  - 验收标准：可执行、可验证的判据
- 交付物
  - 改动文件：
  - 证据：测试输出 / 截图 / 压测数据 / 日志
- 备注（坑、待确认项）：
```

---

## 隔离约定（写每次交接前先看）

防止两个 AI 同时改同一个工作区导致互相覆盖。

| 工具 | 工作区 | 分支命名 | 写权限 |
|---|---|---|---|
| Trae | 主仓库目录 | `feat/<任务ID>-<简述>` | `src/` `tests/` |
| Qoder | 独立 git worktree | `refactor/<任务ID>-<简述>` | `src/` `tests/` |
| 豆包 | 不占用仓库 | 不产生分支 | `docs/` `deliverables/` |
| WorkBuddy | 不占用仓库 | 不产生分支 | `deliverables/` `scripts/` |

**Qoder 开 worktree 的命令**（避免和 Trae 抢同一个目录）：

```bash
git worktree add ../proj-qoder -b refactor/T-002-export-layer
```

**硬约束**：同一个分支不允许两个工具同时 checkout。交接时必须先 `git status` 干净、提交完成，下游再拉。

---

## 交接卡

### [R-008] 模型池分类筛选 + 项目级「允许调用」开关
- 状态：待验收
- 上游：用户 → 下游：Trae（已完成）
- 分支 / 工作区：`feat/R-008-pool-caller-gate`（主仓库目录）
- 契约
  - 范围：
    1. 池管理页在厂商 tab 下新增「模型分类」筛选行（按 modality），同时过滤线路与资源包
    2. `Project` 增加 `allowDispatch`（治理台开关），`PATCH /api/pool/projects/{id}` 切换；关闭后 dispatch/usage/failure 统一 403，令牌保留可随时恢复
    3. 状态文件 v2→v3 迁移：存量项目默认放行，升级不误伤
  - 边界：不改调度排序 / 资源包算法；不做线路级白名单
  - 接口：`PATCH /api/pool/projects/{id}` body `{"allowDispatch": bool}`；`GET /api/pool/projects` 返回 `allowDispatch`
  - 验收标准：见 TASKS.md R-008
- 交付物
  - 改动文件：`internal/pool/pool.go`、`internal/pool/api.go`、`internal/pool/pool_test.go`、`web/src/pages/Pool.tsx`、`web/src/api/types.ts`、`web/src/api/client.ts`、`internal/webui/dist/*`
  - 证据：`go vet ./...` 无告警；`go test ./...` 全 ok（含新增 `TestProjectAllowDispatchGate`，覆盖停用/重启保持/恢复）；`npm run build`（tsc + vite）通过
- 上线执行（2026-12-04 12:37）
  - 新二进制 `bin/lingua-ops`（version `0.2.2-r10`）已替换并运行于 :8787；状态文件已迁移到 v3，`waiyu-baodian` 自动放行
  - 已注册 `languageTV` 项目（`allowDispatch=true`），令牌写入 `waiyu-dialogue-studio/.env`（0600，未入库）
  - 线上实测：`GET /api/pool/dispatch?project=languageTV&profile=balanced` 返回 19 条候选；PATCH 关闭后同请求 403 `pool_project_disabled`，重新打开恢复 200
- 备注：LanguageTv 用治理台「项目注册」新建 `languageTV` 并在面板打开「允许调用」；令牌只展示一次，写进 LanguageTv 的 `.env`（不提交）。

<!-- 以下是完整示例，可保留作为写法参考。 -->

---

### [R-006] 模型池 P0：治理台收编线路/资源包 + 迁移完成
- 状态：已验收（用户确认后合并：lingua-ops main @ `9907a7b`；baodian main @ `99bdf28`）
- 上游：用户（SPEC：waiyu-baodian `docs/POOL-GOVERNANCE-DESIGN.md`，D-005）→ 下游：Trae（已完成）；P1 接入仍归 Trae
- 分支 / 工作区：lingua-ops `feat/R-006-pool-governance` @ `489623f`（Go 侧）+ `7ac6c57`（面板）；waiyu-baodian `feat/R-006-pool-migrate` @ `4d0d088`（迁移脚本）
- 契约
  - 范围：internal/pool 数据权威（pool-state.json + usage-日期.jsonl）、调度算法 TS→Go 1:1 移植、/api/pool/* 三类端点、面板池管理页、baodian 7 线路+4 资源包迁移
  - 边界：不做热路径代理（B 协同）；ECharts 观测页后置 P2；baodian 接入（poolRemote.ts）是 P1
  - 接口：`GET /api/pool/dispatch?project=&profile=&exclude=`（项目 Bearer）/ `POST /api/pool/usage` / `POST /api/pool/failure`；面板 CRUD 走控制台 APIToken；profile ∈ balanced/interactive/long-output/deep/vision
  - 验收标准：TASKS.md R-006 五条，全部已验证（见证据）
- 交付物
  - 改动文件：lingua-ops `internal/pool/`（6 文件）+ `internal/config/config.go` + `cmd/lingua-ops/main.go` + `.env.example` + web 面板 5 文件；waiyu-baodian `scripts/migratePoolToGovernance.ts`
  - 证据：①面板 7+4 可见（浏览器 4/4 PASS，截图 model_pool_full.jpg）；②dispatch 紧急包优先（12-05 到期三条包覆盖线路排最前，与 TS poolCandidates 同序逐字一致）；③余量分摊/停线/冷却/画像 11 项 Go 单测全绿 + usage 上报后礼包 5,000,000→4,988,000、failure 429→exhausted 冷却到本地午夜；④SIGTERM 重启后 exhausted 状态/余量/令牌保持；⑤make test（vet+test）全绿
- 备注（坑、待确认项）：
  - 主密钥自动生成在 `data/pool/.masterkey`（0600，gitignore 内）；如需换 env 管理，配 `APP_POOL_MASTER_KEY` 后重新执行迁移脚本
  - 项目令牌已打印一次并存入 waiyu-baodian `.env`（POOL_REMOTE_TOKEN，未提交 git）；P1 的 poolRemote.ts 直接读取
  - 验收中的 usage/failure 测试上报已清理（usage.jsonl 删除、迁移脚本重跑还原计数），线上当前为纯净初始态
  - 4399 的 waiyu-api 已按 D-004 由平台 supervisor 接管（原手动实例已停）；languageTV / edge-tts 重启后用 API 重新拉起，autostart 仍为 false

---

### [R-005] 治理台一键全部启动 / 一键全部停止
- 状态：已交付（待验收）
- 上游：用户 → 下游：Trae（已完成）
- 分支 / 工作区：`feat/R-005-batch-start-stop`（主仓库目录）

- **契约**
  - 范围：
    1. 新增 `POST /api/services/start-all`、`POST /api/services/stop-all`，返回逐服务结果（started/stopped/skipped/failed + detail）
    2. managed 服务按 dependsOn 拓扑序启动、逆序停止；observed 服务跳过不报错；单个失败不中断整批
    3. 前端服务页新增「全部启动 / 全部停止」按钮，toast 汇总反馈
    4. registry 登记 languageTV（waiyu-dialogue-studio，npm start，端口 4577，/api/health）为 managed 服务
  - 边界：不改单服务启停语义；不做健康就绪等待
  - 验收标准：go vet + go test 全绿；curl 实测批量与单服务启停通过

- **交付物**
  - 改动文件：`internal/core/manager.go`、`internal/core/manager_test.go`、`internal/domain/domain.go`、`internal/api/api.go`、`web/src/api/client.ts`、`web/src/api/types.ts`、`web/src/pages/Services.tsx`、`config/registry.json`、`AGENTS/TASKS.md`、`AGENTS/DECISIONS.md`、`internal/webui/dist/*`（构建产物）
  - 证据：
    - `go vet` 无告警；`go test ./...` 全 ok（core 0.451s，含新增 lifecycleOrder 3 用例）
    - start-all：waiyu-api / edge-tts / languageTV started，observed skipped，failed=0
    - stop-all：waiyu-api / edge-tts stopped，4399 / 8109 探活 000 确认下线
    - 单服务回归：edge-tts stop → 8109 000；start → 8109 200
    - 终态 overview counts：`{total:5, running:5, stopped:0, crashed:0}`

- **备注（坑、待确认项）**：
  - 孤儿进程占端口会造成假 running：collector 按端口探活显示 running，但 supervisor 未托管，stop 报「当前没有由平台托管的进程」。已清理 4399 孤儿（PID 20611）与 4577 手动实例，现 5 个服务全部由治理台托管
  - stop 后立即 start 同一服务，可能因状态快照滞后被 already_running 拒绝，等一个采集周期（数秒）即可
  - 本机无系统 Go，构建须先 `. scripts/goenv.sh` 再 `make build`；替换运行中的二进制前先停 8787

---

### [T-001] 订单导出 CSV 接口
- 状态：已交付
- 上游：豆包 → 下游：Trae
- 分支 / 工作区：`feat/T-001-export`

- **契约**
  - 范围：
    1. 新增 `GET /api/orders/export`，支持 `status`、`from`、`to` 三个查询参数
    2. 流式输出 CSV，字段顺序固定为：订单号、下单时间、金额、状态、买家手机号（脱敏）
    3. 导出上限 10 万行，超过返回 400 并提示缩小时间范围
  - 边界：不改动 `src/billing/`；不新增第三方 CSV 库，用现有 `csv-writer`
  - 接口 / 数据口径：
    - 金额单位：分（整数），不带小数点
    - 时间为 ISO8601，时区 +08:00
    - 手机号脱敏规则：`138****1234`
  - 验收标准：
    - 单测覆盖：空结果、单行、10 万行、超限、字段含逗号与换行
    - 10 万行导出耗时 < 5s（附压测输出）
    - `npm test` 全绿

- **交付物**
  - 改动文件：`src/order/export.controller.ts`、`src/order/export.service.ts`、`tests/export.spec.ts`
  - 证据：`npm test` 输出 42 passed；压测脚本 `scripts/bench-export.ts` 结果 10 万行 3.8s

- **备注**：CSV 里的手机号脱敏放在了 service 层，下一阶段抽公共层时注意不要重复实现。

---

### [T-002] 导出逻辑跨模块抽公共层
- 状态：待接手
- 上游：豆包 → 下游：Qoder
- 分支 / 工作区：`refactor/T-002-export-layer`（独立 worktree）

- **契约**
  - 范围：
    1. 把 `export.service.ts` 里与业务无关的流式写 CSV 逻辑抽到 `src/common/csv/`
    2. 订单导出改为调用公共层，行为完全不变
  - 边界：不改接口签名、不改字段口径；不顺手改其他模块
  - 验收标准：
    - T-001 的测试一行不改仍然全绿（这是硬指标）
    - `src/common/csv/` 有独立单测
    - 订单模块代码行数下降

- **交付物**：（待填）

- **备注**：这是"行为不变"的重构，最容易出错的地方是偷偷改了字段顺序。
