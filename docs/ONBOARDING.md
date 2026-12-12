# 外语学习宝典 · 服务接入单

> **给谁看**：把本文件整份复制到某个对接任务里，按「第 4 节」逐条执行即可；不需要读完整份。
> **平台**：LinguaOps 服务治理台 · 单二进制 Go + React
> **仓库**：`/Users/zhua/workSpace/projects/lingua-ops`
> **默认地址**：`http://127.0.0.1:8787`（API 前缀 `/api`）
> **版本**：2026-11-22 · 已按当前代码逐字段核对，并经真实本地服务演练验证（见第 10 节）

---

## 0. 一页速览

| 你的情况 | 选 mode | 最少要填的字段 |
| --- | --- | --- |
| 服务已经在别的终端 / IDE / pm2 里跑着，不想改启动方式 | `observed` | `id` `name` `kind` `mode` `port` |
| 希望平台统一启停、捕获 stdout、自动记录运行时长 | `managed` | 上面 + `command`（+ `cwd`，可写相对路径，规则见「路径写法」） |
| 还没接，先占位演示 | `demo` | 上面前 4 个字段 |

最短路径（**只填端口即可接入，pid 不需要**）：

```bash
BASE=http://127.0.0.1:8787
curl -s $BASE/api/health                                   # 平台活着？
curl -s -X POST $BASE/api/services -H 'Content-Type: application/json' -d @onboard.json
curl -s $BASE/api/services/<你的服务id>/detail             # 看结果
```

**多个任务并行时**：推荐所有任务共用一个 `:8787` 实例、只做 `POST` 登记 —— 清单会自动原子落盘，不会互相覆盖。若每个任务必须起自己的实例，见 1.3。

---

## 1. 平台侧准备（做一次即可，别在每个任务里重复）

### 1.1 启动

```bash
cd /Users/zhua/workSpace/projects/lingua-ops
. scripts/goenv.sh                    # 本机无系统 Go，工具链在 .tools/
make build                          # 前端 + Go 单二进制
APP_ENV=dev APP_ADDR=127.0.0.1:8787 APP_ALLOW_SYNTHETIC=1 ./bin/lingua-ops
```

浏览器打开 `http://127.0.0.1:8787`。`make run` 等价，但不要用 `cmd &` 启动 —— 会话结束进程会被回收。

### 1.2 启动前必查：端口有没有被旧进程占着

**这是本次演练真实踩到的坑**：旧进程没退干净时，新二进制会打印 `bind: address already in use` 后退出，而 `:8787` 上仍是**旧版本**，后面所有验证都在测旧代码。

```bash
lsof -nP -iTCP:8787 -sTCP:LISTEN -t          # 有输出 = 已被占用
kill -TERM <上一步输出的pid>
lsof -nP -iTCP:8787 -sTCP:LISTEN -t || echo PORT_FREE
lsof -p <新pid> | grep ' txt'                # 确认跑的是 bin/lingua-ops 最新文件
```

### 1.3 每个任务各自起实例（可选）

```bash
APP_ADDR=:8788 \
APP_REGISTRY=./config/registry-asr.json \
APP_DATA_DIR=./data-asr \
./bin/lingua-ops
```

最后把各自 `registry-*.json` 里的 `services` 数组合并回 `config/registry.json`，注意 **id 全局唯一**、`dependsOn` 引用必须存在、不能成环。不要多个实例同时写同一个 registry 文件。

### 1.4 鉴权与模式

若设置了 `APP_API_TOKEN`，所有 API 加 `-H 'Authorization: Bearer <token>'`；SSE 用 `?token=<token>`。`/api/health` 永远免鉴权。

| 变量 | 默认 | 影响接入 |
| --- | --- | --- |
| `APP_READ_ONLY` | `false` | `true` 时登记/启停/发布全部 409 |
| `APP_ALLOW_SYNTHETIC` | `true` | `false` 时 demo 不产生数据，且日志无来源时返回 `empty` |
| `APP_METRICS_INTERVAL` | `5s` | 登记后约一个采集周期才有 runtime 数据 |
| `APP_LOG_RETENTION_DAYS` | `7` | 每日日志保留天数 |
| `APP_CORS_ORIGINS` | localhost:5173 | 从别的来源访问前端时需显式加 |

`curl -s $BASE/api/meta` 可一次性看到当前实例的真实配置。

