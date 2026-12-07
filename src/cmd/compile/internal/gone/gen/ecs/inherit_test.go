// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"strings"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

type allSink struct {
	errs  []string
	warns []string
}

func (s *allSink) Errorf(pos syntax.Pos, format string, args ...any) {
	s.errs = append(s.errs, fmt.Sprintf(format, args...))
}

func (s *allSink) Warnf(pos syntax.Pos, format string, args ...any) {
	s.warns = append(s.warns, fmt.Sprintf(format, args...))
}

const inheritPrelude = `package demo

import "ecs"

type View struct{ Title string }
type SubView struct {
	View
	Fg int
}
type OtherView struct {
	View
	Bg int
}
type Layout struct{ W int }
type Model struct{ V int }
`

// generateInherit lowers and generates src (after inheritPrelude) and
// returns the generated declaration names and the generator errors.
func generateInherit(t *testing.T, src string) (names []string, errs []string) {
	t.Helper()
	f := parse(t, inheritPrelude+src)
	plan := gone.NewPlan([]*syntax.File{f})
	plan.Lower(new(allSink))
	sink := new(allSink)
	outs, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, DumpOnly: true}, sink)
	gone.ResolveOutputs(outs)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, out := range outs {
		for _, d := range out.Decls {
			switch d := d.(type) {
			case *syntax.TypeDecl:
				names = append(names, "type "+d.Name.Value)
			case *syntax.FuncDecl:
				if d.Recv != nil {
					names = append(names, "method "+syntax.String(d.Recv.Type)+"."+d.Name.Value)
				} else {
					names = append(names, "func "+d.Name.Value)
				}
			}
		}
	}
	return names, sink.errs
}

func TestInheritErrors(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
	}{
		{"embedded non-entity", `
type A entity {
	Layout
	V *View
}`, "embedded field Layout is not an entity"},
		{"two bases", `
type A entity { V *View }
type B entity { L *Layout }
type C entity {
	A
	B
}`, "an entity has one base"},
		{"override non-virtual", `
type A entity { V *View }
type B entity {
	A
	V *SubView
}`, "overrides non-virtual A.V"},
		{"override with an unrelated component", `
type A entity { V *View ` + "`ecs:\"virtual\"`" + ` }
type B entity {
	A
	V *Layout
}`, "*Layout does not embed *View"},
		{"override by value", `
type A entity { V *View ` + "`ecs:\"virtual\"`" + ` }
type B entity {
	A
	V SubView
}`, "field V must be a pointer component"},
		{"abstract entity in a world", `
type A entity { V *View ` + "`ecs:\"abstract\"`" + ` }
type W world { A }`, "world W lists abstract entity A"},
		{"virtual on a query field", `
type A entity { V *View }
type Q query { V *View ` + "`ecs:\"virtual\"`" + ` }`, "virtual and abstract apply to entity fields"},
		{"ambiguous base component", `
type A entity {
	S *SubView
	O *OtherView
}
type Q query { V *View }`, "entity A has several fields embedding *View (S, O)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, errs := generateInherit(t, tc.src)
			for _, e := range errs {
				if strings.Contains(e, tc.want) {
					return
				}
			}
			t.Fatalf("errors %q do not contain %q", errs, tc.want)
		})
	}
}

