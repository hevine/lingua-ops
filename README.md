# LinguaOps · 外语学习宝典 服务治理台

一个独立部署的服务管理平台，把分散在不同终端任务里的后台服务、模型服务、语音识别服务收敛到同一块面板：
**运行时长、内存/CPU 占用、异常规则、日志、依赖拓扑、发布流水、项目目录** 都在一处可见可操作。

面向架构师与主设计者设计：单二进制、零第三方 Go 依赖、可离线运行、服务清单可版本化评审。

---

## 1. 架构

```
                    ┌─────────────────────────────────────────────┐
  browser  ──SSE──▶ │  internal/api      控制器：解析 / 校验 / 响应  │
                    ├─────────────────────────────────────────────┤
                    │  internal/core     业务层：启停、发布、拓扑   │
                    ├───────────────┬──────────────┬──────────────┤
                    │ store         │ collector    │ supervisor   │
                    │ 服务清单/指标 │ 采集+探活+规则│ 进程组启停    │
                    │ 事件/日志/发布 │ sysinfo iostat│ SIGTERM→KILL │
                    └───────────────┴──────────────┴──────────────┘
```

- **单进程单二进制**：`go build` 后前端产物通过 `//go:embed` 打进二进制，不需要额外部署静态站点。
- **实时通道**：采集器每 5s 广播一次 SSE `tick`，前端无需轮询；断线自动重连。
- **数据落地**：24h 高精度指标在内存环形缓冲，按分钟降采样写入 `data/metrics/<date>.jsonl`；事件 `events.jsonl` 追加写；发布记录 `releases.json` 原子替换。
- **零第三方依赖**：仅用 Go 标准库；宿主指标来自 cgroup / cAdvisor，本机开发时退回 macOS 自带 `iostat` / `vm_stat` / `sysctl`。

## 2. 快速开始

```bash
# 1) 准备 Go（本机没有系统 Go 时，自动下载到 .tools/，不污染系统）
make bootstrap          # 或手动: sh scripts/bootstrap.sh
. scripts/goenv.sh      # 让当前 shell 指向本地工具链

# 2) 构建（前端 + 单二进制）
make build              # 产物 bin/lingua-ops

# 3) 启动
cp .env.example .env    # 按需修改
make run                # 打开 http://127.0.0.1:8787
```

前端热更新时开两个终端：

```bash
make api                # 后端 :8787
make dev                # Vite :5173，/api 已代理到 8787
```

## 3. 纳管真实服务

> **要逐个对接真实服务，请直接用 [`docs/ONBOARDING.md`（服务接入单）](docs/ONBOARDING.md)**：含字段字典、可复制的 JSON 模板、自检命令、验收标准与排错手册；`config/onboarding/*.example.json` 是可直接 `curl -d @` 的模板，`scripts/onboarding-probe.py` 可在没有真实服务时空跑整条链路。像 Edge Neural TTS 这类「按需 spawn、用完即退」的一次性子进程如何接成常驻可观测服务，见[接入单第 11 节](docs/ONBOARDING.md)与 `services/edge-neural-tts.py`。

服务清单在 `config/registry.json`，每个条目就是一段可评审的 JSON。三种纳管方式：

| mode | 适用场景 | 平台能做什么 |
| --- | --- | --- |
| `managed` | 愿意由平台拉起进程 | 启动/停止/重启、捕获 stdout 日志、读真实 PID 指标、发布后自动重启 |
| `observed` | 进程由别的终端、IDE 或 pm2 管理 | 只读 PID 指标、HTTP 探活、tail 指定日志文件，不干预进程 |
| `demo` | 尚未接入或做方案演示 | 生成确定性模拟指标与日志，可完整走启停与发布流程（界面标注「演示」） |

**托管模式示例**（会真实 fork 进程，进程组独立，停止时连带子进程一起收掉）：

```json
{
  "id": "grammar-checker",
  "name": "语法批改模型",
  "kind": "model",
  "group": "模型推理",
  "mode": "managed",
  "cwd": "../../grammar-checker",
  "command": "python3 -m app.server --port 8203",
  "env": { "CUDA_VISIBLE_DEVICES": "1" },
  "port": 8203,
  "healthPath": "/healthz",
  "version": "v3.8.2",
  "dependsOn": [],
  "autoStart": true
}
```

**只观测模式示例**（不改动现有启动方式，只接管可观测性）：

