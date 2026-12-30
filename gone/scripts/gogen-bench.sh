#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Run the gogen-ecs MoverUpdate benchmarks on the same four components as
# test/gone/testdata/ecs-demo and compare them with GONE.
# Run by hand: test.sh does not call this script.
#
# Usage: gone/scripts/gogen-bench.sh [benchtime] [count] [bench regexp]
#   default: 200ms 10 '^BenchmarkMover(Update|Iterate|UpdateComponents|UpdateEnum)$'
#
#   MENGINE      mengine tree (default: ../mengine next to GONE). If it has no
#                pkg/gogen-test (main_gone pruned it), MENGINE_REF is exported
#                from its git repository, submodules included, and the gogen
#                generators are expanded with go generate.
#   MENGINE_REF  ref to export in that case (default: main).
#   BENCH_OUT    if set, gogen.txt and gone.txt are kept there.
#
# benchstat compares the two sides when it is on PATH; without it the script
# prints the minimum of each benchmark. On a hybrid CPU pin the run to the
# P-cores (see gone/doc/07.performance.md).
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"
mengine=${MENGINE:-$root/../mengine}
ref=${MENGINE_REF:-main}
benchtime=${1:-200ms}
count=${2:-10}
bench=${3:-'^BenchmarkMover(Update|Iterate|UpdateComponents|UpdateEnum)$'}
fixture="$root/test/gone/gogen-diff/bench-gogen"

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
# The Windows go command cannot read MSYS paths such as /tmp/... inside
# go.work, nor an 8.3 short name (TMP is often one): give it the native
# long path.
if command -v cygpath >/dev/null 2>&1; then
	work=$(cygpath -m -l "$work")
	mengine=$(cygpath -m -l "$mengine")
fi
[ -x "$gobin" ] || [ -x "$gobin.exe" ] || { echo "gogen-bench.sh: build the toolchain first" >&2; exit 1; }
[ -d "$mengine" ] || { echo "gogen-bench.sh: set MENGINE" >&2; exit 1; }

# GOTOOLCHAIN=local from env.sh: a go line in a mengine go.mod must not
# switch the generators to another installed Go.
. "$root/gone/scripts/env.sh"
export GO111MODULE=on

if [ ! -d "$mengine/pkg/gogen-test" ]; then
	git -C "$mengine" rev-parse --verify -q "$ref^{commit}" >/dev/null ||
		{ echo "gogen-bench.sh: $mengine has no pkg/gogen-test and no $ref" >&2; exit 1; }
	echo "gogen-bench.sh: exporting mengine $ref" >&2
	src=$mengine
	mengine="$work/mengine"
	mkdir -p "$mengine"
	git -C "$src" archive "$ref" | tar -x -C "$mengine"
	# Submodules come from the stores in .git/modules; --work-tree overrides
	# their core.worktree, which points into the checkout of another branch.
	git -C "$src" ls-tree -r "$ref" | awk '$2 == "commit" { print $3, $4 }' |
		while read -r commit path; do
			store="$src/.git/modules/$path"
			[ -d "$store" ] || continue
			mkdir -p "$mengine/$path"
			if git --git-dir="$store" --work-tree="$mengine/$path" cat-file -e "$commit^{commit}" 2>/dev/null; then
				git --git-dir="$store" --work-tree="$mengine/$path" archive "$commit" |
					tar -x -C "$mengine/$path" 2>/dev/null || true
			fi
		done
	[ -d "$mengine/pkg/gogen-test/core" ] ||
		{ echo "gogen-bench.sh: pkg/gogen-test of $ref is not in $src/.git/modules" >&2; exit 1; }
	cp "$mengine/go.work.in" "$mengine/go.work"
	# The generators are .go.el templates; msh.build.sh expands them the same way.
	(
		cd "$mengine"
		for p in gogen gogen-ecs gogen-gog gogen-lazy gogen-net; do
			"$gobin" generate "./pkg/$p"
		done
	)
fi

cp -a "$mengine/pkg/gogen-test" "$work/gogen-test"
mkdir -p "$work/gogen-test/bench"
cp "$fixture"/*.go "$work/gogen-test/bench"/
cat >"$work/go.work" <<WORK
go 1.27
use (
	./gogen-test
	$mengine/pkg/gamemath
	$mengine/pkg/goecs
	$mengine/pkg/goex
	$mengine/pkg/xiter
)
WORK
(
	cd "$mengine"
	"$gobin" build -o "$work/gogen-bin" ./cmd/gogen
)
(
	cd "$work/gogen-test/bench"
	export GOWORK="$work/go.work"
	"$work/gogen-bin" -ecs -force . >/dev/null
	# The gogen-ecs template references a log package its source does not
	# import; replace those two calls for this benchmark only.
	sed -i 's/log\.Panic(/panicf(/g; s/log\.Warning("Possible Slowdown here!!!")/\/\/ warning/' 0.gen_ecs.go
	cat >panicf.go <<'GO'
package bench

import "fmt"

func panicf(format string, args ...any) { panic(fmt.Sprintf(format, args...)) }
GO
	"$gobin" test -vet=off -run '^$' -bench "$bench" -benchtime="$benchtime" -count="$count" >"$work/gogen.txt"
)
"$root/gone/scripts/ecs-bench.sh" "$benchtime" -run '^$' -bench "$bench" -count="$count" >"$work/gone.txt" 2>&1 ||
	{ cat "$work/gone.txt" >&2; exit 1; }
if [ -n "${BENCH_OUT:-}" ]; then
	mkdir -p "$BENCH_OUT"
	cp "$work/gogen.txt" "$work/gone.txt" "$BENCH_OUT"/
fi
sed 's/^pkg:.*/pkg: bench/' "$work/gogen.txt" >"$work/gogen-n.txt"
sed 's/^pkg:.*/pkg: bench/' "$work/gone.txt" >"$work/gone-n.txt"
if command -v benchstat >/dev/null 2>&1; then
	benchstat "$work/gogen-n.txt" "$work/gone-n.txt"
else
	echo "gogen-bench.sh: no benchstat on PATH; minimum ns/op of $count runs" >&2
	printf "%-34s %14s %14s\n" benchmark gogen gone
	awk '
		/^Benchmark/ {
			n = $1; sub(/-[0-9]+$/, "", n)
			side = FILENAME ~ /gogen-n/ ? "gogen" : "gone"
			k = n SUBSEP side
			if (!(k in min) || $3 + 0 < min[k]) min[k] = $3 + 0
			names[n] = 1
		}
		END {
			for (n in names) {
				g = (n SUBSEP "gogen") in min ? sprintf("%.0f", min[n, "gogen"]) : "-"
				o = (n SUBSEP "gone") in min ? sprintf("%.0f", min[n, "gone"]) : "-"
				printf "%-34s %14s %14s\n", n, g, o
			}
		}' "$work/gogen-n.txt" "$work/gone-n.txt" | sort
fi
