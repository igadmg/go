// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package syntax

import (
	"strings"
	"testing"
)

func parseGone(t *testing.T, src string) *File {
	t.Helper()
	f, err := Parse(NewFileBase("gone_test.gone"), strings.NewReader(src), nil, nil, CheckBranches|Gone)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if f == nil {
		t.Fatal("parse: nil file")
	}
	return f
}

func TestGoneTypeDeclParse(t *testing.T) {
	for _, tc := range []struct {
		keyword string
		kind    GoneKind
	}{
		{"entity", GoneEntity},
		{"query", GoneQuery},
		{"world", GoneWorld},
	} {
		t.Run(tc.keyword, func(t *testing.T) {
			f := parseGone(t, `package p

type X `+tc.keyword+` {
	A int
	B string `+"`tag`"+`
}
`)

			if len(f.DeclList) != 1 {
				t.Fatalf("got %d decls, want 1", len(f.DeclList))
			}
			d, ok := f.DeclList[0].(*TypeDecl)
			if !ok {
				t.Fatalf("decl is %T, want *TypeDecl", f.DeclList[0])
			}
			if d.Gone != tc.kind {
				t.Errorf("Gone = %v, want %v", d.Gone, tc.kind)
			}
			if d.Alias {
				t.Error("Alias = true, want false")
			}
			if d.Name == nil || d.Name.Value != "X" {
				t.Errorf("Name = %v, want X", d.Name)
			}

			st, ok := d.Type.(*StructType)
			if !ok {
				t.Fatalf("Type is %T, want *StructType", d.Type)
			}
			if len(st.FieldList) != 2 {
				t.Fatalf("got %d fields, want 2", len(st.FieldList))
			}
			if st.FieldList[0].Name == nil || st.FieldList[0].Name.Value != "A" {
				t.Errorf("first field = %v, want A", st.FieldList[0].Name)
			}
			if len(st.TagList) != 2 || st.TagList[1] == nil || st.TagList[1].Value != "`tag`" {
				t.Errorf("TagList = %v, want second tag `tag`", st.TagList)
			}
		})
	}
}

// In a .go file entity is a plain name: type X entity defines a type from
// it, and type X = entity is an alias. In a .gone file both are errors.
func TestGoneTypeDeclKeepsDefinedType(t *testing.T) {
	for _, src := range []string{"package p\n\ntype X entity\n", "package p\n\ntype X = entity\n"} {
		f, err := Parse(NewFileBase("plain.go"), strings.NewReader(src), nil, nil, CheckBranches)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		d := f.DeclList[0].(*TypeDecl)
		if d.Gone != GoneNone {
			t.Errorf("Gone = %v, want GoneNone", d.Gone)
		}
		if n, ok := d.Type.(*Name); !ok || n.Value != "entity" {
			t.Errorf("Type = %v, want the name entity", d.Type)
		}
		if errs := goneParseErrors(t, src); len(errs) == 0 {
			t.Errorf("no error in a .gone file for:\n%s", src)
		}
	}
}

func TestGoneTypePrint(t *testing.T) {
	f := parseGone(t, `package p

type X entity {
	A int
	B string
}
`)

	got := String(f)
	for _, want := range []string{"type X entity", "A int", "B string"} {
		if !strings.Contains(got, want) {
			t.Errorf("printed file %q does not contain %q", got, want)
		}
	}
}

func TestGoneKindKeyword(t *testing.T) {
	for _, tc := range []struct {
		kind    GoneKind
		keyword string
		isGone  bool
	}{
		{GoneNone, "", false},
		{GoneEntity, "entity", true},
		{GoneQuery, "query", true},
		{GoneWorld, "world", true},
		{GoneBits, "bits", true},
	} {
		if got := tc.kind.Keyword(); got != tc.keyword {
			t.Errorf("%v.Keyword() = %q, want %q", tc.kind, got, tc.keyword)
		}
		if got := tc.kind.IsGone(); got != tc.isGone {
			t.Errorf("%v.IsGone() = %v, want %v", tc.kind, got, tc.isGone)
		}
	}
}

