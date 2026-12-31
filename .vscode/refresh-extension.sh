#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Install the local vscode-gone extension from extensions/vscode-gone into the
# VS Code user profile as an unpacked extension.
#
# VS Code (1.149) ignores symlinked extension folders in ~/.vscode/extensions,
# so this copies instead. Re-run it after changing the grammar or the client,
# then "Developer: Reload Window" in every window where the extension is loaded.
#
# Needs node (the client bundle is built with npm anyway); rsync is optional.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
src="$root/extensions/vscode-gone"
[ -f "$src/package.json" ] || { echo "no extension at $src" >&2; exit 1; }

if [ ! -f "$src/out/extension.js" ] || [ "$src/src/extension.js" -nt "$src/out/extension.js" ]; then
	echo "building the client bundle"
	(cd "$src" && { [ -d node_modules ] || npm ci; } && npm run build)
fi

# node reads the path relative to its cwd: Git Bash rewrites /c/... only in
# arguments, so run it from the extension folder.
ext=$(cd "$src" && node -e 'const d=require("./package.json");console.log(d.publisher+"."+d.name)')
id=$ext-$(cd "$src" && node -e 'console.log(require("./package.json").version)')

# Drop earlier copies: older versions, and gone.gone-* / igadmg.gone-* from
# before the publisher was mechanicus. Two copies would both start gonepls.
for old in "$HOME/.vscode/extensions/$ext"-* "$HOME/.vscode/extensions/gone.gone"-* "$HOME/.vscode/extensions/igadmg.gone"-*; do
	[ -d "$old" ] && rm -rf "$old"
done

dst="$HOME/.vscode/extensions/$id"
mkdir -p "$dst"
# Only what a VSIX would carry: the bundle has no runtime node_modules.
for f in package.json language-configuration.json README.md NOTICE.md LICENSE images out syntaxes snippets; do
	[ -e "$src/$f" ] && cp -R "$src/$f" "$dst/"
done

echo "installed $id -> $dst"
echo "now reload the VS Code window(s) where .gone files are open"
