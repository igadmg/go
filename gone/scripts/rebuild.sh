#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Rebuild the GONE toolchain (bin/go, bin/gofmt, pkg/tool) from src.
#
# bin/ is git-ignored, so git pull/rebase never updates bin/go. After a pull
# that touches cmd/compile or the GONE standard packages (ecs, bits, ...) the
# demo and test scripts would silently keep using the old compiler. Run this
# script after such a pull, before ecs-demo.sh/test.sh.
#
# The bootstrap toolchain is the usual one for make.bash: $GOROOT_BOOTSTRAP,
# or the `go` command found in $PATH. Nothing is downloaded and nothing is
# installed into the system.
#
# Usage: gone/scripts/rebuild.sh [--quiet]
#   --quiet  keep make.bash output and show it only if the build fails.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
src="$root/src"

quiet=0
while [ $# -gt 0 ]; do
	case "$1" in
	-q | --quiet)
		quiet=1
		;;
	-h | --help)
		echo "usage: $0 [--quiet]"
		exit 0
		;;
	*)
		echo "usage: $0 [--quiet]" >&2
		exit 2
		;;
	esac
	shift
done

if [ ! -f "$src/make.bash" ]; then
	echo "rebuild.sh: not a Go source tree: $src" >&2
	exit 1
fi

# Keep build artifacts in a writable temp area: the sandbox may mount the
# default ~/.cache/go-build read-only.
: "${GOCACHE:=${TMPDIR:-/tmp}/gone-gocache}"
export GOCACHE
mkdir -p "$GOCACHE"

build() {
	case "$(uname -s)" in
	MINGW* | MSYS* | CYGWIN*)
		# make.bash refuses to run under MinGW/MSYS.
		# .\make.bat, not make.bat: with NoDefaultCurrentDirectoryInExePath
		# set, cmd does not look for commands in the current directory.
		(cd "$src" && cmd //c '.\make.bat')
		;;
	*)
		(cd "$src" && ./make.bash)
		;;
	esac
}

if [ "$quiet" -eq 1 ]; then
	log=$(mktemp)
	trap 'rm -f "$log"' EXIT HUP INT TERM
	if ! build >"$log" 2>&1; then
		cat "$log" >&2
		echo "rebuild.sh: the toolchain build failed; bin/go was not updated" >&2
		exit 1
	fi
else
	if ! build; then
		echo "rebuild.sh: the toolchain build failed; bin/go was not updated" >&2
		exit 1
	fi
fi

gobin="$root/bin/go"
if [ ! -x "$gobin" ] && [ -x "$gobin.exe" ]; then
	gobin="$gobin.exe"
fi
if [ ! -x "$gobin" ]; then
	echo "rebuild.sh: $root/bin/go was not installed" >&2
	exit 1
fi

echo "rebuild.sh: ok ($("$gobin" version))"