```json
{
  "id": "asr-stream",
  "name": "流式识别引擎",
  "kind": "asr",
  "mode": "observed",
  "port": 8301,
  "healthPath": "/healthz",
  "logPath": "/var/log/lingua/asr-stream.log",
  "dependsOn": ["redis-cache", "minio-oss"]
}
```

`pid` 可省略：平台每轮从监听端口反查 PID，进程重启换号无需改清单；只填 `port` 也能登记（`port` / `pid` / `logPath` 三者给一个即可）。也可以直接在「服务清单 → 登记服务」里填表写入，平台会同步落盘 `registry.json`。

### 依赖关系

`dependsOn` 指向被调用的下游服务，平台据此推导：

- 拓扑图分层布局（L0 接入 → L4 数据中间件），箭头指向被调用方；
- 故障影响面（递归下游，判断单点风险）；
- 依赖不可用告警：下游 `stopped/crashed` 时向上游服务发 `warning`；
- 依赖成环校验：登记或手改 JSON 时直接拒绝启动。

## 4. 指标口径（重要）

采集层是可插拔的：`internal/metrics.Chain` 按 **cAdvisor → cgroup v2 → cgroup v1 → 本机命令** 的顺序探测，探测结果与置信度随每次 `tick` / `/api/overview` 一起下发（`sourceMeta`）。macOS provider 保留，用于本机开发与演示。

| 指标 | 来源（按优先级） | 说明 |
| --- | --- | --- |
| 实例 CPU | cAdvisor `cpu.usage.total` → cgroup v2 `cpu.stat.usage_usec` → v1 `cpuacct.usage` → macOS `iostat` | 累计 counter **两次差值** ÷ 墙钟时间 ÷ 可用核数；首次采样只建立基线，标记「预热中」，不写入 0 |
| 实例可用核数 | `cpu.max` quota/period → `cpuset.cpus.effective` → 宿主核数 | 容器 `--cpus=1` 时显示 1，而不是宿主 8 核；无配额时回落并标注 |
| 内存上限 | `memory.max` / `memory.limit_in_bytes` | `max` 或 v1 的大哨兵都识别为「无限制」，`memLimitBytes=0` |
| 内存已用 | cAdvisor `memory.usage` → `memory.current` / `memory.usage_in_bytes` → macOS `vm_stat` | 容器内是实例值，不是宿主全局值 |
| 磁盘 | `Statfs(APP_DATA_DIR)` | 数据目录所在挂载点，overlayfs 下同样成立 |
| 系统负载 | `vm.loadavg` / `/proc/loadavg` | 仅 `scope=host` 时展示；容器内是宿主负载，界面隐藏 |
| 服务 CPU / 内存 / 线程 | `/proc/<pid>`（procfs）→ macOS `ps` | CPU 仍是「100% == 1 核」；procfs 用 utime+stime 差值，`ps` 是进程生命周期均值；macOS `ps` 无线程列，线程数为未知（-1） |
| 服务内存占用率 | RSS ÷ cgroup limit | **分母不再是宿主物理内存**；无 limit 时不可用（`memPercent=-1`），`memory_pressure` 规则禁用 |
| 服务运行时长 | `/proc/<pid>/stat` + `/proc/uptime` → `ps etime` | 观测模式重启换 PID 后仍能取到 |
| 健康检查 | `http://<healthHost>:<port><healthPath>` | `healthHost` 默认 `127.0.0.1`，可填 Pod DNS 名 |
| demo 服务 | `internal/sim` | 按服务与日期确定生成的负载曲线，界面明确标注「演示」 |

**数据源元信息**：`sourceMeta = {kind, scope, confidence, stale, error, sampledAt}`。`kind` 为 `cadvisor|cgroup-v2|cgroup-v1|host|unavailable`，`confidence` 为 `measured|estimated|stale|none`。任何读取失败都会保留上一次成功值并把 `stale=true`，连续 3 个周期失败或显式指定源不可用时转为 `unavailable`，前端显示「指标不可用」而不是 0%。

**配置**：`APP_METRICS_SOURCE=cadvisor|cgroup|host` 可跳过自动探测（显式指定不会静默降级）；`APP_CADVISOR_URL` / `APP_CADVISOR_TIMEOUT` / `APP_CADVISOR_MATCH` / `APP_CGROUP_ROOT` 见 `.env.example`。`APP_CADVISOR_TIMEOUT` 必须小于采集间隔的一半，否则启动即报错。

