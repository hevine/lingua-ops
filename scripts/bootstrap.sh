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

VERSION="$(curl -fsSL --max-time 20 'https://go.dev/VERSION?m=text' | head -1)"
if [ -z "$VERSION" ]; then
  echo "无法获取 Go 版本号，请检查网络" >&2
  exit 1
fi

echo "Downloading $VERSION darwin-$ARCH ..."
mkdir -p "$TOOLS"
curl -fsSL --max-time 600 -o "$TOOLS/go.tgz" \
  "https://go.dev/dl/${VERSION}.darwin-${ARCH}.tar.gz"
tar -xzf "$TOOLS/go.tgz" -C "$TOOLS"
rm -f "$TOOLS/go.tgz"

"$GOBIN" version
echo "工具链已就绪，后续请使用: . scripts/goenv.sh"
