# 交接：把 lingua-ops 采集层从 macOS 宿主命令迁移到 cgroup / cAdvisor

> **用途**：这份文档是给一个全新任务用的开工包。新任务不需要重新调研代码库，按本文第 2、5、7、10 节执行即可。
> **交接基线**：2026-11-24 09:30（GMT+8），仓库 HEAD `2e72187`，Go 1.22、标准库 only、零第三方 Go 依赖。
> **触发原因**：平台当前用 `ps` / `iostat` / `vm_stat` / `df` / `sysctl` 采集宿主与进程指标，上云或容器化后这些值反映的是**宿主机**而非**容器/实例**，且部分命令在容器里根本不存在，会导致指标失真甚至整块面板归零。

---

## 0. TL;DR

| 项 | 结论 |
| --- | --- |
| 要改什么 | `internal/sysinfo`（宿主指标）+ `internal/collector`（进程指标、PID 解析、内存口径）+ `internal/domain`（契约）+ `config` + 前端展示 |
| 推荐做法 | 引入 `metrics.Provider` 接口，按「cAdvisor → cgroup v2 → cgroup v1 → 本机 macOS 命令」自动探测与降级；保留 macOS provider 以便本机继续开发 |
| 必须顺手修 | `cpuPercent` 把 `fields[8]` 当 idle，导致本机 CPU 恒显示 100%；`ps` 被限制时服务内存全 0 B |
| 最容易踩的坑 | ① CPU 从「进程平均百分比」变成「累计 counter」，必须做差值换算；② `MemPercent` 分母要从「宿主物理内存」换成「cgroup limit」；③ demo 的 `memScale` 缓存依赖 `MemTotalBytes`，中途变化会让历史曲线断崖 |
| 绝对不要 | 不要引第三方 Go 依赖、不要删 macOS provider、不要静默兜底成 `100%` / `0`、不要覆盖工作区里并行任务的未提交改动 |

---

## 1. 任务目标与范围

### 目标

让服务治理台在**本机 macOS / Linux 裸机 / Docker / Kubernetes** 四种环境下，都能给出语义正确、口径明确、可追溯来源的资源指标；当某数据源不可用时明确标注降级，而不是给出看似正常实则错误的数字。

### 范围内

- 宿主/容器级指标：CPU、内存、磁盘、负载、可用核数、主机标识
- 服务级指标：CPU、内存 RSS、线程数、运行时长、内存占用率
- 数据源标识、置信度、口径文案、告警阈值分母
- 配置项、`.env.example`、`README.md` 第 4/11 节、回归测试

### 范围外（本次不做）

- 不改 `managed` / `observed` / `demo` 三种纳管模式的状态机
- 不改发布流水、日志读取、依赖拓扑、UI Kit 视觉
- 不接 Prometheus / Grafana / 外部告警通道
- 不做多副本聚合（当前一个服务 ID 对应一个容器/进程）

---

## 2. 现状架构（读到这一节即可动手）

### 2.1 数据流

```
cmd/lingua-ops/main.go
  └─ collector.New(st, hub, sup, cfg.MetricsInterval)      // 采集器内部自建 sysinfo.Sampler
       ├─ go c.sys.Run(ctx, interval)                       // 后台刷新宿主快照（iostat 需 1s 窗口）
       ├─ backfill()                                        // demo 服务回填 1h 历史
       └─ tick()  每 5s
            ├─ resources()  -> sysinfo.Sampler.Collect() -> domain.Resources
            ├─ realPids     -> supervisor.Running(managed) / resolveObserved(lsof 反查)
            ├─ readPsBatch  -> 一次 ps 批量取 pcpu/rss/thcount/etime
            ├─ gather()     -> 每个服务一个 domain.Runtime + AppendSample
            ├─ evaluate()   -> 告警规则
            ├─ lastTick     -> SSE "tick" 事件广播
            └─ store        -> 内存 ring(17280) + 每 60s 降采样写 data/metrics/<date>.jsonl
```

前端 `web/src/hooks/useLive.tsx` 初载 `Promise.all([overview, services, events])`，之后靠单条 `EventSource` 消费 `tick`；`web/src/pages/Overview.tsx` 直接消费 `Resources` 字段。

### 2.2 文件地图（精确到函数）

