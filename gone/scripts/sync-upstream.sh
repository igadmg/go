#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Move GONE onto a new upstream release.
#
# Every GONE version lives in its own branch gone-A.B.C, A.B.C being the
# upstream Go version (see gone/doc/03.upstream-sync.md). Run the script on
# the branch of the current version: it makes the branch of the new version
# from it and rebases that one; the current branch stays as it was.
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
#   2. creates the branch gone-<new Go version> from the current branch
#      (and refuses if it exists);
#   3. rebases it onto the new upstream;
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

cur_branch=$(git -C "$root" symbolic-ref --quiet --short HEAD || true)
case "$cur_branch" in
gone | gone-*) ;;
*)
	echo "sync-upstream: run on a gone branch (gone-A.B.C), not on '${cur_branch:-detached HEAD}'" >&2
	exit 1
	;;
esac
new_version=""
if git -C "$root" rev-parse --verify "$new_ref" >/dev/null 2>&1; then
	new_version=$(git -C "$root" show "$new_ref:VERSION" 2>/dev/null | sed -n 1p || true)
fi
new_gone=gone-${new_version#go}

if [ "$action" = dry-run ]; then
	cat <<EOF
dry run; would execute:

  git -C $root status --porcelain
  git -C $root switch -c $new_gone $cur_branch
  git -C $root rebase --onto $new_ref $old_ref $new_gone
  (rewrite gone/upstream.lock: branch/version/commit of $new_ref)
  $root/gone/scripts/check-hooks.sh --enforce --base $new_ref
  $root/gone/scripts/rebuild.sh --quiet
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
if [ -z "$new_version" ]; then
	echo "sync-upstream: no VERSION in $new_ref" >&2
	exit 1
fi
if git -C "$root" rev-parse --verify --quiet "refs/heads/$new_gone" >/dev/null; then
	echo "sync-upstream: branch $new_gone already exists" >&2
	exit 1
fi

echo "== branch $new_gone from $cur_branch ($cur_branch stays as it is)"
git -C "$root" switch -c "$new_gone" "$cur_branch"

echo "== rebasing $new_gone onto $new_ref (from $old_ref)"
if ! git -C "$root" rebase --onto "$new_ref" "$old_ref" "$new_gone"; then
	cat >&2 <<EOF
sync-upstream: rebase failed.
Resolve conflicts, finish the rebase, update gone/upstream.lock
(commit=$new_commit) and run:
  $root/gone/scripts/check-hooks.sh --enforce --base $new_commit
  $root/gone/scripts/test.sh
or abort and go back:
  git -C $root rebase --abort
  git -C $root switch $cur_branch
  git -C $root branch -D $new_gone
EOF
	exit 1
fi

# The rebased tree sits on the new base: record it in upstream.lock (the
# commit is left to the user, together with any hook fixes) and check the
# hooks against it, not against the old locked commit.
new_branch=${new_ref#upstream/}
tmp_lock="$lock.tmp"
sed -e "s|^branch=.*|branch=$new_branch|" \
	-e "s|^commit=.*|commit=$new_commit|" \
	-e "s|^version=.*|version=$new_version|" "$lock" >"$tmp_lock"
mv "$tmp_lock" "$lock"
echo "== upstream.lock: branch=$new_branch version=$new_version commit=$new_commit"

"$root/gone/scripts/check-hooks.sh" --enforce --base "$new_commit"

# test.sh uses bin/go and the installed compiler: rebuild them from the
# rebased sources first, or the tests exercise the old toolchain.
echo "== rebuilding the toolchain"
"$root/gone/scripts/rebuild.sh" --quiet
"$root/gone/scripts/test.sh"

echo "== range-diff (pre-rebase commits vs post-rebase commits)"
git -C "$root" range-diff "$old_ref..$cur_branch" "$new_commit..$new_gone" || true

cat <<EOF
== done
Next steps:
  1. review gone/upstream.lock (rewritten above, not committed);
  2. commit it together with any hook fixes;
  3. tag: git tag -a gone${new_version#go}.0 -m "GONE ${new_version#go}.0 on $new_version";
     push: git push origin $new_gone gone${new_version#go}.0;
  4. refresh patches: $root/gone/scripts/sync-upstream.sh --snapshot.
EOF
