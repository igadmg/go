#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Local test suite for the GONE toolchain.
#
# It never touches the network and never requires root. The toolchain must be
# built first:
#
#   gone/scripts/rebuild.sh
#
# The suite is a list of jobs (job_<name> below) that do not depend on each
# other and run at the same time. Each job writes its own log; the logs of the
# failed jobs are printed at the end. Two jobs must never write to the same
# directory of the tree: checks that share one belong in one job.
#
# The job gonepls needs the tools submodule and is skipped without it. Its
# module dependencies come from the module cache; if they are not there yet,
# run once: (cd tools/gopls && go mod download)
#
# Usage: gone/scripts/test.sh [-j N] [job ...]
#   -j N   run at most N jobs at a time (default: a quarter of the CPUs, 2 to
#          8; every job runs a parallel go command itself).
#   -l     list the jobs and exit.
#   job    run only these jobs.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"
gonebin="$root/bin/gone" # tests everything outside GOROOT/src
self="$root/gone/scripts/test.sh"

# The longest jobs come first, so that none of them is left to run alone.
all="types driver-fast gonepls api driver-cache driver ext extdemo hooks std
frontend cmdgo gogtest goginput lang state-files gogen-diff ecs-demo tools
install"

# The slowest tests of cmd/gone, in jobs of their own. The job driver runs
# every other test, so a new test needs no change here.
driver_fast='^Test(FastPath|NoFastPath|GeneratedImport|TestOnlyImport|UserOverlay|QueryWarnings)'
driver_cache='^(TestGeneratorCache|TestCacheOutput)$'

usage() {
	echo "usage: $0 [-j N] [-l] [job ...]"
}

# skip ends a job that cannot run here.
skip() {
	echo "$*"
	exit 77
}

# modtest runs "go test" of the module in $1 with the command $2.
modtest() (
	cd "$root/$1"
	GO111MODULE=on GOWORK=off "$2" test -count=1 ./...
)

job_hooks() {
	"$root/gone/scripts/check-hooks.sh" --enforce
}

# The compiler front end, and the std packages it and cmd/go read .gone with.
job_frontend() {
	"$gobin" test -count=1 cmd/compile/internal/gone/... \
		cmd/compile/internal/noder cmd/compile/internal/syntax \
		cmd/compile/internal/base cmd/compile/gonefmt \
		cmd/internal/objabi go/parser go/build
}

# With TestStdlib: std still type-checks (GONE syntax packages are skipped).
job_types() {
	"$gobin" test -count=1 go/types cmd/compile/internal/types2
}

# -short leaves out the tests that need the network.
job_cmdgo() {
	"$gobin" test -count=1 -short cmd/go/internal/work \
		cmd/go/internal/load cmd/go/internal/list cmd/go/internal/imports \
		cmd/go/internal/modindex cmd/go/internal/modload cmd/go/internal/fsys \
		cmd/cover cmd/gofmt &&
		"$gobin" test -count=1 cmd/go/internal/doc
}

job_api() {
	"$gobin" test -count=1 cmd/api
}

# The std packages added by GONE.
job_std() {
	"$gobin" test -count=1 ecs/...
	"$gobin" test -count=1 -tags ecscheck ecs
	"$gobin" vet ecs/... lazy xiter/... goex/... gamemath/... constraints
	GOARCH=386 "$gobin" build ecs/... # an int of 32 bits
	"$gobin" test -count=1 lazy xiter/... goex/... gamemath/... constraints
}

job_driver() {
	"$gobin" test -count=1 -skip "$driver_fast|$driver_cache" cmd/gone
}

job_driver_fast() {
	"$gobin" test -count=1 -run "$driver_fast" cmd/gone
}

job_driver_cache() {
	"$gobin" test -count=1 -run "$driver_cache" cmd/gone
}

job_tools() {
	echo "== querygen, gonedist"
	"$gobin" test -count=1 cmd/gone/internal/...
	(cd "$root" && "$gobin" test -count=1 ./gone/tools/gonedist)

	echo "== gone/scripts"
	sh "$root/gone/scripts/check-scripts.sh"

	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT

	echo "== gonefmt smoke test"
	cat >"$tmp/x.go" <<'EOT'
package x

type X struct {
	A int
}

func (x X) Get() int { return x.A }
EOT
	"$root/bin/gonefmt$goexe" "$tmp/x.go" >/dev/null

	echo "== go list -export of a package of .gone files only"
	# External generators type-check against this export data; a package with
	# no .go file used to get none, and its importers saw invalid types.
	mkdir -p "$tmp/goneonly/g"
	printf 'module m\n\ngo 1.27\n' >"$tmp/goneonly/go.mod"
	printf 'package g\n\nfunc F() int { return 1 }\n' >"$tmp/goneonly/g/g.gone"
	export_file=$(cd "$tmp/goneonly" && GO111MODULE=on \
		"$gobin" list -export -f '{{.Export}}' ./g)
	if [ -z "$export_file" ]; then
		echo "go list -export gave no export data for a .gone-only package"
		exit 1
	fi
}

# The external generators: unit tests, then the generated code of three
# modules.
job_ext() {
	modtest gone/ext "$gonebin"
}

job_extdemo() {
	"$root/gone/scripts/ext-demo.sh"
}

job_gogtest() {
	modtest test/gone/gogtest "$gonebin"
	(cd "$root/test/gone/gogtest" && "$gonebin" clean)
}

job_goginput() {
	modtest test/gone/goginput "$gonebin"
	(cd "$root/test/gone/goginput" && "$gonebin" clean)
}

