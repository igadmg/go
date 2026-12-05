#!/bin/sh
# Run the gogen-ecs MoverUpdate benchmark on the same four components as
# test/gone/testdata/ecs-demo and compare it with GONE through benchstat.
#
# Requires MENGINE (default: ../mengine) with its local module workspace.
# Usage: gone/scripts/gogen-bench.sh [benchtime] [count]
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"
mengine=${MENGINE:-$root/../mengine}
benchtime=${1:-200ms}
count=${2:-10}
fixture="$root/test/gone/gogen-diff/bench-gogen"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
: "${GOCACHE:=$work/cache}"
export GOCACHE
mkdir -p "$GOCACHE"
[ -x "$gobin" ] || { echo "gogen-bench.sh: build the toolchain first" >&2; exit 1; }
[ -d "$mengine/pkg/gogen-test" ] || { echo "gogen-bench.sh: set MENGINE" >&2; exit 1; }
command -v benchstat >/dev/null || { echo "gogen-bench.sh: benchstat is required" >&2; exit 1; }

cp -a "$mengine/pkg/gogen-test" "$work/gogen-test"
cp "$fixture"/*.go "$work/gogen-test/bench" 2>/dev/null || {
	mkdir -p "$work/gogen-test/bench"
	cp "$fixture"/*.go "$work/gogen-test/bench"
}
cp "$fixture/ecs.go" "$fixture/bench_test.go" "$fixture/init_test.go" "$work/gogen-test/bench"/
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
	export GOROOT="$root" PATH="$root/bin:$PATH" GO111MODULE=on GOPROXY=off GOSUMDB=off
	"$gobin" build -o "$work/gogen-bin" ./cmd/gogen
)
(
	cd "$work/gogen-test/bench"
	export GOROOT="$root" PATH="$root/bin:$PATH" GO111MODULE=on GOPROXY=off GOSUMDB=off GOWORK="$work/go.work"
	"$work/gogen-bin" -ecs -force . >/dev/null
	# The gogen-ecs template references a log package its source does not
	# import; replace those two calls for this benchmark only.
	sed -i 's/log\.Panic(/panicf(/g; s/log\.Warning("Possible Slowdown here!!!")/\/\/ warning/' 0.gen_ecs.go
	cat >panicf.go <<'GO'
package bench

import "fmt"

func panicf(format string, args ...any) { panic(fmt.Sprintf(format, args...)) }
GO
	"$gobin" test -vet=off -run '^$' -bench '^BenchmarkMoverUpdate$' -benchtime="$benchtime" -count="$count" >"$work/gogen.txt"
)
"$root/gone/scripts/ecs-bench.sh" "$benchtime" -run '^$' -bench '^BenchmarkMoverUpdate$' -count="$count" >"$work/gone.txt" 2>&1
sed 's/^pkg:.*/pkg: bench/' "$work/gogen.txt" >"$work/gogen-n.txt"
sed 's/^pkg:.*/pkg: bench/' "$work/gone.txt" >"$work/gone-n.txt"
benchstat "$work/gogen-n.txt" "$work/gone-n.txt"
