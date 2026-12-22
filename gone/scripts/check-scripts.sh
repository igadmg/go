#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Check check-hooks.sh, sync-upstream.sh and the arguments of ecs-dump.sh on
# a small stand-in for this repository: a new git repository in a temporary
# directory with copies of the scripts and stubs for the ones that build. The
# real repository and the network are not touched.
#
# Usage: gone/scripts/check-scripts.sh

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/gone-scripts-check.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
trap 'exit 1' HUP INT TERM

# Nothing of the user's git: no other repository, no hooks, no signing.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY || true
HOME=$work/home
GIT_CONFIG_GLOBAL=$work/gitconfig
GIT_CONFIG_NOSYSTEM=1
export HOME GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM
mkdir "$HOME"
cat >"$GIT_CONFIG_GLOBAL" <<'EOT'
[user]
	name = check
	email = check@localhost
[core]
	autocrlf = false
EOT

fail() {
	echo "check-scripts: $*" >&2
	[ ! -s "$work/log" ] || sed 's/^/    /' "$work/log" >&2
	exit 1
}

# ok and no run a command that must succeed or fail; its output is in $log.
ok() {
	_what=$1
	shift
	"$@" >"$work/log" 2>&1 || fail "$_what: failed"
}
no() {
	_what=$1
	shift
	if "$@" >"$work/log" 2>&1; then fail "$_what: did not fail"; fi
}
says() {
	grep -qF -- "$1" "$work/log" || fail "the output does not say '$1'"
}

# The upstream base, then GONE on top of it. The path has a space.
repo="$work/re po"
mkdir -p "$repo/src" "$repo/gone/scripts"
cd "$repo"
git init -q
git symbolic-ref HEAD refs/heads/upstream-1.27
echo go1.27.5 >VERSION
printf 'package a\n\n// one\n\n// two\n\n// three\n' >"src/a b.go"
printf 'package c\n' >src/c.go
printf 'package d\n' >"src/д d.go"
git add .
git commit -qm base
base=$(git rev-parse HEAD)

git checkout -qb gone-1.27.5
printf 'package a\n\n// GONE-HOOK: some files\n\n// GONE-HOOK: some files - again\n\n// GONE-HOOK: some files\n' >"src/a b.go"
cp "$root/gone/scripts/check-hooks.sh" "$root/gone/scripts/sync-upstream.sh" \
	"$root/gone/scripts/ecs-dump.sh" gone/scripts/
for stub in rebuild.sh test.sh; do
	printf '#!/bin/sh\necho "$(basename "$0") $*" >>"%s"\n' "$work/calls" >"gone/scripts/$stub"