| 文件 | 关键符号 | 现状职责 |
| --- | --- | --- |
| `internal/sysinfo/sysinfo.go` | `Snapshot`、`Sampler.Run/Collect/refresh`、`memory()`、`cpuPercent()`、`load1()`、`diskUsed()` | **全部是 macOS 命令**：`sysctl -n hw.memsize`、`vm_stat`、`iostat -c 2`、`sysctl -n vm.loadavg`、`df -k /`；`CPUCores = runtime.NumCPU()` |
| `internal/collector/collector.go` | `Collector.sys`、`resources()`、`demoMemScale()`、`backfill()`、`tick()`、`gather()`、`readPsBatch()`、`parseETime()`、`pidOnPort()`、`resolveObserved()`、`execCommand()` | 宿主快照注入 `domain.Resources`；进程指标靠一次 `ps -o pid=,pcpu=,rss=,thcount=,etime= -p <pids>`；`lsof -nP -iTCP:<port> -sTCP:LISTEN -t` 反查 PID；`supervisor.Alive(pid)` 用 `syscall.Kill(pid,0)` |
| `internal/domain/domain.go` | `Resources`、`Runtime`、`MetricSample`、`Service` | `Resources` 只有 6 个标量，**没有任何数据源/口径/limit 字段**；`Runtime.DataSource` 注释为 `process \| probe \| sim` |
| `internal/config/config.go` | `Config`、`Load()` | 所有环境变量集中校验、快速失败；目前**无任何采集源相关配置** |
| `internal/sim/sim.go` | `ProfileForScaled()`、`NextSample()`、`Health()` | demo 数据；`memScale` 把蓝图内存缩放到宿主内存的 ~32% |
| `internal/store/telemetry.go` | `ring`、`AppendSample()`、`Samples()`、`LatestSample()` | 24h 环形缓冲 + 按日 JSONL；`MetricSample` 无 source 字段 |
| `internal/api/api.go` | `metrics()`、`downsample()`、`parseWindow()` | `GET /api/services/{id}/metrics?window=1h&points=180` |
| `internal/core/manager.go` | `Overview()` | `Host = os.Hostname()`；`Resources` 直接透传 `tick.Resources` |
| `web/src/pages/Overview.tsx` | 第 54–137 行 | 硬编码口径：「整机 CPU」「服务内存…占宿主机」、`svcCpuShare = svcCpu / res.cpuCores`、系统负载圆环 = `load1 / cpuCores` |
| `web/src/api/types.ts` | 第 133–160 行 | `Resources` / `Overview` 类型契约 |
| `README.md` | 第 109–127 行（指标口径）、第 202–207 行（已知边界） | 明确写着「宿主指标绑定 macOS；移植 Linux 只需替换 `internal/sysinfo`」 |
| `internal/collector/collector_test.go` | 3 个用例 | 事故内存不越界、内存序列必须波动、`parseETime` |

### 2.3 当前四种服务的登记方式

`config/registry.json` 现有 4 个真实服务，全部依赖本机绝对路径或本机端口：

| id | mode | port | healthPath | cwd / 依赖 |
| --- | --- | --- | --- | --- |
| `lingua-ops` | observed | 8787 | `/api/health` | 平台自举，`repoUrl` 为本机绝对路径 |
| `waiyu-api` | managed | 4399 | `/api/health` | `/Users/zhua/workSpace/projects/waiyu-baodian` |
| `local-asr` | observed | 8108 | `/health` | — |
| `edge-tts` | managed | 8109 | `/health` | `/Users/zhua/.../lingua-ops/services/edge-neural-tts.py` + `.voice-venv` |

**容器化后这些 `cwd` / `logPath` / `repoUrl` 都会失效**，健康探针硬编码 `http://127.0.0.1:<port>` 也无法跨 Pod。这属于同一批次问题，建议纳入范围（至少让 `healthHost` 可配置）。

---

## 3. 为什么会失真（逐项对照）

