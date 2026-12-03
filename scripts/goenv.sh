#!/bin/sh
# Local toolchain shim: this machine has no system Go, so the repository keeps its
# own copy under .tools/ (installed by scripts/bootstrap.sh).
# Source this from the repository root (or from scripts/) before building:
#   . scripts/goenv.sh
# 被 source 时拿不到脚本自身路径，因此按当前目录推导；目录名不写死，搬迁后仍可用
_repo="$PWD"
case "$_repo" in */scripts) _repo="$(cd "$_repo/.." && pwd)" ;; esac
TOOLS="$_repo/.tools"
export GOROOT="$TOOLS/go"
export GOPATH="$TOOLS/gopath"
export GOCACHE="$TOOLS/gocache"
export GOTOOLCHAIN=local
export PATH="$GOROOT/bin:$PATH"
