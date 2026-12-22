#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Check the install and uninstall scripts with a small stand-in for an
# unpacked distribution. Everything happens in a temporary directory: the
# scripts get a prefix and a shell init file there, and HOME is there too;
# the PowerShell ones run with -NoEnv, which leaves the registry alone.
#
# Usage: test/gone/install/check.sh

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../../.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/gone-install-check.XXXXXX")
trap 'rm -rf -- "$work"' 0
trap 'exit 1' HUP INT TERM

fail() {
	echo "install check: $*" >&2
	[ ! -s "$work/log" ] || sed 's/^/    /' "$work/log" >&2
	exit 1
}

exe=
[ ! -f "$root/bin/go.exe" ] || exe=.exe
unset GOROOT GOFLAGS ZDOTDIR || true
HOME=$work/home
SHELL=/bin/bash
export HOME SHELL
mkdir "$HOME"

# What the scripts look at in a distribution, with a go that runs.
dist=$work/dist
mkdir -p "$dist/bin" "$dist/pkg/tool" "$dist/src" "$dist/gone/scripts"
cp "$root/bin/go$exe" "$dist/bin/"
for cmd in gofmt gone gonefmt; do
	: >"$dist/bin/$cmd$exe"
done
: >"$dist/.gone-dist"
: >"$dist/src/make.bash"
: >"$dist/src/make.bat"
if [ -f "$root/VERSION" ]; then
	cp "$root/VERSION" "$dist/"
else
	echo devel >"$dist/VERSION"
