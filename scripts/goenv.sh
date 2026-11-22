#!/bin/sh
# Local toolchain shim: this machine has no system Go, so the workspace keeps its
# own copy under .tools/. Source this before building:  . scripts/goenv.sh
TOOLS="/Users/zhua/WorkBuddy/2026-11-22-18-07-57/.tools"
export GOROOT="$TOOLS/go"
export GOPATH="$TOOLS/gopath"
export GOCACHE="$TOOLS/gocache"
export GOTOOLCHAIN=local
export PATH="$GOROOT/bin:$PATH"
