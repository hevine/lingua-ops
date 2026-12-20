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

### [C-008] 额度停用标记自动跟随线路状态：qwen4-35b-a3b / qwen3.5-ocr 已实测恢复
- 状态：已交付（新代码已上线：二进制已重建、8787 已重启；两条线探针实测自动恢复），待用户面板确认
- 上游：用户拍板「qwen4-35b-a3b 可以恢复启用；标签应该随着线路走，出过内容就该恢复启用」→ 下游：用户 / 面板验收
- 分支 / 工作区：`main`（未提交，叠加既有未提交改动之上）
- 契约
  - 范围：①标签上的「额度已耗尽」标记由治理台自动维护，不再是人手写死的静态文字；②线路真的出过内容（真实调用成功或探针通过）就摘掉标记并恢复启用；③额度类失败自动挂标记
  - 边界：不改调度排序 / 冷却时长 / 失败分类算法；不自动停用线路（停用仍由人做，避免额度误判让线路消失）；热备线路（standby）不自动启用
  - 接口 / 数据口径：新增 `internal/pool/quotapark.go`：`quotaParkMark`（【额度已耗尽，待续额度/换模型】）、`restoreQuotaLabel`（只摘末尾的额度类【…】）、`markQuotaParked`、`(*Module).restoreQuotaParkLocked`；`MarkSuccess` 与 `TestLine` 探针通过都走恢复；`MarkFailure(kind=quota)` 给报错线挂标记；审计动作 `restore-quota-park` / `mark-quota-park`
  - 验收标准：`go vet ./...` 干净；`go test ./...` 全绿（新增 7 条）；线上探针实测两条线标签与启用状态自动恢复；`GET /api/pool/dispatch`（balanced）重新出现这两条线
- 交付物
  - 改动文件：internal/pool/quotapark.go（新增）、internal/pool/quotapark_test.go（新增）、internal/pool/scheduler.go、internal/pool/probe.go
  - 证据：①`go vet ./...` 干净、`go test ./...` 全绿（internal/pool ok 2.038s），新增用例覆盖：只摘额度类标记 / 标记幂等 / 额度失败挂标记→成功恢复 / 停用线成功后恢复启用 / 热备线不被启用 / 同桶兄弟不挂标记 / 探针通过即恢复；②线上实测：`POST /api/pool/lines/3fd308ed…/test` → 200 · chat 探针通过（497ms）→ 该线标签从「qwen4-35b-a3b 【免费额度已耗尽，待续额度/换模型】」变回「qwen4-35b-a3b」、`enabled=true`、`cooldownUntil=null`、`failCount=0`、`lastError` 清空；同法恢复 `c19ce2f0`（百炼 qwen3.5-ocr，探针 166ms 通过）；③审计 `data/pool/audit.jsonl` 新增 `{"action":"restore-quota-park","id":"3fd308ed-…","label":"qwen4-35b-a3b"}`；④`GET /api/pool/dispatch?profile=balanced` 两条线重新出现在候选里（第 2 / 第 7 位）
- 备注（坑、待确认项）：
  - 停用的线路不会被调度，所以它没机会「自己」证明自己活了——探针是唯一的自愈入口。这也是 C-007 里「按标签停用」之后必须靠探针或人工才能翻案的原因。
  - 探针通过的线路会被自动启用。若运营本意是长期停用它（比如成本考虑），要先把标签上的额度标记摘掉，否则下次成功又会被恢复。
  - 额度类失败只给**真正报错的那条线**挂标签：同桶兄弟被带着冷却，但它们没报过错，不该被说成「额度已耗尽」。
  - `qwen4-max`（aliyun-bailian，真正报 403 的那条）仍由治理台自动判 `exhausted`、冷却到 2026-12-21 00:00；它没有标签标记，冷却一过自动回 ready，不需要人工干预。
  - 治理台 `.env` 的 `APP_API_TOKEN` 为空 → 管理接口无鉴权（本机任何进程都能改模型池）；未处理，等用户定。

### [C-007] 停用「标签写耗尽、实际仍在下发」的线路：qwen4-35b-a3b 下线，全池核对归零
- 状态：已交付（治理台数据变更 + 三画像下发核对），待用户在面板确认观感
- 上游：studio 报障（「线路失败：模型接口返回 403：Free quota exhausted…」）+ 用户拍板「去治理台停用那条线」→ 下游：用户 / 面板验收
- 分支 / 工作区：`main`（未提交；本次只动池数据，Go 代码一行没改）
- 契约
  - 范围：①停用标着「免费额度已耗尽，待续额度/换模型」却仍被下发的线路；②核对全池不再有「标签写耗尽但仍 enabled+ready」的线；③把「真正报 403 的那条线」的处置结论写清
  - 边界：不改治理台的调度 / 冷却 / 失败分类算法；不删线路记录（保留现场，随时改回 enabled=true）；不动其它线的优先级与额度账本
  - 接口 / 数据口径：走治理台管理 API `PATCH /api/pool/lines/{id}`（写操作，落 `data/pool/pool-state.json` + `data/pool/audit.jsonl` 审计），不手改 JSON 文件
  - 验收标准：①该线 `enabled=false` 且落盘；②`GET /api/pool/dispatch`（balanced / interactive / long-output）三个画像的候选里都查不到 qwen4-35b-a3b；③审计日志有一条 patch 记录
