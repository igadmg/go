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
	f, err := Parse(NewFileBase("gone_test.go"), strings.NewReader(src), nil, nil, CheckBranches)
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
		{"component", GoneComponent},
		{"query", GoneQuery},
		{"system", GoneSystem},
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

func TestGoneTypeDeclKeepsDefinedType(t *testing.T) {
	f := parseGone(t, `package p

type X entity
`)

	d := f.DeclList[0].(*TypeDecl)
	if d.Gone != GoneNone {
		t.Errorf("Gone = %v, want GoneNone", d.Gone)
	}
	n, ok := d.Type.(*Name)
	if !ok || n.Value != "entity" {
		t.Errorf("Type = %v, want the name entity", d.Type)
	}
}

func TestGoneTypeDeclAliasStaysGo(t *testing.T) {
	f := parseGone(t, `package p

type X = entity
`)

	d := f.DeclList[0].(*TypeDecl)
	if d.Gone != GoneNone {
		t.Errorf("Gone = %v, want GoneNone", d.Gone)
	}
	if !d.Alias {
		t.Error("Alias = false, want true")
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
		{GoneComponent, "component", true},
		{GoneQuery, "query", true},
		{GoneSystem, "system", true},
	} {
		if got := tc.kind.Keyword(); got != tc.keyword {
			t.Errorf("%v.Keyword() = %q, want %q", tc.kind, got, tc.keyword)
		}
		if got := tc.kind.IsGone(); got != tc.isGone {
			t.Errorf("%v.IsGone() = %v, want %v", tc.kind, got, tc.isGone)
		}
	}
}
