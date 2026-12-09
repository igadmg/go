// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"bytes"
	"strings"
	"testing"

	"cmd/compile/internal/syntax"
)

func printFile(t *testing.T, f *syntax.File) string {
	t.Helper()
	var buf bytes.Buffer
	if _, err := syntax.Fprint(&buf, f, syntax.LineForm); err != nil {
		t.Fatalf("print: %v", err)
	}
	return buf.String()
}

// TestLowerValueKeywords: void is struct{} and none is struct{}{} in every
// type and value position of a .gone file (D83).
func TestLowerValueKeywords(t *testing.T) {
	f := mustParse(t, `package p

type Set map[string]void

type Pair struct {
	A, B void
}

var x void = none
var ch = make(chan void, 1)

func f(a, b void) (void, error) {
	ch <- none
	s := Set{"a": none}
	m := map[void]int{none: 1}
	_ = []void{none, void{}}
	_ = void(a)
	_ = func() void { return none }
	if a == none {
	}
	var i any = b
	switch i.(type) {
	case void:
	}
	_, _ = s, m
	return none, nil
}
`)
	var sink allErrorsSink
	LowerValueKeywords([]*syntax.File{f}, &sink)
	if len(sink.errs) != 0 {
		t.Fatalf("errors: %v", sink.errs)
	}
	got := printFile(t, f)
	for _, w := range []string{"void", "none"} {
		if strings.Contains(got, w) {
			t.Errorf("%s left after lowering:\n%s", w, got)
		}
	}
	for _, want := range []string{
		"type Set map[string]struct{}",
		"A, B struct{}",
		"var x struct{} = struct{}{}",
		"make(chan struct{}, 1)",
		"func f(a, b struct{}) (struct{}, error)",
		"ch <- struct{}{}",
		`"a": struct{}{},`,
		"map[struct{}]int{ struct{}{}: 1, }",
		"[]struct{}{struct{}{}, struct{}{}}",
		"struct{}(a)",
		"func() struct{} { return struct{}{} }",
		"a == struct{}{}",
		"case struct{}:",
		"return struct{}{}, nil",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

// TestLowerValueKeywordsSharedType: names declared in one list share their
// type, and keep sharing it after lowering.
func TestLowerValueKeywordsSharedType(t *testing.T) {
	f := mustParse(t, `package p

func f(a, b void) {}
`)
	LowerValueKeywords([]*syntax.File{f}, testSink{t: t})
	params := f.DeclList[0].(*syntax.FuncDecl).Type.ParamList
	if params[0].Type != params[1].Type {
		t.Errorf("a and b no longer share their type")
	}
	if _, ok := params[0].Type.(*syntax.StructType); !ok {
		t.Errorf("type = %T, want *syntax.StructType", params[0].Type)
	}
}

// TestLowerValueKeywordsAsNames: void and none cannot name anything in a
// .gone file; a selector x.none names a field declared elsewhere.
func TestLowerValueKeywordsAsNames(t *testing.T) {
	f := mustParse(t, `package p

import none "fmt"

const void = 1

type none int

var void, y int

func none() {}

type T struct {
	void int
}

type I interface {
	none()
}

func (void T) m(none int) (void int) {
	none := 1
	for void := range 3 {
		_ = void
	}
	var x any
	switch void := x.(type) {
	default:
		_ = void
	}
none:
	for {
		break none
	}
	_ = x.(T).none
	return
}
`)
	var sink allErrorsSink
	LowerValueKeywords([]*syntax.File{f}, &sink)
	const want = 14 // every declaration above, not the uses of void inside the loops
	if len(sink.errs) != want {
		t.Fatalf("got %d errors, want %d:\n%s", len(sink.errs), want, strings.Join(sink.errs, "\n"))
	}
	for _, e := range sink.errs {
		if !strings.Contains(e, "is a keyword in .gone files and cannot be used as a name") {
			t.Errorf("unexpected error %q", e)
		}
	}
	if got := printFile(t, f); !strings.Contains(got, "x.(T).none") {
		t.Errorf("selector rewritten:\n%s", got)
	}
}

// TestLowerValueKeywordsPlainGo: a .go file is plain Go, where void and none
// are ordinary identifiers.
func TestLowerValueKeywordsPlainGo(t *testing.T) {
	src := `package p

type void = struct{}

var none = void{}
`
	f, err := syntax.Parse(syntax.NewFileBase("p.go"), strings.NewReader(src), nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	LowerValueKeywords([]*syntax.File{f}, testSink{t: t})
	got := printFile(t, f)
	if !strings.Contains(got, "type void = struct{}") || !strings.Contains(got, "var none = void{}") {
		t.Errorf("plain Go changed:\n%s", got)
	}
}
