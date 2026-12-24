// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"

	"cmd/gone/internal/querygen"
)

// A query of package a finds the entities of package b through the query
// file of b, which imports a. An in-package test of a that imports b then
// makes a cycle that nobody wrote: a's test, b, a. The go command names the
// query file, which is not in the source tree. Leaving the query out of b
// would let a test change what the program finds, so the driver leaves the
// files alone and says what to do with the test (D119).

// testPackage is what explainTestCycles needs of `go list -test -json`.
type testPackage struct {
	Dir         string
	ImportPath  string
	Name        string
	ForTest     string
	TestGoFiles []string
	Module      *struct{ Path, Dir string }
	Error       *struct{ ImportStack []string }
}

// explainTestCycles returns what to print after go test of patterns failed:
// one message for every tested package that a query file keeps from building.
func (d *driver) explainTestCycles(patterns []string) []string {
	if d.queryOverlay == "" {
		return nil
	}
	args := []string{"list", "-e", "-test", "-json=Dir,ImportPath,Name,ForTest,TestGoFiles,Module,Error"}
	out, err := d.goOutput(d.withQueryOverlay(append(args, patterns...))...)
	if err != nil {
		return nil // go test has said what is wrong
	}
	pkgs := map[string]*testPackage{}
	var broken []*testPackage
	for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); {
		p := new(testPackage)
		if err := dec.Decode(p); err != nil {
			return nil
		}
		pkgs[p.ImportPath] = p
		if p.ForTest != "" && p.Error != nil {
			broken = append(broken, p)
		}
	}
	var msgs []string
	for _, b := range broken {
		if p := pkgs[b.ForTest]; p != nil && p.Module != nil {
			if msg := d.explainTestCycle(p, b.Error.ImportStack); msg != "" {
				msgs = append(msgs, msg)
			}
		}
	}
	return msgs
}

// explainTestCycle explains the import cycle stack, which starts and ends at
// p, or returns "" if no query file takes part in it.
func (d *driver) explainTestCycle(p *testPackage, stack []string) string {
	if len(stack) < 3 || stack[0] != p.ImportPath || stack[len(stack)-1] != p.ImportPath {
		return ""
	}
	for i, from := range stack[1 : len(stack)-1] {
		to := stack[i+2]
		rel, ok := strings.CutPrefix(from, p.Module.Path)
		if !ok {
			continue
		}
		dir := filepath.Join(p.Module.Dir, filepath.FromSlash(rel))
		if !fileImports(filepath.Join(d.cache, "queries", filepath.FromSlash(rel), querygen.FileName), to) || querygen.PackageImports(dir)[to] {
			continue
		}
		test := "a test"
		for _, name := range p.TestGoFiles {
			if fileImports(filepath.Join(p.Dir, name), stack[1]) {
				test = name
				break
			}
		}
		through := ""
		if from != stack[1] {
			through = ", and through it " + from
		}
		return fmt.Sprintf("the import cycle in the test of %s: %s imports %s%s, and %s has entities that a query of %s finds, for which gone makes it import %s. Move the test to %s, or change its package clause to %s_test.",
			p.ImportPath, test, stack[1], through, from, to, to, from, p.Name)
	}
	return ""
}

// fileImports reports whether the Go file name imports path.
func fileImports(name, path string) bool {
	f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
	if err != nil {
		return false
	}
	for _, imp := range f.Imports {
		if p, err := strconv.Unquote(imp.Path.Value); err == nil && p == path {
			return true
		}
	}
	return false
}
