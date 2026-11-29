#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Dump the code generated for the console ECS project.
#
# Usage: ecs-dump.sh [DIR] [--stdout]
#
# DIR defaults to test/gone/testdata/ecs-demo/gen. It is left in place so the
# generated files can be inspected or diffed; add it to .gitignore when using a
# different path inside the tree.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"
mod="$root/test/gone/testdata/ecs-demo"
out=""
show=0

for arg in "$@"; do
	case "$arg" in
	--stdout) show=1 ;;
	-*) echo "ecs-dump.sh: unknown option: $arg" >&2; exit 2 ;;
	*)
		if [ -n "$out" ]; then
			echo "ecs-dump.sh: only one output directory is allowed" >&2
			exit 2
		fi
		out=$arg
		;;
	esac
done

if [ -z "$out" ]; then
	out="$mod/gen"
fi
case "$out" in
/*) ;;
*) out="$root/$out" ;;
esac

if [ ! -x "$gobin" ]; then
	echo "ecs-dump.sh: toolchain is not built: $gobin" >&2
	echo "ecs-dump.sh: run: (cd $root/src && ./make.bash)" >&2
	exit 1
fi

mkdir -p "$out"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM

export GOROOT="$root"
export PATH="$root/bin:$PATH"
: "${GOCACHE:=${TMPDIR:-/tmp}/gone-gocache}"
export GOCACHE
mkdir -p "$GOCACHE"
export GO111MODULE=on
export GOFLAGS=-tags=gone
export GOTOOLCHAIN=local
export GOPROXY=off
export GOSUMDB=off

# The package path is the module path from ecs-demo/go.mod.
(
	cd "$mod"
	"$gobin" build -gcflags="gone.test/ecsdemo=-gone-dump-gen=$out" -o "$work/ecsdemo" .
)

files=$(find "$out" -type f -name '*.go' | sort)
if [ -z "$files" ]; then
	echo "ecs-dump.sh: no generated files in $out" >&2
	exit 1
fi

printf 'Generated files in %s:\n' "$out"
printf '%s\n' "$files"

if [ "$show" -eq 1 ]; then
	for f in $files; do
		printf '\n===== %s =====\n' "$f"
		cat "$f"
	done
fi
