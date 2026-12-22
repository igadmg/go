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
	"cmd/internal/gonetest"
	"cmd/internal/obj"
)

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

	// base.Ctxt is not set up: reaching lowering would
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
	oldCtxt, oldLang, oldMat, oldCount, oldDone := base.Ctxt, base.Flag.Lang, base.Flag.GoneMaterialize, goneErrorCount, materializeDone
	t.Cleanup(func() {
		base.Ctxt = oldCtxt
		base.Flag.Lang = oldLang
		base.Flag.GoneMaterialize = oldMat
		goneErrorCount = oldCount
		materializeDone = oldDone
	})
	// The compile ends once the view is written (D93); record it instead.
	done := false
	materializeDone = func() { done = true }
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
		src    string
		errors int // reported once lowering has started
		want   bool
	}{
		{"clean", src, 0, true},
		{"errors", src, 1, false},
		{"plain clean", "package p\n\nvar X void\n", 0, true},
		{"plain errors", "package p\n\nvar X void\n", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, err := syntax.Parse(syntax.NewFileBase("p.gone"), strings.NewReader(tc.src), nil, nil, syntax.CheckBranches|syntax.Gone)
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
			dir := gonetest.TempDir(t)
			base.Flag.GoneMaterialize = dir
			done = false
			goneProcess(new(posMap), []*noder{{file: f}})

			_, err = os.Stat(filepath.Join(dir, "p", "materialize.json"))
			if got := err == nil; got != tc.want {
				t.Errorf("materialize.json written = %v, want %v", got, tc.want)
			}
			// A written view ends the compile; one with errors goes on, so
			// the type check reports them.
			if done != tc.want {
				t.Errorf("compile ended after the view = %v, want %v", done, tc.want)
			}

			// A plain package is dumped like any other (R97).
			base.Flag.GoneMaterialize = ""
			dump := gonetest.TempDir(t)
			base.Flag.GoneDumpGen = dump
			f, err = syntax.Parse(syntax.NewFileBase("p.gone"), strings.NewReader(tc.src), nil, nil, syntax.CheckBranches|syntax.Gone)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			calls = 0
			goneProcess(new(posMap), []*noder{{file: f}})
			base.Flag.GoneDumpGen = ""
			if files, _ := filepath.Glob(filepath.Join(dump, "*")); len(files) == 0 {
				t.Error("-gone-dump-gen wrote nothing")
			}
		})
	}
}
