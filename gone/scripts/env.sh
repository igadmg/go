# Copyright 2026 The GONE Authors. All rights reserved.
# Use of this source code is governed by a BSD-style
# license that can be found in the LICENSE file.
#
# The environment of the GONE scripts, sourced after $root is set:
#
#   . "$root/gone/scripts/env.sh"
#
# The go command of this tree, offline and without toolchain switching. The
# build cache stays in a writable temp area unless GOCACHE is set: the
# sandbox may mount the default ~/.cache/go-build read-only. GO111MODULE is
# the caller's: std and cmd tests need it off, module tests on.

export GOROOT="$root"
export PATH="$root/bin:$PATH"
: "${GOCACHE:=${TMPDIR:-/tmp}/gone-gocache}"
export GOCACHE
mkdir -p "$GOCACHE"
export GOTOOLCHAIN=local
export GOPROXY=off
export GOSUMDB=off

# goexe is the suffix of executables (.exe on Windows): a binary built with
# go build -o "$root/bin/name$goexe" is the one PATH finds.
goexe=$("$root/bin/go" env GOEXE)
