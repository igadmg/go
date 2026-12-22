#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Run the ECS console-project benchmark (10k entities) with the forked
# toolchain. This is a baseline for the real ecs-storage comparison in slice E.
# Run by hand: test.sh does not call this script.
#
# Usage: gone/scripts/ecs-bench.sh [benchtime] [go test flags...]
#   e.g. gone/scripts/ecs-bench.sh 500ms -count=10
#        gone/scripts/ecs-bench.sh 300ms -bench BenchmarkMoverUpdate -count=3

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"
mod="$root/test/gone/testdata/ecs-demo"
benchtime="${1:-300ms}"
shift || true

if [ ! -x "$gobin" ]; then
	echo "ecs-bench.sh: toolchain is not built: $gobin" >&2
	echo "ecs-bench.sh: run: $root/gone/scripts/rebuild.sh" >&2
	exit 1
fi

. "$root/gone/scripts/env.sh"
export GO111MODULE=on
# GONE sources are .gone files: no build tag is needed.

cd "$mod"
exec "$gobin" test -vet=off -run '^$' -bench . -benchtime="$benchtime" "$@"