| 指标 | 现在怎么取 | 容器/云上会发生什么 | 正确口径 |
| --- | --- | --- | --- |
| 整机 CPU | `iostat -c 2` 取 `100 - idle` | 看到的是**宿主整机**，且容器通常没有 `iostat`；兜底走 `load1/cores*100` 并 **clamp 到 100** | `cpu.stat.usage_usec` 两次差值 / 墙钟时间 / 可用核数；或 cAdvisor `cpu.usage.total` 差值 |
| 可用核数 | `runtime.NumCPU()` | 返回宿主核数（如 96），而容器 `--cpus=1` | `cpu.max` 的 `quota/period`，或 `cpuset.cpus.effective` 计数；无限制时回落宿主值并标注 |
| 内存总量 | `sysctl -n hw.memsize` | 宿主物理内存（如 8 GB），而容器 `--memory=512m` | `memory.max` / `memory.limit_in_bytes`；值为 `max` 或极大哨兵时标注「无限制」 |
| 内存已用 | `vm_stat` 扣 free/inactive/... | 宿主全局，与容器无关；macOS 命令在 Linux 容器里不存在 | `memory.current` / `memory.usage_in_bytes`，或 cAdvisor `memory.usage` |
| 磁盘 | `df -k /` | overlayfs / 宿主根，不是数据卷 | `statfs(APP_DATA_DIR)`，按数据目录所在挂载点 |
| 系统负载 | `sysctl -n vm.loadavg` → `/proc/loadavg` | 宿主全局，容器里无意义 | 隐藏，或改标「宿主负载（容器内不可信）」；可换成 CPU 配额使用率 |
| 服务 CPU | `ps -o pcpu` | 100% = 1 核的**进程生命周期平均**；跨 PID namespace / 无 `ps` 时取不到 | `/proc/<pid>/stat` utime+stime 差值，或 cAdvisor 按容器聚合 |
| 服务内存 | `ps -o rss` × 1024 | 同上；取不到时 `gather()` 写 0 | `/proc/<pid>/status` VmRSS，或 `memory.current`（单进程容器） |
| `MemPercent` | `RSS / Res.MemTotalBytes * 100` | 分母是宿主物理内存 → 永远接近 0，告警 `≥88%` 永不触发 | `usage / cgroup memory limit * 100` |
| 线程数 | `ps -o thcount` | 同上 | `/proc/<pid>/status` Threads |
| 运行时长 | `ps etime` → `parseETime` | 同上 | `/proc/<pid>/stat` starttime + `/proc/uptime` |
| PID 解析 | `lsof -iTCP:<port> -t` | 容器里通常没有 `lsof`；即使有也只看到本 PID namespace | 由编排器注入容器 ID / 标签映射，或直接用 cAdvisor 容器名 |
| 健康检查 | `http://127.0.0.1:<port><healthPath>` | 跨 Pod / sidecar 场景不成立 | 服务级 `healthHost`（支持 DNS 名、env 模板） |
| 主机标识 | `os.Hostname()` | 变成 Pod 名，语义从「机器」变「实例」 | 显式区分 `scope=host` / `scope=container` |

### 实测证据（交接时 `:8787` 正在运行）

```json
// GET /api/overview -> data.resources
{"cpuPercent":100,"load1":16.41,"memUsedBytes":7376912384,
 "memTotalBytes":8589934592,"diskUsedPercent":69.5,"cpuCores":8}
// data.serviceCpu = 0, data.serviceMem = 0
```

```text
lingua-ops  cpu=0 memBytes=0 dataSource=process lastError=进程指标不可读（ps 受限或属主不同）
waiyu-api   cpu=0 memBytes=0 dataSource=probe   lastError=进程指标不可读（PID 未解析，仅端口探活）
local-asr   cpu=0 memBytes=0 dataSource=process lastError=进程指标不可读（ps 受限或属主不同）
edge-tts    cpu=0 memBytes=0 dataSource=process lastError=进程指标不可读（ps 受限或属主不同）
```

也就是说：**即使在 macOS 本机**，`ps` 被环境限制时服务级指标就已经全 0 了；上云只会更糟。这三条 `lastError` 分支（`collector.go` 第 355–395 行）是现有的降级逻辑，改造时要保留「健康探活通过就不判 stopped」这个语义，但要把「不可读」改成真正去读 cgroup/cAdvisor。

---

## 4. 已确认缺陷（不是需求，但必须顺手修）

1. **`cpuPercent` 列解析错误**（`internal/sysinfo/sysinfo.go:135-164`）
   代码把 `iostat` 输出的 `fields[8]` 当 idle。本机有 disk0/disk4/disk5 三块盘，列向右偏移，`fields[8]` 实际是磁盘 MB/s 的 `0.00`，于是 `100 - 0 = 100`，CPU 恒显示 100%。真实值约 32%（`iostat -c 2` 第二行 `us 17 sy 15 id 68`）。
   **修法**：先按表头 `us sy id` 定位列偏移，或只解析 `cpu` 段；不要硬编码下标。同时给 `Snapshot` 增加来源标记，兜底 loadavg 值不要静默钳到 100。
