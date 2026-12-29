// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"cmd/compile/internal/syntax"
)

// marksSource has all that moves a token when the syntax printer writes the
// file: comments, blank lines, several statements on a line, lines broken
// elsewhere, code that gofmt would write otherwise.
const marksSource = `package p

import "fmt"

const (
	A = iota // a comment

	B

	C = "c" + "d"
)

var (
	x, y int

	z = map[string]int{

		"one": 1, "two":   2,
	}
)

type S struct {
	// F is a field.
	F, G int ` + "`json:\"f\"`" + `

	H func(a, b int) (c string)
	I ` + "[]string `gog:\"new: {\n\t\ta: 1,\n\t}\" json:\"i\"`" + `
	J int
}

func (s *S) M(a, b int, rest ...string) (n int, err error) {

	// a comment

	fmt.Println(a,
		b,

		rest)
	if a := b; a > 0 { /* c */ n++; return -a, nil } else if b < 0 {

		goto done
	}

	for i, r := range rest {
		defer func(k int) {

			fmt.Print(k, r)
		}(i)
	}
	switch v := any(a).(type) {
	case int, string:

		_ = v
	default:
	}
	raw := ` + "`one\n\ntwo`" + `

	select {
	default: _ = raw[1:2]
	}

done:
	return
}

func Generic[K comparable, V any](m map[K]V) { _ = m; var _ [3]K }
`

// D147: in the view for vet every name and literal is at its position in the
// source, by the rules of go/token.
func TestMarkPositions(t *testing.T) {
	f, err := syntax.Parse(syntax.NewFileBase("dir/p.gone"), strings.NewReader(marksSource), nil, nil, syntax.SaveComments)
	if err != nil {
		t.Fatal(err)
	}
	type at struct {
		text      string
		line, col int
	}
	leaves := func(src string) []at {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "dir/p.gone", src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("%v\n%s", err, src)
		}
		var out []at
		for _, d := range file.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.IMPORT {
				continue
			}
			ast.Inspect(d, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.Ident:
					p := fset.Position(n.Pos())
					out = append(out, at{n.Name, p.Line, p.Column})
				case *ast.BasicLit:
					p := fset.Position(n.Pos())
					out = append(out, at{strings.NewReplacer("\n", " ").Replace(n.Value), p.Line, p.Column})
				}
				return true
			})
		}
		return out
	}
	want := leaves(marksSource)
	joinTagLines([]*syntax.File{f})
	got, err := materializedFile(f, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if have := leaves(got); !slices.Equal(have, want) {
		for i := range min(len(have), len(want)) {
			if have[i] != want[i] {
				t.Errorf("%q is at %d:%d, want %q at %d:%d", have[i].text, have[i].line, have[i].col, want[i].text, want[i].line, want[i].col)
			}
		}
		t.Fatalf("%d names and literals, want %d:\n%s", len(have), len(want), got)
	}

	// Without the marks they are not, or the test shows nothing.
	plain, err := materializedFile(f, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Equal(leaves(plain), want) {
		t.Error("the view without marks has the positions of the source")
	}
}
