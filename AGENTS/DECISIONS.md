# DECISIONS.md — 架构决策记录

> 唯一目的：**防止 AI 反复推翻已经定过的事。**
> 没有这份文件，Trae 今天换一个方案，Qoder 明天换另一个，一周后你有一堆互不兼容的代码。
>
> 新增决策时追加到末尾，不要改写历史条目。决策被推翻时，**新增一条并注明替代了哪条**。

---

## 模板

```
### D-00X 决策标题
- 日期：YYYY-MM-DD
- 状态：生效 / 已废弃（被 D-00Y 替代）/ 待定
- 背景：为什么需要做这个决定（1-2 句）
- 决策：具体选了什么
- 理由：为什么选它，而不是别的
- 代价：这个选择的缺点，已知的妥协
- 影响面：涉及哪些目录 / 模块
```

---

## 示例（可删）

### D-001 CSV 导出使用流式写入，不做全量内存拼接
- 日期：2026-12-02
- 状态：生效
- 背景：10 万行订单数据全量拼字符串会导致 Node 进程内存峰值超过 1.5G
- 决策：使用 `csv-writer` 的流式 API，边查边写，配合游标分页读库
- 理由：内存可控；断点续传更容易做；后续接对象存储直传时改动最小
- 代价：错误处理变复杂——流中途失败时已写出的部分数据需要清理
- 影响面：`src/order/export/`、`src/common/csv/`

### D-002 不引入新的 ORM，继续用现有查询构造器
- 日期：2026-12-02
- 状态：生效
- 背景：多次有 AI 建议迁移到 Prisma，理由是类型更安全
- 决策：维持现状，至少在完成导出功能重构之前不迁移
- 理由：迁移会牵动全部 40+ 数据访问点，当前迭代周期承接不了；收益（类型安全）可以用 zod 在边界层补
- 代价：手写 SQL 的类型错误要到运行时才暴露
- 影响面：全局

---

## 决策清单

> 用一句话索引，方便快速扫。

| ID | 决策 | 状态 |
|---|---|---|
| D-001 | CSV 导出使用流式写入 | 生效 |
| D-002 | 不引入新 ORM | 生效 |

---

### D-003 批量启停按依赖拓扑序编排，逐服务容错
- 日期：2026-12-03
- 状态：生效
- 背景：一键全部启动 / 停止需要确定的顺序，且单个服务失败不能拖垮整批操作
- 决策：core 层 `lifecycleOrder` 按 `dependsOn` 做拓扑排序（tier+id 决胜，结果确定）；start-all 按依赖序、stop-all 逆序执行；observed 服务与「已在运行 / 未托管」记为 skipped，真实失败记入 failed 并继续；逐服务结果随响应返回，同时写一条汇总事件
- 理由：顺序确定可复现；部分失败不影响其余服务；前端可直接展示逐服务结果
- 代价：批量接口串行执行，服务多时耗时长；不做健康等待，只保证依赖方先于被依赖方拉起
- 影响面：`internal/core/manager.go`、`internal/api/api.go`、`web/src/pages/Services.tsx`

### D-004 managed 服务的启停语义只认 supervisor 托管进程
- 日期：2026-12-03
- 状态：生效
- 背景：验证时发现孤儿进程（12/2 遗留，PPID=1）占用 4399 端口，collector 按端口探活显示假 running，导致治理台每次拉起的 waiyu-api 因 EADDRINUSE 秒退，stop-all 正确报「未托管」却与假 running 状态自相矛盾
- 决策：managed 服务必须由治理台 supervisor 拉起并托管；手动 / 遗留实例一律清理后由平台接管，不做「认领已在运行进程」的机制
- 理由：只有平台自己拉起的进程，启停语义才可靠；认领机制会让 PID、进程组、日志归集全部失真
- 代价：手动启动的实例必须先停掉才能被平台接管
- 影响面：`internal/collector/`（状态判定语义）、运维流程

