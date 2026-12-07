#!/bin/sh
# 治理台发布重启（本机 macOS，单端口 :8787）
#
# 阶段：预检 → 备份 → 构建 → 预演（影子端口） → 停旧 → 前台启动
#
# 为什么有「预演」：治理台的线路密钥是 AES-256-GCM 封存的，解密依赖
# data/pool/.masterkey。如果新二进制读不到这个文件，停掉生产后才发现起不来，
# 就是一次全量断线。预演用「data 副本 + 影子端口」先把真实状态跑一遍，
# 通过了才动生产。
#
# 用法（在项目根目录）：
#   ./scripts/release.sh                # 版本默认 0.2.2-r11
#   ./scripts/release.sh 0.2.2-r12
#
# 启动后当前终端被服务占用（Ctrl-C 停止）。自检另开终端：
#   ./scripts/verify-release.sh
set -eu

VERSION="${1:-0.2.2-r11}"
# DRY_RUN=1：只跑 预检/备份/构建/预演，不动 bin/lingua-ops、不停旧进程、不启动
DRY_RUN="${DRY_RUN:-0}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

TS="$(date +%Y%m%d-%H%M%S)"
BK="$ROOT/data/backup-$TS"
PREFLIGHT_PORT=8799
GO_BIN=""

say() { printf '\n\033[1m== %s ==\033[0m\n' "$*"; }
die() { printf '\n\033[31m✗ %s\033[0m\n' "$*" >&2; exit 1; }

# ---------------------------------------------------------------- 预检
say "预检"
[ -f .env ] || die "缺少 .env（配置全部来自环境变量，没有它起不来）"

# APP_DATA_DIR 是相对路径（./data），所以必须在项目根启动
set -a
. ./.env
set +a

PORT="${APP_ADDR##*:}"
[ -f "$ROOT/data/pool/.masterkey" ] || die "缺少 data/pool/.masterkey —— 这是线路密钥的解密主密钥。
  丢了它，pool-state.json 里所有 keyCipher 都解不开，生产会全量断线。
  如果你确认要用新密钥重来，请先人工确认，不要用本脚本。"

NEW_BIN="$ROOT/bin/lingua-ops"
if [ "$DRY_RUN" = "1" ]; then
  NEW_BIN="$ROOT/bin/lingua-ops.dryrun"
  printf '\033[33mDRY_RUN=1：只演练，不动生产\033[0m\n'
fi
if command -v go >/dev/null 2>&1; then
  GO_BIN="$(command -v go)"
elif [ -x "$HOME/sdk/go/bin/go" ]; then
  GO_BIN="$HOME/sdk/go/bin/go"
elif [ -x "$ROOT/.tools/go/bin/go" ]; then
  GO_BIN="$ROOT/.tools/go/bin/go"
else
  die "找不到 go 工具链（试过 PATH、~/sdk/go、.tools/go）"
fi

printf '端口 %s · 数据目录 %s · 版本 %s\n' "$PORT" "$APP_DATA_DIR" "$VERSION"
printf 'go: %s\n' "$GO_BIN"

# ---------------------------------------------------------------- 备份
say "备份到 data/backup-$TS"
mkdir -p "$BK"
cp -a data/pool/pool-state.json "$BK/"
cp -a data/pool/.masterkey "$BK/"
# 当天 usage 账本一起留档，回滚时可直接对照
TODAY_USAGE="data/pool/usage-$(date +%Y-%m-%d).jsonl"
[ -f "$TODAY_USAGE" ] && cp -a "$TODAY_USAGE" "$BK/" || true
# 回滚用的旧二进制必须在 rm -f 之前存下来：进程还映射着这个 inode，
# 但文件名一旦被删，磁盘上就再也找不回来了。
if [ -x "$ROOT/bin/lingua-ops" ]; then
  # 每次发布都留一份带时间戳的副本（历史可追）
  cp -a "$ROOT/bin/lingua-ops" "$ROOT/bin/lingua-ops-prev-$TS"
  # 固定的 lingua-ops-prev 只在第一次创建：它是「上一个已知可用版本」的锚点，
  # 不能被一个刚发现问题的新版本悄悄顶掉。
  if [ ! -e "$ROOT/bin/lingua-ops-prev" ]; then
    cp -a "$ROOT/bin/lingua-ops" "$ROOT/bin/lingua-ops-prev"
  fi
  printf '回滚锚点: bin/lingua-ops-prev (sha256 %s)\n' "$(shasum -a 256 "$ROOT/bin/lingua-ops-prev" | cut -c1-16)"
  printf '本次副本: bin/lingua-ops-prev-%s\n' "$TS"
