#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Compare the ecs:"a" accessors of the GONE port with expected.txt, the
# recorded output of gogen-ecs for the same declarations.
#
# Usage: gone/scripts/gogen-diff.sh [--check-only]
#   --check-only  accepted for test.sh; there is no other mode
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"
fixture="$root/test/gone/gogen-diff"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM

[ -x "$gobin" ] || { echo "gogen-diff.sh: build the toolchain first" >&2; exit 1; }
. "$root/gone/scripts/env.sh"
export GO111MODULE=on

# GONE: materialize the port and keep the generated declarations.
cp -a "$fixture/gone" "$work/gone"
(
	cd "$work/gone"
	"$gobin" build -gcflags=example.com/gonediff=-gone-dump-gen="$work/gone-gen" ./...
)
# Accessors only: the baseline leaves out the standard ECS API of gogen and
# its implicit <Entity>Query rows.
# Locals of generated functions carry their generator's prefix (D70).
cat "$work"/gone-gen/example.com_gonediff/*.go 2>/dev/null |
	sed -E 's/_gone_[a-z]+_//g' |
	grep -E '^func \([eq] [A-Za-z0-9_]+\) ' |
	grep -vE ' (Allocate|AllocateBlock|Clear|ClearSaveRefs|Dispose|EcsAccess|EcsDesc|EcsFields|Free|FreeAll|Enum|Each|Get|IsValid|Len|Load|Make|Ref|RefFromId|Restore|Save|Store|TypeId|TypeName)\(' |
	sed -E 's/^func \([eq] ([A-Za-z0-9_]+)\)/func (e \1)/; s/ \{$//; s/ecs\.Seq\[/iter.Seq[/g' | sort >"$work/gone.txt"

sort "$fixture/expected.txt" >"$work/expected.txt"
if ! diff -u "$work/expected.txt" "$work/gone.txt"; then
	echo "gogen-diff.sh: GONE accessors differ from the recorded gogen baseline" >&2
	exit 1
fi
echo "gogen-diff.sh: ok (GONE matches the recorded gogen baseline)"
