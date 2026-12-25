#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Install GONE as a self-contained toolchain, so the checkout can be moved or
# removed after the install. The distribution gets its own GOROOT with bin/,
# pkg/, src/, lib/ and gone/ (gone.ext is a runtime part of the toolchain).
# In a checkout, building uses the regular rebuild.sh (--no-build installs
# what is already in bin/ and pkg/) and gone/tools/gonedist stages the files a
# distribution has: the tracked tree, not the checkout's build outputs. Run
# from an unpacked GONE archive (gonedist, see gone/doc/16.install.md), it
# installs that tree as it is.
#
# The default prefix is $HOME/.local/share/gone. The installer also adds
# GOROOT and the prefix's bin/ to the shell init file. No root is needed and
# nothing outside the prefix and that file is written.
#
# Usage: gone/scripts/install.sh [options]
#   --prefix DIR   install to DIR (default: $HOME/.local/share/gone)
#   --no-build     use the existing build, do not run rebuild.sh
#   --no-gonepls   do not install gonepls (the editor language server)
#   --no-shell     do not edit a shell init file
#   --rc FILE      shell init file to edit (default: from $SHELL)
#   -q, --quiet    hide build output and progress
#   -h, --help     show this help

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
prefix=${HOME:?}/.local/share/gone
no_build=0
no_gonepls=0
no_shell=0
quiet=0
rc=

usage() {
	sed -n '/^# Usage:/,/^#   -h/s/^# \{0,1\}//p' "$0"
}

die() {
	printf 'install.sh: %s\n' "$*" >&2
	exit 1
}

note() {
	if [ "$quiet" -eq 0 ]; then
		printf 'install.sh: %s\n' "$*"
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
	--no-build)
		no_build=1
		;;
	--no-gonepls)
		no_gonepls=1
		;;
	--no-shell)
		no_shell=1
		;;
	--rc)
		[ $# -ge 2 ] || die "--rc needs a file"
		rc=$2
		shift
		;;
	--rc=*)
		rc=${1#--rc=}
		;;
	-q | --quiet)
		quiet=1
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		printf 'install.sh: unknown argument %s\n' "$1" >&2
		usage >&2
		exit 2
		;;
	esac
	shift
done

[ -f "$root/src/make.bash" ] || die "not a GONE source tree: $root"
[ -f "$root/VERSION" ] || die "not a GONE source tree (no VERSION): $root"

# The shell init of a previous install exports its GOROOT. It points at the
# old prefix, not at this checkout, and must not be inherited by the go
# commands of the rebuild or by the staged tree's go.
unset GOROOT

# An unpacked archive carries the gonedist marker and is already built.
from_dist=0
if [ -f "$root/.gone-dist" ]; then
	from_dist=1
	no_build=1
fi
[ "$no_shell" -eq 0 ] || [ -z "$rc" ] ||
	die "--rc and --no-shell cannot be used together"