### D-005 新增模型池模块：数据权威与调度算法落治理台，协同模式接入（不做热路径代理）
- 日期：2026-12-03
- 状态：生效
- 背景：模型池（线路/Key 轮换/资源包）现内嵌于 waiyu-baodian（TS），languageTV 也要用，用户要求收敛到治理台统一维护并增加 token 观测（ECharts）。治理台是 Go 零第三方依赖，调用方是 TS——只能走服务边界
- 决策：新增 `internal/pool` 模块（线路/资源包/项目注册存 `data/pool/pool-state.json` 原子替换，用量逐笔进 `usage.jsonl` 追加 + 内存日聚合）；对外三个 API：`GET /api/pool/dispatch`（发有序候选租约）/ `POST /api/pool/usage` / `POST /api/pool/failure`（触发冷却）；面板新增池管理页 + ECharts 观测页。**不做 OpenAI 兼容反代**：调用热路径（SSE/重试/能力匹配）留在各项目 TS 内，治理台故障只影响「换线」，应用回落本地缓存/本地池。Key 用 Go 标准库 AES-GCM 加密，主密钥来自治理台 env。资源包带 provider 维度；usage 带 project/kind 维度
- 理由：TS 调用环细节（SSE 透传、max_tokens 截断加预算重试、超时语义）已踩平，Go 重建风险高且治理台成单点；JSON 落地与本项目现有风格一致（releases.json 原子替换 / events.jsonl 追加），池数据量小，不引入 SQL 依赖
- 代价：统计靠上报（对账脚本兜底）；TS→Go 需移植对齐五个算法（调度排序/停线规则/余量分摊/冷却/能力画像），逐项对拍验收；Key 明文出现在回环响应体（治理台仅监听 127.0.0.1 + 项目 Bearer）
- 影响面：`internal/pool/`（新增）、`internal/api/`、`web/src/pages/`；完整 SPEC 见 waiyu-baodian `docs/POOL-GOVERNANCE-DESIGN.md`（分期 P0–P3 与验收标准）

### D-006 调用方准入开关放治理台，按项目维度控制
- 日期：2026-12-04
- 状态：生效
- 背景：LanguageTv 也要可选调用模型池，但「谁能用池子」不应写在各调用方的配置文件里；需要运维在治理台一键切断某个调用方，而不是回收再签发令牌
- 决策：`Project` 增加 `allowDispatch` 开关，面板「项目注册」逐项目展示「允许调用 / 已停用」；关闭后该项目的 dispatch/usage/failure 一律 403（错误码 `pool_project_disabled`），令牌继续保留，重新打开立即恢复。状态文件 v2→v3 迁移时存量项目默认 true
- 理由：权限收敛到数据权威一侧，调用方无需改代码即可停用；令牌不轮换，排查/演练成本低
- 代价：开关是项目级粗粒度，暂不支持按线路给不同调用方开不同白名单
- 影响面：`internal/pool/pool.go`、`internal/pool/api.go`、`web/src/pages/Pool.tsx`；调用方（waiyu-baodian / LanguageTv）无需改动鉴权逻辑

### D-007 共享通用包（'*'）也可作为停线依据
- 日期：2026-12-04
- 状态：生效
- 背景：七牛云新用户 500 万 tokens 是一张**跨模型共享**的通用包。若拆成多条按模型显式包，额度会被切碎；若只建 `*` 包，原有规则只把它用于展示/紧迫排序，包耗尽后线路仍会继续走按量计费
- 决策：新增 `providerUniversalStopped`。一个平台**只有**通用 token 包、没有任何显式包时，所有通用包都耗尽/过期/停用即整平台停线；若平台还有显式包，则完全保持原有的按模型停线语义，通用包仍只参与展示与紧迫排序
- 理由：既支持“一张共享包用到底”，又不改变已有厂商（智谱等同时有显式包）的行为；宁可回落其它额度，也不触发钱包计费
- 代价：共享包粒度下无法只停某个模型；需要按模型停时，仍应建显式包
- 影响面：`internal/pool/scheduler.go`；`internal/pool/scheduler_universal_test.go` 覆盖纯通用包耗尽、停用、混合显式包三种情况