- 交付物
  - 改动文件：data/pool/pool-state.json（经管理 API 写入）；data/pool/audit.jsonl（新增 1 条 patch 审计）
  - 证据：①PATCH 返回 `{"id":"3fd308ed-…","label":"qwen4-35b-a3b 【免费额度已耗尽，待续额度/换模型】","enabled":false}`；②三画像 dispatch 命中 qwen4-35b-a3b = 0，候选首位变为 GLM-4-Flash；③audit.jsonl 记录 `2026-12-20T09:36:50 patch lines 3fd308ed-…`；④全池扫描：标签含「已耗尽 / 额度用尽」的 2 条线（qwen3.5-ocr、qwen4-35b-a3b）现已全部 `enabled=false`，「仍 enabled 且 ready」的 0 条
- 备注（坑、待确认项）：
  - **标签 ≠ 停用**：这条线只是标签写了「免费额度已耗尽」，`status` 仍是 ready、`enabled` 仍是 true，所以调度照旧每次下发它——这才是「以为停了、其实还在跑」的根因。真正的停线只有两种：`enabled=false`（人工下线）或 `status=exhausted`（失败上报自动置位）。
  - **真正报 403 的是另一条**：`qwen4-max`（aliyun-bailian，走 maas 聚合端点，背后是 Google 免费档）。治理台已自动判成 quota → `status=exhausted`、冷却到 2026-12-21 00:00（Google 免费档每天重置，之后会再被下发一次；仍 403 会再次自动停线）。这条无需手工干预。
  - **待用户确认**：qwen4-35b-a3b 在 12-19 11:53 实际出过内容（studio 侧 llm-calls.jsonl 有一条 ok），说明标签可能已过期（额度后来恢复过）。本次按「标签已耗尽」的判断先下线；要恢复发一次 `PATCH {"enabled":true}` 即可。
  - **建议（未做，需另开任务）**：面板上「标签」与「停用」是两件事，建议加「按标签批量停用」的动作，或在标签写「已耗尽」时直接置 status=exhausted，避免再出现「以为停了其实还在跑」。

### [C-006] 视频接入成本：视频额度水位 + 上报口径改 second
- 状态：已交付（本机 8787 已上线，待真机生成片段后验收水位变化）
- 上游：用户 → 下游：Trae
- 分支 / 工作区：lingua-ops `main` 工作区（未提交，叠加在既有未提交改动之上）；LanguTV `feat/M-001-video-core`
- 契约
  - 范围：
    1. 新增 `GET /api/pool/video-quota`：只读 LanguTV `.data/video-quota.json`（v1 平铺 / v2 双账本兼容），返回 Seedance AFP 与千问 Credits 的 used/limit，并叠加本月台账里 kind=video 的调用次数、计费秒数与按模型明细
    2. 「LanguTV 成本管理」页新增「视频额度水位」面板：两条水位条 + 本月调用/秒数 + 按模型表，15s 自动刷新
    3. LanguTV 视频用量上报口径 `unit=video-token` → `unit=second`（amount=上游计费秒），与套餐闸门计价单位对齐；`inferModality` 优先看 kind=video，避免视频秒数被归进 TTS
  - 边界：不做人民币折算（用户选择只看套餐水位）；治理台不参与扣减，闸门仍在 LanguTV；不新增上报协议
  - 接口 / 数据口径：`GET /api/pool/video-quota` → `{configured, month, updatedAt, seedance:{used,limit,unit}, qwen, calls, seconds, byModel[]}`；账本路径由 registry 的 languageTV.cwd 推导，`LANGUTV_DATA_DIR` 可覆盖
  - 验收标准：v1 账本 qwen=null、v2 双账本正确；沙箱/跨月/非视频记录不进统计；页面面板显示水位与本月台账
