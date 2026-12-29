// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package load

import (
	"path/filepath"
	"slices"
	"strings"

	"cmd/go/internal/base"
	"cmd/go/internal/fsys"
)

// goneCheckPatterns reports a .gone file among the package patterns, as in
// go run main.gone. Without it, the file is taken for an import path: "no
// required module provides package main.gone". A package can be made of .go
// files on the command line, not of .gone files: they need their directory,
// which has the state files and the generated code (R63).
func goneCheckPatterns(patterns []string) {
	for _, p := range patterns {
		if !strings.HasSuffix(p, ".gone") {
			continue
		}
		fi, err := fsys.Stat(p)
		if err != nil || fi.IsDir() {
			continue
		}
		dir := filepath.ToSlash(filepath.Dir(p))
		if dir != "." && dir != ".." && !strings.HasPrefix(dir, "../") && !filepath.IsAbs(p) {
			dir = "./" + dir
		}
		base.Fatalf("go: %s: a .gone file cannot be named on the command line; name its package (%s)", p, dir)
	}
}

// allGoneFiles returns the .gone files of p with those that the build
// constraints exclude, which go/build has among the other ignored files.
func (p *Package) allGoneFiles() []string {
	files := slices.Clone(p.GoneFiles)
	for _, name := range p.IgnoredOtherFiles {
		if strings.HasSuffix(name, ".gone") {
			files = append(files, name)
		}
	}
	return files
}
