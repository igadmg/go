#!/bin/sh
# Install the local vscode-gone extension from extensions/vscode-gone into the
# VS Code user profile as an unpacked extension.
#
# VS Code (1.149) ignores symlinked extension folders in ~/.vscode/extensions,
# so this copies instead. Re-run it after changing the grammar, then
# "Developer: Reload Window" in every window where the extension is loaded.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
src="$root/extensions/vscode-gone"
[ -f "$src/package.json" ] || { echo "no extension at $src" >&2; exit 1; }

version=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["version"])' \
	"$src/package.json")
name=$(python3 -c 'import json,sys;d=json.load(open(sys.argv[1]));print(d["publisher"]+"."+d["name"])' \
	"$src/package.json")

dst="$HOME/.vscode/extensions/$name-$version"
mkdir -p "$dst"
rsync -a --delete --exclude '.git/' --exclude 'node_modules/' "$src/" "$dst/"

echo "installed $name@$version -> $dst"
echo "now reload the VS Code window(s) where .gone files are open"