- 交付物
  - 改动文件：lingua-ops `internal/pool/videoquota.go`（新增）、`internal/pool/videoquota_test.go`（新增）、`internal/pool/api.go`、`internal/pool/cost.go`、`web/src/api/types.ts`、`web/src/api/client.ts`、`web/src/pages/LangutvCost.tsx`、`internal/webui/dist`（重建）；LanguTV `server/src/services/poolRemote.ts`、`server/src/services/videoLoop.ts`、`scripts/check-video-quota.ts`
  - 证据：
    - `go vet ./internal/pool/` 通过；`go build ./...` 通过；`go test ./internal/pool/` ok（新增 5 例：v1 / v2 / 缺文件 / 月度聚合 / 模态归属）
    - `web npm run build`（tsc --noEmit + vite）通过；LanguTV `npm run typecheck` 0 error；`npm run check:videoquota` 19 项通过（含「上报 unit=second amount=秒数」）
    - 线上 8787 重启后 `GET /api/pool/video-quota` 返回 `configured:true, seedance:{used:0,limit:30000,unit:AFP}, qwen:null`（磁盘当前仍是 v1，LanguTV 首次写入后升级 v2）
- 备注（坑、待确认项）：
  - 本机还没有真实视频生成记录（`video-quota.json` usedAfp=0、项目里 0 条片段），面板先显示水位与空台账
  - 历史 `video-token` 记录（若有）只计调用次数、不计秒数；前端单位映射保留了可读标签
  - 两个仓库的改动都未提交

### [P1-POOL] 模型池多模态调度接入（TTS 池化 / ASR 逐词对齐 / vision 收编 omni）
- 状态：已交付（待 review 后重启上线；数据侧「非 llm 模态热备去重」仍待清理）
- 上游：用户（「⑤⑥④ 全部一次做完」）→ 下游：Trae（已完成）
- 分支 / 工作区
  - waiyu-dialogue-studio `feat/P1-pool-multimodal`：`fec1cbe`（⑤ TTS）、`1d62f77`（⑥ ASR）
  - lingua-ops `feat/P1-vision-omni`：`45fb8b7`（④ vision 收编 omni）
- 交付范围
  - **⑤ TTS 池化（火山豆包）**：本地没配豆包 Key 时，`synthesizeLine` 豆包分支回落治理台 `modality=tts` dispatch 的 `doubao-seed-tts-2.0` 线路，Key 托管治理台不落盘；成功按 `unit=char` 上报用量、失败上报冷却坏线。
  - **⑥ ASR 逐词对齐（通义）**：`alignWordsWithAsr` 走通义同步 multimodal-generation（`qwen3-asr-flash`/`qwen-audio-3.1-asr-flash`），解析 `output.sentence.words` 词级时间戳；配音设置新增 `voice.asrAlign`（默认关），打开后桥接音色（无原生词轴）从「文本估算」升级为「真实词轴」。
  - **④ vision 收编 omni**：治理台 scheduler 新增 `isVisionCapableOmni`，vision 画像额外纳入 `qwen3.5-omni-plus`/`hy-vision-2.0-instruct`/`hunyuan-t1-vision` 等视觉多模态 omni 线路，排除音频/实时/实时翻译（qwen-audio-*/-realtime/livetranslate），omni 仍不进文本画像。
  - **边界**：通义/小米 TTS 未接（音色体系与本项目 `_bigtts` 目录不兼容，MiMo 只支持 en，需单独扩音色库）；ASR 对齐只作用于桥接音色分支（doubao/edge 原生词轴优先，估算回落仅在桥接路径）；vision 无调用方（应用侧 `remoteDispatch('vision')` 已就绪，纯预备）。
- 改动文件
  - waiyu-dialogue-studio：`server/src/services/poolRemote.ts`（`remoteTtsLines`/`remoteAsrLines`/`reportTtsUsage`/`reportAsrUsage`/`reportTtsFailure`/`reportAsrFailure`）、`server/src/services/ttsPool.ts`（新）、`server/src/services/asrPool.ts`（新）、`server/src/services/tts.ts`、`server/src/services/store.ts`、`server/src/domain/types.ts`
  - lingua-ops：`internal/pool/scheduler.go`、`internal/pool/pool_test.go`
- 证据
  - waiyu-dialogue-studio `tsc --noEmit` 通过（两次）
  - 实测 TTS 池化：`doubao-seed-tts-2.0` 合成 19629B mp3、usageChars=32、5 个词级时间戳
  - 实测 ASR 对齐：`'Hello, nice to meet you.'` 转写出 5 个词级时间戳（520/1080/1280/1400/1600ms）
  - lingua-ops `go vet ./internal/pool/` 无告警；`go test ./internal/pool/ -count=1` 全 ok（新增 `TestDispatchVisionIncludesVisionCapableOmni`）
