// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import "strings"

// gonePkgRoots are the standard-library trees added by the GONE fork. They
// are not covered by the Go 1 compatibility promise that the api/*.txt files
// guard, so the API check skips them.
var gonePkgRoots = []string{"constraints", "ecs", "gamemath", "goex", "lazy", "xiter"}

func isGonePkg(path string) bool {
	for _, root := range gonePkgRoots {
		if path == root || strings.HasPrefix(path, root+"/") {
			return true
		}
	}
	return false
}

// goneFeatures are the API additions GONE makes to upstream standard-library
// packages, as api/go1*.txt lines. A release toolchain reads no api/next
// files, so they are listed here rather than there.
var goneFeatures = []string{
	"pkg go/build, type Package struct, GoneFiles []string",
}