2. **`Snapshot.Stale` 字段已定义但从未使用**（`sysinfo.go:26`）
   采样失败时仍返回旧快照且无任何标记。改造后应真正置位并透传到前端。
3. **兜底值无标注**：`cpuPercent` 失败 → `load/cores*100`；`memory()` 失败 → `used=0`；`diskUsed()` 失败 → `0`。这些「看起来正常的 0」比报错更危险。
4. **告警文案与分母不一致**：`collector.go:574-587` 的 `memory_pressure` 写「内存配额」，实际分母是宿主物理内存。改成 cgroup limit 后文案才名副其实。

---

## 5. 目标架构

### 5.1 引入 Provider 抽象（建议新增 `internal/metrics/` 包）

```go
// 宿主/容器级：返回统一口径 + 来源元信息
type HostProvider interface {
    Name() string                                  // cadvisor | cgroup-v2 | cgroup-v1 | host-macos
    Sample(ctx context.Context) (domain.Resources, domain.SourceMeta, error)
}

// 服务级：按服务定义取进程/容器指标
type ServiceProvider interface {
    Name() string
    Sample(ctx context.Context, svc domain.Service) (domain.ProcessMetrics, error)
}

// 探测链：显式选择 > 自动探测 > 明确 unavailable（不再伪造数字）
func Chain(cfg config.Config) (HostProvider, ServiceProvider)
```

`internal/sysinfo` 保留，改造成 `host-macos` provider 的实现（修掉第 4 节的 bug），**不要删除**——本机开发和演示还要用。

### 5.2 数据源优先级

| 优先级 | 源 | 触发条件 | 备注 |
| --- | --- | --- | --- |
| 1 | cAdvisor | `APP_CADVISOR_URL` 已配置且探活通过 | 适合 K8s DaemonSet，一次拿全容器指标 |
| 2 | cgroup v2 | `/sys/fs/cgroup/cgroup.controllers` 存在 | 统一层级，读 `memory.*` / `cpu.*` |
| 3 | cgroup v1 | `/sys/fs/cgroup/memory/` 与 `/sys/fs/cgroup/cpu/` 存在 | 老内核 / 部分 Docker |
| 4 | 本机命令 | macOS 或裸 Linux，无上述条件 | 现有 `sysinfo` + `/proc` |
| 5 | unavailable | 全部失败 | **返回 0 + `Confidence=none` + 明确 error，前端显示「指标不可用」** |

### 5.3 各源的读取要点（标准库即可）

**cgroup v2**
- 内存：`/sys/fs/cgroup/memory.current`、`memory.max`（`max` 表示无限制）、`memory.stat`、`memory.events`
- CPU：`/sys/fs/cgroup/cpu.stat` 的 `usage_usec` / `nr_throttled` / `throttled_usec`；`/sys/fs/cgroup/cpu.max` 的 `quota period`
- 核数：`quota/period`，或 `cpuset.cpus.effective` 计数
- **CPU% 必须用两次采样的差值**：`Δusage_usec / Δwall_usec / allowedCores × 100`。进程内保留上一次 counter；首次采样返回「预热中」而不是 0。

**cgroup v1**
- `/sys/fs/cgroup/memory/memory.usage_in_bytes`、`memory.limit_in_bytes`（无限制时是 `~9.22e18` 哨兵，必须识别）
- `/sys/fs/cgroup/cpu/cpuacct.usage`（纳秒累计）、`cpu.cfs_quota_us` / `cpu.cfs_period_us`

**cAdvisor（JSON API，零依赖）**
- `GET http://<cadvisor>:8080/api/v1.3/subcontainers/`，`stats[]` 里取 `timestamp`、`cpu.usage.total`（ns 累计）、`memory.usage`（bytes）、`memory.working_set`
- 需要把服务 ID 映射到容器：建议 `Service` 新增 `container` / `containerLabel` 字段，或 `APP_CADVISOR_MATCH` 规则
- 拉取走 `net/http` + `encoding/json`，超时 ≤ `APP_METRICS_INTERVAL` 的一半；失败缓存上一次成功值并置 `Stale=true`，**不要**每次 tick 都阻塞