- 备注（坑、待确认项）
  - **生效需重启**：:8787 治理台与 :4577 languageTV 都跑的是旧二进制/旧代码，本次改动需 rebuild + 重启后才生效；languageTV 由治理台托管，`autoStart=false`，重启治理台后需手动拉起（沿用既有重启方案）
  - **数据侧热备去重仍未做**：P0 只清了 llm 模态，tts/asr/omni 还有大量同 provider+model 重复线路（如 qwen-ai 的 cosyvoice/qwen-audio-tts 各挂两遍、aliyun-bailian sambert 两遍），建议在治理台面板按 modality 再跑一次「同 model 保留一条」清理，否则 dispatch 会下发重复模型
  - **通义/小米 TTS 待扩音色库**：现有音色目录只有 edge/doubao/bridge 三套，通义（cosyvoice/qwen3-tts）、小米（mimo）要接池需先扩 catalog 条目 + 引擎类型，属独立后续任务
  - lingua-ops `docs/model-pool-plan-2026-12-14.md` 有未提交改动（P0 方案 v2，本卡未含）

### [C-005] 模型池 P1/P2 全量收口
- 状态：已合入 main（0.3.0-p1p2 已线上验证）
- 上游：用户 → 下游：Trae
- 分支：lingua-ops `fix/C-005-pool-p1p2`；宝典 `fix/C-005-pool-p1p2`；LanguTV 仍在其原工作区 `feat/LIB-01-skeleton-core`（叠加，未提交）
- 交付范围
  - **P1**
    - 403 归为单线路 `model`（2h），不再按账号 invalid 连坐
    - 换平台统一 Key 时自动清除该平台线路的 invalid/exhausted 与冷却
    - dispatch 下发 `thinking: off|on`，宝典/LanguTV 按指令下发，不再各自判断画像
    - usage/failure 支持 `reportId` 幂等（10 分钟窗口、8192 上限），两个调用方每次上报生成 UUID
    - 用量启动只载入最近 200 天；资源包扣减从「每记录排序」改为「按单位排序一次 + 线性扫描」
  - **P2**
    - `Provider.Enabled=false` 真正影响调度与 stoppedModels
    - 面板线路状态按当前时间重算，冷却过期即时显示 ready
    - `NextReadyAt` 按项目可见性 + 模态计算
    - TTS/ASR/3D 按 char/second/minute/request 资源包停线，不再只认 image
    - 跨厂商交错按「紧急/旗舰档位」分组，组内轮转，保住紧急包与 deep 旗舰优先
    - 400 的模型关键词收紧，普通参数错误不再误冷却 1h
    - 非 token 用量未上报时不再虚构 1 个单位
    - 价格表新增 `inputCacheHitPerM`，用量新增 `cacheHitTokens`，两个调用方解析 `prompt_tokens_details.cached_tokens`
    - 「测通」加互斥，重复点击返回 `probe_busy`
- 验收证据
  - `go vet ./...` 通过；`go test ./... -count=1` 全 ok（新增 5 个回归：停用平台、TTS 包停线、换 Key 清冷却、thinking 指令、reportId 幂等）
  - 宝典 / LanguTV `tsc --noEmit` 均 EXIT=0
  - 线上 0.3.0-p1p2：interactive 12 条全部带 `thinking=off`，balanced 无 thinking 字段；同一 `reportId` 第二次上报返回 `duplicated:true`
  - 治理台 19:14 重启；宝典 19:14、LanguTV 19:14:41 重启加载新代码；5 个服务全部 health ok
- 备注
  - 已合并：lingua-ops `b1f1e67`、宝典 `fc51939`、LanguTV `96f2099`（均合入各自 main）
  - 已推送远端：lingua-ops `81bc0ab`、宝典 `fc51939`、LanguTV `96f2099`，三仓 main 与 origin/main 一致
  - 推送时 pre-push gitleaks 命中 `internal/config/config_test.go:18` 的测试假令牌（20 位十六进制串），未改写历史，改为新增 `.gitleaks.toml` 窄范围 allowlist（只放行该字符串，其余沿用默认规则）并在该行加 `gitleaks:allow` 注释，提交 `81bc0ab` 后扫描 18 个提交无命中
  - LanguTV 工作区仍有他人 34 个暂存文件（剧本库/A-007），本次只提交 `llm.ts`、`poolRemote.ts`；该仓仍在 `feat/A-007-pack-bpm-tags` 继续开发，勿整仓提交
  - 明确未做：严格「无租约即拒绝」开关（保留可见性兜底）

### [C-004] 治理台 P0 鉴权 + P1 上报租约校验
- 状态：待验收（0.2.7-auth-lease 已线上验证，已提交并合入 main）
- 上游：用户 → 下游：Trae
- 分支 / 工作区：lingua-ops `fix/C-004-console-auth-lease`（已合入 main）；宝典 `fix/C-004-lease-report`（已合入 main）
- 契约
  - 范围：
    1. **P0 鉴权**：`APP_ADDR` 默认改为 `127.0.0.1:8787`；监听非回环地址时强制 `APP_API_TOKEN` 非空且 ≥16 位，否则启动失败；管理令牌比较改常量时间
    2. **P1 租约**：dispatch 时把「项目 → 本次下发的线路集合」写入内存租约（TTL 15 分钟，上限 4096 条）；usage/failure 上报时校验 `keyId` 归属：租约有效则以租约为准，租约缺失/过期回落到项目可见性（沙箱 + allowlist）
    3. failure 上报的未知 `kind` 回到服务端分类；`cooldownMs` 上限截断 24h
    4. 宝典上报链路补齐 `leaseId`（candidate → RotationLine → usage/failure）
  - 边界：不做严格「无租约即拒绝」（保留老客户端可见性兜底）；不改明文 Key 下发方式；不处理 Provider.Enabled 失效等其它 P1/P2
  - 接口 / 数据口径：`leaseId` 仍为字符串，空值允许；403 错误码 `report_not_authorized`
  - 验收标准：见 TASKS.md C-004