---

## 2. 字段字典（与 `internal/domain.Service` 一一对应）

| 字段 | 类型 | 必填 | 说明 |
| --- | --- | --- | --- |
| `id` | string | ✅ | 稳定唯一标识，小写连字符；发布与依赖都引用它，**不要改** |
| `name` | string | ✅ | 界面展示名 |
| `kind` | enum | ✅ | `edge` / `backend` / `model` / `asr` / `storage` / `worker` |
| `mode` | enum | ✅ | `managed` / `observed` / `demo` |
| `version` | string | 建议 | 不填界面为空；发布流会写回此字段 |
| `dependsOn` | []string | ✅（可 `[]`） | 指向**被调用的下游** id，拓扑图箭头指向它 |
| `group` `description` `owner` | string | | 分组、说明、负责人 |
| `tier` | int | | 0–4，拓扑分层布局依据（0 接入层 → 4 数据层） |
| `port` | int | observed 见下 | HTTP 探活端口；平台探活走 `127.0.0.1` |
| `healthPath` | string | | 默认 `/healthz`，需返回 < 400 |
| `pid` | int | | **建议省略**：进程重启必然失配，平台会从监听端口自动反查 |
| `logPath` | string | | 日志文件路径，必须是文件不是目录；相对路径规则见下 |
| `command` | string | managed ✅ | 启动命令；含空格且无 `args` 时走 `/bin/sh -c`；裸命令名走 PATH，带 `/` 的相对路径相对 `cwd` |
| `args` | []string | | 与 `command` 配合直接 exec；进程工作目录是 `cwd`，文件参数写相对 `cwd` 的路径即可 |
| `env` | map | | 追加到进程环境变量 |
| `cwd` | string | | 填了就必须是已存在的目录，否则启动报 `cwd_missing`；相对路径规则见下 |
| `repoUrl` `branch` | string | | 项目目录 / 仓库地址，界面「发布」页展示 |
| `tags` | []string | | 如 `["P0","asr"]` |
| `autoStart` | bool | | 平台启动 1.5s 后自动拉起（仅 managed 有意义） |
| `createdAt` `updatedAt` | | | 平台生成，**不要填** |

**路径写法（换机器不用改）**：`cwd` / `logPath` / `repoUrl` 的相对路径以 **`registry.json` 所在目录**为基准。
本仓库的 registry 在 `config/` 下，因此 `../services` 指仓库内的 `services/`，`../../waiyu-baodian` 指与本仓库
同级的宝典项目，`..` 指本仓库根目录。`command` 的相对路径以服务 `cwd` 为基准；裸命令名
（`node`、`python3`）按 PATH 查找，此时要保证启动治理台的终端 PATH 里有正确的解释器。`~` 会展开。
解析发生在使用时（`store.ResolvePath` / `ResolveCommand`），写回文件时保持你填的原样，绝对路径照样兼容。

**会被拒绝的写法**（错误码 `invalid_service` / `unknown_dependency` / `dependency_cycle`）：

- `managed` 没给 `command`；`cwd` 指向不存在的目录；
- `observed` 连 `port` / `pid` / `logPath` 一个都没给（三者给一个即可，本轮已放宽）；
- `kind` 为空、`mode` 不是三者之一；
- `dependsOn` 引用了未登记的 id、依赖自身、或形成环（校验在登记时立即执行，返回具体环路径）。

**重复 POST 同一个 `id` 是覆盖更新**（`UpsertService`），不会报 409；想改单个字段用 `PATCH /api/services/{id}`，只传要改的键。

---

## 3. 接入模板（复制成 `onboard.json` 再提交）

仓库里已有可直接 `curl -d @` 的模板：`config/onboarding/observed.example.json` 与 `config/onboarding/managed.example.json`。复制一份、把 `CHANGE_ME_*` 改掉即可，下面两节是带说明的同一份内容。

### 3.1 `observed` —— 推荐起步，只填端口

```json
{
  "id": "asr-stream",
  "name": "流式语音识别",
  "kind": "asr",
  "group": "语音服务",
  "description": "实时音频流转写，WebSocket 入口",
  "owner": "语音组",
  "tier": 2,
  "mode": "observed",
  "port": 8301,
  "healthPath": "/healthz",
  "logPath": "/var/log/lingua/asr-stream.log",
  "repoUrl": "git@git.example.internal:lingua/asr-stream.git",
  "branch": "main",
  "version": "v2.4.0",
  "dependsOn": ["redis-cache", "minio-oss"],
  "tags": ["P0"],
  "autoStart": false
}
```