# Golden files and behaviour of test/gone/testdata/mod. One job: both build
# that module, and a build may write its state files.
job_lang() {
	"$root/gone/scripts/golden.sh" check
	modtest test/gone/testdata/mod "$gonebin"
	(cd "$root/test/gone/testdata/mod" && "$gonebin" clean)
}

job_state_files() {
	"$root/gone/scripts/state-files.sh"
}

job_ecs_demo() {
	"$root/gone/scripts/ecs-demo.sh" --quiet
}

# The install and uninstall scripts, in a temporary directory.
job_install() {
	sh "$root/test/gone/install/check.sh"
}

# Accessors of game/np/ui, then the full API.
job_gogen_diff() {
	"$root/gone/scripts/gogen-diff.sh" --check-only
	"$root/test/gone/gogen-diff/full/check.sh"
}

# The language server: the packages that map .gone positions, and the GONE
# integration tests.
job_gonepls() {
	if [ ! -f "$root/tools/gopls/gonepls/main.go" ]; then
		skip "no tools submodule: git submodule update --init tools"
	fi
	# gopls takes no workspace folder with a short 8.3 name (USER~1), which
	# is how Windows may spell the temp directory.
	if command -v cygpath >/dev/null 2>&1; then
		TMP=$(cygpath -m -l "${TEMP:-/tmp}")
		TEMP=$TMP
		export TMP TEMP
	fi
	# No GOWORK=off here: tests of go.work files would see it.
	export GO111MODULE=on
	(cd "$root/tools" && "$gobin" test -count=1 ./internal/gonetext)
	cd "$root/tools/gopls"
	"$gobin" test -count=1 ./gonepls ./internal/analysis/gonecheck \
		./internal/cache ./internal/cache/parsego ./internal/protocol
	"$gobin" test -count=1 -run Gone ./internal/test/integration/misc
}

# The script calls itself for every job: "--run job" keeps the log and the
# result of "--job job". A separate process, because sh ignores set -e in a
# function whose status is tested.
case "${1:-}" in
--job)
	"job_$(printf %s "$2" | tr - _)"
	exit 0
	;;
--run)
	start=$(date +%s)
	rc=0
	sh "$self" --job "$2" >"$GONE_TEST_LOGS/$2.log" 2>&1 || rc=$?
	case $rc in
	0) result=ok note= ;;
	77) result=skip note=" ($(tail -n 1 "$GONE_TEST_LOGS/$2.log"))" ;;
	*) result=FAIL note= ;;
	esac
	echo "$result" >"$GONE_TEST_LOGS/$2.result"
	printf '%-4s  %-12s %4ss%s\n' "$result" "$2" $(($(date +%s) - start)) "$note"
	exit 0
	;;
esac

parallel=
while [ $# -gt 0 ]; do
	case "$1" in
	-j)
		parallel=${2:-}
		case "$parallel" in
		'' | *[!0-9]* | 0)
			usage >&2
			exit 2
			;;
		esac
		shift
		;;
	-l)
		printf '%s\n' $all
		exit 0
		;;
	-h | --help)
		usage
		exit 0
		;;
	-*)
		usage >&2
		exit 2
		;;
	*) break ;;
	esac
	shift
done
for job in "$@"; do
	case " $(echo $all) " in
	*" $job "*) ;;
	*)
		echo "test.sh: no job $job; the jobs are:" $all >&2
		exit 2
		;;
	esac
done
if [ $# -eq 0 ]; then
	set -- $all
fi

if [ ! -x "$gobin" ]; then
	echo "test.sh: toolchain is not built: $gobin" >&2
	echo "test.sh: run: $root/gone/scripts/rebuild.sh" >&2
	exit 1
fi

if [ -z "$parallel" ]; then
	cpus=$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 8)
	parallel=$((cpus / 4))
	if [ "$parallel" -lt 2 ]; then parallel=2; fi
	if [ "$parallel" -gt 8 ]; then parallel=8; fi
fi

. "$root/gone/scripts/env.sh"
export goexe
# The fork is a GOROOT tree, not a module. In module mode the go command
# refuses to resolve cmd/... packages ("not in std").
export GO111MODULE=off

GONE_TEST_LOGS=$(mktemp -d)
export GONE_TEST_LOGS
trap 'rm -rf "$GONE_TEST_LOGS"' EXIT
trap 'exit 130' HUP INT TERM

# What the jobs share is built before they start: the driver and gonefmt,
# which several of them run, and the std packages of GONE for the cache.
begin=$(date +%s)
echo "== build cmd/gone, gonefmt and the std packages of GONE"
"$gobin" build -o "$root/bin/gonefmt$goexe" cmd/compile/gonefmt
"$gobin" build -o "$root/bin/gone$goexe" cmd/gone
"$gobin" build ecs/... lazy xiter/... goex/... gamemath/... constraints

echo "== $# jobs, $parallel at a time"
printf '%s\n' "$@" | xargs -n 1 -P "$parallel" sh "$self" --run || true

failed=
skipped=
for job in "$@"; do
	# No result: the job was killed.
	case $(cat "$GONE_TEST_LOGS/$job.result" 2>/dev/null || true) in
	ok) ;;
	skip) skipped="$skipped $job" ;;
	*)
		failed="$failed $job"
		echo
		echo "== FAIL $job"
		cat "$GONE_TEST_LOGS/$job.log" 2>/dev/null || true
		;;
	esac
done

echo
if [ -n "$skipped" ]; then
	echo "== skipped:$skipped"
fi
if [ -n "$failed" ]; then
	echo "== FAILED:$failed (rerun: gone/scripts/test.sh$failed)"
	exit 1
fi
echo "== ok ($(($(date +%s) - begin))s)"