// goneParseErrors parses src and returns all reported errors.
func goneParseErrors(t *testing.T, src string) []Error {
	t.Helper()
	var errs []Error
	errh := func(err error) { errs = append(errs, err.(Error)) }
	if _, err := Parse(NewFileBase("gone_test.gone"), strings.NewReader(src), errh, nil, CheckBranches|Gone); err != nil && len(errs) == 0 {
		t.Fatalf("parse: %v", err)
	}
	return errs
}

func TestGoneTypeDeclRejectedInFunction(t *testing.T) {
	for _, src := range []string{
		"package p\n\nfunc f() {\n\ttype T entity { A int }\n\t_ = T{}\n}\n",
		"package p\n\nvar f = func() {\n\ttype W world {\n\t\tE\n\t}\n}\n",
	} {
		errs := goneParseErrors(t, src)
		if len(errs) != 1 {
			t.Fatalf("got %d errors %v, want 1 for:\n%s", len(errs), errs, src)
		}
		if !strings.Contains(errs[0].Msg, "only allowed at package level") {
			t.Errorf("error = %q, want a package-level hint", errs[0].Msg)
		}
		if errs[0].Pos.Line() != 4 {
			t.Errorf("error at line %d, want 4", errs[0].Pos.Line())
		}
	}

	// In a .gone file entity is a keyword: a type cannot be defined from a
	// type named entity. In a .go file it is a plain identifier.
	const local = "package p\n\nfunc f() {\n\ttype T entity\n}\n"
	if errs := goneParseErrors(t, local); len(errs) == 0 {
		t.Errorf("type T entity without a body: no error in a .gone file")
	}
	if errs := plainParseErrors(t, local); len(errs) != 0 {
		t.Errorf("unexpected errors in a .go file: %v", errs)
	}
}

// plainParseErrors parses src as a plain .go file and returns all reported
// errors.
func plainParseErrors(t *testing.T, src string) []Error {
	t.Helper()
	var errs []Error
	errh := func(err error) { errs = append(errs, err.(Error)) }
	if _, err := Parse(NewFileBase("plain.go"), strings.NewReader(src), errh, nil, CheckBranches); err != nil && len(errs) == 0 {
		t.Fatalf("parse: %v", err)
	}
	return errs
}

// entity, query, world and bits are keywords in .gone files and plain
// identifiers in .go files.
func TestGoneKeywords(t *testing.T) {
	for _, kw := range []string{"entity", "query", "world", "bits"} {
		for _, src := range []string{
			"package p\n\nvar " + kw + " int\n",
			"package p\n\nfunc " + kw + "() {}\n",
			"package p\n\nfunc f(" + kw + " int) {}\n",
			"package p\n\nvar _ = " + kw + ".X\n",
		} {
			errs := goneParseErrors(t, src)
			if len(errs) == 0 {
				t.Errorf(".gone: no error for:\n%s", src)
			} else if !strings.Contains(errs[0].Msg, kw+" is a keyword in .gone files") {
				t.Errorf(".gone: error = %q, want a keyword error for:\n%s", errs[0].Msg, src)
			}
			if errs := plainParseErrors(t, src); len(errs) != 0 {
				t.Errorf(".go: unexpected errors %v for:\n%s", errs, src)
			}
		}
	}
}

// GONE declarations are not Go: in a .go file they are syntax errors.
func TestGoneDeclInPlainGo(t *testing.T) {
	for _, src := range []string{
		"package p\n\ntype E entity {\n\tA *int\n}\n",
		"package p\n\ntype W world {\n\tE\n}\n",
		"package p\n\ntype Q query { A *int }\n",
		"package p\n\ntype B bits {\n\tA uint8 : 3\n}\n",
	} {
		if errs := plainParseErrors(t, src); len(errs) == 0 {
			t.Errorf("no error for a GONE declaration in a .go file:\n%s", src)
		}
	}
}