fi
ls -1a "$BK"

# ---------------------------------------------------------------- 构建
say "构建前端"
( cd web && npm run build ) || die "前端构建失败，生产未改动"

DIST="$ROOT/internal/webui/dist"
[ -f "$DIST/index.html" ] || die "前端产物缺失：$DIST/index.html"
if ! ls "$DIST"/assets/PoolUsage-*.js >/dev/null 2>&1; then
  die "产物里没有 PoolUsage chunk —— 消耗分析页没被切出来，检查 App.tsx 的 lazy import"
fi
printf '前端产物: %s\n' "$(ls "$DIST"/assets/ | tr '\n' ' ')"

# 注意：变量后紧跟中文/全角字符时一律写 ${VAR}，否则 bash 会把多字节首字节
# 当成变量名的一部分（曾在这里报 VERSION<乱码>: unbound variable）
say "构建后端（${VERSION}）"
# macOS 上原地覆盖正在运行的二进制会让旧进程的签名失效（后续 launch 被 SIGKILL），
# 先 unlink 让新文件落在新 inode 上。
rm -f "$NEW_BIN"
"$GO_BIN" build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$NEW_BIN" ./cmd/lingua-ops \
  || die "go build 失败，生产未改动"
printf '二进制: %s\n' "$(ls -lh "$NEW_BIN" | awk '{print $5}')"

# ---------------------------------------------------------------- 预演
say "预演（影子 data + :${PREFLIGHT_PORT}，不碰生产）"
PRE="$ROOT/data/preflight-$TS"
PF_PID=""
cleanup() {
  [ -n "$PF_PID" ] && kill "$PF_PID" 2>/dev/null || true
  [ -n "$PF_PID" ] && wait "$PF_PID" 2>/dev/null || true
}
trap cleanup EXIT INT TERM

mkdir -p "$PRE"
cp -a data/pool "$PRE/pool"
# registry 里 autoStart 全部关掉：预演实例绝不能去抢生产服务的端口
python3 - "$ROOT/config/registry.json" "$PRE/registry.json" <<'PY'
import json, sys
src, dst = sys.argv[1], sys.argv[2]
doc = json.load(open(src))
items = doc['services'] if isinstance(doc, dict) and 'services' in doc else doc
for svc in items:
    svc['autoStart'] = False
json.dump(doc, open(dst, 'w'), ensure_ascii=False, indent=2)
PY

APP_ADDR=":$PREFLIGHT_PORT" APP_DATA_DIR="$PRE" APP_REGISTRY="$PRE/registry.json" \
  "$NEW_BIN" >"$PRE/preflight.log" 2>&1 &
PF_PID=$!

i=0
while [ $i -lt 30 ]; do
  curl -sf -m 1 "http://127.0.0.1:$PREFLIGHT_PORT/healthz" >/dev/null 2>&1 && break
  kill -0 "$PF_PID" 2>/dev/null || break
  i=$((i + 1)); sleep 1
done
if ! curl -sf -m 1 "http://127.0.0.1:$PREFLIGHT_PORT/healthz" >/dev/null 2>&1; then
  printf '%s\n' '--- preflight.log ---'
  tail -20 "$PRE/preflight.log" || true
  die "预演没起来，生产未改动（旧进程仍在 :$PORT 服务）"
fi

AUTH="Authorization: Bearer ${APP_API_TOKEN:-}"
P="http://127.0.0.1:$PREFLIGHT_PORT"

check() { # 名称 URL python断言
  if curl -s -m 5 -H "$AUTH" "$2" | python3 -c "$3"; then
    printf '  ✓ %s\n' "$1"
  else
    printf '  ✗ %s\n' "$1"
    return 1
  fi
}