fi
cp "$root"/gone/scripts/*install.sh "$root"/gone/scripts/*install.ps1 "$dist/gone/scripts/"

# The shell scripts: the block goes into the init file and out of it, the
# rest of the file stays.
prefix=$work/sh/gone
rc=$work/rc
printf 'before\nafter\n' >"$rc"
# The prefix may be there already, but only empty.
mkdir -p "$prefix"
echo mine >"$prefix/.file"
if sh "$dist/gone/scripts/install.sh" --prefix "$prefix" --rc "$rc" -q >"$work/log" 2>&1; then
	fail "install.sh replaced a directory that is not empty"
fi
[ -f "$prefix/.file" ] || fail "install.sh removed the files of $prefix"
rm "$prefix/.file"
sh "$dist/gone/scripts/install.sh" --prefix "$prefix" --rc "$rc" -q >"$work/log" 2>&1 || fail "install.sh failed for an empty directory"
echo last >>"$rc"
sh "$dist/gone/scripts/install.sh" --prefix "$prefix" --rc "$rc" -q >"$work/log" 2>&1 || fail "the second install.sh failed"
[ "$(grep -c '^# >>> gone >>>$' "$rc")" = 1 ] || fail "want one GONE block after two installs"
cp "$rc" "$work/rc.good"

# A block without one of its markers (R52): both scripts refuse, and change
# neither the file nor the installation. The uninstaller used to drop
# everything after the begin marker.
for lost in '# <<< gone <<<' '# >>> gone >>>'; do
	grep -vxF "$lost" "$work/rc.good" >"$rc"
	cp "$rc" "$work/rc.broken"
	for script in uninstall.sh install.sh; do
		if sh "$dist/gone/scripts/$script" --prefix "$prefix" --rc "$rc" -q >"$work/log" 2>&1; then
			fail "$script accepted a block without '$lost'"
		fi
		cmp -s "$rc" "$work/rc.broken" || fail "$script changed an init file whose block has no '$lost'"
		[ -x "$prefix/bin/go$exe" ] || fail "$script damaged the installation"
	done
done

cp "$work/rc.good" "$rc"
sh "$dist/gone/scripts/uninstall.sh" --prefix "$prefix" --rc "$rc" -q >"$work/log" 2>&1 || fail "uninstall.sh failed"
[ ! -e "$prefix" ] || fail "uninstall.sh left $prefix"
[ "$(grep -v '^$' "$rc" | tr '\n' ' ')" = 'before after last ' ] || fail "uninstall.sh changed the rest of the init file: $(cat "$rc")"

# Both scripts have the function: uninstall.sh works as a single file.
strip_block() {
	sed -n '/^block_begin=/,/^block_end=/p; /^strip_block() {/,/^}/p' "$root/gone/scripts/$1"
}
[ -n "$(strip_block install.sh)" ] && [ "$(strip_block install.sh)" = "$(strip_block uninstall.sh)" ] ||
	fail "strip_block of install.sh and uninstall.sh differ"

# The PowerShell scripts.
command -v powershell.exe >/dev/null 2>&1 && command -v cygpath >/dev/null 2>&1 || {
	echo "install check: ok (no PowerShell)"
	exit 0
}
ps1() {
	_script=$1
	shift
	powershell.exe -NoProfile -ExecutionPolicy Bypass \
		-File "$(cygpath -w "$dist/gone/scripts/$_script")" "$@" -NoEnv -Quiet >"$work/log" 2>&1
}

# As a pattern, g[o]ne is the directory gone next to it (R51): a prefix is
# never a pattern. The uninstaller used to remove the other installation.
mkdir "$work/ps"
other=$work/ps/gone
mkdir "$other"
echo mine >"$other/file"
if ps1 install.ps1 -Prefix "$(cygpath -w "$other")"; then
	fail "install.ps1 replaced a directory that is not empty"
fi
[ -f "$other/file" ] || fail "install.ps1 removed the files of $other"
rm "$other/file"
prefix="$work/ps/g[o]ne"
ps1 install.ps1 -Prefix "$(cygpath -w "$other")" || fail "install.ps1 failed"
if ps1 uninstall.ps1 -Prefix "$(cygpath -w "$prefix")"; then
	fail "uninstall.ps1 found an installation at $prefix"
fi
[ -f "$other/.gone-install" ] || fail "uninstall.ps1 -Prefix $prefix removed $other"
ps1 install.ps1 -Prefix "$(cygpath -w "$prefix")" || fail "install.ps1 failed for $prefix"
[ -x "$prefix/bin/go$exe" ] || fail "install.ps1 did not install into $prefix"
ps1 install.ps1 -Prefix "$(cygpath -w "$prefix")" || fail "the second install.ps1 failed for $prefix"
ps1 uninstall.ps1 -Prefix "$(cygpath -w "$prefix")" || fail "uninstall.ps1 failed for $prefix"
[ ! -e "$prefix" ] || fail "uninstall.ps1 left $prefix"
[ -f "$other/.gone-install" ] || fail "uninstall.ps1 -Prefix $prefix removed $other"
[ -z "$(ls -A "$work/ps" | grep -v '^gone$')" ] || fail "leftovers in $work/ps: $(ls -A "$work/ps")"

# The search for another Go on the system PATH, without a change to the
# environment: a drive that is gone, quotes and characters no path has must
# not stop it.
cat >"$work/find.ps1" <<'EOT'
param([string]$Script, [string]$Dir)
Set-StrictMode -Version 2.0
$ErrorActionPreference = 'Stop'
$ast = [Management.Automation.Language.Parser]::ParseFile($Script, [ref]$null, [ref]$null)
$def = $ast.Find({ param($n) $n -is [Management.Automation.Language.FunctionDefinitionAst] -and $n.Name -eq 'Find-GoDir' }, $true)
if (-not $def) { throw 'no function Find-GoDir' }
Invoke-Expression $def.Extent.Text
$gone = [char[]](68..90) | Where-Object { -not (Test-Path "${_}:") } | Select-Object -Last 1
$found = Find-GoDir "${gone}:\go\bin;;a|b<c;%GONE_NO_SUCH%\bin;`"$Dir`";$Dir"
if ($found -ne "`"$Dir`"") { throw "found $found" }
if (Find-GoDir "${gone}:\go\bin;$Dir\none") { throw 'found a directory without go.exe' }
EOT
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(cygpath -w "$work/find.ps1")" \
	"$(cygpath -w "$root/gone/scripts/install.ps1")" "$(cygpath -w "$dist/bin")" >"$work/log" 2>&1 ||
	fail "install.ps1 does not search a system PATH with a missing drive"

echo "install check: ok"