demo 数据的两条硬约束，改代码时别破坏：

1. **按实例内存上限缩放**：19 个蓝图服务的基准内存总和远超单机预算，所以 `memScale` 会整体缩放到「有效内存上限」（有 cgroup limit 用 limit，否则宿主内存）的 ~32%。缩放系数烘进 `ProfileForScaled`（基准、方差、配额一起缩），不能在算完样本之后再乘 —— 样本对上一轮做自回归，事后乘会把历史值滚成复利曲线。
2. **配额按实例分布**：每个实例的配额由 `id` 哈希派生（基准的 1.28–1.78 倍），否则同类服务占用率完全相同，内存告警要么全响要么全不响。

回归用例在 `internal/collector/collector_test.go`（事故内存不越界、内存序列必须波动、`parseETime`）与 `internal/metrics/*_test.go`（counter 差值、v1 哨兵、cAdvisor JSON、降级链）。

每条运行时数据都带 `dataSource`（`process` / `procfs` / `cgroup` / `cadvisor` / `probe` / `sim` / `unavailable`），前端据此显示数据来源，不会把探测失败或模拟值当作生产指标。

## 5. 异常规则

采集器每轮评估，命中即生成告警并通过 SSE 推送到界面：

| 规则 | 触发条件 | 级别 |
| --- | --- | --- |
| 进程异常退出 | 托管进程非预期结束 | critical |
| 健康检查失败 | 探针超时或返回 ≥400 | critical |
| CPU 持续高位 | 连续 2 次采样 ≥ 85% | warning |
| 内存接近上限 | 配额占用 ≥ 88% | warning |
| 依赖服务不可用 | `dependsOn` 中存在 stopped/crashed | warning |
| 异常重启偏高 | 累计异常退出 ≥ 3 次 | warning |

## 6. 发布流水

「发布流水 → 发起发布」会创建一条真实的发布状态机：

`构建镜像 → 单元测试 → 灰度 10% → 全量发布 → 健康校验`

每个阶段的状态、耗时、产物摘要都会持久化并实时推送；成功后写回服务版本，**托管模式会真实重启进程**；
失败或人工选择回滚时，版本号回退到 `prevVersion` 并记录一条回滚步骤。

阶段耗时被压缩到秒级，便于演示与联调；接真实 CI 时可把 `internal/core/release.go` 的 `runPipeline`
换成调用流水线 API（结构已按"步骤 + 状态 + 耗时"抽象好）。

## 6.1 一键上线（远程部署到阿里云 ECS）

「发布流水」是沙箱内的交付状态机演示；「一键上线」是**真实远程部署**，两者互不干扰。前者继续用 `internal/core/release.go` 的模拟流水线，后者走独立的 `internal/deploy` 执行器与 `/api/deploy/*` 端点，但共用同一套 SSE 通道、事件审计和状态抽象。

### 配置

```bash
cp config/deploy-targets.example.json config/deploy-targets.json
# 填写 host / appDir / repoUrl / sources；私钥路径写进 .env，不写进 JSON
```

```dotenv
APP_DEPLOY_TARGETS=./config/deploy-targets.json
APP_DEPLOY_SSH_KEY=/Users/you/.ssh/aliyun-hk.pem   # 必须 chmod 600
APP_DEPLOY_TIMEOUT=10m
APP_DEPLOY_DRY_RUN=true                            # 首次接入口先演练
```

目标清单在 `config/deploy-targets.json`，可纳入 Git 评审；**密钥内容永不入库、也不下发前端**，只有路径经 `ValidateTarget` 校验后进入命令。

### 四件套与阶段

每个目标可独立勾选 `code / sdk / data / env`（请求留空则继承目标默认配置）。执行器按此顺序推进，每一步的状态、真实命令输出和耗时都会持久化到 `data/deploy-jobs.json` 并经 SSE 推送：

| 阶段 | 做什么 | 固化的坑位 |
|---|---|---|
| preflight | SSH 连通、私钥权限、Node ≥ 24、磁盘 | 私钥权限过宽直接拒绝 |
| sdk | rsync 三个 SDK → 远端 `npm ci && npm run build` | 校验 `dist/*.cjs` 存在（dist 不入库） |
| code | `git clone/pull`，无 repoUrl 时 rsync + `git init` | 排除 node_modules / .data / dist |
| env | scp `.env` → `chmod 600` | 不回显任何配置内容 |
| data | `sqlite3 .backup` → rsync 数据目录 → scp 快照 | 不直接拷 app.db（WAL 未落盘）；chown 给 appUser |
| bootstrap | 全量调 `bootstrap-aliyun-hk.sh`，只代码调 `deploy.sh` | 复用仓库脚本，不复制一份逻辑 |
| verify | `curl /api/ready` | 失败即终止并保留前序输出 |