**进程级 `/proc`（裸 Linux 或单进程容器）**
- `/proc/<pid>/stat`：utime/stime（差值换算 CPU）、starttime
- `/proc/<pid>/status`：VmRSS、Threads
- `/proc/uptime`：配合 starttime 求运行时长
- 注意 PID namespace：平台登记的 `pid` / `lsof` 结果在跨 namespace 时无效，优先用 cAdvisor 按容器聚合

### 5.4 磁盘与主机标识

- `diskUsed("/")` → `syscall.Statfs(filepath.Clean(cfg.DataDir), &st)`，macOS / Linux 字段类型不同，抽到 `statfs_darwin.go` / `statfs_linux.go`（build tag）
- `os.Hostname()` 保留，但 `SourceMeta.Scope` 要标 `host` / `container` / `pod`，前端 `Overview.tsx` 的 chip 相应显示

---

## 6. 数据契约变更（前后端必须同步）

### 6.1 `domain.Resources`（建议新增字段，旧字段全部保留以保证兼容）

```go
type Resources struct {
    CPUPercent      float64 `json:"cpuPercent"`
    Load1           float64 `json:"load1"`
    MemUsedBytes    int64   `json:"memUsedBytes"`
    MemTotalBytes   int64   `json:"memTotalBytes"`   // 语义改为「实例可用上限」
    DiskUsedPercent float64 `json:"diskUsedPercent"`
    CPUCores        int     `json:"cpuCores"`        // 语义改为「实例可用核数」
    // 新增
    MemLimitBytes   int64   `json:"memLimitBytes,omitempty"`  // 无限制时为 0
    CPUQuotaCores   float64 `json:"cpuQuotaCores,omitempty"`
    Scope           string  `json:"scope"`                    // host | container | pod
}

type SourceMeta struct {
    Kind       string    `json:"kind"`        // cadvisor | cgroup-v2 | cgroup-v1 | host | unavailable
    Scope      string    `json:"scope"`
    Confidence string    `json:"confidence"`  // measured | estimated | stale | none
    Stale      bool      `json:"stale"`
    Error      string    `json:"error,omitempty"`
    SampledAt  time.Time `json:"sampledAt"`
}
```

`Tick` / `Overview` 都带一份 `SourceMeta`，SSE 的 `tick` 事件结构同步扩展（前端 `useLive.tsx` 用 `unwrap<T>()` 解 `{type,data}` 信封，新增字段不会破坏它）。

### 6.2 `Runtime.DataSource` 取值扩展

`process | probe | sim` → 增加 `cgroup | cadvisor | procfs | unavailable`。
`collector.go` 第 355–395 行的三段降级逻辑保留，但 `LastError` 文案要改成真实原因；`dataSource=probe` 时也要明确「仅探活、无资源指标」。

### 6.3 告警阈值

| 规则 | 现在 | 改后 |
| --- | --- | --- |
| `cpu_saturation` | 连续 2 次 `rt.CPU ≥ 85` | 保持，但要注明是「占实例可用 CPU 的百分比」，且 cgroup 源需加 `nr_throttled` 观察 |
| `memory_pressure` | `rt.MemPercent ≥ 88`，分母宿主内存 | 分母改为 `MemLimitBytes`；无 limit 时**禁用该规则**并标注，不要用宿主内存冒充配额 |

### 6.4 前端（`web/src/pages/Overview.tsx` 第 54–137 行）

- 「整机 CPU」→ 按 `Scope` 显示「实例 CPU」/「宿主 CPU」
- 「服务内存…占宿主机」→ 「占实例配额」，分母用 `memLimitBytes`
- `svcCpuShare = svcCpu / res.cpuCores` 的 `cores` 必须是**实例可用核数**，不是宿主核数
- 「系统负载」圆环在 `Scope != host` 时隐藏或标注不可信
- 新增数据源徽标（`SourceMeta.Kind` + `Confidence`）；`stale` / `none` 时显示「指标不可用」而不是 0
- `web/src/api/types.ts` 同步补字段

### 6.5 历史数据

`MetricSample` 目前没有 source 字段，JSONL 里已落盘的数据无法区分口径。建议：
- `MetricSample` 加 `source string`（omitempty，旧数据为空即视为 `host`）
- 数据源切换时写一条 `service.metric_source_changed` 事件到 `events.jsonl`，前端图表可标注切换点
- **不要**把历史样本重新换算单位，避免破坏 `collector_test.go` 的自回归不变量

---

## 7. 文件级改动清单