- 交付物
  - 改动文件：`internal/config/config.go`、`internal/config/config_test.go`、`internal/pool/api.go`、`internal/pool/lease.go`、`internal/pool/authz_test.go`、`internal/pool/pool.go`、`internal/pool/pool_test.go`、`.env.example`、`docs/ONBOARDING.md`、`docs/HANDOFF-metrics-container.md`；宝典 `server/src/services/keyPool.ts`、`poolRemote.ts`、`llm.ts`
  - 证据：`go vet ./...` 通过；`go test ./... -count=1` 全 ok（新增 `TestLoadRequiresAdminTokenOnNonLoopback`、`TestLoadDefaultsToLoopback`、`TestAuthorizeReport`、`TestReportRejectsLineOutsideLease`、`TestFailureKindNormalizedAndCooldownClamped`）；宝典 `tsc --noEmit` EXIT=0
  - 线上证据（0.2.7-auth-lease，18:50 重启）：
    - `lsof` 仅 `127.0.0.1:8787`；用 `en0` 地址访问 `connection refused`
    - `APP_ADDR=0.0.0.0:8798` + 空令牌启动直接报 `config_invalid: APP_ADDR 监听非回环地址时必须设置 APP_API_TOKEN`
    - 真实 langutv 令牌：dispatch 18 条 → 排除 1 条后用租约上报 → 租约外 usage/failure 均 403，租约内 usage 200，无租约可见线路 usage 200（兼容兜底）
    - 宝典 `waiyu-api` 已重启，health ok（pid 57718）
- 备注（坑、待确认项）：
  - 线上 `.env` 已改 `APP_ADDR=127.0.0.1:8787`，重启后仅本机可访问；若需局域网访问，必须同时设置 ≥16 位 `APP_API_TOKEN`
  - LanguTV 已带 leaseId，无需改动；宝典改动未重启前仍走可见性兜底
  - 遗留：`TestSandboxFailureDoesNotCoolProduction` 的期望由 200 改为 403（沙箱看不到生产线路，明确拒绝）

### [C-003] 接入小米 MiMo + 打通 TTS dispatch + 消费方思考开关
- 状态：待验收（2026-12-12 真实 Key 验收：3 条免费 TTS 全部通过；付费 LLM 返回 402，已停用待充值）
- 上游：用户 → 下游：Trae（已完成）；消费方：waiyu-baodian / waiyu-dialogue-studio
- 分支 / 工作区：lingua-ops `feat/C-003-mimo-tts-c002`（提交 `b5a3ad7`，基于未合并的 C-002 分支，因 price.go 依赖 C-002）；宝典 `feat/C-003-mimo-thinking`（提交 `15cefb8`）；LanguTV `feat/LIB-01-skeleton-core` 工作区（该仓另有未提交改动，勿整仓提交）
- 契约
  - 范围：
    1. 池内追加厂商 `xiaomi-mimo`（OpenAI 兼容，`https://api.xiaomimimo.com/v1`），tab 顺序在七牛云之后；6 条线路：`mimo-v2.6-flash`(p41)、`mimo-v2.6-pro`(p42)、`mimo-v2.5-tts`(p43)、`mimo-v2.5-tts-voicedesign`(p44)、`mimo-v2.5-tts-voiceclone`(p45)、`mimo-v2-tts`(p46)
    2. `GET /api/pool/dispatch` 放行 `modality=tts`（此前只 llm/image），TTS 线路可交付给调用方
    3. MiMo TTS 探针改走 `/chat/completions` + `audio` 对象，解析 `choices[0].message.audio.data`（voiceclone 仅校验 Key）
    4. 价格表补录 MiMo Pro/Flash token 价与 4 条 0 元 TTS；`defaultPrices` 同步，线上 `prices.json` 已 PUT
    5. 宝典 `thinkingPatch` 与 LanguTV `postChat` 识别 `xiaomi-mimo`：interactive/long-output 下发 `thinking:{type:disabled}`，deep 下发 enabled
  - 边界：不做热路径代理；不改免费 TTS 的调用方链路（LanguTV 主配音依赖逐词时间戳，MiMo TTS 不返回，故不接）；不把厂商写进 `defaultProviders`（沿用七牛云的运行态追加方式）
  - 接口 / 数据口径：`modality` 合法值 llm/image/tts；MiMo TTS 请求体 `{model, messages:[{role:'assistant',content}], audio:{format:'wav',voice:'mimo_default'}}`
  - 验收标准：见 TASKS.md C-003
