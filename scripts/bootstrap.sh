#!/bin/sh
# Installs a local Go toolchain into .tools/go when the host has none.
# Keeps the console dependency-free: no Homebrew, no sudo, no global state.
set -e

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TOOLS="$ROOT/.tools"
GOBIN="$TOOLS/go/bin/go"

if [ -x "$GOBIN" ]; then
  echo "Go already present: $("$GOBIN" version)"
  exit 0
fi

if command -v go >/dev/null 2>&1; then
  echo "Using system Go: $(go version)"
  exit 0
fi

case "$(uname -m)" in
  arm64|aarch64) ARCH=arm64 ;;
  x86_64) ARCH=amd64 ;;
  *) echo "unsupported arch: $(uname -m)" >&2; exit 1 ;;
esac

# go.dev is not reachable from every network; the official China mirror serves
# the same artefacts. Try the upstream first, then fall back.
HOSTS="https://go.dev https://golang.google.cn"
VERSION=""
HOST=""
for h in $HOSTS; do
  VERSION="$(curl -fsSL --max-time 20 "$h/VERSION?m=text" 2>/dev/null | head -1)"
  if [ -n "$VERSION" ]; then HOST="$h"; break; fi
done
if [ -z "$VERSION" ]; then
  echo "无法获取 Go 版本号，请检查网络（已尝试: $HOSTS）" >&2
  exit 1
fi

echo "Downloading $VERSION darwin-$ARCH from $HOST ..."
mkdir -p "$TOOLS"
curl -fsSL --max-time 600 -o "$TOOLS/go.tgz" \
  "$HOST/dl/${VERSION}.darwin-${ARCH}.tar.gz"
tar -xzf "$TOOLS/go.tgz" -C "$TOOLS"
rm -f "$TOOLS/go.tgz"

"$GOBIN" version
echo "工具链已就绪，后续请使用: . scripts/goenv.sh"
