// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

import (
	"os"
	"path/filepath"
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

// TestGoneProcessSkipsBrokenPackage checks that the GONE pass does not run on
// a package whose parse reported errors: the trees may contain Bad* nodes, and
// generators must never see them.
func TestGoneProcessSkipsBrokenPackage(t *testing.T) {
	old := goneErrorCount
	t.Cleanup(func() { goneErrorCount = old })
	goneErrorCount = func() int { return 1 }

	src := `package p

import "ecs"

type E entity {
	A *int
}

func f() { x := ; _ = x }
`
	f, _ := syntax.Parse(syntax.NewFileBase("p.gone"), strings.NewReader(src), func(error) {}, nil, syntax.CheckBranches|syntax.Gone)
	if f == nil {
		t.Fatal("parse: nil file")
	}
	var td *syntax.TypeDecl
	for _, d := range f.DeclList {
		if d, ok := d.(*syntax.TypeDecl); ok {
			td = d
		}
	}
	if td == nil || td.Gone != syntax.GoneEntity {
		t.Fatal("entity declaration not found")
	}

	// base.Ctxt is not set up: reaching lowering or the shallow check would
	// crash, so returning early is also what keeps this test alive.
	goneProcess(new(posMap), []*noder{{file: f}})

	if td.Gone != syntax.GoneEntity {
		t.Errorf("Gone = %v after goneProcess, want the declaration left unlowered", td.Gone)
	}
}

// TestGoneMaterializeSkippedOnErrors checks that a package whose lowering or
// generation reported errors gets no materialized view: external generators
// would read its unlowered GONE declarations as broken Go, and the driver
// would show their parse error instead of the GONE diagnostics.
func TestGoneMaterializeSkippedOnErrors(t *testing.T) {
	oldCtxt, oldLang, oldMat, oldCount := base.Ctxt, base.Flag.Lang, base.Flag.GoneMaterialize, goneErrorCount
	t.Cleanup(func() {
		base.Ctxt = oldCtxt
		base.Flag.Lang = oldLang
		base.Flag.GoneMaterialize = oldMat
		goneErrorCount = oldCount
	})
	base.Ctxt = new(obj.Link)
	base.Ctxt.Pkgpath = "p"
	base.Flag.Lang = "go1.27"

	src := `package p

import "ecs"

type C struct{ N int }

type E entity {
	C *C
}
`
	for _, tc := range []struct {
		name   string
		errors int // reported once lowering has started
		want   bool
	}{
		{"clean", 0, true},
		{"errors", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := syntax.Parse(syntax.NewFileBase("p.gone"), strings.NewReader(src), nil, nil, syntax.CheckBranches|syntax.Gone)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			calls := 0
			goneErrorCount = func() int {
				calls++
				if calls == 1 {
					return 0 // the parse was clean
				}
				return tc.errors
			}
			dir := t.TempDir()
			base.Flag.GoneMaterialize = dir
			goneProcess(new(posMap), []*noder{{file: f}})

			_, err = os.Stat(filepath.Join(dir, "p", "materialize.json"))
			if got := err == nil; got != tc.want {
				t.Errorf("materialize.json written = %v, want %v", got, tc.want)
			}
		})
	}
}