# Absolute prefix without a trailing slash. A literal newline cannot go into
# the shell block below, so reject it.
case "$prefix" in
	/*) ;;
	*) prefix=$(pwd)/$prefix ;;
esac
while [ "$prefix" != "/" ] && [ "${prefix%/}" != "$prefix" ]; do
	prefix=${prefix%/}
done
case "$prefix" in
	/ | "" | "$HOME")
		die "refusing to install into $prefix; choose a dedicated directory"
		;;
	*'
'*)
		die "the prefix must not contain a newline"
		;;
esac

# Copying the source tree into a destination inside itself would recurse.
# An ancestor of the source tree is just as dangerous to replace.
case "$prefix/" in
	"$root/"*) die "the prefix must be outside the source tree: $root" ;;
esac
case "$root/" in
	"$prefix/"*) die "the prefix must not contain the source tree: $root" ;;
esac

if [ -e "$prefix" ]; then
	[ -d "$prefix" ] || die "$prefix exists and is not a directory"
	[ -L "$prefix" ] && die "$prefix is a symlink; choose the real path"
	_files=$(ls -A "$prefix") || die "cannot read $prefix"
	[ -z "$_files" ] || [ -f "$prefix/.gone-install" ] ||
		die "$prefix is not empty and was not installed by this script; use --prefix to choose another directory"
fi

# The shell block points GOROOT at the installed tree (cmd/gone's built-in
# runtime.GOROOT is the tree it was compiled in, not where it was copied);
# PATH puts the installed go first.
shell_quote() {
	_sq=$1
	printf "'"
	while :; do
		case "$_sq" in
		*\'*)
			printf "%s" "${_sq%%\'*}'\\''"
			_sq=${_sq#*\'}
			;;
		*)
			printf "%s'" "$_sq"
			break
			;;
		esac
	done
}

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

# remove_block takes the GONE block out of a shell init file. A file with a
# damaged block is left as it is.
remove_block() {
	_rb_file=$1
	_rb_tmp=$(mktemp "${TMPDIR:-/tmp}/gone-rc.XXXXXX") || return 1
	if ! strip_block "$_rb_file" >"$_rb_tmp"; then
		rm -f "$_rb_tmp"
		return 1
	fi
	# cat into the original keeps its ownership, mode and a symlinked rc.
	if ! cat "$_rb_tmp" >"$_rb_file"; then
		rm -f "$_rb_tmp"
		return 1
	fi
	rm -f "$_rb_tmp"
}

add_shell_block() {
	_ab_file=$1
	_ab_dir=$(dirname -- "$_ab_file")
	mkdir -p "$_ab_dir" || return 1
	[ -e "$_ab_file" ] || : >"$_ab_file" || return 1
	[ -f "$_ab_file" ] || return 1
	remove_block "$_ab_file" || return 1
	_ab_quoted=$(shell_quote "$prefix")
	{
		printf '\n%s\n' "$block_begin"
		printf '%s\n' '# Added by gone/scripts/install.sh. Remove with gone/scripts/uninstall.sh.'
		printf 'export GOROOT=%s\n' "$_ab_quoted"
		printf '%s\n' 'export PATH="$GOROOT/bin:$PATH"'
		printf '%s\n' 'if [ "$(uname -s)" = Darwin ] && command -v launchctl >/dev/null 2>&1; then'
		printf '%s\n' '	launchctl setenv GOROOT "$GOROOT" 2>/dev/null || true'
		printf '%s\n' 'fi'
		printf '%s\n' "$block_end"
	} >>"$_ab_file"
}

if [ -z "$rc" ] && [ "$no_shell" -eq 0 ]; then
	case "${SHELL-}" in
	*/zsh)
		rc=${ZDOTDIR:-$HOME}/.zshrc
		;;
	*/bash)
		if [ -f "$HOME/.bash_profile" ]; then
			rc=$HOME/.bash_profile
		else
			rc=$HOME/.bashrc
		fi
		;;
	*)
		rc=$HOME/.profile
		;;
	esac
fi

# Before the build, not after it: a damaged block stops the install.
if [ -n "$rc" ] && [ "$no_shell" -eq 0 ] && [ -f "$rc" ] && ! strip_block "$rc" >/dev/null; then
	die "$rc has a GONE block without one of its markers ('$block_begin', '$block_end'); repair or remove the block, or use --no-shell"
fi

stage=
backup=
installed=0

cleanup() {
	_cleanup_status=$?
	trap - 0 HUP INT TERM
	if [ "$installed" -eq 0 ] && [ -n "$backup" ] && [ -d "$backup" ] && [ ! -e "$prefix" ]; then
		mv "$backup" "$prefix" 2>/dev/null || true
	fi
	if [ -n "$stage" ] && [ -d "$stage" ]; then
		rm -rf -- "$stage" || true
	fi
	if [ "$installed" -eq 1 ] && [ -n "$backup" ] && [ -d "$backup" ]; then
		rm -rf -- "$backup" || true
	fi
	exit "$_cleanup_status"
}
trap cleanup 0
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

if [ "$from_dist" -eq 1 ]; then
	:
elif [ "$no_build" -eq 1 ]; then
	[ -f "$root/bin/go" ] || [ -f "$root/bin/go.exe" ] ||
		die "the toolchain is not built; run gone/scripts/rebuild.sh or drop --no-build"
else
	note "building GONE ($("$root/bin/go" version 2>/dev/null || echo "$root"))"
	_build_args=
	[ "$quiet" -eq 1 ] && _build_args=--quiet
	[ "$no_gonepls" -eq 1 ] && _build_args="$_build_args --no-gonepls"
	# shellcheck disable=SC2086 # the flags are fixed words, not user input
	"$root/gone/scripts/rebuild.sh" $_build_args ||
		die "the toolchain build failed; nothing was installed"
fi

if [ ! -e "$root/bin/go" ] && [ ! -e "$root/bin/go.exe" ]; then
	die "the toolchain has no bin/go; run gone/scripts/rebuild.sh"
fi
for _cmd in gofmt gone gonefmt; do
	[ -e "$root/bin/$_cmd" ] || [ -e "$root/bin/$_cmd.exe" ] ||
		die "the toolchain has no bin/$_cmd; run gone/scripts/rebuild.sh"
done

if [ "$no_gonepls" -eq 0 ] && [ "$from_dist" -eq 0 ]; then
	if [ ! -e "$root/bin/gonepls" ] && [ ! -e "$root/bin/gonepls.exe" ]; then
		if [ -f "$root/tools/gopls/gonepls/main.go" ]; then
			"$root/gone/scripts/install-gonepls.sh" ||
				note "warning: gonepls was not built; the rest of GONE is installed"
		else
			note "warning: no tools submodule, gonepls is not installed"
		fi
	fi
