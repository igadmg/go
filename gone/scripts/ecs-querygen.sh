#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Global query phase: read 0.gone_meta.json files and generate world query
# methods and package query registrations for imported queries.
#
# The gone driver runs this phase automatically after materialization and feeds
# the generated files through an overlay ($GOCACHE/gone/<module>/queries).
# This script remains for manual runs; it writes next to the sources.
#
# Usage: gone/scripts/ecs-querygen.sh [target-root ...]
# Default targets: test/gone/testdata/ecs-demo and test/gone/testdata/mod.
#
# The compiler generates the metadata during a normal GONE build.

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

export GOROOT="$root"
export PATH="$root/bin:$PATH"
export GO111MODULE=off
: "${GOCACHE:=${TMPDIR:-/tmp}/gone-gocache}"
export GOCACHE
mkdir -p "$GOCACHE"

tmp=$(mktemp "${TMPDIR:-/tmp}/gone-querygen.XXXXXX")
trap 'rm -f "$tmp"' EXIT INT TERM

(cd "$root" && "$gobin" build -o "$tmp" ./gone/tools/querygen)
for target in "$@"; do
	"$tmp" -root "$target"
done
