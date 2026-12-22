#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Write the output of the global query phase (zz_gone_queries.go: world query
# methods and registrations of queries from other packages) next to the
# sources. Modules that plain go build compiles, as those of test/gone/testdata,
# keep these files in git; the gone driver makes them itself and passes them to
# go build through an overlay. Run by hand after a change of the entities or
# queries: test.sh does not call this script.
#
# Usage: gone/scripts/ecs-querygen.sh [module-root ...]
# Default modules: test/gone/testdata/ecs-demo and test/gone/testdata/mod.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"

if [ ! -x "$gobin" ]; then
	echo "ecs-querygen.sh: toolchain is not built: $gobin" >&2
	exit 1
fi
if [ "$#" -eq 0 ]; then
	set -- "$root/test/gone/testdata/ecs-demo" "$root/test/gone/testdata/mod"
fi

. "$root/gone/scripts/env.sh"
export GO111MODULE=on

# The module is copied: the driver writes its state and the manifest of the
# editor into the module it works on. In a new cache the generated files are
# those of this module only, under <module key>/queries, laid out as the
# packages are.
work=$(mktemp -d "${TMPDIR:-/tmp}/gone-querygen.XXXXXX")
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

n=0
for target in "$@"; do
	n=$((n + 1))
	mkdir "$work/$n"
	cp -R "$target/." "$work/$n/mod"
	rm -rf "$work/$n/mod/.gone"
	(
		cd "$work/$n/mod"
		GONE_CACHE="$work/$n/cache" "$root/bin/gone$goexe" overlay ./...
	) >"$work/log" 2>&1 || {
		cat "$work/log" >&2
		exit 1
	}
	(cd "$target" && find . -name zz_gone_queries.go) >"$work/old"
	(cd "$work/$n/cache"/*/queries && find . -name zz_gone_queries.go) >"$work/new"
	# A package that needs no file any more. Other directories, as the output
	# of ecs-dump.sh, have no .gone files and are left alone.
	while IFS= read -r f; do
		grep -qxF "$f" "$work/new" && continue
		set -- "$target/${f%/*}"/*.gone
		[ ! -e "$1" ] || rm "$target/$f"
	done <"$work/old"
	while IFS= read -r f; do
		cp "$work/$n/cache"/*/queries/"$f" "$target/$f"
	done <"$work/new"
	echo "ecs-querygen.sh: $target: $(grep -c . "$work/new" || true) files"
done