- 交付物
  - 改动文件：`internal/pool/api.go`、`internal/pool/probe.go`、`internal/pool/price.go`、`internal/pool/pool_test.go`；宝典 `server/src/services/llm.ts`；LanguTV `server/src/services/llm.ts`
  - 证据：
    - `gofmt -l` 本次改动无新增差异；`go vet ./internal/pool/` 通过；`go test ./internal/pool/ -count=1` ok（新增 `TestDispatchHTTPAllowsTTSModality`、`TestProbeMimoTTSReadsAudioPayload`）
    - 隔离 :8799（拷贝池数据 + dummy Key）：`modality=tts` 返回 9 条含 4 条 MiMo TTS；默认画像 20 条含 `mimo-v2.6-flash/pro`
    - 线上 :8787 已换 0.2.6-mimo（screen 会话 `lingua-ops`）：厂商顺序 `…qiniu, xiaomi-mimo`；真实 langutv 令牌 `modality=tts` 返回 8 条含 3 条 MiMo TTS，balanced 18 条不含 MiMo（LLM 已停用）；waiyu-api / languageTV / local-asr / edge-tts health ok
    - 模态隔离线上验证：对 LLM 线路 POST `/api/pool/failure`（模拟 quota 402）→ 该 LLM `exhausted`、同 Key 的 TTS 保持 `ready`；随后已 reset
    - 两消费方 `npx tsc --noEmit` 均 EXIT=0
    - 真实 Key 验收（0.2.5-mimo）：`mimo-v2.5-tts` 858ms / `-voicedesign` 812ms / `-voiceclone` 25ms 全绿；直连 mp3 合成 7–8KB 可解码；`mimo-v2-tts` 上游返回 400 Unsupported model，已停用；`mimo-v2.6-flash/pro` 返回 402 Insufficient account balance，已停用待充值
    - 探针修复：MiMo TTS 探针改用 mp3（wav 60KB+ 会撞 64KB 读取上限导致误报），并增加「截断但含 audio/data 键名」兜底；新增回归用例
    - 风险实测：LLM 的 402 属 quota，会按同 Key 桶把 4 条免费 TTS 一起冷却到次日；已停用 LLM 并 reset TTS。**已补模态隔离**：`rate`/`quota`/`transient` 只牵连同模态线路，`invalid`（凭证失效）仍整账号扩散；新增 `TestQuotaFailureIsolatedByModality` 覆盖 402/429/401 三种传播范围
- 备注（坑、待确认项）：
  - **待用户操作**：面板 → 小米 MiMo → 设置统一 Key，6 条线路才会参与调度；未填前 lines `keySource=none` 自动跳过
  - 免费 TTS 目前只有治理台可调度，LanguTV / 宝典均未走 `modality=tts`；宝典已有独立的 `mimoTts.ts`（读 `MIMO_API_KEY`），未接池
  - 线上治理台由 `screen -dmS lingua-ops` 托管；原始 `go run` 进程已停，勿再手动 `go run` 抢 8787
  - `APP_API_TOKEN` 当前为空，仅因监听回环才允许（C-004 起非回环会拒绝启动）

### [LT-R030-FELLBACK] dispatch 响应透出 fellBack
- 状态：已上线（2026-12-05 09:3x：r15 二进制重启 :8787，languageTV 已手动拉起，真实 dispatch 验证 fellBack 字段生效；待 review）
- 上游：用户 → 下游：WorkBuddy（已完成，客户端配套 F-008）
- 分支 / 工作区：治理台主工作区（未提交，待 review）
- 契约
  - 范围：`GET /api/pool/dispatch` 响应体新增 `fellBack: boolean`——`dispatch()` 内部早已算出该值并写进日志，但没进响应体，客户端无从判断手里的线路是否「非目标画像的回落」（vision 筛空 → 文本线路）。
  - 边界：不改画像规则、不改回落行为本身（仍回落到非思考文本线路）；不改 stoppedModels/leaseId/ttlMs/retryAfterMs 等既有字段；不改治理台前端展示（调用方是 languageTV）。
  - 接口 / 数据口径：`data.fellBack: boolean` 恒返回（不是 omitempty）；vision 命中视觉线路时为 false，vision 筛空回落时为 true。
  - 验收标准：`TestDispatchHTTPExposesFellBack` 断言两种取值；`go vet ./...`、`go test ./... -count=1`、`go build` 全绿。