> `port` 是唯一关键字段。平台每轮按「缓存 pid → 登记表 pid → `lsof` 反查监听端口」解析，**进程重启换 pid 无需改清单**。`logPath` 可选；不填则该服务日志为空（不会串到别的服务）。

### 3.2 `managed` —— 由平台拉起并托管

```json
{
  "id": "grammar-checker",
  "name": "语法批改模型",
  "kind": "model",
  "group": "模型推理",
  "owner": "算法组",
  "tier": 3,
  "mode": "managed",
  "cwd": "../../grammar-checker",
  "command": "python3",
  "args": ["-m", "app.server", "--port", "8203"],
  "env": { "CUDA_VISIBLE_DEVICES": "1" },
  "port": 8203,
  "healthPath": "/healthz",
  "version": "v3.8.2",
  "dependsOn": [],
  "autoStart": true
}
```

> `command` 写裸命令名（`python3` / `node`）时按治理台进程的 PATH 查找；venv 解释器建议写成相对 `cwd` 的路径（如 `../../xxx/.voice-venv/bin/python`），换机器不用改。平台用独立进程组启动，停止时 SIGTERM → 宽限 → SIGKILL，会连带子进程一起收掉；stdout/stderr 按日落到 `data/logs/<id>/`，日志来源显示 `captured`。

### 3.3 `demo` → 真实服务（不新增条目，只改模式）

清单里已有的 19 个蓝图服务都是 `demo`。逐个替换时**保留原 id**，只改模式与真实字段，拓扑和发布历史不会断：

```bash
curl -s -X PATCH $BASE/api/services/asr-stream \
  -H 'Content-Type: application/json' \
  -d '{"mode":"observed","port":8301,"logPath":"/var/log/lingua/asr-stream.log","cwd":"/srv/lingua/asr-stream","repoUrl":"git@example:lingua/asr-stream.git","version":"v2.4.0"}'
```

改完界面上的「演示」角标会消失，`dataSource` 从 `sim` 变成 `process` / `probe`。

---

## 4. 每个任务里执行的工单

1. **确认服务在跑**：`curl -i http://127.0.0.1:<port><healthPath>` 返回 < 400；记下端口。
2. **选模式**，按第 3 节把模板存为 `onboard.json`，只改这 6 项：`id` `name` `kind` `port` `logPath`/`command` `dependsOn`。
3. **登记**：

   ```bash
   curl -s -X POST $BASE/api/services -H 'Content-Type: application/json' -d @onboard.json | python3 -m json.tool
   ```

   返回 `data.id` 即成功；返回 `error.code` 对照第 2 节。
4. **等一个采集周期（~5s）**，执行第 5 节自检。
5. **启停验证**（managed 才做）：`POST /api/services/{id}/start` → 看 status → `/stop` → 确认端口释放、事件里没有 `critical`（见 7.7）。
6. **回填回执**：在第 8 节表格里补一行。

> 想先空跑一遍链路、不碰真实服务，用 `scripts/onboarding-probe.py`（第 9 节）。

---

## 5. 自检命令与期望值

```bash
ID=asr-stream; BASE=http://127.0.0.1:8787

curl -s $BASE/api/health
curl -s $BASE/api/services/$ID/detail | python3 -m json.tool
curl -s "$BASE/api/services/$ID/logs?limit=10"
curl -s "$BASE/api/services/$ID/metrics?window=1h"
curl -s $BASE/api/graph | python3 -m json.tool
curl -s "$BASE/api/alerts"
curl -s "$BASE/api/events?limit=10"
```

`detail` 返回 `service` / `metrics` / `alerts` / `events` / `releases` / `logsPreview` / `logSource` / `impact`。**运行时数据在 `data.service.runtime` 里**，重点看：

