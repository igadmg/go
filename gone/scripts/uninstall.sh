#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Remove a GONE toolchain installed by install.sh and its block in the shell
# init file. It refuses to delete a directory without the install marker, so
# a typo in --prefix cannot remove an unrelated tree.
#
# Usage: gone/scripts/uninstall.sh [options]
#   --prefix DIR   installed toolchain to remove (default: the installation
#                  this script belongs to, else $HOME/.local/share/gone)
#   --rc FILE      remove the block from FILE instead of the recorded rc
#   --no-shell     keep the shell init file unchanged
#   -q, --quiet    hide progress
#   -h, --help     show this help

set -eu

# Run from an installed tree (<prefix>/gone/scripts), remove that tree.
self=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
if [ -f "$self/.gone-install" ]; then
	prefix=$self
else
	prefix=${HOME:?}/.local/share/gone
fi
rc=
no_shell=0
quiet=0

block_begin='# >>> gone >>>'
block_end='# <<< gone <<<'

# strip_block prints a shell init file without the GONE block. The block must
# have both its markers: without the end marker the rest of the file would
# go with it (R52); then the status is not 0.
strip_block() {
	awk -v b="$block_begin" -v e="$block_end" '
		$0 == b { if (skip) bad = 1; skip = 1; next }
		$0 == e { if (!skip) bad = 1; skip = 0; next }
		!skip { print }
		END { exit skip || bad ? 3 : 0 }
	' "$1"
}

usage() {
	sed -n '/^# Usage:/,/^#   -h/s/^# \{0,1\}//p' "$0"
}

die() {
	printf 'uninstall.sh: %s\n' "$*" >&2
	exit 1
}

note() {
	if [ "$quiet" -eq 0 ]; then
		printf 'uninstall.sh: %s\n' "$*"
	fi
}

while [ $# -gt 0 ]; do
	case "$1" in
	--prefix)
		[ $# -ge 2 ] || die "--prefix needs a directory"
		prefix=$2
		shift
		;;
	--prefix=*)
		prefix=${1#--prefix=}
		;;
	--rc)
		[ $# -ge 2 ] || die "--rc needs a file"
		rc=$2
		shift
		;;
	--rc=*)
		rc=${1#--rc=}
		;;
	--no-shell)
		no_shell=1
		;;
	-q | --quiet)
		quiet=1
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		printf 'uninstall.sh: unknown argument %s\n' "$1" >&2
		usage >&2
		exit 2
		;;
	esac
	shift
done

case "$prefix" in
	/*) ;;
	*) prefix=$(pwd)/$prefix ;;
esac
while [ "$prefix" != "/" ] && [ "${prefix%/}" != "$prefix" ]; do
	prefix=${prefix%/}
done
case "$prefix" in
	/ | "" | "$HOME")
		die "refusing to remove $prefix"
		;;
esac
[ "$no_shell" -eq 0 ] || [ -z "$rc" ] ||
	die "--rc and --no-shell cannot be used together"

if [ -L "$prefix" ]; then
	die "$prefix is a symlink; pass the real installation directory"
fi
if [ ! -e "$prefix" ]; then
	die "no GONE installation at $prefix"
fi
[ -d "$prefix" ] || die "$prefix is not a directory"

marker=$prefix/.gone-install
[ -f "$marker" ] || die "$prefix has no .gone-install marker; refusing to remove it"
grep -qx 'gone-install=1' "$marker" ||
	die "$prefix/.gone-install is not a GONE install marker; refusing to remove it"

# Canonicalize after the marker check. The path that rm will receive is the
# resolved directory, not a path built from a relative argument.
prefix=$(CDPATH= cd -- "$prefix" && pwd -P) ||
	die "cannot resolve $prefix"
case "$prefix" in
	/ | "$HOME")
		die "refusing to remove $prefix"
		;;
esac
case "$HOME/" in
	"$prefix/"*) die "refusing to remove a parent of HOME: $prefix" ;;
esac

if [ -z "$rc" ] && [ "$no_shell" -eq 0 ]; then
	rc=$(sed -n 's/^rc=//p' "$marker" | head -n 1)
fi

if [ -n "$rc" ] && [ "$no_shell" -eq 0 ] && [ -f "$rc" ]; then
	tmp=$(mktemp "${TMPDIR:-/tmp}/gone-rc.XXXXXX") ||
		die "cannot create a temporary file"
	if ! strip_block "$rc" >"$tmp"; then
		rm -f "$tmp"
		die "$rc: cannot read it, or its GONE block lacks one of its markers ('$block_begin', '$block_end'); repair or remove the block, or use --no-shell"
	fi
	# cat into the original keeps its ownership, mode and a symlinked rc.
	cat "$tmp" >"$rc" || {
		rm -f "$tmp"
		die "cannot write $rc"
	}
	rm -f "$tmp"
	note "removed the GONE block from $rc"
fi

# install.sh also sets GOROOT in the macOS GUI session for VS Code.
if [ "$(uname -s)" = Darwin ] && command -v launchctl >/dev/null 2>&1; then
	if [ "$(launchctl getenv GOROOT 2>/dev/null || true)" = "$prefix" ]; then
		launchctl unsetenv GOROOT 2>/dev/null || true
	fi
	if [ "$(launchctl getenv GONE_TOOLCHAIN 2>/dev/null || true)" = "$prefix" ]; then
		launchctl unsetenv GONE_TOOLCHAIN 2>/dev/null || true
	fi
fi

rm -rf -- "$prefix" || die "cannot remove $prefix"
note "removed $prefix"
if [ -n "$rc" ] && [ "$no_shell" -eq 0 ]; then
	note "open a new shell for the old PATH to go away"
elif [ "$no_shell" -eq 1 ]; then
	note "the shell init file was left unchanged (--no-shell)"
fi