PREFLIGHT_OK=1
check "线路可读且密钥能解密" "$P/api/pool/lines" "
import json,sys
d=json.load(sys.stdin).get('data')
lines = d if isinstance(d,list) else (d or {}).get('lines', [])
assert lines, '没有读到任何线路'
assert any(l.get('hasKey') for l in lines), '所有线路 hasKey 都是 false —— master key 可能对不上'
" || PREFLIGHT_OK=0

check "回收站端点（R-011 新增）" "$P/api/pool/trash" "
import json,sys
d=json.load(sys.stdin).get('data')
assert d is not None, 'data 为空'
# 空回收站必须返回 []：Go 的 nil slice 会变成 null，前端 .map 会在渲染期崩
assert isinstance(d.get('entries'), list), 'entries 不是数组（空回收站返回了 null），前端会崩在 .length'
" || PREFLIGHT_OK=0

check "审计端点（R-011 新增）" "$P/api/pool/audit" "
import json,sys
d=json.load(sys.stdin).get('data')
assert d is not None, 'data 为空'
assert isinstance(d.get('records'), list), 'records 不是数组'
" || PREFLIGHT_OK=0

check "stats.summary（R-012 新增聚合）" "$P/api/pool/stats?days=7" "
import json,sys
d=json.load(sys.stdin).get('data') or {}
assert 'summary' in d, '缺少 summary'
assert 'latency' in d['summary'], 'summary 缺少 latency'
assert 'byProjectKind' in d['summary'], 'summary 缺少 byProjectKind'
" || PREFLIGHT_OK=0

# 预演进程的启动日志里能看到版本号，确认跑的是新二进制
printf '  预演版本: %s\n' "$(grep -o '"version":"[^"]*"' "$PRE/preflight.log" | head -1)"

cleanup
PF_PID=""
trap - EXIT INT TERM

if [ "$PREFLIGHT_OK" -ne 1 ]; then
  printf '%s\n' '--- preflight.log ---'
  tail -20 "$PRE/preflight.log" || true
  die "预演断言未全部通过，生产未改动"
fi
rm -rf "$PRE"
printf '预演通过，临时目录已清理\n'

if [ "$DRY_RUN" = "1" ]; then
  rm -f "$NEW_BIN"
  printf '\n\033[32mDRY_RUN 通过：构建与预演都没问题，生产未改动\033[0m\n'
  printf '旧进程仍在 :%s 上服务。正式执行：去掉 DRY_RUN=1\n' "$PORT"
  exit 0
fi

# ---------------------------------------------------------------- 停旧
say "停旧进程"
OLD_PID="$(lsof -nP -iTCP:"$PORT" -sTCP:LISTEN -t 2>/dev/null | head -1 || true)"
if [ -n "${OLD_PID:-}" ]; then
  printf '向 %s 发送 SIGTERM（优雅停机上限 %s，期间会停掉托管的 waiyu-api / languageTV）\n' \
    "$OLD_PID" "${APP_SHUTDOWN_GRACE:-12s}"
  kill -TERM "$OLD_PID" 2>/dev/null || true
  i=0
  while [ $i -lt 25 ]; do
    if ! lsof -nP -iTCP:"$PORT" -sTCP:LISTEN -t >/dev/null 2>&1; then break; fi
    i=$((i + 1)); sleep 1
  done
  if lsof -nP -iTCP:"$PORT" -sTCP:LISTEN -t >/dev/null 2>&1; then
    die "旧进程 25s 内没退出（可能卡在子进程回收）。
  不要盲目 kill -9：先用 lsof -p $OLD_PID 看它卡在哪，必要时停掉托管服务再重试。"
  fi
  printf '旧进程已退出，端口 %s 已释放\n' "$PORT"
else
  printf '端口 %s 当前没有监听，直接启动\n' "$PORT"
fi

# ---------------------------------------------------------------- 启动
say "启动（前台，Ctrl-C 停止）"
cat <<TIPS

  启动后自检（另开一个终端）：
    ./scripts/verify-release.sh

  注意：languageTV 的 autoStart=false，不会被自动拉起。
  治理台起来后需要手动启动它（verify-release.sh 会检测并给出命令）。

TIPS

exec "$NEW_BIN"
