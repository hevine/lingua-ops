#!/bin/sh
# 拆分提交的 hunk 等价校验（snapshot / check / clean）
#
# 解决的痛点：把一批工作区改动按 hunk 拆成多个提交时，人工看 diff 很容易漏一块——
# 尤其是「拆到一半把这块补到那个提交里」，最终结果看着像对的，其实少了改动。
# 本脚本用「快照 tree 哈希逐字节对比」把「没丢、没多」变成可自动判定的结论：
#
#   snapshot：动手拆之前跑。用临时索引把整棵工作树（含未跟踪文件、遵守 .gitignore）
#             固化成 tree 哈希，同时把跟踪文件的补丁备份到 .git/split-verify/。
#             不碰真实索引，不会打乱你已经暂存的内容。
#   check   ：拆完提交后跑。校验 ①工作区干净 ②HEAD 的 tree 与快照逐字节一致
#             ③HEAD 在快照基线之上 ④基线到 HEAD 之间无空提交。
#             加 --build 再对每个提交用临时 worktree 跑 `go build ./...`，
#             保证「每个提交都能独立编译」（对 bisect / revert 友好）。
#   clean   ：确认无误后删除快照。
#
# 用法（在项目根目录或任意位置均可）：
#   scripts/verify-split.sh snapshot
#   ... git add -p 分 hunk 暂存，逐个 git commit ...
#   scripts/verify-split.sh check            # 树哈希 + 提交结构校验
#   scripts/verify-split.sh check --build    # 额外逐提交编译校验
#   scripts/verify-split.sh clean
#
# 退出码：0 全部通过；1 校验失败（脚本会指出差异文件）；2 用法/环境错误。
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

if ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  echo "不是 git 仓库：$ROOT" >&2
  exit 2
fi

GITDIR="$(git rev-parse --absolute-git-dir)"
SNAP="$GITDIR/split-verify"
SNAP_TREE="$SNAP/expected.tree"
SNAP_BASE="$SNAP/base"
SNAP_PATCH="$SNAP/before.patch"
SNAP_MANIFEST="$SNAP/working-tree.txt"
SNAP_META="$SNAP/meta.txt"

say() { printf '\n\033[1m== %s ==\033[0m\n' "$*"; }
ok() { printf '  \033[32m✓\033[0m %s\n' "$*"; }
bad() { printf '  \033[31m✗\033[0m %s\n' "$*" >&2; }
die() { bad "$*"; exit 1; }
short() { printf '%s' "$1" | cut -c1-7; }

usage() {
  echo "用法：scripts/verify-split.sh snapshot | check [--build] | clean" >&2
}

# 优先系统 go，其次仓库内置工具链（无系统 Go 的机器上由 make bootstrap 安装）。
find_go() {
  if command -v go >/dev/null 2>&1; then
    command -v go
    return 0
  fi
  if [ -x "$ROOT/.tools/go/bin/go" ]; then
    echo "$ROOT/.tools/go/bin/go"
    return 0
  fi
  return 0
}

cmd_snapshot() {
  if [ -e "$SNAP_TREE" ]; then
    printf '  注意：已有旧快照，将被覆盖（旧快照基线 %s）\n' "$(short "$(cat "$SNAP_BASE" 2>/dev/null || echo unknown)")"
  fi

  say "快照当前工作树"
  BASE="$(git rev-parse HEAD)"
  BRANCH="$(git rev-parse --abbrev-ref HEAD)"

  # 用临时索引做 git add -A：得到「若此刻把所有改动一次性提交」应有的 tree 哈希。
  # 不碰真实索引，已暂存/未暂存的内容都留在原位，便于随后继续 git add -p。
  # 注意：临时索引必须是「不存在的路径」，mktemp 建出的空文件会被 git 当成损坏索引。
  TMPIDXDIR="$(mktemp -d "${TMPDIR:-/tmp}/split-verify-idx.XXXXXX")"
  TMPIDX="$TMPIDXDIR/index"
  if ! GIT_INDEX_FILE="$TMPIDX" git add -A; then
    rm -rf "$TMPIDXDIR"
    die "临时索引写入失败"
  fi
  TREE="$(GIT_INDEX_FILE="$TMPIDX" git write-tree)"
  rm -rf "$TMPIDXDIR"

  mkdir -p "$SNAP"
  printf '%s\n' "$TREE" > "$SNAP_TREE"
  printf '%s\n' "$BASE" > "$SNAP_BASE"
  # 备份补丁与工作树清单：只作对照/人工恢复用；等价性判定以 tree 哈希为准。
  git diff HEAD --binary > "$SNAP_PATCH"
  git status --porcelain --untracked-files=all > "$SNAP_MANIFEST"
  {
    printf 'created_at=%s\n' "$(date '+%Y-%m-%d %H:%M:%S')"
    printf 'branch=%s\n' "$BRANCH"
    printf 'base=%s\n' "$BASE"
    printf 'expected_tree=%s\n' "$TREE"
  } > "$SNAP_META"

  CHANGED="$(git status --porcelain --untracked-files=all | wc -l | tr -d ' ')"
  ok "基线提交 $(short "$BASE")（分支 ${BRANCH}）"
  ok "期望 tree ${TREE}（${CHANGED} 个改动路径）"
  if [ "$CHANGED" = "0" ]; then
    printf '  注意：工作区本来就没有改动，快照与 HEAD 相同，无需拆分。\n'
  fi
  printf '  快照目录：%s\n' "$SNAP"
  printf '  补丁备份：%s\n' "$SNAP_PATCH"
  printf '  下一步：git add -p 分 hunk 暂存并逐个提交，然后跑 check。\n'
}