### D-008 额度停用标记由治理台自动维护：额度类失败挂标记，线路真的出过内容就摘标记并恢复启用
- 日期：2026-12-20
- 状态：生效
- 背景：2026-12-20 用户拍板两件事：①`qwen4-35b-a3b` 可以恢复启用；②「标签这种东西应该随着线路走，比如出过内容的话就应该给它恢复启用状态」。
  查清了标签与状态是两套东西：线路的 `status` / `cooldownUntil` 是自动的（额度类失败 → `status=exhausted` + 冷却到次日，冷却一过 `effectiveStatus` 自动回 ready），但标签里的「【免费额度已耗尽，待续额度/换模型】」是人手写上去的**静态文字**，写完就永远挂着。实测这条线 12-19 19:53 还出过内容（`successCount=9`），标签却还写着「已耗尽」，上一轮还因为这句话被人为停掉了（C-007）。
  更麻烦的是：停用的线路不会被调度，于是它永远没有机会「自己」证明自己活了——没有自愈路径。
- 决策：
  1. **额度停用标记归治理台维护**：标签尾部一段【…】说的是「额度没了，等续额度 / 换模型」时算「额度停用标记」（`quotaParkMark` / `restoreQuotaLabel` / `markQuotaParked`）。只认末尾的【…】——中段的括号是名字的一部分（如「qwen3.5-ocr · 热备」），认不出来就不动。
  2. **额度类失败自动挂标记**：`MarkFailure` 判为 `kind=quota` 时，给**真正报错的那条线**的标签挂上标记；同桶连坐的兄弟只冷却、不挂标签（它们没报过错）。审计记 `mark-quota-park`。
  3. **真的出过内容就恢复**：`MarkSuccess`（真实调用成功）与 `TestLine` 探针通过，都把标记摘掉并把线路**重新启用**（热备 `standby` 线路除外：它们本来就该待命）。审计记 `restore-quota-park`。
  4. **探针是停用线路唯一的自愈入口**：停用的线路不会被调度，探针是唯一能给它翻案的机会——探针通过即视为「上游此刻是通的」，同时清掉冷却、失败计数与上一条错误。
- 理由：标签是给人看的，状态是给调度器看的，两者必须讲同一个故事。把标签变成由状态驱动的注解，「人工写一句就永远挂着」的问题从根上消失；而「出过内容」是唯一可靠的活体证据——比任何人工判断都准。
- 代价：①治理台会改写人写的标签（只在尾部追加 / 摘掉一段【…】，其余一字不动，审计可追）；②探针通过的线路会被自动启用，若运营本意是长期停用它，得先把标签上的额度标记摘掉，否则下次成功又会被恢复；③额度类失败只标报错的那条线，同桶兄弟的标签不反映「被带着冷却」。
- 影响面：internal/pool/quotapark.go（新增）、internal/pool/scheduler.go（MarkSuccess / MarkFailure）、internal/pool/probe.go（TestLine）、internal/pool/quotapark_test.go（新增）

### D-009 资源包停线判定按平台（providerId）隔离，与用量扣减口径一致
- 日期：2026-12-24
- 状态：生效
- 背景：接入第二个 TokenHub 账号（`tencent-tokenhub-2` / TokenHub-2 tab）后发现，`allocateUsed`/`packCovers` 扣减本就按 `providerId` 隔离，但 `modelPackStopped`/`nonTokenPackStopped`/`imagePackStopped` 只按 `model` 名跨平台聚合 `alive/seen`，导致本账号包耗尽时被他账号或他厂商同名模型的余量包「挡住停线」。
- 决策：`modelPackStopped`、`nonTokenPackStopped`、`imagePackStopped` 增加 `providerID` 参数并过滤 `view.ProviderID == line.ProviderID`（PackView 的 `ModelStopped` 同步传本平台 ID）；本平台无显式包的线路保持「无包不拦」。
- 理由：同一厂商多账号并存时，免费额度与停线边界属于「账号（平台 provider）× 模型」，跨平台合并会既漏停又误停。
- 代价：跨平台同名模型的显式 token 包不再互相兜底（符合各账号独立免费包语义）。
- 影响面：`internal/pool/scheduler.go`、`internal/pool/pool.go`、`internal/pool/pool_test.go`、`internal/pool/scheduler_credit_test.go`（新增 `TestPackStopScopedByProvider`）
