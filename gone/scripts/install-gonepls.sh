#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Install gonepls, the language server of .gone files, into bin/ next to
# bin/go. It is built from the tools submodule (tools/gopls/gonepls) with the
# go command of this tree, so it always matches this compiler and driver.
#
# This is a local `go install`: the fork's modules keep their upstream paths
# (golang.org/x/tools/...) and a replace directive, which `go install
# path@version` would refuse. The VS Code extension runs the same command
# (Gone: Install/Update gonepls) in a checkout, and a GONE installer puts
# the result into its bin/, see gone/doc/15.editor.md.
#
# Module dependencies are fetched through the usual GOPROXY on the first run;
# after that they come from the module cache.
#
# Usage: gone/scripts/install-gonepls.sh

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
mod="$root/tools/gopls"

gobin="$root/bin/go"
if [ ! -x "$gobin" ] && [ -x "$gobin.exe" ]; then
	gobin="$gobin.exe"
fi
if [ ! -x "$gobin" ]; then
	echo "install-gonepls.sh: toolchain is not built: run gone/scripts/rebuild.sh" >&2
	exit 1
fi
if [ ! -f "$mod/gonepls/main.go" ]; then
	echo "install-gonepls.sh: no tools submodule at $root/tools" >&2
	echo "install-gonepls.sh: run: git -C $root submodule update --init tools" >&2
	exit 1
fi

export GOROOT="$root"
export PATH="$root/bin:$PATH"
export GOBIN="$root/bin"
export GOTOOLCHAIN=local
export GO111MODULE=on
export GOWORK=off
: "${GOCACHE:=${TMPDIR:-/tmp}/gone-gocache}"
export GOCACHE
mkdir -p "$GOCACHE"

(cd "$mod" && "$gobin" install ./gonepls)
echo "install-gonepls.sh: ok ($("$root/bin/gonepls" version 2>/dev/null | head -1))"