执行器只调系统 `ssh`/`scp`/`rsync`/`sqlite3`，**零第三方 Go 依赖**；所有目标字段经正则白名单校验后才进入 `exec.Command` 参数数组，不经 shell 拼接。同一目标同时只允许一个进行中的任务。

### 端点

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/deploy/targets` | 目标列表 + 当前是否演练模式 |
| GET | `/api/deploy/jobs?limit=40` | 上线记录（含活跃数） |
| GET | `/api/deploy/jobs/{id}` | 单条记录详情 |
| POST | `/api/deploy/run` | `{targetId, scope, version?, author?, note?}`，202 返回排队中的任务 |

界面入口：侧栏「一键上线」。首次上线全选四件套，日常更新只勾「代码」；改配置后先开 `APP_DEPLOY_DRY_RUN=true` 演练一次，确认命令序列再关掉。完整部署前置条件与服务器设置见 `../waiyu-baodian/docs/阿里云香港ECS全量部署教学.md`。

## 7. 日志

- 托管服务：stdout/stderr 被捕获到 `data/logs/<service>/<date>.log`；
- 观测服务：读取 `logPath` 指向的文件（按日期过滤，最多读尾部 2MB）；
- 演示服务：`internal/sim` 按（服务, 日期）确定性生成，随当天时间推进而增长。

日志中心支持按日期、级别、关键字检索，界面会显示当前来源（日志文件 / 平台捕获 / 演示流）。

## 8. 数据目录

```
data/
├── metrics/2026-11-22.jsonl   # 每分钟降采样，按日期分片
├── logs/<service>/2026-11-22.log
├── events.jsonl               # 追加写的事件审计
├── releases.json              # 发布记录（原子替换）
└── ...
```

超期日志由 `APP_LOG_RETENTION_DAYS` 在启动时清理。`data/` 已在 `.gitignore` 中。

## 9. API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/overview` | 汇总：计数、实例资源与采集源元信息、告警、事件 |
| GET | `/api/services` | 服务清单 + 实时运行时 |
| GET | `/api/services/{id}/detail` | 详情：指标、告警、事件、发布、日志预览、影响面 |
| POST | `/api/services/{id}/start` \| `stop` \| `restart` | 生命周期操作 |
| GET | `/api/services/{id}/metrics?window=1h` | 降采样时间序列 |
| GET | `/api/services/{id}/logs?date=&level=&q=` | 日志检索 |
| GET | `/api/graph` | 拓扑节点与边 |
| GET | `/api/releases` · POST `/api/releases` · POST `/api/releases/{id}/rollback` | 发布流水 |
| GET | `/api/events` · `/api/alerts` | 审计与告警 |
| GET | `/api/stream` | SSE：`tick` / `event` / `service` / `release` |
| GET | `/api/health` · `/api/ready` | 健康与就绪探针 |

统一响应信封：`{"data": ...}` 或 `{"error": {"code","message"}}`，服务端错误只返回规范化文案，
详细堆栈与请求 ID 只落服务端结构化日志。

## 10. 安全与加固

- 令牌走 `Authorization: Bearer`，SSE 走查询参数；令牌只存 `sessionStorage`，关闭标签页即失效；
- 全局令牌桶限流、CORS 显式来源（生产拒绝 `*`）、安全响应头、请求体 1MB 上限；
- 所有输入在边界校验，依赖成环、未知依赖、端口/目录缺失都会在写入前拒绝；
- 优雅停机：先停 HTTP，再逐个 SIGTERM 托管进程，超时才 SIGKILL；
- `APP_READ_ONLY=true` 可把平台降级为纯看板。

## 11. 已知边界

