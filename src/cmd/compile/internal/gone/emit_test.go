// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"strings"
	"testing"

	"cmd/compile/internal/syntax"
)

// Every node of a chunk after a //line directive is at the directive's
// line, however long the chunk: generated lines have no lines of their own
// in the source. They used to count on from the directive (5, 6, 7, ...),
// into unrelated code and past the end of the file.
func TestParseGeneratedPinsLines(t *testing.T) {
	src := "package p\n\n" +
		"//line a.gone:5\n" +
		"func F(x int) int {\n" +
		"\tif x > 0 {\n" +
		"\t\treturn x\n" +
		"\t}\n" +
		"\n" +
		"\treturn -x\n" +
		"}\n" +
		"//line a.gone:9\n" +
		"const S = `one\n" +
		"//line not.gone:1\n" +
		"three`\n" +
		"var V = struct{ A int `tag:\"x\"` }{\n" +
		"\tA: 1, // a ` in a comment\n" +
		"}\n" +
		"const R = '`'\n" +
		"const Q = \"`\"\n" +
		"var W = 2\n"
	decls, err := ParseGenerated(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(decls) != 6 {
		t.Fatalf("got %d declarations, want 6", len(decls))
	}
	for i, d := range decls {
		want := uint(5)
		if i > 0 {
			want = 9
		}
		syntax.Inspect(d, func(n syntax.Node) bool {
			if n == nil {
				return false
			}
			if pos := n.Pos(); pos.RelFilename() != "a.gone" || pos.RelLine() != want {
				t.Errorf("decl %d: %T at %s:%d, want a.gone:%d", i, n, pos.RelFilename(), pos.RelLine(), want)
			}
			return true
		})
		if fd, ok := d.(*syntax.FuncDecl); ok {
			if pos := fd.Body.Rbrace; pos.RelLine() != want {
				t.Errorf("closing brace of F at line %d, want %d", pos.RelLine(), want)
			}
		}
	}
	// The raw string keeps its lines: no directive is put inside it.
	lit := decls[1].(*syntax.ConstDecl).Values.(*syntax.BasicLit)
	if want := "`one\n//line not.gone:1\nthree`"; lit.Value != want {
		t.Errorf("raw string = %q, want %q", lit.Value, want)
	}
}

// Line names the source line that a //line directive of the source gives,
// as LineCol does, not the line in the file on disk (R100).
func TestLineOfDirective(t *testing.T) {
	f := mustParse(t, "package p\n\n//line x.y:70\nvar A int\n")
	var b strings.Builder
	Line(&b, f.DeclList[0].Pos())
	if want := "//line x.y:70\n"; b.String() != want {
		t.Errorf("Line wrote %q, want %q", b.String(), want)
	}
}

func TestTypeString(t *testing.T) {
	const src = "[len([2]int{1, 2})]struct{ A int }"
	f := mustParse(t, "package p\n\ntype T "+src+"\n")
	got := TypeString(f.DeclList[0].(*syntax.TypeDecl).Type)
	if strings.Contains(got, "…") || !strings.Contains(got, "1, 2") {
		t.Errorf("TypeString = %q, want %q", got, src)
	}
}

func TestEndsInRawString(t *testing.T) {
	for _, tc := range []struct {
		line       string
		in, wantIn bool
	}{
		{"x := `a", false, true},
		{"b`", true, false},
		{"b` + `c", true, true},
		{"s := \"`\"", false, false},
		{"r := '`'", false, false},
		{"s := \"\\\"`\"", false, false},
		{"// `", false, false},
		{"/* ` */ x := `", false, true},
		{"/* ` ", false, false},
		{"A int `json:\"a\"`", false, false},
	} {
		if got := endsInRawString(tc.line, tc.in); got != tc.wantIn {
			t.Errorf("endsInRawString(%q, %v) = %v, want %v", tc.line, tc.in, got, tc.wantIn)
		}
	}
}
