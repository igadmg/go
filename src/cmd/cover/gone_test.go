// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"
)

// D148: without its GONE declarations a .gone file is Go, and all that is left
// is where it was.
func TestGoneSource(t *testing.T) {
	const src = `package p

import "ecs"

// Unit is a type; its body has braces of all sorts.
type Unit entity {
	HP *HP ` + "`gog:\"new: {\n\t\ta: 1,\n\t}\"`" + ` // a comment }
	/* { */ F struct{ A int }
	Имя *Name
}

type (
	Q query { HP *HP }

	A int; W world { Unit }; B string

	Id bits {
		X uint16 : 3
		Y uint16
	}
)

type E entity {}; type HP struct { V void }

func (u *Unit) Hit() int { return 1 }

type (
	Last query {}
)

func F() void { x := "type X entity {"; _ = x; return none }
`
	for _, nl := range []string{"\n", "\r\n"} {
		content := []byte(strings.ReplaceAll(src, "\n", nl))
		orig := bytes.Clone(content)
		got := goneSource("a/p.gone", content)
		if !bytes.Equal(content, orig) {
			t.Fatal("the content was changed")
		}
		if len(got) != len(content) {
			t.Fatalf("%d bytes, want %d", len(got), len(content))
		}
		for i := range got {
			if got[i] != content[i] && (got[i] != ' ' || content[i] == '\n') {
				t.Fatalf("byte %d is %q, was %q", i, got[i], content[i])
			}
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "p.gone", got, parser.ParseComments)
		if err != nil {
			t.Fatalf("%v\n%s", err, got)
		}
		var names []string
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.TypeSpec:
				names = append(names, n.Name.Name)
			case *ast.FuncDecl:
				names = append(names, n.Name.Name)
			}
			return true
		})
		if want := []string{"A", "B", "HP", "Hit", "F"}; !slices.Equal(names, want) {
			t.Errorf("declarations %v, want %v:\n%s", names, want, got)
		}
	}

	// In a .go file the words are ordinary names.
	if got := goneSource("p.go", []byte(src)); string(got) != src {
		t.Errorf("a .go file was changed:\n%s", got)
	}
	// An error is for the parser and the compiler to report.
	const open = "package p\n\ntype X entity {\n"
	if got := goneSource("p.gone", []byte(open)); string(got) != open {
		t.Errorf("an unfinished declaration was changed:\n%s", got)
	}
}