| 动作 | 文件 | 要点 |
| --- | --- | --- |
| 新增 | `internal/metrics/provider.go` | `HostProvider` / `ServiceProvider` 接口、`Chain()` 探测与降级、`SourceMeta` 构造 |
| 新增 | `internal/metrics/cgroup_v2.go` | 读 `/sys/fs/cgroup` 文件；counter 差值状态；`memory.max=max` 与 v1 大哨兵识别 |
| 新增 | `internal/metrics/cgroup_v1.go` | v1 兼容路径 |
| 新增 | `internal/metrics/cadvisor.go` | JSON API 拉取、容器名映射、超时、成功值缓存 + Stale |
| 新增 | `internal/metrics/procfs.go` + `statfs_linux.go` / `statfs_darwin.go` | `/proc` 进程指标与跨平台 `Statfs` |
| 改造 | `internal/sysinfo/sysinfo.go` | 实现 `HostProvider`，**修 `cpuPercent` 列解析**，启用 `Stale`，去掉静默 100%/0 兜底 |
| 改造 | `internal/collector/collector.go` | `sys` 字段换成 provider；`resources()` 带 meta；`readPsBatch` 换成 `ServiceProvider`；`MemPercent` 分母改 limit；`memScale` 用「有效内存上限」且进程生命周期内只算一次 |
| 改造 | `internal/domain/domain.go` | `Resources` / `SourceMeta` / `ProcessMetrics` / `MetricSample.source` / `Service.healthHost|container` |
| 改造 | `internal/config/config.go` + `.env.example` | 新增第 8 节配置项，集中校验、快速失败 |
| 改造 | `internal/core/manager.go`、`internal/api/api.go` | `Overview` 带 `SourceMeta`；`/api/meta` 暴露当前采集源便于验收 |
| 改造 | `web/src/api/types.ts`、`web/src/pages/Overview.tsx`、`web/src/hooks/useLive.tsx` | 契约与口径文案 |
| 改造 | `README.md` 第 4 节、第 11 节 | 更新口径表，删掉「移植 Linux 只需替换 sysinfo」这句已过时的描述 |
| 新增/扩充 | `internal/metrics/*_test.go`、`internal/collector/collector_test.go` | 至少覆盖：counter 差值、无 limit 哨兵、cAdvisor JSON 解析、降级链、macOS 回归 |

---

## 8. 新增配置项（放进 `Load()` 统一校验，同步 `.env.example`）

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `APP_METRICS_SOURCE` | `auto` | `auto \| cadvisor \| cgroup \| host`；显式指定时不自动降级到其他源，便于验收 |
| `APP_CADVISOR_URL` | 空 | 例 `http://127.0.0.1:8080`；非空则先探活 |
| `APP_CADVISOR_TIMEOUT` | `2s` | 必须 `< APP_METRICS_INTERVAL / 2`，否则启动报错 |
| `APP_CADVISOR_MATCH` | 空 | 服务 ID → 容器名/标签的映射规则 |
| `APP_CGROUP_ROOT` | `/sys/fs/cgroup` | 便于挂载到非标准路径 |
| `APP_DATA_DIR` | 已有 | 磁盘指标改为对该目录 `Statfs` |

服务级可选字段：`healthHost`（默认 `127.0.0.1`）、`container`（cAdvisor 匹配名）、`logSource`（`file | stdout`）。

---

## 9. 兼容性与降级策略

1. **本机 macOS 必须继续能跑**：未配置 cAdvisor、无 `/sys/fs/cgroup` 时自动走 `host-macos`，数值与现在一致（除了修掉 100% bug）。
2. **显式指定不静默切换**：`APP_METRICS_SOURCE=cadvisor` 而 cAdvisor 挂了，就返回 `unavailable` + error，不要偷偷回落到 `ps` 让口径在两套数字间跳。
3. **缓存 + Stale**：外部源失败时保留上一次成功快照，置 `Stale=true`，超过 N 个周期（建议 3）后转 `unavailable`。
4. **数据口径必须写在响应里**：`SourceMeta` 随 `tick` / `overview` 一起下发，前端可显示来源；不要把来源只放日志。
5. **容器环境禁用 managed fork**：建议在 `APP_ENV=prod` 或检测到 cgroup 时，`managed` 服务的启停按钮走编排器（或只读），至少要在 UI 明示「由编排器托管」。这一条可作为第二阶段。
6. **健康探针地址可配**：`127.0.0.1` 硬编码在 `collector.go:511`，必须抽成 `svc.HealthHost` + 默认值。

