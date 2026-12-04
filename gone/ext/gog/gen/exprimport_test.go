// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

func parseFiles(t *testing.T, srcs ...string) []*ast.File {
	t.Helper()
	fset := token.NewFileSet()
	var files []*ast.File
	for _, src := range srcs {
		f, err := parser.ParseFile(fset, "", src, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	return files
}

// An expression copied from a gog tag ('#g.LayerAuto') imports its package
// under the source's name; the printer's own qualifiers and field selections
// (x.g.F) import nothing.
func TestImportExprQualifiers(t *testing.T) {
	files := parseFiles(t, `package p
import (
	g "example.com/gfx"
	"example.com/ui"
)
`)
	p := newPrinter(types.NewPackage("example.com/p", "p"))
	p.imports["example.com/ui"] = "ui"
	body := "func f() {\n\tuse(g.LayerAuto, x.g.Field, ui.Y)\n}\n"
	if err := p.importExprQualifiers(body, files); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	p.writeImports(&b)
	want := "import (\n\tg \"example.com/gfx\"\n\tui \"example.com/ui\"\n)\n\n"
	if b.String() != want {
		t.Fatalf("imports:\n%s\nwant:\n%s", b.String(), want)
	}
}

// The source's name for a package wins even when the printer qualifies the
// same package by another name: both imports are written.
func TestImportExprQualifiersSecondName(t *testing.T) {
	files := parseFiles(t, `package p
import gfx "example.com/gogtest"
`)
	p := newPrinter(types.NewPackage("example.com/p", "p"))
	p.imports["example.com/gogtest"] = "gogtest"
	if err := p.importExprQualifiers("var _ = gfx.X\n", files); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	p.writeImports(&b)
	if !strings.Contains(b.String(), "\tgfx \"example.com/gogtest\"\n") || !strings.Contains(b.String(), "\tgogtest \"example.com/gogtest\"\n") {
		t.Fatalf("imports:\n%s", b.String())
	}
}

// A qualifier whose name the printer uses for another package is an error,
// not a silently wrong import.
func TestImportExprQualifiersConflict(t *testing.T) {
	files := parseFiles(t, `package p
import gfx "example.com/a"
`)
	p := newPrinter(types.NewPackage("example.com/p", "p"))
	p.imports["example.com/b"] = "gfx"
	err := p.importExprQualifiers("var _ = gfx.X\n", files)
	if err == nil || !strings.Contains(err.Error(), "gfx") {
		t.Fatalf("err = %v, want a qualifier conflict", err)
	}
}

// An input scheme with no items (main's `desktop: {}`) binds no screen: its
// Build must not declare an unused s.
func TestEmptyInputScheme(t *testing.T) {
	p := newPrinter(types.NewPackage("example.com/p", "p"))
	e := &entity{name: "S"}

	var b strings.Builder
	if err := generateInputScheme(p, &b, e, &inputScheme{Name: "desktop"}, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "s := o.Screen()") {
		t.Fatalf("empty scheme declares s:\n%s", b.String())
	}

	b.Reset()
	if err := generateInputScheme(p, &b, e, &inputScheme{Name: "desktop"}, "W.Enabled"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "\ts := o.Screen()\n\t_ = s\n\tif W.Enabled {\n") {
		t.Fatalf("a condition that may not use s must not leave it unused:\n%s", b.String())
	}
}
