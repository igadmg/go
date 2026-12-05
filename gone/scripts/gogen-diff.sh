#!/bin/sh
# Compare the ecs:"a" accessors of the GONE port with gogen-ecs output.
#
# Usage: gone/scripts/gogen-diff.sh [--check-only]
#   MENGINE  path to the mengine tree (default: ../mengine next to GONE)
#   --check-only  do not build gogen; compare GONE with expected.txt
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"
fixture="$root/test/gone/gogen-diff"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
# Keep build artifacts writable even when the sandbox mounts the default
# ~/.cache/go-build read-only.
: "${GOCACHE:=$work/gocache}"
export GOCACHE
mkdir -p "$GOCACHE"

[ -x "$gobin" ] || { echo "gogen-diff.sh: build the toolchain first" >&2; exit 1; }

# GONE: materialize the port and keep the generated declarations.
cp -a "$fixture/gone" "$work/gone"
(
	cd "$work/gone"
	export GOROOT="$root" GO111MODULE=on GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off GOCACHE
	"$gobin" build -gcflags=example.com/gonediff=-gone-write-gen="$work/gone-gen" ./...
)
# Entity accessors only: gogen also emits the standard ECS API and query
# rows, which GONE names differently or declares explicitly.
grep -hE '^func \(e [A-Za-z0-9_]+\) ' \
	"$work"/gone-gen/example.com_gonediff/*.go 2>/dev/null |
	grep -v 'Query)' |
	grep -vE ' (Allocate|AllocateBlock|Clear|ClearSaveRefs|EcsDesc|EcsFields|Free|FreeAll|Enum|Each|IsValid|Len|Load|Make|Ref|RefFromId|Restore|Save|Store|TypeId|TypeName)\(' |
	sed 's/ {$//; s/ecs\.Seq\[/iter.Seq[/g' | sort >"$work/gone.txt"

check_only=0
[ "${1:-}" = "--check-only" ] && check_only=1
mengine=${MENGINE:-$root/../mengine}
if [ "$check_only" -eq 0 ] && [ -d "$mengine/cmd/gogen" ]; then
	cp -a "$fixture/gogen" "$work/gogen"
	gogen_ok=1
	if ! (
		cd "$mengine"
		export GO111MODULE=on GOPROXY=off GOSUMDB=off GOCACHE
		go build -o "$work/gogen-bin" ./cmd/gogen
	); then
		echo "gogen-diff.sh: cannot build gogen; checking the recorded baseline" >&2
		gogen_ok=0
	fi
	if [ "$gogen_ok" -eq 1 ] && ! (
		cd "$work/gogen"
		export GO111MODULE=on GOPROXY=off GOSUMDB=off GOCACHE
		"$work/gogen-bin" -ecs -force .
	); then
		echo "gogen-diff.sh: gogen failed; checking the recorded baseline" >&2
		gogen_ok=0
	fi
	if [ "$gogen_ok" -eq 1 ]; then
		grep -hE '^func \(e [A-Za-z0-9_]+\) ' \
			"$work"/gogen/0.gen_ecs.go 2>/dev/null |
			grep -v 'Query)' |
			grep -vE ' (Allocate|AllocateBlock|Clear|ClearSaveRefs|EcsDesc|EcsFields|Free|FreeAll|Enum|Each|IsValid|Len|Load|Make|Ref|RefFromId|Restore|Save|Store|TypeId|TypeName)\(' |
			sed 's/ {$//; s/ecs\.Seq\[/iter.Seq[/g' | sort >"$work/gogen.txt"
		if ! diff -u "$work/gogen.txt" "$work/gone.txt"; then
			echo "gogen-diff.sh: GONE and gogen-ecs accessors differ" >&2
			exit 1
		fi
		echo "gogen-diff.sh: ok (gogen and GONE agree)"
		exit 0
	fi
fi

sort "$fixture/expected.txt" >"$work/expected.txt"
if ! diff -u "$work/expected.txt" "$work/gone.txt"; then
	echo "gogen-diff.sh: GONE accessors differ from the recorded gogen baseline" >&2
	exit 1
fi
echo "gogen-diff.sh: ok (GONE matches the recorded gogen baseline)"
