#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# End-to-end check of the GONE state files (0.gone_schema.json,
# 0.gone_meta.json) that the compiler keeps next to package sources:
#
#   - go build writes them;
#   - go test leaves them as go build wrote them (DF2): the test variant of
#     a package sees the same GONE declarations, and an external p_test
#     package declares none (cmd/go parses _test.go files with go/parser,
#     so GONE syntax cannot appear there; a compile that would see such
#     declarations does not write the files at all, see gone.Plan.Test);
#   - go test bumps the versions after a component change, as go build;
#   - with -overlay the files stay in the package directory, not next to
#     the overlay copy (cmd/go passes -gone-pkgdir, DF14);
#   - a build with -gone-dump-gen writes its dump again after the dump was
#     deleted (such a build is never a cache hit, DF14).
#
# Usage: gone/scripts/state-files.sh

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"

if [ ! -x "$gobin" ]; then
	echo "state-files.sh: toolchain is not built: $gobin" >&2
	exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT HUP INT TERM

export GOROOT="$root"
export PATH="$root/bin:$PATH"
: "${GOCACHE:=${TMPDIR:-/tmp}/gone-gocache}"
export GOCACHE
mkdir -p "$GOCACHE"
export GO111MODULE=on
export GOFLAGS=-tags=gone
export GOTOOLCHAIN=local
export GOPROXY=off
export GOSUMDB=off

mod="$work/mod"
mkdir -p "$mod/foo"
cat >"$mod/go.mod" <<'EOF'
module gone.test/state

go 1.26
EOF
cat >"$mod/foo/foo.go" <<'EOF'
//go:build gone

package foo

import "ecs"

type Pos struct{ X, Y int }

type Thing entity {
	Pos *Pos
}

type W world {
	Thing
}
EOF
cat >"$mod/foo/int_test.go" <<'EOF'
//go:build gone

package foo

import "testing"

func TestInternal(t *testing.T) {
	w := NewW()
	t.Cleanup(w.Destroy)
	if w.Thing.Make().Pos == nil {
		t.Fatal("no Pos")
	}
}
EOF
cat >"$mod/foo/ext_test.go" <<'EOF'
//go:build gone

package foo_test

import (
	"testing"

	"gone.test/state/foo"
)

func TestExternal(t *testing.T) {
	w := foo.NewW()
	t.Cleanup(w.Destroy)
	_ = w
}
EOF

fail() {
	echo "state-files.sh: $*" >&2
	exit 1
}

schema=foo/0.gone_schema.json

cd "$mod"
"$gobin" build ./...
for f in 0.gone_schema.json 0.gone_meta.json; do
	[ -f "foo/$f" ] || fail "go build did not write foo/$f"
	cp "foo/$f" "$work/$f.v1"
done
grep -q '"gone.test/state/foo.Thing"' "$schema" || fail "the manifest does not list foo.Thing"

# DF2: go test leaves the manifests as go build wrote them.
"$gobin" test -count=1 -vet=off ./... >/dev/null
for f in 0.gone_schema.json 0.gone_meta.json; do
	cmp -s "foo/$f" "$work/$f.v1" || {
		diff "$work/$f.v1" "foo/$f" >&2 || true
		fail "go test rewrote foo/$f (DF2)"
	}
done

# A changed component bumps Pos and Thing to version 2 in go test too.
sed 's/type Pos struct{ X, Y int }/type Pos struct{ X, Y, Z int }/' foo/foo.go >foo/foo.go.new
mv foo/foo.go.new foo/foo.go
"$gobin" test -count=1 -vet=off ./... >/dev/null
grep -q '"version": 2' "$schema" || fail "go test did not bump the versions after a component change"

# -overlay hands the compiler a copy of foo.go from another directory; the
# state files must still be read and written in foo/.
# The copy is outside the module, so ./... does not build it as a package.
mkdir "$work/over"
sed 's/type Pos struct{ X, Y, Z int }/type Pos struct{ X, Y, Z, W int }/' foo/foo.go >"$work/over/foo.go"
printf '{"Replace": {"foo/foo.go": "../over/foo.go"}}
' >overlay.json
"$gobin" build -overlay overlay.json ./...
[ ! -e "$work/over/0.gone_schema.json" ] || fail "-overlay: the manifest was written next to the overlay copy"
grep -q '"version": 3' "$schema" || fail "-overlay: the manifest in foo/ was not updated"

# A dump build runs the compiler even when nothing changed.
"$gobin" build -gcflags=gone.test/state/foo=-gone-dump-gen=dump ./...
[ -d dump ] || fail "-gone-dump-gen wrote no dump"
rm -rf dump
"$gobin" build -gcflags=gone.test/state/foo=-gone-dump-gen=dump ./...
[ -d dump ] || fail "-gone-dump-gen wrote no dump on the second build (cache hit)"

echo "state-files.sh: ok"