// An abstract entity has the value, the ref and the storage interface, but
// no storage; its concrete subclass implements the interface.
func TestInheritAbstract(t *testing.T) {
	names, errs := generateInherit(t, `
type A entity {
	L *Layout
	V *View  `+"`ecs:\"virtual\"`"+`
	M *Model `+"`ecs:\"abstract\"`"+`
}
type B entity {
	A
	V *SubView
	M *Model
}
type W world { B }
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %q", errs)
	}
	joined := strings.Join(names, "\n")
	for _, want := range []string{
		"type AStorageI",
		"method A.Ref",
		"method A.RefFromId",
		"type BStorage",
		"method *BStorage.AsA",
		"method *BStorage.ReleaseId",
		"method B.Ref",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("generated declarations do not contain %q:\n%s", want, joined)
		}
	}
	for _, bad := range []string{"type AStorage\n", "func NewAStorage", "method *AStorage.Make"} {
		if strings.Contains(joined+"\n", bad) {
			t.Errorf("abstract entity A has %q", strings.TrimSpace(bad))
		}
	}
}

// fakeImports serves gone.Imports from a table keyed by "path.Name".
type fakeImports map[string]*gone.ImportedStruct

func (f fakeImports) Struct(path, name string) (*gone.ImportedStruct, bool) {
	st, ok := f[path+"."+name]
	return st, ok
}

func entityMarker() gone.ImportedField {
	return gone.ImportedField{Name: "MetaTag", Embedded: true, Exported: true, Tag: `ecs:"archetype"`, TypePath: "ecs", TypePkgName: "ecs", TypeName: "MetaTag"}
}

func compField(name, typ, tag string) gone.ImportedField {
	return gone.ImportedField{Name: name, Exported: true, Tag: tag, Pointer: true, TypePath: "x/base", TypePkgName: "base", TypeName: typ}
}

var baseImports = fakeImports{
	"x/base.Widget": {PkgName: "base", Fields: []gone.ImportedField{
		entityMarker(),
		{Name: "Archetype", Embedded: true, Exported: true, TypePath: "ecs", TypePkgName: "ecs", TypeName: "Archetype"},
		compField("Label", "Label", `ecs:"virtual"`),
	}},
	"x/base.Secret": {PkgName: "base", Fields: []gone.ImportedField{
		entityMarker(),
		{Name: "hidden", Pointer: true, TypePath: "x/base", TypePkgName: "base", TypeName: "Label"},
	}},
	"x/base.Shape": {PkgName: "base", Fields: []gone.ImportedField{
		entityMarker(),
		compField("Label", "Label", `ecs:"abstract"`),
	}},
	"x/base.Label":    {PkgName: "base", Fields: []gone.ImportedField{{Name: "Text", Exported: true}}},
	"x/base.BigLabel": {PkgName: "base", Fields: []gone.ImportedField{{Name: "Label", Embedded: true, Exported: true, TypePath: "x/base", TypePkgName: "base", TypeName: "Label"}}},
}

func generateXpkg(t *testing.T, imports gone.Imports, src string) (names []string, errs []string) {
	t.Helper()
	f := parse(t, `package demo

import (
	"ecs"
	"x/base"
)

type Fancy struct {
	base.BigLabel
	Color int
}
type Clicks struct{ N int }
`+src)
	plan := gone.NewPlan([]*syntax.File{f})
	plan.Lower(new(allSink))
	sink := new(allSink)
	outs, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, Imports: imports, DumpOnly: true}, sink)
	gone.ResolveOutputs(outs)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, out := range outs {
		for _, d := range out.Decls {
			switch d := d.(type) {
			case *syntax.TypeDecl:
				names = append(names, "type "+d.Name.Value)
			case *syntax.FuncDecl:
				if d.Recv != nil {
					names = append(names, "method "+syntax.String(d.Recv.Type)+"."+d.Name.Value)
				}
			}
		}
	}
	return names, sink.errs
}

func TestInheritXpkg(t *testing.T) {
	names, errs := generateXpkg(t, baseImports, `
type Button entity {
	base.Widget
	Label  *Fancy
	Clicks *Clicks
}
type Q query { L *base.Label }
type W world { Button }
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %q", errs)
	}
	joined := strings.Join(names, "\n")
	for _, want := range []string{
		"type ButtonStorageI",
		"method *ButtonStorage.AsButton",
		"method *ButtonStorage.AsWidget",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("generated declarations do not contain %q:\n%s", want, joined)
		}
	}
}

func TestInheritXpkgErrors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		imports gone.Imports
		src     string
		want    string
	}{
		{"no export data", nil, `
type B entity { base.Widget }`, "the export data of its package is not available"},
		{"imported non-entity", baseImports, `
type B entity { base.Label }`, "embedded field base.Label is not an entity"},
		{"unexported base field", baseImports, `
type B entity { base.Secret }`, "base entity base.Secret has unexported field hidden"},
		{"abstract field of an imported base", baseImports, `
type B entity {
	base.Shape
	Clicks *Clicks
}`, "entity B must override abstract field Label"},
		{"override of an imported non-virtual", fakeImports{
			"x/base.Widget": {PkgName: "base", Fields: []gone.ImportedField{entityMarker(), compField("Label", "Label", "")}},
			"x/base.Label":  baseImports["x/base.Label"],
		}, `
type B entity {
	base.Widget
	Label *Fancy
}`, "overrides non-virtual Widget.Label"},
		{"local and imported base", baseImports, `
type A entity { C *Clicks }
type B entity {
	A
	base.Widget
}`, "an entity has one base"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, errs := generateXpkg(t, tc.imports, tc.src)
			for _, e := range errs {
				if strings.Contains(e, tc.want) {
					return
				}
			}
			t.Fatalf("errors %q do not contain %q", errs, tc.want)
		})
	}
}
