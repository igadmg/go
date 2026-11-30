#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Verify that every hook listed in gone/hooks.manifest is still present.
#
# Applied hooks must be found; planned hooks are only reported. This is the
# safety net for upstream rebases: if upstream moved or deleted the code we
# patched, the marker disappears and the script fails.
#
# Usage: gone/scripts/check-hooks.sh [--enforce]

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
manifest="$root/gone/hooks.manifest"
enforce=0

case "${1:-}" in
--enforce)
	enforce=1
	;;
-h | --help)
	echo "usage: $0 [--enforce]"
	exit 0
	;;
"") ;;
*)
	echo "usage: $0 [--enforce]" >&2
	exit 2
	;;
esac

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

	if grep -Fq -- "$marker" "$root/$file"; then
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

# Warn about GONE-HOOK markers in the compiler that are not in the manifest.
# Limit the scan to the directories we are allowed to patch.
found=$(grep -RFls "GONE-HOOK" "$root/src/cmd/compile" "$root/src/cmd/go" 2>/dev/null || true)
if [ -n "$found" ]; then
	for f in $found; do
		rel=${f#"$root/"}
		if ! grep -q "^[^#]*|$rel|" "$manifest"; then
			echo "WARN  unlisted GONE-HOOK in $rel" >&2
		fi
	done
fi

# Compare with the upstream base from upstream.lock: every upstream file the
# fork modifies (or deletes) must be listed in the manifest. New files are
# allowed anywhere. Needs the base commit locally; skipped otherwise.
lock="$root/gone/upstream.lock"
base=$(sed -n 's/^commit=//p' "$lock" 2>/dev/null || true)
if [ -n "$base" ] && git -C "$root" rev-parse --verify --quiet "$base^{commit}" >/dev/null; then
	changed=$(git -C "$root" diff --name-only --diff-filter=MDRT "$base" -- . ':!gone' || true)
	for rel in $changed; do
		if ! grep -q "^[^#]*|$rel|" "$manifest"; then
			echo "FAIL  upstream file changed outside hooks.manifest: $rel" >&2
			missing=1
		fi
	done
else
	echo "WARN  upstream base ${base:-<none>} not available; skipped the diff check" >&2
fi

echo "check-hooks: applied=$applied planned=$planned"

if [ "$missing" -ne 0 ] && [ "$enforce" -ne 0 ]; then
	echo "check-hooks: FAILED" >&2
	exit 1
fi

exit 0
