#!/bin/sh
# 重启后自检：确认新二进制活着、密钥能解密、R-011/R-012 新端点在线、
# 托管服务恢复情况。只读，不改任何状态。
#
# 用法（项目根目录，另开终端）：
#   ./scripts/verify-release.sh
set -u

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
[ -f .env ] || { echo "缺少 .env"; exit 1; }
set -a
. ./.env
set +a

PORT="${APP_ADDR##*:}"
BASE="http://127.0.0.1:$PORT"
AUTH="Authorization: Bearer ${APP_API_TOKEN:-}"
FAIL=0

say() { printf '\n\033[1m== %s ==\033[0m\n' "$*"; }
ok()  { printf '  \033[32m✓\033[0m %s\n' "$*"; }
bad() { printf '  \033[31m✗\033[0m %s\n' "$*"; FAIL=$((FAIL + 1)); }

# ---------------------------------------------------------------- 基本面
say "进程与端口"
PID="$(lsof -nP -iTCP:"$PORT" -sTCP:LISTEN -t 2>/dev/null | head -1 || true)"
if [ -n "${PID:-}" ]; then
  ok ":$PORT 由 PID $PID 监听"
else
  bad ":$PORT 没有监听 —— 服务没起来"
fi

if curl -sf -m 3 "$BASE/healthz" >/dev/null 2>&1; then
  ok "/healthz 200"
else
  bad "/healthz 不通"
fi

# ---------------------------------------------------------------- 模型池
say "模型池（R-011 沙箱 / R-012 聚合）"
check() { # 名称 URL 断言
  if curl -s -m 8 -H "$AUTH" "$2" | python3 -c "$3" 2>/dev/null; then
    ok "$1"
  else
    bad "$1"
  fi
}

check "线路可读，密钥可解密" "$BASE/api/pool/lines" "
import json,sys
d=json.load(sys.stdin).get('data')
lines = d if isinstance(d,list) else (d or {}).get('lines', [])
assert lines, '没有线路'
assert any(l.get('hasKey') for l in lines), '所有线路 hasKey=false'
"

check "回收站 GET /api/pool/trash" "$BASE/api/pool/trash" "
import json,sys
d=json.load(sys.stdin).get('data')
assert d is not None
assert isinstance(d.get('entries'), list), 'entries 不是数组（null 会让模型池页崩）'
"

check "审计 GET /api/pool/audit" "$BASE/api/pool/audit" "
import json,sys
assert json.load(sys.stdin).get('data') is not None
"

check "stats.summary + latency + byProjectKind" "$BASE/api/pool/stats?days=7" "
import json,sys
s=(json.load(sys.stdin).get('data') or {})
assert 'summary' in s, '缺 summary'
for k in ('latency','byProjectKind','byModality','successRate'):
    assert k in s['summary'], 'summary 缺 ' + k
assert 'days' in s, 'days 结构被破坏'
"

# 真实账本里有没有数据（沙箱/生产分开记）
curl -s -m 8 -H "$AUTH" "$BASE/api/pool/stats?days=7" | python3 -c "
import json,sys
d=json.load(sys.stdin).get('data') or {}
s=d.get('summary')
if not s:
    print('  \033[90m·\033[0m 旧版本 stats 只有 days 结构，没有 summary（重启后会补上）')
else:
    print('  生产 %s tokens / %s 次调用 · 沙箱 %s tokens · 成功率 %s%%' % (
      s.get('totalTokens',0), s.get('calls',0), s.get('sandboxTokens',0),
      round((s.get('successRate') or 0)*100,1)))
" 2>/dev/null || true

# ---------------------------------------------------------------- 托管服务
say "托管服务"
SVC_JSON="$(curl -s -m 8 -H "$AUTH" "$BASE/api/services" 2>/dev/null || echo '')"
if [ -n "$SVC_JSON" ]; then
  echo "$SVC_JSON" | python3 -c "
import json,sys
base=sys.argv[1]
d=json.load(sys.stdin).get('data') or []
svcs = d if isinstance(d,list) else d.get('services',[])
need_start=[]
for s in svcs:
    r = s.get('runtime') or {}
    st = r.get('status','?')
    mark = '\033[32m●\033[0m' if st=='running' else '\033[90m○\033[0m'
    up = r.get('uptimeSec',0)
    print('  %s %-12s %-9s pid=%-7s up=%ss' % (mark, s.get('id'), st, r.get('pid',0), up))
    if s.get('mode')=='managed' and st!='running':
        need_start.append(s.get('id'))
# 治理台自己的 uptime 用来判断「是不是真的重启了」
me=[s for s in svcs if s.get('id')=='lingua-ops']
if me:
    up=(me[0].get('runtime') or {}).get('uptimeSec',0)
    if up > 180:
        print('  \033[33m! 治理台 uptime=%ss，看起来没换进程\033[0m' % up)
    else:
        print('  \033[32m✓ 治理台 uptime=%ss，确认是新进程\033[0m' % up)
if need_start:
    print('')
    print('  以下 managed 服务当前未运行（若重启前在跑，需要手动拉起 —— autoStart=false）：')
    for i in need_start:
        print('    curl -s -X POST -H \"Authorization: Bearer \$APP_API_TOKEN\" %s/api/services/%s/start' % (base, i))
" "$BASE" 2>/dev/null || bad "服务列表解析失败"
else
  bad "取不到 /api/services"
fi

# ---------------------------------------------------------------- 落盘产物
say "落盘产物"
[ -f data/pool/pool-state.json ] && ok "pool-state.json 存在（$(shasum -a 256 data/pool/pool-state.json | cut -c1-12)）" \
  || bad "pool-state.json 不见了"
for f in trash.json audit.jsonl; do
  if [ -f "data/pool/$f" ]; then
    ok "data/pool/$f 已生成"
  else
    printf '  \033[90m·\033[0m data/pool/%s 尚未生成（首次删除/恢复后才会创建，正常）\n' "$f"
  fi
done

# ---------------------------------------------------------------- 汇总
if [ "$FAIL" -eq 0 ]; then
  printf '\n\033[32m全部检查通过\033[0m\n'
  printf '最后人工确认一项：启动终端的首行日志里 "version" 应该是本次发布的版本号。\n'
  exit 0
fi
printf '\n\033[31m有 %s 项失败\033[0m —— 回滚见 AGENTS/HANDOFF.md 或 release.sh 输出里的回滚点\n' "$FAIL"
exit 1