---

## 10. 验收清单（命令可直接复制）

### 10.1 编译与测试

```bash
cd /Users/zhua/workSpace/projects/lingua-ops
. ./scripts/goenv.sh          # 本机无系统 Go，工作区自带 .tools/go
go vet ./...
go test ./...
(cd web && npm run build)
go build -trimpath -ldflags "-s -w -X main.version=0.1.0" -o bin/lingua-ops ./cmd/lingua-ops
```

### 10.2 本机 macOS 不回归

```bash
APP_ENV=dev APP_ADDR=127.0.0.1:8787 APP_ALLOW_SYNTHETIC=1 ./bin/lingua-ops
curl -s http://127.0.0.1:8787/api/overview | python3 -m json.tool | head -30
```

- `cpuPercent` 不再是恒定 100（本机参考约 30–40%，用 `iostat -c 2` 对照 `us+sy`）
- `sourceMeta.kind == "host"`、`confidence == "measured"`
- 4 个服务仍为 `running`（健康探活语义未被破坏）、0 告警、SSE `: connected`

### 10.3 容器限额生效（环境允许时）

```bash
docker run --rm --memory=512m --cpus=1 -p 8787:8787 <image>
curl -s http://127.0.0.1:8787/api/overview | python3 -c \
  "import json,sys; d=json.load(sys.stdin)['data']; print(d['resources'], d.get('sourceMeta'))"
```

- `memTotalBytes` ≈ 512 MiB（**不是宿主 8 GB**）
- `cpuCores` ≈ 1（**不是宿主 8 核**）
- `scope == "container"`，`kind` 为 `cgroup-v2` / `cgroup-v1` / `cadvisor`
- 内存圆环 = `memUsed / 512MiB`，`memory_pressure` 规则按配额触发

### 10.4 边界用例

- 无 cgroup 读权限、`/sys/fs/cgroup` 只读、`memory.max=max`（无限制）
- cAdvisor 超时 / 返回残缺 JSON → 缓存 + `Stale`，不 panic、不阻塞 tick
- cgroup v1 大哨兵值不参与除法（不能出现 `1e19` 或 NaN）
- 首次采样（无上一次 counter）返回「预热中」，不写 0 样本污染图表
- 前端在 `confidence=none` 时显示「指标不可用」，不出现 `NaN` / `Infinity` / `0%` 伪装

### 10.5 不变量（别破坏）

- `collector_test.go` 三条用例全绿：事故期间内存不越界、内存序列有波动、`parseETime` 三种格式
- `memScale` 在 backfill 与 live 循环共用同一个缓存值——历史曲线不能在进程启动处出现断崖
- `APP_READ_ONLY=true` 仍然禁止一切写操作
- 24h ring 容量 17280（24h @ 5s）与 JSONL 降采样节奏不变

---

## 11. 约束、地雷与「不要做的事」

- **零第三方 Go 依赖**：`go.mod` 只有 `module` + `go 1.22`。cAdvisor 用 `net/http` + `encoding/json` 手写解析；不要引 Prometheus client、docker SDK、gopsutil。
- **不要删 macOS provider**：本机开发、演示、CDP 截图回归都依赖它。
- **不要静默兜底**：`0` / `100%` / 空字符串这类「看起来正常的假数字」是本次要消灭的对象，必须带 `Confidence` 与 `Error`。
- **CPU 是 counter 不是 gauge**：`cpu.stat.usage_usec` / `cpuacct.usage` / cAdvisor `cpu.usage.total` 都是累计值，必须做差值；直接除以时间会得到一个随时间递减的怪数。
- **`MemPercent` 分母**：有 limit 用 limit，无 limit 时该规则应禁用，不要用宿主内存顶替。
- **`memScale` 与历史**：`demoMemScale` 读 `res.MemTotalBytes`，切到 cgroup limit 后基准骤变；必须在进程生命周期内只计算一次，且 `backfill()` 与 `tick()` 用同一个值。
- **PID namespace**：不要以为把 `ps` 换成 `/proc` 就完事；跨 namespace 时 PID 对不上，容器场景优先按容器聚合。
- **健康探针**：`collector.go:511` 的 `127.0.0.1` 硬编码必须处理，否则 K8s 下所有服务都会判 fail。
- **不要覆盖并行任务的改动**：交接时工作区有 4 个前端文件与 `dist` 产物未提交（见第 14 节）。改动前先看 `git status`，不要 `git checkout --` / `git reset --hard`。