| 字段 | 期望 | 不对时看 |
| --- | --- | --- |
| `status` | `running` | 7.2 / 7.6 |
| `health.state` | `ok`（配了 port 时） | 7.2 |
| `pid` | > 0 | 7.2 |
| `dataSource` | `process` 或 `probe`，**不能是 `sim`** | 说明 `mode` 还是 `demo` |
| `uptimeSec` | > 0（managed 一定有；observed 依赖 `ps`） | 7.3 |
| `memBytes` / `cpu` | 有值 | 7.3 — 受限环境允许为 0 |
| `logSource` | `file` 或 `captured`，**不能是 `synthetic`** | 7.4 |

`logs` 支持 `date=YYYY-MM-DD` `level=DEBUG|INFO|WARN|ERROR` `q=关键字` `limit`（≤2000）；`metrics` 支持 `window=30m|1h|3h|6h|12h|24h` 与 `points`。

---

## 6. 验收标准（Definition of Done）

- [ ] `dataSource ≠ sim`，界面「演示」角标消失
- [ ] `status=running` 且（配了端口时）`health.state=ok`
- [ ] 日志面板能看到**这个服务自己的**今日日志，`logSource` 为 `file` / `captured`
- [ ] 拓扑页出现该节点，`dependsOn` 连线方向正确（箭头指向被调用方）
- [ ] 指标页有曲线；停掉服务后状态变 `stopped`，上游出现「依赖服务不可用」warning
- [ ] 发布页能对该服务发起发布，版本写回成功
- [ ] 主动停止不产生 `critical` 假告警（7.7）

---

## 7. 排错手册（均为本次演练实测）

**7.1 `bind: address already in use`** — 旧进程占着 8787，新二进制起不来，验证的一直是旧代码。按 1.2 杀干净再启动。

**7.2 端口活着却显示「进程未运行」** — PID 解析失败。检查端口是否监听在 `127.0.0.1`（平台探活与端口反查都走本机）、`lsof` 是否可用。已在代码里为 `/usr/sbin/lsof` 等做绝对路径兜底，且**探活通过时即使 PID 解析失败也会判为 `running`**（`dataSource=probe`）。

**7.3 `进程指标不可读（ps 受限或属主不同）`** — 沙箱禁用 `ps` 或进程属主不同。此时 `cpu` / `memBytes` / `uptimeSec` 为 0 属**预期**，但 `status` 仍应为 `running`（探活通过）。`managed` 由平台自己记 `startedAt`，uptime 不受影响。想拿到完整指标就用 `managed`，或在允许 `ps` 的环境跑。

**7.4 `logSource=synthetic` / 日志为空** — 没读到文件。`logPath` 必须指向**文件**（相对路径以 `config/` 为基准），日期参数要用日志实际产生的那天。优先级：`logPath` 文件 → 平台捕获文件 → 模拟流。

**7.5 日志出现 `DEBUG DEBUG ...` 或时间倒序** — 旧构建。当前版本会把级别前缀从消息里剥掉（界面已有独立级别列），并在读取出口统一按时间排序。用 1.2 确认二进制是新的。

**7.6 登记被拒** — 看返回的 `error.code`：`invalid_service`（缺字段/枚举错）、`unknown_dependency`（依赖 id 未登记）、`dependency_cycle`（成环，消息里带完整环路径）、`read_only`（`APP_READ_ONLY=true`）。

**7.7 主动停止报 `critical 进程异常退出`** — 旧构建。当前版本把「是否平台主动停止」传到退出回调，主动 SIGTERM 不记 critical、不计入重启次数；状态机也不再重复记「已停止」。

**7.8 `pid` 重启后失配** — 不用管，也不要手改清单。端口反查会自动重新绑定；`pid` 字段只是初始提示。

---

## 8. 接入回执（每接完一个服务补一行）

