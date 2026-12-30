#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Golden-test the GONE compiler front-end on test/gone/testdata/mod.
#
# The package there mixes plain Go with GONE declarations. We build it with the
# forked toolchain while asking the compiler to dump:
#   - the GONE schema (before lowering);
#   - the package after lowering (plain Go).
#
# Both are then compared with test/gone/golden. The dump is a by-product of a
# normal build: no network, no root. The only files written into the source
# tree are the committed gen/ecs manifests 0.gone_schema.json and
# 0.gone_meta.json (D28).
#
# A second compile is dumped as well and must be byte-identical (determinism).
#
# Usage:
#   gone/scripts/golden.sh          # check
#   gone/scripts/golden.sh update   # rewrite golden files (review the diff!)
#
# Requirements: the toolchain has been built (gone/scripts/rebuild.sh).

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"

if [ ! -x "$gobin" ]; then
	echo "golden.sh: toolchain is not built: $gobin" >&2
	echo "golden.sh: run: $root/gone/scripts/rebuild.sh" >&2
	exit 1
fi

mode="${1:-check}"
case "$mode" in
check | update) ;;
*)
	echo "usage: $0 [check|update]" >&2
	exit 2
	;;
esac

mod="$root/test/gone/testdata/mod"
golden="$root/test/gone/golden"
pkgdir="gone.test_demo"

if [ ! -d "$mod" ]; then
	echo "golden.sh: missing test module: $mod" >&2
	exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM

. "$root/gone/scripts/env.sh"
export GO111MODULE=on
# GONE sources are .gone files: no build tag is needed.

gen="$work/gen"
schema="$work/schema"

(
	cd "$mod"
	"$gobin" build -gcflags="gone.test/demo=-gone-dump-gen=$gen" ./...
	# The optional stock-toolchain check below needs the lowered form of every
	# package of the module, and of the ecs runtime, which itself uses GONE
	# syntax (ecs.Id is a bits type).
	if [ -n "${STOCK_GO_BIN:-}" ]; then
		"$gobin" build -gcflags="gone.test/demo/...=-gone-dump-gen=$work/all-gen" ./...
		"$gobin" build -gcflags="ecs=-gone-dump-gen=$work/ecs-gen" ecs
		"$gobin" list ./... >"$work/packages"
	fi
	"$gobin" build -gcflags="gone.test/demo=-gone-dump-schema=$schema" ./...
)

# Determinism: a second compile must dump byte-identical output. The dump
# directory is part of -gcflags, so the package is really recompiled.
gen2="$work/gen2"
(
	cd "$mod"
	"$gobin" build -gcflags="gone.test/demo=-gone-dump-gen=$gen2" ./...
)
if ! diff -r "$gen/$pkgdir" "$gen2/$pkgdir" >/dev/null; then
	echo "golden.sh: two compiles produced different output (non-deterministic generation):" >&2
	diff -ru "$gen/$pkgdir" "$gen2/$pkgdir" >&2 || true
	exit 1
fi

# The dump is ordinary Go; format it with the standard gofmt front-end. This
# both makes golden files readable and proves the printer output parses.
if [ -d "$gen/$pkgdir" ]; then
	find "$gen/$pkgdir" -name '*.go' -exec "$root/bin/gofmt" -w {} +
fi

if [ ! -d "$gen/$pkgdir" ]; then
	echo "golden.sh: the compiler did not dump $pkgdir" >&2
	echo "golden.sh: dump directory: $gen" >&2
	exit 1
fi
if [ ! -f "$schema/$pkgdir.schema" ]; then
	echo "golden.sh: the compiler did not dump the schema" >&2
	exit 1
fi

# The lowered package must be ordinary Go: no GONE declaration keywords.
if grep -REn '^type [A-Za-z_][A-Za-z0-9_]* (entity|query|world|bits)\b' "$gen" >/dev/null; then
	echo "golden.sh: lowered output still contains GONE declarations:" >&2
	grep -REn '^type [A-Za-z_][A-Za-z0-9_]* (entity|query|world|bits)\b' "$gen" >&2
	exit 1
fi