done
chmod +x gone/scripts/*.sh
cat >gone/hooks.manifest <<'EOT'
# comment
applied|src/a b.go|GONE-HOOK: some files|3|edits of a file (a|b)
planned|src/none.go|GONE-HOOK: later|not made yet
EOT
printf 'branch=release-branch.go1.27\nversion=go1.27.5\ncommit=%s\n' "$base" >gone/upstream.lock
git add .
git commit -qm gone
hooks() {
	sh gone/scripts/check-hooks.sh --enforce "$@"
}

echo "== check-hooks.sh"
ok "a tree with its hooks" hooks
says "applied=1 planned=1"
cp "src/a b.go" "$work/a.go"
sed '3d' "$work/a.go" >"src/a b.go"
no "one marker of three is lost" hooks
says "found 2 times, not 3: src/a b.go"
{ cat "$work/a.go" && echo '// GONE-HOOK: some files'; } >"src/a b.go"
no "a marker more than listed" hooks
says "found 4 times, not 3"
sed 's/some files/other files/' "$work/a.go" >"src/a b.go"
no "all markers are lost" hooks
says "hook not found: src/a b.go"
cp "$work/a.go" "src/a b.go"
sed '/^applied/s/|3|/|/' gone/hooks.manifest >"$work/manifest"
cp gone/hooks.manifest "$work/manifest.good"
cp "$work/manifest" gone/hooks.manifest
no "no count is a count of one" hooks
says "found 3 times, not 1"
cp "$work/manifest.good" gone/hooks.manifest
echo '// GONE-HOOK: unknown' >>src/c.go
no "a marker without a manifest line" hooks
says "not in hooks.manifest: src/c.go:2"
printf 'package c // changed\n' >src/c.go
printf 'package d // changed\n' >"src/д d.go"
no "a change outside the manifest" hooks
says "outside hooks.manifest: src/c.go"
says "outside hooks.manifest: src/д d.go"
git checkout -q .
ok "the tree as it was" hooks

echo "== sync-upstream.sh"
sync() {
	sh gone/scripts/sync-upstream.sh "$@"
}
# New releases of upstream, as git fetch would leave them.
git checkout -q upstream-1.27
echo go1.28 >VERSION
printf 'package c // 1.28\n' >src/c.go
git commit -qam 1.28
new=$(git rev-parse HEAD)
git update-ref refs/remotes/upstream/release-branch.go1.28 HEAD
echo go1.29 >VERSION
printf 'package a\n\n// 1.29\n' >"src/a b.go"
git commit -qam 1.29
git update-ref refs/remotes/upstream/release-branch.go1.29 HEAD
git checkout -qb other gone-1.27.5
no "a branch that is not gone's" sync upstream/release-branch.go1.28
says "run on a gone branch"
git checkout -q gone-1.27.5
gone=$(git rev-parse HEAD)

no "no arguments" sync
no "an unknown flag" sync --snapshot
says "unknown flag --snapshot"
ok "a dry run" sync upstream/release-branch.go1.28
says "switch -c gone-1.28 gone-1.27.5"
[ "$(git rev-parse HEAD) $(git branch --list 'gone*' | wc -l | tr -d ' ')" = "$gone 1" ] ||
	fail "the dry run changed the repository"
[ ! -e "$work/calls" ] || fail "the dry run built something"
no "an unknown release" sync upstream/release-branch.go1.30 --apply
says "not found"
echo dirt >src/new.go
no "a dirty tree" sync upstream/release-branch.go1.28 --apply
says "working tree is dirty"
rm src/new.go

no "a conflict" sync upstream/release-branch.go1.29 --apply
says "rebase failed"
git rebase --abort
git switch -q gone-1.27.5
git branch -qD gone-1.29

ok "a new release" sync upstream/release-branch.go1.28 --apply
[ "$(git symbolic-ref --short HEAD)" = gone-1.28 ] || fail "not on the new branch"
[ "$(git rev-parse gone-1.27.5)" = "$gone" ] || fail "the old branch has moved"
[ "$(git merge-base HEAD "$new")" = "$new" ] || fail "the new branch is not on the new release"
[ "$(tr '\n' ' ' <gone/upstream.lock)" = "branch=release-branch.go1.28 version=go1.28 commit=$new " ] ||
	fail "upstream.lock: $(cat gone/upstream.lock)"
[ "$(tr '\n' ' ' <"$work/calls")" = "rebuild.sh --quiet test.sh  " ] || fail "calls: $(cat "$work/calls")"
git commit -qam lock
git checkout -q gone-1.27.5
no "a branch that exists" sync upstream/release-branch.go1.28 --apply
says "gone-1.28 already exists"

echo "== ecs-dump.sh"
dump() {
	sh gone/scripts/ecs-dump.sh "$@"
}
mkdir -p "$work/mine/player" "$work/empty"
echo mine >"$work/mine/player/save"
no "a directory with other files" dump "$work/mine"
says "was not made by this script"
[ -f "$work/mine/player/save" ] || fail "ecs-dump.sh removed a file"
no "a file" dump "$work/mine/player/save"
says "was not made by this script"
# Past the check there is no toolchain here.
no "an empty directory" dump "$work/empty"
says "toolchain is not built"
: >"$work/mine/.ecs-dump"
no "a directory of the script" dump "$work/mine"
says "toolchain is not built"

echo "check-scripts: ok"
