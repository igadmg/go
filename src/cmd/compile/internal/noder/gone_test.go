// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

import (
	"strings"
	"testing"

	"cmd/compile/internal/base"
	"cmd/compile/internal/syntax"
	"cmd/internal/obj"
)

func TestGoneShallowCheckOracle(t *testing.T) {
	oldCtxt, oldLang := base.Ctxt, base.Flag.Lang
	t.Cleanup(func() {
		base.Ctxt = oldCtxt
		base.Flag.Lang = oldLang
	})
	base.Ctxt = new(obj.Link)
	base.Ctxt.Pkgpath = "p"
	base.Flag.Lang = "go1.27"

	src := `package p

type T struct{ A int }

func (t T) lazy_X() int { return t.A }
`
	f, err := syntax.Parse(syntax.NewFileBase("p.go"), strings.NewReader(src), nil, nil, syntax.CheckBranches)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	oracle := goneShallowCheck(new(posMap), []*syntax.File{f})
	if oracle == nil {
		t.Fatal("goneShallowCheck returned nil")
	}

	var fd *syntax.FuncDecl
	for _, d := range f.DeclList {
		if fn, ok := d.(*syntax.FuncDecl); ok {
			fd = fn
		}
	}
	if fd == nil {
		t.Fatal("func declaration not found")
	}

	results, ok := oracle.FuncResultTypes(fd)
	if !ok {
		t.Fatal("FuncResultTypes failed")
	}
	if len(results) != 1 || results[0] != "int" {
		t.Fatalf("FuncResultTypes = %v, want [int]", results)
	}
}
