#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Verify that every hook listed in gone/hooks.manifest is still present, as
# many times as the manifest says, and that every GONE-HOOK marker in src has
# its own manifest line.
#
# Applied hooks must be found; planned hooks are only reported. This is the
# safety net for upstream rebases: if upstream moved or deleted the code we
# patched, the marker disappears and the script fails.
#
# Usage: gone/scripts/check-hooks.sh [--enforce] [--base <upstream-ref>]
#
# --base overrides the upstream base (commit= in gone/upstream.lock) for the
# diff check. sync-upstream.sh passes the new upstream ref right after a
# rebase, before upstream.lock is committed: comparing the rebased tree with
# the old base would report every file upstream changed between releases.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
manifest="$root/gone/hooks.manifest"
enforce=0
base_override=""

usage() {
	echo "usage: $0 [--enforce] [--base <upstream-ref>]"
}

while [ $# -gt 0 ]; do
	case "$1" in
	--enforce)
		enforce=1
		;;
	--base)
		if [ $# -lt 2 ] || [ -z "$2" ]; then
			usage >&2
			exit 2
		fi
		base_override=$2
		shift
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		usage >&2
		exit 2
		;;
	esac
	shift
done

if [ ! -f "$manifest" ]; then
	echo "check-hooks: missing manifest: $manifest" >&2
	exit 1
fi

missing=0
applied=0
planned=0

while IFS='|' read -r status file marker desc; do
	case "$status" in
	'' | '#'*) continue ;;
	esac

	# The number of lines with the marker may stand before the description,
	# which can have a "|" of its own.
	want=${desc%%|*}
	case "$want" in
	"$desc" | '' | *[!0-9]*) want=1 ;;
	*) desc=${desc#*|} ;;
	esac

	case "$status" in
	applied | planned) ;;
	*)
		echo "check-hooks: bad status '$status' for $file" >&2
		missing=1
		continue
		;;
	esac

	if [ ! -f "$root/$file" ]; then
		if [ "$status" = applied ]; then
			echo "FAIL  missing file: $file ($desc)" >&2
			missing=1
		else
			echo "plan  missing file: $file ($desc)"
			planned=$((planned + 1))
		fi
		continue
	fi

	found=$(grep -Fc -- "$marker" "$root/$file" || true)
	if [ "$found" -ne 0 ]; then
		if [ "$found" -ne "$want" ]; then
			echo "FAIL  hook found $found times, not $want: $file: [$marker] ($desc)" >&2
			missing=1
			continue
		fi
		case "$status" in
		applied) applied=$((applied + 1)) ;;
		planned) planned=$((planned + 1)) ;;
		esac
	else
		if [ "$status" = applied ]; then
			echo "FAIL  hook not found: $file: [$marker] ($desc)" >&2
			missing=1
		else
			echo "plan  $file: [$marker] ($desc)"
			planned=$((planned + 1))
		fi
	fi
done <"$manifest"

# Every GONE-HOOK marker in the source must have its own manifest line for
# its file. Hooks live in the compiler, cmd/go, go/types, go/build and
# cmd/api, so scan all of src. The source marker is the comment text after
# "GONE-HOOK: "; it may go on with a description (" - ..."), a closing
# parenthesis, a colon or a parenthesized note, and some names contain
# parentheses themselves ("operator overloading (binary)"). So a manifest
# marker matches when it is the whole source text or a prefix of it
# followed by " - ", ":", ")" or " (". A word after a space does not
# continue it: a short marker "gone" does not cover "gone files" (R41).
unlisted=$(grep -RHn --include='*.go' -- 'GONE-HOOK: ' "$root/src" 2>/dev/null |
	awk -v root="$root/" -v manifest="$manifest" '
	BEGIN {
		while ((getline line < manifest) > 0) {
			if (line ~ /^[ \t]*#/ || line == "")
				continue
			n = split(line, f, "|")
			if (n < 3)
				continue
			m = f[3]
			if (substr(m, 1, 11) != "GONE-HOOK: ")
				continue
			cnt[f[2]]++
			mk[f[2], cnt[f[2]]] = substr(m, 12)
		}
	}
	{
		s = $0
		if (index(s, root) == 1)
			s = substr(s, length(root) + 1)
		c = index(s, ":")
		path = substr(s, 1, c - 1)
		rest = substr(s, c + 1)
		c = index(rest, ":")
		lineno = substr(rest, 1, c - 1)
		text = substr(rest, index(rest, "GONE-HOOK: ") + 11)
		ok = 0
		for (i = 1; i <= cnt[path]; i++) {
			m = mk[path, i]
			if (index(text, m) != 1)
				continue
			tail = substr(text, length(m) + 1)
			if (tail == "" || tail ~ /^( - |:|\)| \()/) {
				ok = 1
				break
			}
		}
		if (!ok)
			printf "%s:%s: GONE-HOOK: %s\n", path, lineno, text
	}' || true)
if [ -n "$unlisted" ]; then
	printf '%s\n' "$unlisted" | while IFS= read -r hook; do
		echo "FAIL  GONE-HOOK marker not in hooks.manifest: $hook" >&2
	done
	missing=1
fi

# Compare with the upstream base (--base, else upstream.lock): every upstream
# file the fork modifies (or deletes) must be listed in the manifest. New
# files are allowed anywhere. Needs the base commit locally; skipped otherwise.
lock="$root/gone/upstream.lock"
if [ -n "$base_override" ]; then
	base=$base_override
	if ! git -C "$root" rev-parse --verify --quiet "$base^{commit}" >/dev/null; then
		echo "check-hooks: base $base not found" >&2
		exit 2
	fi
else
	base=$(sed -n 's/^commit=//p' "$lock" 2>/dev/null || true)
fi
if [ -n "$base" ] && git -C "$root" rev-parse --verify --quiet "$base^{commit}" >/dev/null; then
	# One path per line, as it is: no quotes around letters outside ASCII.
	unlisted=$(git -C "$root" -c core.quotePath=false diff --name-only --diff-filter=MDRT "$base" -- . ':!gone' |
		awk -F '|' '
		NR == FNR { if ($0 !~ /^#/ && NF > 2) listed[$2] = 1; next }
		!($0 in listed)' "$manifest" - || true)
	if [ -n "$unlisted" ]; then
		printf '%s\n' "$unlisted" | while IFS= read -r rel; do
			echo "FAIL  upstream file changed outside hooks.manifest: $rel" >&2
		done
		missing=1
	fi
else
	echo "WARN  upstream base ${base:-<none>} not available; skipped the diff check" >&2
fi

echo "check-hooks: applied=$applied planned=$planned"

if [ "$missing" -ne 0 ] && [ "$enforce" -ne 0 ]; then
	echo "check-hooks: FAILED" >&2
	exit 1
fi

exit 0