---

## 12. 建议的任务拆分

| 阶段 | 内容 | 交付标志 |
| --- | --- | --- |
| A | 修 `cpuPercent` 列解析 + `Snapshot.Stale` + 去掉静默兜底 | 本机 `cpuPercent` 不再恒为 100，`go test ./...` 全绿 |
| B | 抽 `metrics.Provider` 接口，把 `sysinfo` 改造成第一个实现 | 本机行为零回归，`/api/meta` 能返回当前 source |
| C | 实现 cgroup v2 / v1 provider（含 counter 差值、limit 哨兵） | 容器内 `memTotal` / `cpuCores` 正确 |
| D | 实现 cAdvisor provider + 容器名映射 + 超时缓存 | K8s DaemonSet 下指标正确，cAdvisor 掉线时 Stale |
| E | 契约与前端：新字段、口径文案、数据源徽标、告警分母 | 页面无 NaN，口径与 `SourceMeta` 一致 |
| F | 文档、`.env.example`、回归测试、跨环境验收 | 第 10 节清单全过 |

---

## 13. 给新任务的提示词（可直接复制）

> 在 `/Users/zhua/workSpace/projects/lingua-ops` 里，按 `docs/HANDOFF-metrics-container.md` 完成采集层改造：把基于 `ps` / `iostat` / `vm_stat` / `df` / `sysctl` 的 macOS 宿主指标，改造成基于 cgroup v2/v1 与 cAdvisor 的可插拔数据源，保留 macOS provider 供本机开发。先修 `internal/sysinfo/sysinfo.go:cpuPercent` 把 `fields[8]` 当 idle 导致 CPU 恒 100% 的 bug，再抽 `metrics.Provider` 接口，按第 5 节的优先级链实现探测与降级；服务级 `MemPercent` 的分母要从宿主物理内存改为 cgroup limit，CPU 从累计 counter 做差值换算。同步扩展 `domain.Resources` / `SourceMeta`、`config` + `.env.example`、前端 `Overview.tsx` 的口径文案与数据源徽标，并更新 `README.md` 第 4/11 节。约束：Go 1.22 标准库 only、零第三方依赖；不要删 macOS provider；不要用 0/100% 静默兜底；不要破坏 `internal/collector/collector_test.go` 的三条不变量和 `memScale` 缓存；不要覆盖工作区里并行任务的未提交改动。验收按文档第 10 节执行：`go vet ./...`、`go test ./...`、`npm run build`、本机数值不回归、容器 `--memory=512m --cpus=1` 下 `memTotalBytes≈512MiB` 且 `cpuCores≈1`。

---

## 14. 交接基线状态（动手前请复核）

```text
仓库      /Users/zhua/workSpace/projects/lingua-ops
分支/HEAD main @ 2e72187  chore: 新增 .dsh/skills/api-contract 项目规则
Go        1.22，工作区自带工具链 .tools/go（用 . ./scripts/goenv.sh）
前端      React 19 + Vite 6 + @waiyubaodian/ui-kit v0.2.0（file: 软链到 2026-11-22-14-24-29/ui-kit-sdk）
```

**未提交改动（属于并行任务与上一轮构建，勿覆盖、勿 `git reset --hard`）**：

```text
 M web/src/pages/Events.tsx        ┐
 M web/src/pages/Logs.tsx          ├ 并行任务新增的 FilterChips 筛选胶囊
 M web/src/pages/Services.tsx      │
 M web/src/styles/glass.css        ┘
 D internal/webui/dist/assets/index-CYi_J30x.js
 D internal/webui/dist/assets/index-ij1PkIjs.css
 M internal/webui/dist/index.html
?? internal/webui/dist/assets/index-3LShSNF1.css
?? internal/webui/dist/assets/index-CoOtdsKs.js
```

**运行时**：`:8787` 控制台正在跑（后台任务，health 200），4/4 服务 running、0 告警；`edge-tts` 的 `autoStart=false`，每次重启控制台后需手动 `curl -X POST http://127.0.0.1:8787/api/services/edge-tts/start` 恢复。

**其他参考文档**：`docs/ONBOARDING.md`（真实服务接入单，第 11 节是 Edge TTS 常驻化套路）、`README.md` 第 4/11 节（当前指标口径与已知边界）、`../../2026-11-22-14-24-29/ui-kit-sdk/INTEGRATION.md`（前端组件库）。