- 交付物
  - 改动文件：`internal/pool/api.go`（响应体 + 注释）、`internal/pool/pool_test.go`（新增 HTTP 层测试）
  - 证据：`go vet ./...` 无输出；`go test ./... -count=1` 全 ok（`internal/pool` 1.754s）；`go build -o /tmp/lingua-ops-fellback ./cmd/lingua-ops` 成功（12M）。
- 备注（坑、待确认项）：
  - 改动只在二进制里生效，:8787 需重启才对客户端可见；重启会连带 managed 子进程，languageTV `autoStart=false` 需手动 `POST /api/services/languageTV/start`（沿用 r12 重启方案，见本文件 R-011 备注）。
  - 客户端有 30s dispatch 缓存，重启后客户端最快半分钟内拿到带 fellBack 的新响应。
  - 同模型双线路（zhipu glm-5.3-flash 两条）是另一个结构性问题，本次未动。

### [R-011] 模型池沙箱：写保护 / 调用方隔离 / 测试隔离
- 状态：待验收（代码与本地验证完成，待 review 后上线）
- 上游：用户 → 下游：WorkBuddy（已完成）
- 分支 / 工作区：治理台工作区（未提交，待 review）
- 契约
  - 范围：
    1. 四类资产 DELETE 改软删除，快照进 `data/pool/trash.json`，写前快照进 `data/pool/audit.jsonl`；新增回收站列表/恢复/永久删除与审计查询端点
    2. `POOL_READ_ONLY` / `APP_READ_ONLY` 冻结所有池写端点；调度与上报不受影响
    3. 项目级 `allowedLineIds` 白名单 + `sandbox` 标记，线路 `sandbox` 标记；dispatch 双向隔离，沙箱上报不挂生产冷却
  - 边界：不改额度扣减与资源包算法；不做用户级 RBAC（沿用单一 admin 令牌）；不改 languageTV
  - 接口：`GET /api/pool/trash`、`POST /api/pool/trash/{kind}/{id}/restore`、`DELETE /api/pool/trash/{kind}/{id}`、`GET /api/pool/audit?limit=`；`PATCH /api/pool/projects/{id}` 增 `sandbox` / `allowedLineIds`；`POST/PATCH /api/pool/lines` 增 `sandbox`
  - 验收标准：见 TASKS.md R-011
- 交付物
  - 改动文件：`internal/pool/sandbox.go`（新增）、`api.go`、`pool.go`、`scheduler.go`、`usage.go`、`pool_test.go`、`internal/config/config.go`、`AGENTS/TASKS.md`
  - 证据：`gofmt -d` 全库干净；`go vet ./...` 无告警；`go test ./... -count=1` 全 ok（新增 5 用例）；`go build -o /tmp/lingua-ops-r009` 成功；隔离 :8791 实测生产 dispatch 只出生产线、沙箱项目只出沙箱线、白名单生效、删除进回收站并可恢复、审计 4 条；:8792 实测只读 POST 403/pool_read_only
- 备注（坑、待确认项）：
  - 回收站是独立文件而非软删除字段，因此**无需状态迁移**，恢复保留原 ID 与封存令牌；永久删除才不可恢复
  - 历史上 `gofmt` 对若干旧行有差异，本次已顺手格式化到一致（纯排版）
  - 需要 Trae review 后用新二进制重启 :8787；线上数据目录会首次生成 trash.json / audit.jsonl

---

### [R-012] 模型池消耗分析（ECharts）
- 状态：待验收（代码与本地验证完成，待 review 后上线）
- 上游：用户 → 下游：WorkBuddy（已完成）
- 分支 / 工作区：治理台工作区（未提交，待 review）
- 契约
  - 范围：左侧「模型池」改二级菜单（线路与资源包 / 消耗分析），新增 `/pool/usage` 页，ECharts 渲染趋势、项目、用途、模型类型、能力档位、模型形态、成功率、延迟、项目×用途热力图；后端 stats 扩展聚合维度
  - 边界：不引入 echarts-for-react（直接实例化 + ResizeObserver）；ECharts 走 `echarts/core` 按需注册（仅 5 种图 + 5 个组件），页面 `React.lazy` 单独切包；不做导出与自定义看板；沙箱账单独列示不并入生产
  - 接口：`GET /api/pool/stats?days=7|14|30` 返回 `days` + `summary`
  - 验收标准：见 TASKS.md R-012
- 交付物
  - 改动文件：`web/src/pages/PoolUsage.tsx`（新增）、`web/src/App.tsx`、`web/src/api/types.ts`、`web/src/api/client.ts`、`web/src/styles/glass.css`、`web/package.json`、`internal/pool/usage.go`、`AGENTS/TASKS.md`
  - 证据：`npm run build` 通过（tsc + vite，654 modules）；产物体积 `index.js 402.74kB / gzip 124.54kB`、`PoolUsage.js 621.10kB / gzip 211.91kB`、`index.css 58.79kB`，`index.html` 只引主包、无 modulepreload；隔离实例 :8793 实测 `/assets/PoolUsage-*.js` 返回 200（621103 bytes），`/api/pool/stats` 200；无头 Chrome（CDP）从总览点「消耗分析」：`location.pathname` 为 `#/pool/usage`、11 个 canvas、9 张图全部绘制、生产/沙箱口径与 P95 数值正确、控制台 0 异常
