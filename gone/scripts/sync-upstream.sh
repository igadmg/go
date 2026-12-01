#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Rebase the GONE branch onto a new upstream release.
#
# The script never fetches from the network: run `git fetch upstream --tags`
# yourself first. This is deliberate, see the user's global rules.
#
# Usage:
#   gone/scripts/sync-upstream.sh upstream/release-branch.go1.28          # dry run
#   gone/scripts/sync-upstream.sh upstream/release-branch.go1.28 --apply  # rebase + test
#   gone/scripts/sync-upstream.sh --snapshot                              # refresh patch series
#
# On --apply the script:
#   1. refuses to run on a dirty tree;
#   2. saves a `gone-backup-<timestamp>` branch;
#   3. rebases `gone` onto the new upstream;
#   4. rewrites gone/upstream.lock for the new base (left uncommitted);
#   5. runs check-hooks.sh --enforce against the new base;
#   6. rebuilds the toolchain and runs test.sh;
#   7. prints the range-diff against the pre-rebase state.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
lock="$root/gone/upstream.lock"

usage() {
	cat >&2 <<EOF
usage: $0 <new-upstream-ref> [--apply]
       $0 --snapshot
EOF
}

if [ ! -f "$lock" ]; then
	echo "sync-upstream: missing $lock" >&2
	exit 1
fi

old_branch=$(sed -n 's/^branch=//p' "$lock")
if [ -z "$old_branch" ]; then
	echo "sync-upstream: branch= is missing in $lock" >&2
	exit 1
fi
# The exact base is the locked commit: upstream/$old_branch moves on with new
# point releases, and after a sync to a newer branch it would no longer be
# the base at all.
old_ref=$(sed -n 's/^commit=//p' "$lock")
if [ -z "$old_ref" ]; then
	old_ref="upstream/$old_branch"
fi

action=dry-run
snapshot=0
new_ref=""

while [ $# -gt 0 ]; do
	case "$1" in
	--apply)
		action=apply
		;;
	--dry-run)
		action=dry-run
		;;
	--snapshot)
		snapshot=1
		;;
	-h | --help)
		usage
		exit 0
		;;
	-*)
		echo "sync-upstream: unknown flag $1" >&2
		usage
		exit 2
		;;
	*)
		if [ -n "$new_ref" ]; then
			echo "sync-upstream: only one new ref is supported" >&2
			exit 2
		fi
		new_ref=$1
		;;
	esac
	shift
done

if [ "$snapshot" -eq 1 ] && [ -z "$new_ref" ]; then
	if ! git -C "$root" rev-parse --verify "$old_ref" >/dev/null 2>&1; then
		echo "sync-upstream: base ref $old_ref not found" >&2
		echo "sync-upstream: add the upstream remote and fetch first:" >&2
		echo "  git remote add upstream https://go.googlesource.com/go" >&2
		echo "  git fetch upstream --tags" >&2
		exit 1
	fi
	echo "== writing patch snapshot to gone/patches"
	git -C "$root" format-patch "$old_ref..gone" -o "$root/gone/patches"
	exit 0
fi

if [ -z "$new_ref" ]; then
	usage
	exit 2
fi

if [ "$action" = dry-run ]; then
	cat <<EOF
dry run; would execute:

  git -C $root status --porcelain
  git -C $root branch gone-backup-\$(date +%Y%m%d-%H%M%S) gone
  git -C $root switch gone
  git -C $root rebase --onto $new_ref $old_ref gone
  (rewrite gone/upstream.lock: branch/version/commit of $new_ref)
  $root/gone/scripts/check-hooks.sh --enforce --base $new_ref
  (rebuild the toolchain: src/make.bash, or src/make.bat on Windows)
  $root/gone/scripts/test.sh

Run again with --apply to do it.
EOF
	exit 0
fi

if [ -n "$(git -C "$root" status --porcelain)" ]; then
	echo "sync-upstream: working tree is dirty; commit or stash first" >&2
	exit 1
fi

if ! git -C "$root" rev-parse --verify "$old_ref" >/dev/null 2>&1; then
	echo "sync-upstream: base ref $old_ref not found" >&2
	echo "sync-upstream: add the upstream remote and fetch first:" >&2
	echo "  git remote add upstream https://go.googlesource.com/go" >&2
	echo "  git fetch upstream --tags" >&2
	exit 1
fi

if ! git -C "$root" rev-parse --verify "$new_ref" >/dev/null 2>&1; then
	echo "sync-upstream: new ref $new_ref not found; run: git fetch upstream --tags" >&2
	exit 1
fi
# Pin the commit now: a remote branch may move while we work.
new_commit=$(git -C "$root" rev-parse "$new_ref^{commit}")

backup="gone-backup-$(date +%Y%m%d-%H%M%S)"
echo "== backup branch: $backup"
git -C "$root" branch "$backup" gone

git -C "$root" switch gone

echo "== rebasing gone onto $new_ref (from $old_ref)"
if ! git -C "$root" rebase --onto "$new_ref" "$old_ref" gone; then
	cat >&2 <<EOF
sync-upstream: rebase failed.
Resolve conflicts, finish the rebase, update gone/upstream.lock
(commit=$new_commit) and run:
  $root/gone/scripts/check-hooks.sh --enforce --base $new_commit
  $root/gone/scripts/test.sh
or abort and restore:
  git -C $root rebase --abort
  git -C $root switch gone
  git -C $root reset --hard $backup
EOF
	exit 1
fi

# The rebased tree sits on the new base: record it in upstream.lock (the
# commit is left to the user, together with any hook fixes) and check the
# hooks against it, not against the old locked commit.
new_branch=${new_ref#upstream/}
new_version=$(git -C "$root" show "$new_commit:VERSION" 2>/dev/null | sed -n 1p || true)
tmp_lock="$lock.tmp"
sed -e "s|^branch=.*|branch=$new_branch|" \
	-e "s|^commit=.*|commit=$new_commit|" \
	-e "s|^version=.*|version=${new_version:-unknown}|" "$lock" >"$tmp_lock"
mv "$tmp_lock" "$lock"
echo "== upstream.lock: branch=$new_branch version=${new_version:-unknown} commit=$new_commit"

"$root/gone/scripts/check-hooks.sh" --enforce --base "$new_commit"

# test.sh uses bin/go and the installed compiler: rebuild them from the
# rebased sources first, or the tests exercise the old toolchain.
echo "== rebuilding the toolchain"
case "$(uname -s)" in
MINGW* | MSYS* | CYGWIN*)
	# make.bash refuses to run under MinGW/MSYS.
	# .\make.bat, not make.bat: with NoDefaultCurrentDirectoryInExePath
	# set, cmd does not look for commands in the current directory.
	(cd "$root/src" && cmd //c '.\make.bat')
	;;
*)
	(cd "$root/src" && ./make.bash)
	;;
esac
"$root/gone/scripts/test.sh"

echo "== range-diff (pre-rebase commits vs post-rebase commits)"
git -C "$root" range-diff "$old_ref..$backup" "$new_commit..gone" || true

cat <<EOF
== done
Next steps:
  1. review gone/upstream.lock (rewritten above, not committed);
  2. commit it together with any hook fixes;
  3. tag: git tag -a gone-vX.Y-goA.B.C -m "...";
  4. refresh patches: $root/gone/scripts/sync-upstream.sh --snapshot.
EOF
