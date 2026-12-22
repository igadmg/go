#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Dump the code generated for the console ECS project, including every
# subpackage with GONE declarations (player, enemy, ...). The output mirrors
# the module layout: <DIR>/main, <DIR>/player, <DIR>/enemy.
#
# Run by hand: test.sh does not call this script.
#
# Usage: ecs-dump.sh [DIR] [--stdout]
#
# DIR defaults to test/gone/testdata/ecs-demo/gen. It is left in place so the
# generated files can be inspected or diffed; add it to .gitignore when using a
# different path inside the tree. The next run replaces the packages in it, so
# DIR must be new, empty, or made by this script (it has the file .ecs-dump).

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"
mod="$root/test/gone/testdata/ecs-demo"
out=""
show=0

for arg in "$@"; do
	case "$arg" in
	--stdout) show=1 ;;
	-*) echo "ecs-dump.sh: unknown option: $arg" >&2; exit 2 ;;
	*)
		if [ -n "$out" ]; then
			echo "ecs-dump.sh: only one output directory is allowed" >&2
			exit 2
		fi
		out=$arg
		;;
	esac
done

if [ -z "$out" ]; then
	out="$mod/gen"
fi
case "$out" in
/*) ;;
*) out="$root/$out" ;;
esac

if [ -e "$out" ] && [ "$out" != "$mod/gen" ] && [ ! -f "$out/.ecs-dump" ]; then
	files=$(ls -A "$out")
	if [ ! -d "$out" ] || [ -n "$files" ]; then
		echo "ecs-dump.sh: $out is not empty and was not made by this script" >&2
		exit 1
	fi
fi

if [ ! -x "$gobin" ]; then
	echo "ecs-dump.sh: toolchain is not built: $gobin" >&2
	echo "ecs-dump.sh: run: $root/gone/scripts/rebuild.sh" >&2
	exit 1
fi

mkdir -p "$out"
: >"$out/.ecs-dump"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM

. "$root/gone/scripts/env.sh"
export GO111MODULE=on
# GONE sources are .gone files: no build tag is needed.

# A dump is written only when the compiler really runs. go build would reuse
# the object cached by the previous dump and write nothing, so ask for a
# unique -trimpath: it changes the build id of the dumped package (forcing a
# compile) without changing the dumped text.
bust="$work/trimpath"

# Dump every package of the module that has GONE declarations, subpackages
# included. go list gives the import path and the source directory; the
# output tree mirrors the source tree.
(cd "$mod" && "$gobin" list -e -f '{{.ImportPath}}|{{.Dir}}|{{.Name}}' ./...) >"$work/packages"

count=0
while IFS='|' read -r pkg dir name; do
	[ -n "$pkg" ] || continue
	# On Windows go list gives D:\...; the script works with /d/... paths.
	if command -v cygpath >/dev/null 2>&1; then
		dir=$(cygpath -u "$dir")
	fi
	case "$dir" in
	"$out" | "$out"/*) continue ;;
	esac

	has_gone=0
	for f in "$dir"/*.gone; do
		if [ -e "$f" ]; then
			has_gone=1
			break
		fi
	done
	[ "$has_gone" -eq 1 ] || continue

	rel=${dir#"$mod"}
	rel=${rel#/}
	[ -n "$rel" ] || rel=.

	# The root package goes to <out>/<package name>: the compiler names a
	# command package "main", not by its import path.
	if [ "$rel" = . ]; then
		dest="$out/$name"
	else
		dest="$out/$rel"
	fi

	# A private dump directory per package: the compiler makes one directory
	# in it, named after the import path (objabi.GonePathName), and that is
	# moved into place.
	tmpdump="$work/dump/$count"
	mkdir -p "$tmpdump"
	count=$((count + 1))

	(
		cd "$mod"
		if [ "$name" = main ]; then
			"$gobin" build -gcflags="$pkg=-gone-dump-gen=$tmpdump -trimpath=$bust" -o "$work/ecsdemo.bin" "$pkg"
		else
			"$gobin" build -gcflags="$pkg=-gone-dump-gen=$tmpdump -trimpath=$bust" "$pkg"
		fi
	)

	set -- "$tmpdump"/*/
	if [ $# -ne 1 ] || [ ! -d "$1" ]; then
		echo "ecs-dump: $pkg: want one package in $tmpdump" >&2
		exit 1
	fi
	raw=${1%/}
	rm -rf "$dest"
	mkdir -p "$(dirname -- "$dest")"
	mv "$raw" "$dest"
done <"$work/packages"

files=$(find "$out" -type f -name '*.go' | sort)
if [ -z "$files" ]; then
	echo "ecs-dump.sh: no generated files in $out" >&2
	exit 1
fi

printf 'Generated files in %s:\n' "$out"
printf '%s\n' "$files"

if [ "$show" -eq 1 ]; then
	printf '%s\n' "$files" | while IFS= read -r f; do
		printf '\n===== %s =====\n' "$f"
		cat "$f"
	done
fi