func TestGoneTypeDeclRejectsTypeParams(t *testing.T) {
	errs := goneParseErrors(t, "package p\n\ntype E[T any] entity {\n\tA T\n}\n\ntype Q[K comparable, V any] query { A *V }\n")
	if len(errs) != 2 {
		t.Fatalf("got %d errors %v, want 2", len(errs), errs)
	}
	for i, kw := range []string{"entity", "query"} {
		if !strings.Contains(errs[i].Msg, "type parameters are not supported on GONE "+kw) {
			t.Errorf("error %d = %q, want a type parameter error for %s", i, errs[i].Msg, kw)
		}
	}
	if errs[0].Pos.Line() != 3 || errs[1].Pos.Line() != 7 {
		t.Errorf("error lines = %d, %d, want 3, 7", errs[0].Pos.Line(), errs[1].Pos.Line())
	}
}

func TestGoneBitsParse(t *testing.T) {
	f := parseGone(t, `package p

type Id bits {
	Remote bool : 1
	_      uint8 : 0x3
	Type   pkg.T : 15
	Index  uint64
}
`)
	d := f.DeclList[0].(*TypeDecl)
	if d.Gone != GoneBits {
		t.Fatalf("Gone = %v, want bits", d.Gone)
	}
	st := d.Type.(*StructType)
	if len(st.FieldList) != 4 {
		t.Fatalf("got %d fields, want 4", len(st.FieldList))
	}
	wantNames := []string{"Remote", "_", "Type", "Index"}
	wantWidths := []string{"1", "0x3", "15", ""}
	for i, fld := range st.FieldList {
		if fld.Name == nil || fld.Name.Value != wantNames[i] {
			t.Errorf("field %d name = %v, want %s", i, fld.Name, wantNames[i])
		}
		var w string
		if i < len(st.TagList) && st.TagList[i] != nil {
			if st.TagList[i].Kind != IntLit {
				t.Errorf("field %d width kind = %v, want IntLit", i, st.TagList[i].Kind)
			}
			w = st.TagList[i].Value
		}
		if w != wantWidths[i] {
			t.Errorf("field %d width = %q, want %q", i, w, wantWidths[i])
		}
	}
	if _, ok := st.FieldList[2].Type.(*SelectorExpr); !ok {
		t.Errorf("field Type type = %T, want *SelectorExpr", st.FieldList[2].Type)
	}

	got := String(f)
	for _, want := range []string{"type Id bits", "Remote bool : 1", "Type pkg.T : 15", "Index uint64"} {
		if !strings.Contains(got, want) {
			t.Errorf("printed file %q does not contain %q", got, want)
		}
	}
}

func TestGoneBitsParseErrors(t *testing.T) {
	for _, tc := range []struct {
		body string
		want string
	}{
		{"A uint8 : x", "expected integer bit width"},
		{"A uint8 : 1.5", "expected integer bit width"},
		{"A uint8 `tag`", "struct tags are not allowed"},
		{"A, B uint8 : 1", "unexpected comma"},
		{"*A", "expected bit field name"},
	} {
		errs := goneParseErrors(t, "package p\n\ntype X bits {\n\t"+tc.body+"\n}\n")
		if len(errs) == 0 || !strings.Contains(errs[0].Msg, tc.want) {
			t.Errorf("%s: errors = %v, want %q", tc.body, errs, tc.want)
		}
	}

	// `type X bits` without a body is a plain defined type in a .go file
	// and an error in a .gone file.
	if errs := plainParseErrors(t, "package p\n\ntype X bits\n"); len(errs) != 0 {
		t.Errorf("unexpected errors: %v", errs)
	}
	if errs := goneParseErrors(t, "package p\n\ntype X bits\n"); len(errs) == 0 {
		t.Errorf("type X bits without a body: no error in a .gone file")
	}
}
