#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Rebuild the GONE toolchain (bin/go, bin/gofmt, bin/gone, bin/gonefmt,
# pkg/tool) from src, then install gonepls from the tools submodule
# (install-gonepls.sh).
#
# bin/ is git-ignored, so git pull/rebase never updates bin/go. After a pull
# that touches cmd/compile or the GONE standard packages (ecs, lazy, ...) the
# demo and test scripts would silently keep using the old compiler. Run this
# script after such a pull, before ecs-demo.sh/test.sh.
#
# The bootstrap toolchain is the usual one for make.bash: $GOROOT_BOOTSTRAP,
# or the `go` command found in $PATH. Nothing is installed into the system;
# the only download is the module dependencies of gonepls, through GOPROXY,
# on its first build.
#
# Usage: gone/scripts/rebuild.sh [--quiet] [--no-gonepls]
#   --quiet       keep make.bash output and show it only if the build fails.
#   --no-gonepls  do not install gonepls into bin/.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
src="$root/src"

quiet=0
gonepls=1
while [ $# -gt 0 ]; do
	case "$1" in
	-q | --quiet)
		quiet=1
		;;
	--no-gonepls)
		gonepls=0
		;;
	-h | --help)
		echo "usage: $0 [--quiet] [--no-gonepls]"
		exit 0
		;;
	*)
		echo "usage: $0 [--quiet] [--no-gonepls]" >&2
		exit 2
		;;
	esac
	shift
done

if [ ! -f "$src/make.bash" ]; then
	echo "rebuild.sh: not a Go source tree: $src" >&2
	exit 1
fi

# Keep build artifacts in a writable temp area: the sandbox may mount the
# default ~/.cache/go-build read-only.
: "${GOCACHE:=${TMPDIR:-/tmp}/gone-gocache}"
export GOCACHE
mkdir -p "$GOCACHE"

build() {
	case "$(uname -s)" in
	MINGW* | MSYS* | CYGWIN*)
		# make.bash refuses to run under MinGW/MSYS.
		# .\make.bat, not make.bat: with NoDefaultCurrentDirectoryInExePath
		# set, cmd does not look for commands in the current directory.
		(cd "$src" && cmd //c '.\make.bat')
		;;
	*)
		(cd "$src" && ./make.bash)
		;;
	esac
}

if [ "$quiet" -eq 1 ]; then
	log=$(mktemp)
	trap 'rm -f "$log"' EXIT HUP INT TERM
	if ! build >"$log" 2>&1; then
		cat "$log" >&2
		echo "rebuild.sh: the toolchain build failed; bin/go was not updated" >&2
		exit 1
	fi
else
	if ! build; then
		echo "rebuild.sh: the toolchain build failed; bin/go was not updated" >&2
		exit 1
	fi
fi

gobin="$root/bin/go"
if [ ! -x "$gobin" ] && [ -x "$gobin.exe" ]; then
	gobin="$gobin.exe"
fi
if [ ! -x "$gobin" ]; then
	echo "rebuild.sh: $root/bin/go was not installed" >&2
	exit 1
fi

# install.sh puts the prefix into the shell's GOROOT, so the next rebuild can
# inherit the old installation. make.bash resets GOROOT for its own build,
# but these go commands would otherwise compile cmd/gone and gonefmt from
# that old tree instead of this checkout.
export GOROOT="$root"

# make.bash installs std and the upstream cmd/ commands, not GONE's own
# cmd/gone and cmd/compile/gonefmt. Build them with the fresh toolchain too:
# the driver and the formatter are part of a usable GONE installation.
goexe=$("$gobin" env GOEXE)
(cd "$root" && "$gobin" build -o "$root/bin/gone$goexe" cmd/gone) || {
	echo "rebuild.sh: cmd/gone was not built" >&2
	exit 1
}
(cd "$root" && "$gobin" build -o "$root/bin/gonefmt$goexe" cmd/compile/gonefmt) || {
	echo "rebuild.sh: cmd/compile/gonefmt was not built" >&2
	exit 1
}

echo "rebuild.sh: ok ($("$gobin" version))"

# gonepls goes with the compiler: the editor resolves .gone files through
# the overlay this driver writes. A failed gonepls build does not undo the
# toolchain; --no-gonepls skips it.
if [ "$gonepls" -eq 1 ]; then
	if [ -f "$root/tools/gopls/gonepls/main.go" ]; then
		"$root/gone/scripts/install-gonepls.sh" ||
			echo "rebuild.sh: gonepls was not installed; the toolchain is" >&2
	else
		echo "rebuild.sh: no tools submodule, gonepls skipped (git submodule update --init tools)" >&2
	fi
fi