| 服务 id | mode | 端口 | 所属任务 / 项目目录 | 负责人 | 自检结果 | 备注 |
| --- | --- | --- | --- | --- | --- | --- |
| `probe-observed` | observed | 19101 | 演练 · `/tmp/lingua-probe` | 架构组 | ✅ 见第 10 节 | 已删除，仅作演练 |
| `probe-managed` | managed | 19102 | 演练 · `/tmp/lingua-probe` | 架构组 | ✅ 见第 10 节 | 已删除，仅作演练 |
| `waiyu-api` | managed | 4399 | 外语学习宝典 · `/Users/zhua/workSpace/projects/waiyu-baodian` | 待填 | ✅ 2026-11-22 | `running` / health ok / pid=端口反查+平台fork / `dataSource=process` / `logSource=captured`；日志面板 `data.lines`；cpu/mem=0 为沙箱禁 ps 预期（7.3）；`dependsOn=[local-asr]` |
| `local-asr` | observed | 8108 | 外语学习宝典语音兜底 · `…/waiyu-baodian/local-asr` | 待填 | ✅ 2026-11-22 | `running` / health ok（/health）/ pid=36712 端口反查 / `dataSource=process` / `logSource=file`（logs/asr-local.log，含 FunASR 实时识别日志）；19 个蓝图 demo 已全部清理（先 PATCH 清空 `dependsOn` 再 DELETE，避免 `service_in_use` 依赖锁） |
| `lingua-ops` | observed | 8787 | 服务治理台自举 · `/Users/zhua/workSpace/projects/lingua-ops` | 待填 | ✅ 2026-11-22 | `running` / health ok / `dataSource=process` / `logSource=file`（logPath=所在沙箱重定向日志，按日轮换，建议改为稳定路径，见 8.1） |
| `edge-tts` | managed | 8109 | Edge Neural 语音合成 · `…/lingua-ops/services/edge-neural-tts.py`（引擎在 `…/waiyu-baodian/.voice-venv`） | 架构组 | ✅ 见第 11 节 | 一次性子进程 → 常驻 HTTP 封装；`running` / health ok 4ms / pid=69236 平台fork / `uptimeSec` 自记 / `logSource=captured`；真实合成 20016B mp3；发布 5 阶段后真实重启并回滚；`dependsOn=[]`（不制造假依赖，见 11.4） |

---

## 9. 附：空跑自检探针 & API 速查

没有真实服务时，可以用仓库自带的探针先验证整条链路：

```bash
cd /Users/zhua/workSpace/projects/lingua-ops
python3 scripts/onboarding-probe.py 19101 /tmp/lingua-probe/service.log &   # 提供 /healthz + 按日日志
# 然后用第 3.1 节模板把 port 改成 19101 登记，跑第 5 节自检
```

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| GET | `/api/health` `/api/ready` `/api/meta` | 探活 / 就绪 / 当前配置 |
| GET | `/api/overview` `/api/services` `/api/graph` | 总览 / 清单 / 依赖图 |
| POST | `/api/services` | 登记（同 id 覆盖） |
| GET/PATCH/DELETE | `/api/services/{id}` | 详情 / 改字段 / 删除 |
| POST | `/api/services/{id}/start` `stop` `restart` | 启停（managed / demo） |
| GET | `/api/services/{id}/detail` `metrics` `logs` | 详情 / 指标 / 日志 |
| GET | `/api/events` `/api/alerts` `/api/releases` | 事件 / 告警 / 发布 |
| POST | `/api/releases` | 发布，最少 `{ "serviceId":"x", "version":"v3.9.0", "env":"prod" }`；5 阶段约 30s，成功后写回 `version`，managed 会真实重启 |
| POST | `/api/releases/{id}/rollback` | 回滚到 `prevVersion` |
| GET | `/api/stream` | SSE 实时流（`tick` / `event` / `service` / `release`） |

发布 `version` 建议带 `v` 前缀且不能等于当前版本；`env` 仅 `dev` / `staging` / `prod`。

---

## 10. 本轮演练实测记录（接入单的可信依据）

演练用真实本地 Python HTTP 服务（`/healthz` + 按日日志），接完即删除，清单已恢复为 19 个蓝图服务、数据目录已重置。

| 项 | 结果 |
| --- | --- |
| `observed`（只填 port，未填 pid） | 登记成功；`pid=47233` 由端口反查得到；`health ok 8ms`；`dataSource=process`；`logSource=file`；日志级别不再重复 |
| `managed` | 平台 fork 出 `pid=49391`；`uptimeSec=10`（平台自记，不依赖 `ps`）；`health ok 9ms`；stdout `OUT [boot] ...` 被捕获，`logSource=captured` |
| 停止 | 端口 19102 立即释放、无残留监听；`status=stopped` |
| 启停事件 | 仅「由平台启动」+「已停止」两条 `info`，**0 条 critical**；`restarts=0` |
| 当前环境限制 | 沙箱禁用 `ps`，故 `cpu`/`mem`/observed 的 `uptime` 为 0；探活仍正确判定运行 |
| 全量测试 | `go test ./...` 通过（含 `parseETime`、日志级别剥离、事故内存不越界等回归） |