- 备注（坑、待确认项）：ECharts 全量引入曾把 JS 从 ~0.4MB 推到 1.54MB，已改 `echarts/core` + `use([...])` 按需注册（Line/Bar/Pie/Gauge/Heatmap + Grid/Tooltip/Legend/Title/VisualMap + CanvasRenderer），并给 `/pool/usage` 加 `React.lazy`，主包回到 402.74kB、图表包只在进页面时下载；新增图表类型时记得同步在 `echarts.use` 里注册，否则会抛「Component xxx is used but not imported」。图表颜色在运行时从 CSS 变量读取，跟随明暗主题

---

### [R-009] 七牛云接入 + 500 万 tokens 共享包（耗尽停线）
- 状态：待验收（数据已上线；仅差平台 Key 一步）
- 上游：用户 → 下游：Trae（已完成）
- 分支 / 工作区：`feat/R-009-qiniu-quota-stop`（数据为运行时状态，不在 Git）
- 契约
  - 范围：
    1. 新增厂商 `qiniu`（七牛云，OpenAI 兼容，`https://api.qnaigc.com/v1`）
    2. 登记 10 条主力 LLM 线路（p30–p39）：deepseek-v4.1-flash / qwen3.8-flash-next / glm-5.3-flash / minimax-m2.5 / kimi-k3 / glm-5.4 / qwen4-max / deepseek-v4-pro / doubao-seed-2-1-pro / step-5
    3. 新增共享通用包 `*`：4,900,000 tokens（官方 500 万留 2% 安全余量），到期 2027-12-04
    4. 调度新增 `providerUniversalStopped`：只有通用包、没有显式包的平台，通用包耗尽/过期/停用后整平台停线
  - 边界：不做七牛云账户侧扣费控制；不改其它厂商已有显式包语义
  - 验收标准：见 TASKS.md R-009
- 交付物
  - 改动文件：`internal/pool/scheduler.go`、`internal/pool/scheduler_universal_test.go`（新增）
  - 证据：`go test ./internal/pool/ -run TestProviderUniversalPackStopsLines` 通过；`go test ./...` 全绿；线上 r11 已运行；`GET https://api.qnaigc.com/v1/models` 实测返回 95 个模型 / 91 个 available，10 条线路模型名全部在列表中
- 备注（待确认项）：
  - **平台统一 Key 尚未填写**：面板池管理 → 七牛云 → 填 API Key 后 10 条线路才参与调度（当前 `keyMasked` 为空，dispatch 自动跳过）
  - 额度安全：本地按 490 万停线；七牛云官方“资源包用完自动转按量”，建议账户保持 0 余额且不绑定支付方式/信用额度，作为第二道保险

---

### [LT-R005-LEASE] 配合 languageTV R-005：usage/failure 接收 leaseId
- 状态：待验收（代码 + 本地验证完成，待 review 后上线）
- 上游：WorkBuddy（代码已写并验证） → 下游：Trae
- 分支 / 工作区：治理台工作区（未提交，待 review）
- 契约
  - 范围：`usageRequest` / `failureRequest` 增加 `leaseId`；`UsageRecord.LeaseID` 随 usage 落 `data/pool/usage-<日>.jsonl`；新增 `TestUsageAndFailureAcceptLeaseID`
  - 边界：不改额度扣减、冷却分类、dispatch 返回结构（leaseId 早已在 dispatch 响应里）
  - 验收标准：见 TASKS.md LT-R005-LEASE
- 交付物
  - 改动文件：`internal/pool/api.go`、`internal/pool/usage.go`、`internal/pool/pool_test.go`、`AGENTS/TASKS.md`
  - 证据：`gofmt -d` 对本次改动无差异（仅历史行有差异，未改）；`go vet ./internal/pool/` 无告警；`go test ./internal/pool/ -run TestUsageAndFailureAcceptLeaseID -count=1` 通过；`go test ./... -count=1` 全 ok；`go build -o /tmp/lingua-ops-r005 ./cmd/lingua-ops` 成功；languageTV 侧 `npm run check:dispatch` 17/17 已验证调用方确实发送 `leaseId`
- 备注（坑、待确认项）：Go 1.27.4 已装至 `~/sdk/go/bin` 并写入 `~/.zshrc` PATH；非交互 shell 需用绝对路径。仍需 Trae review 后用新二进制重启 :8787，languageTV 的上报才会真正落账

---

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
