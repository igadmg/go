#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Compare the full GONE port of pkg/gogen-test with the recorded gogen
# accessor baseline. GONE may generate extra accessors for fields inherited
# from embedded components (known-extra.txt); it must not miss or change any
# accessor gogen emits.
set -eu
export LC_ALL=C
root=$(CDPATH= cd -- "$(dirname -- "$0")/../../../.." && pwd)
gobin="$root/bin/go"
here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM
. "$root/gone/scripts/env.sh"

cp -a "$here/gone" "$work/gone"
(
	cd "$work/gone"
	export GO111MODULE=on
	"$gobin" build -gcflags=example.com/gonediff/...=-gone-dump-gen="$work/gen" ./...
)
(
	cd "$here/extract"
	export GO111MODULE=off
	"$gobin" build -o "$work/extract" .
)
# gogen called Dispose Defer (D139); the baseline is what it wrote.
"$work/extract" -src "$here/gone" -gen "$work/gen" |
	sed 's/) Dispose\([A-Z]\)/) Defer\1/' | LC_ALL=C sort -u >"$work/got.txt"
comm -23 "$here/expected.txt" "$work/got.txt" >"$work/missing.txt"
# DTO differences caused by ecs.Ref[T] saved as ecs.Id, embedded DTOs and the port's
# adjusted save tags are recorded, not silently ignored.
cat "$here/known-dto-diff.txt" "$here/known-storage-diff.txt" | LC_ALL=C sort >"$work/known-missing.txt"
comm -23 "$work/missing.txt" "$work/known-missing.txt" >"$work/unexplained-missing.txt"
if [ -s "$work/unexplained-missing.txt" ]; then
	echo "gogen-diff-full: GONE misses gogen API:" >&2
	cat "$work/unexplained-missing.txt" >&2
	exit 1
fi
# Every extra must be a recorded embedded-component accessor.
grep -vxF -f "$here/expected.txt" "$work/got.txt" | LC_ALL=C sort -u >"$work/extra.txt" || true
comm -23 "$work/extra.txt" "$here/known-extra.txt" >"$work/unexpected.txt"
if [ -s "$work/unexpected.txt" ]; then
	echo "gogen-diff-full: unexpected extra GONE accessors:" >&2
	cat "$work/unexpected.txt" >&2
	exit 1
fi
echo "gogen-diff-full.sh: ok ($(wc -l <"$here/expected.txt") gogen API lines, $(wc -l <"$work/extra.txt") known extras)"
