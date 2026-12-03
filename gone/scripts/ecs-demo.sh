#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Build and run the console ECS sample with the forked toolchain, then compare
# its output with test/gone/testdata/ecs-demo/expected.txt.
#
# The sample uses GONE entity/component/query declarations and the in-compiler
# ECS generator; it needs no raylib and no network.
#
# Usage: ecs-demo.sh [--quiet]
#   --quiet  only check the output; do not print it.

set -eu

quiet=0
case "${1:-}" in
"") ;;
-q | --quiet) quiet=1 ;;
-h | --help)
	echo "usage: $0 [--quiet]"
	exit 0
	;;
*)
	echo "usage: $0 [--quiet]" >&2
	exit 2
	;;
esac

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"
mod="$root/test/gone/testdata/ecs-demo"
expected="$mod/expected.txt"

if [ ! -x "$gobin" ]; then
	echo "ecs-demo.sh: toolchain is not built: $gobin" >&2
	echo "ecs-demo.sh: run: $root/gone/scripts/rebuild.sh" >&2
	exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM

export GOROOT="$root"
export PATH="$root/bin:$PATH"
: "${GOCACHE:=${TMPDIR:-/tmp}/gone-gocache}"
export GOCACHE
mkdir -p "$GOCACHE"
export GO111MODULE=on
# GONE sources are .gone files: no build tag is needed.
export GOTOOLCHAIN=local
export GOPROXY=off
export GOSUMDB=off

(
	cd "$mod"
	"$gobin" run .
) >"$work/out.txt" 2>"$work/err.txt" || {
	cat "$work/err.txt" >&2
	exit 1
}

if ! diff -u "$expected" "$work/out.txt"; then
	echo "ecs-demo.sh: output differs from expected.txt" >&2
	exit 1
fi

if [ "$quiet" -eq 0 ]; then
	cat "$work/out.txt"
fi

# Storage save/load round-trip, including typed refs.
(
	cd "$mod"
	"$gobin" test -vet=off -run '^TestWorldSaveLoad$' . >/dev/null
)

echo "ecs-demo.sh: ok"
