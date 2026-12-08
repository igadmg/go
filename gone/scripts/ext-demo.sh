#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# End-to-end check of the external generator pipeline: the gone driver
# materializes a .gone package, runs gone.ext/gog and gone.ext/net, and the
# generated files are compiled and tested by the GONE toolchain.
#
# Usage: gone/scripts/ext-demo.sh [--quiet]

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"
demo="$root/test/gone/extdemo"

if [ ! -x "$gobin" ]; then
	echo "ext-demo.sh: toolchain is not built: $gobin" >&2
	echo "ext-demo.sh: run: $root/gone/scripts/rebuild.sh" >&2
	exit 1
fi

. "$root/gone/scripts/env.sh"
export GO111MODULE=on
export GOWORK=off

# Built every run: go build is a no-op when cmd/gone is up to date, and a
# driver left from an older tree would test old code.
driver="$root/bin/gone$goexe"
"$gobin" build -o "$driver" cmd/gone

cd "$demo"

# The driver runs the generators; the go command then builds the generated
# files. No msh generate and no network.
"$driver" generate ./...

# Generation must be deterministic and idempotent: a second run keeps the
# same bytes (and normally the same mtimes, so the go build cache stays warm).
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
for f in 0.gen_gog.go 0.gen_net.go only/0.gen_gog.go cmd/app/0.gen_gog.go; do
	if [ -f "$f" ]; then
		mkdir -p "$tmp/$(dirname "$f")"
		cp "$f" "$tmp/$f"
	fi
done
"$driver" generate ./...
for f in 0.gen_gog.go 0.gen_net.go only/0.gen_gog.go cmd/app/0.gen_gog.go; do
	if [ -f "$tmp/$f" ]; then
		diff -u "$tmp/$f" "$f"
	fi
done

"$driver" test -count=1 ./...

# Leave the tree as found: the generated files are disposable.
"$driver" clean >/dev/null