fi

mkdir -p "$(dirname -- "$prefix")" || die "cannot create the prefix's parent directory"
stage=$(mktemp -d "$(dirname -- "$prefix")/.gone-install.XXXXXX") ||
	die "cannot create a staging directory next to $prefix"
chmod 755 "$stage" || die "cannot set permissions on the staging directory"
note "copying the toolchain to $stage"

if [ "$from_dist" -eq 1 ]; then
	# An archive is a distribution already: copy it whole.
	cp -R "$root/." "$stage/" || die "cannot copy $root to the staging directory"
	rm -f "$stage/.gone-install"
	if [ "$no_gonepls" -eq 1 ]; then
		rm -f "$stage/bin/gonepls" "$stage/bin/gonepls.exe"
	fi
else
	# The same tree a binary distribution of Go ships, plus gone/: gone.ext
	# is loaded from GOROOT at build time. gonedist copies the
	# files git tracks (not the submodules), the files cmd/dist generates,
	# and the binaries this checkout built; ignored outputs such as .gone/
	# manifests or test binaries stay behind.
	_gobin="$root/bin/go"
	[ -x "$_gobin" ] || _gobin="$root/bin/go.exe"
	# The options are parsed: the positional parameters carry gonedist's,
	# so a prefix with spaces stays one argument.
	set -- -reuse -stage "$stage"
	[ "$quiet" -eq 1 ] && set -- "$@" -q
	[ "$no_gonepls" -eq 1 ] && set -- "$@" -no-gonepls
	(cd "$root" && env -u GOFLAGS -u GOOS -u GOARCH GOROOT="$root" GO111MODULE=off GOTOOLCHAIN=local \
		"$_gobin" run ./gone/tools/gonedist "$@") ||
		die "cannot stage the toolchain"
fi

# Check the staged tree before it replaces anything. At this point its go
# command must find the staged GOROOT, not the checkout it was built in.
_stage_go=$stage/bin/go
[ -x "$_stage_go" ] || _stage_go=$stage/bin/go.exe
_stage_goroot=$(env -u GOROOT "$_stage_go" env GOROOT 2>/dev/null || true)
# -ef, not string equality: the go command may spell the same directory
# differently (a resolved symlink, a Windows path under MSYS).
if [ -z "$_stage_goroot" ] || ! [ "$_stage_goroot/VERSION" -ef "$stage/VERSION" ]; then
	die "the staged go does not find its GOROOT at $stage (got: ${_stage_goroot:-nothing})"
fi
_version=$("$_stage_go" version 2>/dev/null || true)
[ -n "$_version" ] || die "the staged go does not run"

{
	printf 'gone-install=1\n'
	printf 'version=%s\n' "$_version"
	printf 'source=%s\n' "$root"
	printf 'prefix=%s\n' "$prefix"
	if [ -n "$rc" ]; then
		printf 'rc=%s\n' "$rc"
	fi
} >"$stage/.gone-install" || die "cannot write the install marker"

if [ -e "$prefix" ]; then
	backup=$(mktemp -d "$(dirname -- "$prefix")/.gone-backup.XXXXXX") ||
		die "cannot create a backup directory"
	rmdir "$backup" || die "cannot use backup path $backup"
	mv "$prefix" "$backup" || die "cannot move the old install aside"
fi
if ! mv "$stage" "$prefix"; then
	[ -n "$backup" ] && mv "$backup" "$prefix"
	die "cannot move the new install into $prefix"
fi
installed=1

if [ -n "$rc" ]; then
	if add_shell_block "$rc"; then
		note "updated $rc (GOROOT and PATH)"
	else
		note "warning: could not update $rc; add $prefix/bin to PATH yourself"
	fi
fi
# macOS GUI applications (VS Code from the Dock) do not read a shell init
# file. launchctl setenv gives apps started from now on the same GOROOT; the
# shell block repeats this for later login sessions.
if [ -n "$rc" ] && [ "$(uname -s)" = Darwin ] && command -v launchctl >/dev/null 2>&1; then
	launchctl setenv GOROOT "$prefix" 2>/dev/null || true
	# Earlier versions of this installer exported a separate GONE_TOOLCHAIN.
	# GOROOT is all the editor's ${env:GONE_TOOLCHAIN} settings need to fall
	# back to now that the extension expands missing variables to unset.
	if [ "$(launchctl getenv GONE_TOOLCHAIN 2>/dev/null || true)" = "$prefix" ]; then
		launchctl unsetenv GONE_TOOLCHAIN 2>/dev/null || true
	fi
fi

note "installed $_version in $prefix"
if [ -n "$rc" ]; then
	note "open a new shell (or source $rc) to put GONE first on PATH"
else
	note "add $prefix/bin to PATH (GOROOT=$prefix)"
fi
note "uninstall with: $prefix/gone/scripts/uninstall.sh"
