#!/bin/sh
# Local toolchain shim: this machine has no system Go, so the workspace keeps its
# own copy under .tools/. Source this before building:  . scripts/goenv.sh
# 路径由当前目录推导（在仓库根或 scripts/ 下 source 都行），不写死绝对路径，目录搬迁后仍可用
_repo="$PWD"
case "$_repo" in */scripts) _repo="$(cd "$_repo/.." && pwd)" ;; esac
TOOLS="$(cd "$_repo/.." && pwd)/.tools"
export GOROOT="$TOOLS/go"
export GOPATH="$TOOLS/gopath"
export GOCACHE="$TOOLS/gocache"
export GOTOOLCHAIN=local
export PATH="$GOROOT/bin:$PATH"
