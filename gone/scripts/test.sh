#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Local test suite for the GONE toolchain.
#
# It never touches the network and never requires root. The toolchain must be
# built first:
#
#   gone/scripts/rebuild.sh
#
# Usage: gone/scripts/test.sh

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"

if [ ! -x "$gobin" ]; then
	echo "test.sh: toolchain is not built: $gobin" >&2
	echo "test.sh: run: $root/gone/scripts/rebuild.sh" >&2
	exit 1
fi

. "$root/gone/scripts/env.sh"
# The fork is a GOROOT tree, not a module. In module mode the go command
# refuses to resolve cmd/... packages ("not in std").
export GO111MODULE=off

echo "== go test cmd/compile/internal/gone/..."
"$gobin" test cmd/compile/internal/gone/...

echo "== go test cmd/compile/internal/syntax"
"$gobin" test cmd/compile/internal/syntax -count=1

echo "== go test noder (GONE hook) and gonefmt"
"$gobin" test -count=1 -run Gone cmd/compile/internal/noder
"$gobin" test -count=1 cmd/compile/gonefmt

echo "== go test std packages added by GONE"
# ecs uses GONE syntax (ecs.Id is a bits type), which go vet cannot parse.
"$gobin" test -count=1 -vet=off ecs/...
"$gobin" test -count=1 lazy xiter/... goex/... gamemath/... constraints

echo "== go test gone/tools/querygen"
(cd "$root" && "$gobin" test -count=1 ./gone/tools/querygen)

echo "== go/types and types2 std checks (GONE syntax packages are skipped)"
"$gobin" test -count=1 -run 'TestStdlib' go/types cmd/compile/internal/types2

echo "== go/build dependency rules for the new std packages"
"$gobin" test -count=1 -run TestDependencies go/build

echo "== go build cmd/compile/gonefmt"
"$gobin" build -o "$root/bin/gonefmt$goexe" cmd/compile/gonefmt

echo "== gonefmt smoke test"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
cat >"$tmp/x.go" <<'EOF'
package x

type X struct {
	A int
}

func (x X) Get() int { return x.A }
EOF
"$root/bin/gonefmt$goexe" "$tmp/x.go" >/dev/null

echo "== go list -export of a package of .gone files only"
# External generators type-check against this export data; a package with
# no .go file used to get none, and its importers saw invalid types.
mkdir -p "$tmp/goneonly/g"
printf 'module m\n\ngo 1.27\n' >"$tmp/goneonly/go.mod"
printf 'package g\n\nfunc F() int { return 1 }\n' >"$tmp/goneonly/g/g.gone"
export_file=$(cd "$tmp/goneonly" && GO111MODULE=on GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local \
	"$gobin" list -export -f '{{.Export}}' ./g)
if [ -z "$export_file" ]; then
	echo "test.sh: go list -export gave no export data for a .gone-only package" >&2
	exit 1
fi
echo "== go build cmd/gone and driver unit tests"
"$gobin" test -count=1 cmd/gone
"$gobin" build -o "$root/bin/gone$goexe" cmd/gone

echo "== go test gone/ext (external generators)"
(
	cd "$root/gone/ext"
	GO111MODULE=on GOWORK=off GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local \
		"$gobin" test -count=1 ./...
)

echo "== external generators end-to-end"
"$root/gone/scripts/ext-demo.sh"

echo "== gog component conformance (gfx)"
(
	cd "$root/test/gone/gogtest"
	GO111MODULE=on GOWORK=off GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local \
		"$root/bin/gone$goexe" test -count=1 ./...
	"$root/bin/gone$goexe" clean >/dev/null
)

echo "== gog input codegen"
(
	cd "$root/test/gone/goginput"
	GO111MODULE=on GOWORK=off GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local \
		"$root/bin/gone$goexe" test -count=1 ./...
	"$root/bin/gone$goexe" clean >/dev/null
)

echo "== golden tests"
"$root/gone/scripts/golden.sh" check

echo "== go test test/gone/testdata/mod (GONE + lazy behaviour)"
(
	cd "$root/test/gone/testdata/mod"
	# A module outside GOROOT/src: module mode, .gone files, no vet
	# (vet cannot parse GONE declarations).
	GO111MODULE=on GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off \
		"$gobin" test -count=1 -vet=off ./...
)

echo "== GONE state files and go test"
"$root/gone/scripts/state-files.sh"

echo "== console ECS demo"
"$root/gone/scripts/ecs-demo.sh" --quiet

echo "== gogen differential (accessors of game/np/ui, then the full API)"
"$root/gone/scripts/gogen-diff.sh" --check-only
"$root/test/gone/gogen-diff/full/check.sh"

echo "== ok"