# Optional independent check: build the lowered module with a stock Go toolchain.
# Set STOCK_GO_BIN to a go binary outside this GOROOT, for example
# STOCK_GO_BIN=/usr/lib/golang/bin/go.
if [ -n "${STOCK_GO_BIN:-}" ]; then
	stock_root=$(CDPATH= cd -- "$(dirname -- "$STOCK_GO_BIN")/.." && pwd)

	# The dump imports the GOROOT package ecs. A stock GOROOT does not have it,
	# so build a temporary GOROOT that symlinks everything except src/ecs,
	# which is copied from this fork. This keeps the verification with the
	# stock compiler while testing the lowered code against the new runtime.
	stock_goroot="$work/stock-goroot"
	mkdir -p "$stock_goroot/src"
	for d in "$stock_root"/src/*; do
		if [ "$(basename "$d")" = internal ]; then
			continue
		fi
		ln -s "$d" "$stock_goroot/src/$(basename "$d")"
	done
	# internal/ecsschema is new in this fork, so internal/ cannot be a single
	# symlink to the stock tree.
	mkdir -p "$stock_goroot/src/internal"
	for d in "$stock_root"/src/internal/*; do
		ln -s "$d" "$stock_goroot/src/internal/$(basename "$d")"
	done
	cp -R "$root/src/internal/ecsschema" "$stock_goroot/src/internal/ecsschema"
	for pkg in goex gamemath xiter constraints lazy; do
		rm -rf "$stock_goroot/src/$pkg"
		cp -R "$root/src/$pkg" "$stock_goroot/src/$pkg"
	done
	# ecs is copied in lowered form: its source uses GONE syntax.
	rm -rf "$stock_goroot/src/ecs"
	cp -R "$work/ecs-gen/ecs" "$stock_goroot/src/ecs"
	for d in bin pkg lib; do
		if [ -e "$stock_root/$d" ]; then
			ln -s "$stock_root/$d" "$stock_goroot/$d"
		fi
	done
	if [ -e "$stock_root/VERSION" ]; then
		ln -s "$stock_root/VERSION" "$stock_goroot/VERSION"
	fi

	stock_work="$work/stock"
	mkdir -p "$stock_work"
	# The dump of a package is a directory named after its import path with _
	# for /; put it back where the import path says. Not ops: overloaded
	# operators are resolved by the type checker of this fork, and the dump has
	# them as written (D33).
	tr -d '\r' <"$work/packages" | while read -r pkg; do
		if [ "$pkg" = gone.test/demo/ops ]; then
			continue
		fi
		dst="$stock_work${pkg#gone.test/demo}"
		mkdir -p "$dst"
		cp "$work/all-gen/$(printf %s "$pkg" | tr / _)"/*.go "$dst/"
	done
	cat >"$stock_work/go.mod" <<EOF2
module gone.test/demo

go 1.27
EOF2
	(
		cd "$stock_work"
		GOROOT="$stock_goroot" GO111MODULE=on GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off \
			GOCACHE="${STOCK_GOCACHE:-$work/stock-gocache}" "$STOCK_GO_BIN" build ./...
	)
	echo "golden.sh: stock Go build ok"
fi

if [ "$mode" = update ]; then
	rm -rf "$golden"
	mkdir -p "$golden/$pkgdir"
	cp -R "$gen/$pkgdir/." "$golden/$pkgdir/"
	cp "$schema/$pkgdir.schema" "$golden/$pkgdir.schema"
	echo "golden.sh: updated $golden"
	exit 0
fi

if [ ! -d "$golden/$pkgdir" ]; then
	echo "golden.sh: no golden files; run: $0 update" >&2
	exit 1
fi

failed=0
if ! diff -ru "$golden/$pkgdir" "$gen/$pkgdir"; then
	failed=1
fi
if ! diff -u "$golden/$pkgdir.schema" "$schema/$pkgdir.schema"; then
	failed=1
fi

if [ "$failed" -ne 0 ]; then
	cat >&2 <<EOF
golden.sh: output differs from test/gone/golden.
If the change is intended, run: $0 update
and review the diff before committing.
EOF
	exit 1
fi

echo "golden.sh: ok"
