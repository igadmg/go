#!/bin/sh
# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# Build GONE distributions with gone/tools/gonedist: archives and native
# installer packages (msi, pkg, deb, rpm) for the targets given, into
# pkg/gonedist. See gone/doc/16.install.md.
#
# The toolchain of this tree must be built first (rebuild.sh); gonedist
# cross-compiles every target with it and leaves bin/ and pkg/ as they are.
#
# Usage: gone/scripts/dist.sh [gonedist flags] [goos/goarch ... | all]
#   gone/scripts/dist.sh                       # the host: archive + native package
#   gone/scripts/dist.sh -formats archive all  # archives for every target
#   gone/scripts/dist.sh -h                    # every flag

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd)
gobin="$root/bin/go"
if [ ! -x "$gobin" ] && [ -x "$gobin.exe" ]; then
	gobin="$gobin.exe"
fi
if [ ! -x "$gobin" ]; then
	echo "dist.sh: toolchain is not built: run gone/scripts/rebuild.sh" >&2
	exit 1
fi

: "${GOCACHE:=${TMPDIR:-/tmp}/gone-gocache}"
export GOCACHE
mkdir -p "$GOCACHE"

cd "$root"
exec env -u GOFLAGS -u GOOS -u GOARCH GOROOT="$root" GO111MODULE=off GOTOOLCHAIN=local \
	"$gobin" run ./gone/tools/gonedist "$@"