cmd_check() {
  WANT_BUILD=0
  for arg in "$@"; do
    case "$arg" in
      --build) WANT_BUILD=1 ;;
      -h|--help) usage; exit 0 ;;
      *) printf '未知参数：%s\n' "$arg" >&2; usage; exit 2 ;;
    esac
  done

  [ -f "$SNAP_TREE" ] || die "没有找到快照（${SNAP_TREE}）。先跑 scripts/verify-split.sh snapshot"
  EXPECTED="$(cat "$SNAP_TREE")"
  BASE="$(cat "$SNAP_BASE")"
  FAILED=0

  say "1/5 工作区状态"
  DIRTY="$(git status --porcelain --untracked-files=all)"
  if [ -n "$DIRTY" ]; then
    printf '%s\n' "$DIRTY" | sed 's/^/    /'
    bad "工作区不干净：还有改动没进提交（或未处理的文件），处理完再校验"
    FAILED=1
  else
    ok "工作区干净"
  fi

  say "2/5 HEAD 与快照基线、tree 对比"
  if git merge-base --is-ancestor "$BASE" HEAD 2>/dev/null; then
    ok "HEAD 在快照基线 $(short "$BASE") 之上"
  else
    bad "HEAD 不在快照基线 $(short "$BASE") 之上（历史被改写过？）"
    FAILED=1
  fi
  HEAD_TREE="$(git rev-parse 'HEAD^{tree}')"
  if [ "$HEAD_TREE" = "$EXPECTED" ]; then
    ok "tree 逐字节一致：${HEAD_TREE}（无 hunk 丢失、无额外改动）"
  else
    bad "tree 不一致：期望 ${EXPECTED}，实际 ${HEAD_TREE}"
    printf '  差异文件（期望 → 实际，多/少的内容都在这里）：\n' >&2
    git diff --stat "$EXPECTED" "$HEAD_TREE" 2>/dev/null | sed 's/^/    /' >&2 || true
    git diff --name-status "$EXPECTED" "$HEAD_TREE" 2>/dev/null | sed 's/^/    /' >&2 || true
    FAILED=1
  fi

  say "3/5 提交结构（$(short "$BASE")..HEAD）"
  COUNT="$(git rev-list --count "$BASE..HEAD")"
  if [ "$COUNT" = "0" ]; then
    bad "还没有新提交：$(short "$BASE")..HEAD 为空"
    FAILED=1
  else
    ok "新增 $COUNT 个提交"
    for c in $(git rev-list --reverse "$BASE..HEAD"); do
      SUBJ="$(git log -1 --format='%s' "$c")"
      if [ -z "$(git diff-tree --no-commit-id --name-only -r "$c")" ]; then
        bad "$(short "$c") 是空提交：$SUBJ"
        FAILED=1
      else
        printf '    %s %s\n' "$(short "$c")" "$SUBJ"
      fi
    done
  fi

  if [ "$WANT_BUILD" = "1" ]; then
    say "4/5 逐提交编译校验（临时 worktree 中 go build ./...）"
    GOB="$(find_go)"
    if [ -z "$GOB" ]; then
      bad "找不到 go 工具链（先 make bootstrap 或安装 Go）"
      FAILED=1
    elif [ "$COUNT" = "0" ]; then
      printf '  没有可校验的新提交。\n'
    else
      for c in $(git rev-list --reverse "$BASE..HEAD"); do
        SUBJ="$(git log -1 --format='%s' "$c")"
        WTBASE="$(mktemp -d "${TMPDIR:-/tmp}/split-verify-wt.XXXXXX")"
        WT="$WTBASE/wt"
        if ! git worktree add --quiet --detach "$WT" "$c" >/dev/null 2>&1; then
          bad "$(short "$c") 创建临时 worktree 失败"
          rm -rf "$WTBASE"
          FAILED=1
          continue
        fi
        if (cd "$WT" && "$GOB" build ./... >/dev/null 2>&1); then
          ok "$(short "$c") 编译通过：$SUBJ"
        else
          bad "$(short "$c") 编译失败：$SUBJ"
          (cd "$WT" && "$GOB" build ./... 2>&1 | head -20 | sed 's/^/      /' >&2) || true
          FAILED=1
        fi
        git worktree remove --force "$WT" >/dev/null 2>&1 || rm -rf "$WT"
        rm -rf "$WTBASE"
      done
      git worktree prune >/dev/null 2>&1 || true
    fi
  else
    say "4/5 逐提交编译校验（跳过；加 --build 开启）"
  fi

  say "5/5 结论"
  if [ "$FAILED" = "0" ]; then
    ok "校验通过：所有改动都进了提交，且没有夹带多余内容"
    printf '  tree=%s  提交数=%s\n' "$EXPECTED" "$COUNT"
    printf '  确认后可运行 scripts/verify-split.sh clean 删除快照（补丁备份也会一并删除）。\n'
    exit 0
  fi

  bad "校验未通过（见上方 ✗ 项）"
  printf '  原始补丁备份在 %s，可对照恢复被漏掉的 hunk。\n' "$SNAP_PATCH" >&2
  printf '  若差异来自「故意不提交的改动」，请先提交或 stash 后再跑 check。\n' >&2
  exit 1
}

cmd_clean() {
  if [ -d "$SNAP" ]; then
    rm -rf "$SNAP"
    ok "已删除快照目录 $SNAP"
  else
    printf '没有快照可清理（%s 不存在）。\n' "$SNAP"
  fi
}

case "${1:-}" in
  snapshot)
    shift
    cmd_snapshot "$@"
    ;;
  check)
    shift
    cmd_check "$@"
    ;;
  clean)
    shift
    cmd_clean "$@"
    ;;
  -h|--help|help)
    usage
    exit 0
    ;;
  *)
    usage
    exit 2
    ;;
esac