- 采集层按 cAdvisor → cgroup v2 → cgroup v1 → 本机命令自动探测；macOS provider 只是其中一档，裸 Linux 无 cgroup 时才会退回 `ps`/`iostat` 那套命令；
- 服务级指标依赖 PID namespace：跨容器/跨 Pod 时 `lsof` 与 `/proc` 对不上，需给服务配置 `container` 或 `APP_CADVISOR_MATCH`，由 cAdvisor 按容器聚合；cgroup 源目前只提供实例级指标，服务级默认走 procfs；
- 告警只做面板展示与事件流，尚未接入外部通知（钉钉/企微/邮件）——如需可在 `core.recordEvent` 处加分发；
- 发布流水当前是内置状态机，未对接真实 CI 系统；
- 容器内 `managed` 服务的启停仍由本进程 fork，接入 K8s 后应改由编排器托管（第二阶段的只读/委派模式）；
- 数据源切换前的历史样本没有 `source` 字段（读取时视为 `host`），不做单位换算，避免破坏既有曲线；
- 初始 `registry.json` 是"外语学习宝典"的架构蓝图，路径与仓库地址为占位，接入真实服务时请替换。

## 12. 界面与 UI Kit

前端接入独立组件库 [`@waiyubaodian/ui-kit` v0.2.0](../../2026-11-22-14-24-29/ui-kit-sdk/INTEGRATION.md)，
统一实现 iOS 27 流光玻璃（liquid glass）视觉：**极光背景 → 渐变玻璃层 → 镜面描边 → 指针跟随高光**。

**安装与构建**：`web/package.json` 用 `file:../../../2026-11-22-14-24-29/ui-kit-sdk` 软链安装，
源码唯一，SDK 改完在 `web/` 重跑 `npm run build` 即可生效。`vite.config.ts` 锁了单一 React 实例
（`resolve.dedupe` + `alias` + `optimizeDeps.exclude`），`tsconfig.json` 用 `paths` 把 `react` 的类型
解析锁到宿主 React 19，避免与 SDK 的 `@types/react@18` 混用报 `ReactNode` 不兼容。

**样式分层**：`main.tsx` 先引 `styles.css`（SDK 令牌 + 组件），再引 `styles/glass.css`（业务）。
业务 CSS **不再定义任何同名颜色变量**，只保留字体/圆角/缓动等私有变量，并把旧别名映射到 SDK 令牌
（`--glass-hi → var(--glass-strong)`、`--ink-2 → color-mix(var(--ink) 66%)` 等）。
CSS 变量在使用时才展开，所以换主题/明暗时面板、抽屉、表格、按钮一起变，无需维护第二套深色 CSS。

**主题两根轴**：

| 属性 | 含义 | 取值 / API |
| --- | --- | --- |
| `data-theme` | 强调色 | blue / indigo / purple / pink / teal / green / orange / graphite · `applyTheme` `resolveTheme` `saveTheme` |
| `data-mode` | 明暗 | light / dark · `applyMode` `resolveMode` |

顶栏按钮切明暗，设置页可选 8 套色系并有组件预览面板。旧版 `localStorage['lingua.theme']`（明暗）
在启动时一次性迁移到 `wb-mode`。`web/index.html` 里另有一段首屏引导脚本，在 module JS 执行前
就按 `wb-mode` / `wb-theme`（兼容旧 `lingua.theme`）写好两根轴，避免深色模式首帧闪白；
入口不再写 `data-theme="light"` 这种 v0.1 的旧语义。

**组件映射**（宿主保留原组件名，实现改为组件库的薄适配层，页面零改动）：

| 宿主 | UI Kit |
| --- | --- |
| `Panel` `SectionHead` | `GlassPanel` `SectionHeader`（含 `useGlare` 指针高光） |
| `Drawer` `Modal` `Toasts` | `Drawer` `Modal` `ToastHost`（ESC 关闭 + 滚动锁定） |
| `Sparkline` `Ring` | `Sparkline` `Ring`（`AreaChart` 绑定后端结构，留在宿主） |
| `KindChip` `ModeBadge` | `Badge` |
| 表单 `<input>` `<select>` | `Field` `Select`（登记服务 / 发起发布 / 日志筛选 / 访问控制） |
| `.btn` 主操作 | `Button`（含 loading、图标、四种 variant） |
| 抽屉 tab / 时间窗 | `Tabs` |
| 服务表内存条 | `Meter`（按阈值自动变色） |
| 总览 KPI 卡 | `StatCard` |
| 空态 / 悬浮说明 | `EmptyState` `Tooltip` |

> v0.2.0 为本次接入在组件库里新增了上表中的控制台通用组件、暗色令牌层
> （`--control-*`）与 `applyMode/resolveMode` 主题 API。完整 API 与迁移细节见
> SDK 的 `INTEGRATION.md` 第 12–13 节。