**本轮为接入顺带修掉的 5 个问题**：`lsof` 绝对路径兜底、PID 解析失败时用探活兜底判定、日志级别前缀剥离、`observed` 只填端口即可登记、主动停止不报 critical 且不重复记事件。

---

## 11. 特例：把「按需子进程」接成常驻可观测服务（Edge Neural TTS）

### 11.1 能不能接？——能，但要先补一层常驻壳

`edge-tts 7.3.1`（微软 Edge Neural 语音合成）在「外语学习宝典」里原本**不是一个服务**，
而是被 `waiyu-api` 按需 `spawn` 的一次性子进程：

- 入口 `…/waiyu-baodian/scripts/edge_tts_synth.py`：`stdin` 收 JSON、`stdout` 吐 mp3、用完即退；
- 由 `server/src/services/edgeTts.ts` 调用，**不常驻、不监听端口、没有稳定 PID**。

治理台两种真实模式都以「常驻 PID + 端口探活」为前提（`observed` 从监听端口反查 PID，
`managed` 由平台 fork 常驻进程），所以**这类用完即走的进程无法直接登记**：硬填 `port`
也会因没有监听而被判「进程未运行」。按目的二选一：

| 目的 | 做法 | 结果 |
| --- | --- | --- |
| 让「语音合成能力」成为独立条目，有运行时长 / 资源 / 异常 / 日志 / 发布 / 依赖 | 补一层常驻 HTTP 封装，`managed` 托管（**本轮采用**） | ✅ 完整可观测，平台统一启停 |
| 只把它当 `waiyu-api` 的内部实现 | 不新增条目，在主服务日志/指标里体现 | 无独立条目，也不出现在拓扑里 |

### 11.2 封装层：`services/edge-neural-tts.py`

标准库 `http.server` 实现，零额外依赖；必须用**装了 edge-tts 的解释器**执行
（本机 `…/waiyu-baodian/.voice-venv/bin/python`，已确认 `edge-tts 7.3.1` + `aiohttp 3.14.5`；
默认 `python3` 里没有这个包）。

| 端点 | 用途 | 联网 |
| --- | --- | --- |
| `GET /health` `/healthz` | 平台探活，**只报本地就绪**（引擎可 import、版本可读），恒 200 | ❌ 绝不联网，适配 1500ms 探针超时 |
| `GET /status` | 运行时长、合成成功/失败计数、最近耗时、`online` 状态 | ❌ 纯本地 |
| `POST /tts` `/v1/audio/speech` | `{"text","voice","rate"}` → `audio/mpeg` | ✅ 访问微软 Edge 语音端点 |
| `GET /voices` | 嗓音清单，联网失败回落内置清单 | ✅（允许失败） |
| `--probe` | 只打印版本后退出，不联网不监听，供第 5 节自检 | ❌ |

**口径里最重要的一条**：`/health` 的 `ok` = 「本地引擎就绪」，**不等于「此刻能合成」**。
离线或上游拒绝时 `POST /tts` 返回 503 并打一条 `ERROR` 日志（被平台 stdout 捕获，出现在日志页），
但 `/health` 仍为 ok —— 外网不可达不等于服务挂了，否则会制造假降级告警。
合成能力是否可用看 `/status` 的 `synthOk / synthFailed / online`。

### 11.3 本机已验证、可直接提交的登记 JSON

```json
{
  "id": "edge-tts",
  "name": "Edge Neural 语音合成",
  "kind": "model",
  "group": "外语学习宝典",
  "description": "微软 Edge Neural TTS（edge-tts 7.3.1）常驻 HTTP 封装：/health 本地探活、/status 运行时长与合成计数、POST /tts 输出 mp3。引擎来自 .voice-venv；与 waiyu-api 内置 spawn 子进程同源，本条目把语音合成提升为独立可观测服务（合成依赖外网微软端点）。",
  "owner": "架构组",
  "tier": 3,
  "mode": "managed",
  "cwd": "../services",
  "command": "../../waiyu-baodian/.voice-venv/bin/python",
  "args": ["edge-neural-tts.py", "--port", "8109"],
  "env": { "PYTHONUNBUFFERED": "1", "TTS_SYNTH_TIMEOUT": "10" },
  "port": 8109,
  "healthPath": "/health",
  "repoUrl": "..",
  "branch": "main",
  "version": "v7.3.1",
  "dependsOn": [],
  "tags": ["P1", "tts", "edge-neural", "model-service", "needs-internet"],
  "autoStart": false
}
```

