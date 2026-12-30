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
type Q query { V *View }`, "query Q: entity A: several fields embed the component of V: S, O"},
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

// A wrong override of an abstract field is not a missing one as well.
func TestWrongOverrideOfAbstract(t *testing.T) {
	_, errs := generateInherit(t, `
type A entity { V *View `+"`ecs:\"abstract\"`"+` }
type B entity {
	A
	V *Layout
}
type C entity {
	B
	O *OtherView
}`)
	if len(errs) != 1 || !strings.Contains(errs[0], "*Layout does not embed *View") {
		t.Errorf("errors = %q, want only that Layout does not embed View", errs)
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

// Named takes a struct with a field of an ecs.Ref, or with the methods, for
// one that holds refs, as the compiler's imports find by its types.
func (f fakeImports) Named(path, name string) (gone.ImportedNamed, bool) {
	st, ok := f.Struct(path, name)
	if !ok {
		return gone.ImportedNamed{}, false
	}
	n := gone.ImportedNamed{Methods: st.Methods, HoldsRefs: st.HasMethod(remapMethod)}
	for _, field := range st.Fields {
		n.HoldsRefs = n.HoldsRefs || strings.Contains(field.Type, "ecs.Ref[")
	}
	return n, true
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

const aliasedBase = `package demo

import "ecs"

type Pos struct {
	X  int          ` + "`ecs:\"a, dto\"`" + `
	To ecs.Ref[Unit]
}

type Place = Pos

// Spot embeds Pos under another name.
type Spot struct{ Place }

type Unit entity {
	Pos *Pos ` + "`ecs:\"virtual\"`" + `
}

type Tower entity {
	Unit
	Pos *Spot ` + "`ecs:\"save\"`" + `
}

type Places query { Pos *Pos }
`

// S5: a base spelled through an alias is a base for the overrides, the
// queries, the accessors, the DTO and ClearSaveRefs alike.
func TestAliasedEmbedding(t *testing.T) {
	out, errs := eventSource(t, nil, aliasedBase)
	wantErrors(t, errs)
	for _, want := range []string{
		"e.Unit.Pos = &e.Pos.Place",
		"func (e Tower) X() int { return e.Pos.Place.X }",
		"Pos: &e.Pos.Place",
		"Place: c.Place.Dto()",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if n := strings.Count(out, "ClearSaveRefs()"); strings.Contains(out, "func (e *Pos) ClearSaveRefs()") && !strings.Contains(out, "func (e *Spot) ClearSaveRefs() {}") {
		t.Errorf("Spot is saved, but gets the ClearSaveRefs of Pos (%d mentions)", n)
	}
}

// A saved component embeds one of another package that clears its refs: the
// method would be promoted and clear what Load restored (R35).
func TestClearSaveRefsOfImportedBase(t *testing.T) {
	imports := fakeImports{
		"x/base.Link":    {PkgName: "base", Fields: []gone.ImportedField{{Name: "To", Exported: true, Type: "ecs.Ref[x/base.T]"}}, Methods: []string{"ClearSaveRefs", "Dto", "EcsCloneIds", "EcsRemapIds"}},
		"x/base.LinkDto": {PkgName: "base"},
	}
	out, errs := eventSource(t, imports, "package demo\n\nimport (\n\t\"ecs\"\n\t\"x/base\"\n)\n\ntype Wire struct{ base.Link }\n\ntype Post entity {\n\tWire *Wire `ecs:\"save\"`\n}\n")
	wantErrors(t, errs)
	if !strings.Contains(out, "func (e *Wire) ClearSaveRefs() {}") {
		t.Errorf("Wire gets the ClearSaveRefs of base.Link:\n%s", funcOf(out, "ClearSaveRefs"))
	}
}

// R78: a component embedded in two places as deep has no field of its own in
// Go: neither a query nor an override takes the first of them.
func TestDiamondEmbedding(t *testing.T) {
	const decls = "package demo\n\nimport \"ecs\"\n\ntype Pos struct{ X int }\n\ntype L struct{ Pos }\n\ntype R struct{ Pos }\n\ntype Both struct {\n\tL\n\tR\n}\n\ntype Near struct {\n\tL\n\tPos\n}\n\n"
	_, errs := eventSource(t, nil, decls+"type A entity { Both *Both }\n\ntype Q query { Pos *Pos }\n")
	wantErrors(t, errs, "query Q: entity A: Both embeds the component of Pos in several places")
	_, errs = eventSource(t, nil, decls+"type A entity { Pos *Pos `ecs:\"virtual\"` }\n\ntype B entity {\n\tA\n\tPos *Both\n}\n")
	wantErrors(t, errs, "*Both does not embed *Pos in one place")
	out, errs := eventSource(t, nil, decls+"type A entity { Near *Near }\n\ntype Q query { Pos *Pos }\n")
	wantErrors(t, errs)
	if !strings.Contains(out, "Pos: &e.Near.Pos") {
		t.Error("Q must take the shallowest Pos of Near")
	}
}

// R78: the descriptor says that an override of a saved field is saved; the
// type keeps its version.
func TestInheritedSaveFlag(t *testing.T) {
	src := "package demo\n\nimport \"ecs\"\n\ntype Pos struct { X int `ecs:\"dto\"` }\n\ntype A entity { Pos *Pos `ecs:\"virtual, save\"` }\n\ntype B entity {\n\tA\n\tPos *Pos\n}\n"
	out, errs := eventSource(t, nil, src)
	wantErrors(t, errs)
	desc := out[strings.Index(out, "_BDesc = "):]
	desc = desc[:strings.Index(desc, "Hash")]
	if !strings.Contains(desc, "Flags: 4") {
		t.Errorf("no FlagSave in %s", desc)
	}
	f := descField{name: "Pos", typ: "*Pos", flags: flagSave, inherited: flagSave}
	g := descField{name: "Pos", typ: "*Pos"}
	if descriptorHash("B", kindArchetype, []descField{f}) != descriptorHash("B", kindArchetype, []descField{g}) {
		t.Error("the inherited flag is in the hash")
	}
}

func TestPredeclaredNames(t *testing.T) {
	_, errs := eventSource(t, nil, "package demo\n\nimport \"ecs\"\n\ntype any struct{}\n\nfunc len() {}\n\nfunc max() {}\n\ntype Pos struct{ X int }\n\ntype A entity { Pos *Pos }\n")
	wantErrors(t, errs, "declares any, a predeclared name", "declares len, a predeclared name")
}

func TestReservedRefFromId(t *testing.T) {
	_, errs := eventSource(t, nil, "package demo\n\nimport \"ecs\"\n\ntype Pos struct { X int `ecs:\"a: RefFromId\"` }\n\ntype A entity { Pos *Pos }\n")
	wantErrors(t, errs, "method RefFromId")
}