要点（都能在代码里对上）：路径一律写**相对路径**（规则见 1.2，换机器不用改）：`cwd: "../services"`
是相对 registry.json 所在的 `config/` 目录；`command` 相对 `cwd` 解析到同级宝典的 venv 解释器；
`args` 的脚本名相对进程工作目录。`env` 是**追加**到平台环境（`os.Environ()` + append，见 `supervisor.Manager.Start`），
给 `PYTHONUNBUFFERED=1` 让 stdout 即时进日志页；`healthPath=/health`；
`kind=model`（平台无 tts 枚举，模型服务 + `tts` 标签）；`autoStart=false` 先手动 `start` 验证。

自检（第 5 节同款）：
```bash
VENV=../waiyu-baodian/.voice-venv/bin/python
"$VENV" services/edge-neural-tts.py --probe          # edge-tts 7.3.1
curl -s http://127.0.0.1:8109/health                 # {"status":"ok", ...}
curl -s http://127.0.0.1:8109/status
curl -s -X POST http://127.0.0.1:8109/tts -H 'Content-Type: application/json' \
  -d '{"text":"你好","voice":"zh-CN-XiaoxiaoNeural"}' -o /tmp/a.mp3 -w '%{http_code} %{size_download}\n'
```

### 11.4 依赖关系怎么建模（别制造假依赖）

`dependsOn: []`（本轮）。原因：当前业务调用路径是 `waiyu-api` **spawn 本地脚本**，
并不请求这个 HTTP 服务；标成依赖会画出一条并不存在的边，故障影响面也随之失真。
它在拓扑里是独立节点，唯一外部依赖是微软语音端点（平台拓扑图不表达外部依赖，故以
`needs-internet` 标签提示）。

若将来把 `edgeTts.ts` 改为统一走这个 HTTP 服务（属另一个任务），再把 `edge-tts` 加进
`waiyu-api.dependsOn` —— 那时这条边才是真的，`dependency_down` 告警与影响面才有意义。

### 11.5 本轮实测（2026-11-22，本机外网可用）

| 项 | 结果 |
| --- | --- |
| 登记 + `start` | `running`，平台 fork `pid=69236`，`health ok 4ms`，`dataSource=process`，`logSource=captured` |
| 运行时长 | `uptimeSec` 由平台自记（不依赖 `ps`）；`restarts=0` |
| 日志 | boot banner + 每次探活 access log + 合成结果行，均解析为 `INFO`，级别无重复 |
| 真实合成 | `POST /tts` → `200`，`20016 bytes` MPEG mp3，`1.5s`；`/status` 显示 `synthOk=1 online=true` |
| 事件流 | 仅「已登记」+「由平台启动」两条 `info`，**0 条 critical** |
| 发布流 | 5 阶段全 `success`，`v7.3.1→v7.3.2`，**managed 真实重启**（`pid 69236→69687`、uptime 归零、health 恢复 ok）；演练后回滚回 `v7.3.1` |
| 拓扑 / 全局 | 4 节点 / 1 边，4 个服务全 `running`，0 告警 |

> **发布流口径**：治理台的发布是「状态机编排 + 真实进程重启」，不是真实 CI 构建/部署
> （不会真的编译或换包）。上面的 `v7.3.2` 只是一条发布记录，演练完已回滚，
> 清单里的 `version` 与真实引擎版本保持一致。

### 11.6 复用这个套路接别的「一次性 CLI」

任何「库 / CLI 型」能力（ffmpeg 转码、离线打分脚本、模型推理 CLI）都可照此接入：
① 写一个常驻 HTTP 壳，`/health` 只做本地自检、绝不依赖外部；② 把真正的调用放在另一个
端点，失败写 `ERROR` 日志但不拖累探活；③ `managed` 登记、`command` 指向对应 venv 解释器；
④ 只有当该能力确实被某服务调用时，才把依赖边补到调用方。

---

*有问题先看第 7 节；字段拿不准时以 `internal/domain/domain.go` 与 `internal/store/store.go::validateService` 为准。*
