// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"

	"cmd/compile/internal/gone"
)

const tilePrelude = `package demo

import (
	"ecs"
	"gamemath/vector2"
	v3 "gamemath/vector3"
)

var _ v3.Int

type Position struct{ XY vector2.Int ` + "`ecs:\"a\"`" + ` }
type Model struct{ V int }
`

// hasCode reports whether out has the code want, however both are laid out.
func hasCode(out, want string) bool {
	flat := func(s string) string {
		return strings.ReplaceAll(strings.Join(strings.Fields(s), ""), ",}", "}")
	}
	return strings.Contains(flat(out), flat(want))
}

// D131: a field by value has no column. The storage computes it from the cell
// of the entity.
func TestComputedField(t *testing.T) {
	out, errs := generateFiles(t, nil, tilePrelude+`
type Tile entity {
	xy    Position
	Model *Model
}
func (Tile) fill_xy(cell vector2.Int) Position { return Position{XY: cell} }

type All query { P Position }
type ByPointer query { P *Position }
`)
	wantErrors(t, errs)
	for _, want := range []string{
		"func (s *TileStorage) Make(w, h int) Tile {",
		"s.ForgeBlockShape(w, h)",
		"xy: Tile{}.fill_xy(vector2.Int{X: x0, Y: x1})",
		"xy: Tile{}.fill_xy(vector2.Int{X: y0, Y: y1})",
		"return []any{&e.xy, e.Model}",
		"func (e Tile) XY() vector2.Int",
	} {
		if !hasCode(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	for _, no := range []string{"compPosition", "func (e Tile) SetXY"} {
		if strings.Contains(out, no) {
			t.Errorf("%q in\n%s", no, out)
		}
	}
}

func TestComputedDims(t *testing.T) {
	for _, tt := range []struct{ cell, make, call string }{
		{"int", "Make(n int)", "fill_xy(x0)"},
		{"vector2.Int", "Make(w, h int)", "fill_xy(vector2.Int{X: x0, Y: x1})"},
		{"v3.Int", "Make(w, h, d int)", "fill_xy(v3.Int{X: x0, Y: x1, Z: x2})"},
		{"[2]int", "Make(w, h int)", "fill_xy([2]int{x0, x1})"},
		{"[4]int", "Make(n0, n1, n2, n3 int)", "fill_xy([4]int{x0, x1, x2, x3})"},
	} {
		out, errs := generateFiles(t, nil, tilePrelude+"type Tile entity { xy Position }\nfunc (Tile) fill_xy(cell "+tt.cell+") Position { return Position{} }\n")
		wantErrors(t, errs)
		for _, want := range []string{tt.make, tt.call} {
			if !hasCode(out, want) {
				t.Errorf("%s: no %q in\n%s", tt.cell, want, out)
			}
		}
	}
}

// An heir computes the field with the method of its base, in a file that need
// not import the type of the cell.
func TestComputedInherited(t *testing.T) {
	out, errs := generateFiles(t, nil, tilePrelude+`
type Tile entity { xy Position }
func (Tile) fill_xy(cell vector2.Int) Position { return Position{XY: cell} }
`, "package demo\n\nimport \"ecs\"\n\ntype Heir entity {\n\tTile\n\tModel *Model\n}\n")
	wantErrors(t, errs)
	for _, want := range []string{
		"func (s *HeirStorage) Make(w, h int) Heir {",
		"e.xy = Tile{}.fill_xy(_gone__vector2.Int{X: x0, Y: x1})",
	} {
		if !hasCode(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

func TestComputedErrors(t *testing.T) {
	const fill = "func (Tile) fill_xy(cell vector2.Int) Position { return Position{} }\n"
	for _, tt := range []struct{ name, src, want string }{
		{"no method", "type Tile entity { xy Position }",
			"entity Tile field xy must be a pointer component, *Position, or have a method that computes it from the place in the block: func (Tile) fill_xy(cell vector2.Int) Position (D131)"},
		{"named receiver", "type Tile entity { xy Position }\nfunc (e Tile) fill_xy(cell vector2.Int) Position { return Position{} }",
			"Tile.fill_xy is called before there is an entity"},
		{"pointer receiver", "type Tile entity { xy Position }\nfunc (*Tile) fill_xy(cell vector2.Int) Position { return Position{} }",
			"Tile.fill_xy is called before there is an entity"},
		{"wrong cell", "type Tile entity { xy Position }\nfunc (Tile) fill_xy(cell vector2.Float64) Position { return Position{} }",
			"Tile.fill_xy takes the place of the entity in its block"},
		{"too many dimensions", "type Tile entity { xy Position }\nfunc (Tile) fill_xy(cell [17]int) Position { return Position{} }",
			"Tile.fill_xy takes the place of the entity in its block"},
		{"no cell", "type Tile entity { xy Position }\nfunc (Tile) fill_xy() Position { return Position{} }",
			"Tile.fill_xy takes the place of the entity in its block"},
		{"wrong result", "type Tile entity { xy Position }\nfunc (Tile) fill_xy(cell vector2.Int) Model { return Model{} }",
			"Tile.fill_xy computes the field xy: its result is Position"},
		{"saved", "type Tile entity { xy Position `ecs:\"save\"` }\n" + fill,
			"does not apply to a field by value: it is computed, it is not stored"},
		{"virtual", "type Tile entity { xy Position `ecs:\"virtual\"` }\n" + fill,
			"it cannot be overridden"},
		{"two shapes", "type Tile entity {\n\txy Position\n\tm Model\n}\n" + fill + "func (Tile) fill_m(cell int) Model { return Model{} }",
			"the cell of xy has 2 dimensions and the one of m has 1"},
		{"twice", "type Tile entity {\n\tm Model\n\tM *Model\n}\nfunc (Tile) fill_m(cell int) Model { return Model{} }",
			"both have the component Model"},
		{"overrides a stored one", "type Base entity { xy *Position `ecs:\"virtual\"` }\ntype Tile entity {\n\tBase\n\txy Position\n}\n" + fill,
			"a field by value cannot override Base.xy"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, errs := generateFiles(t, nil, tilePrelude+tt.src+"\n")
			wantErrors(t, errs, tt.want)
		})
	}

	imports := fakeImports{
		"x/base.Tile": {PkgName: "base", Fields: []gone.ImportedField{
			entityMarker(),
			{Name: "Archetype", Embedded: true, Exported: true, TypePath: "ecs", TypePkgName: "ecs", TypeName: "Archetype"},
			{Name: "XY", Exported: true, TypePath: "x/base", TypePkgName: "base", TypeName: "Label"},
		}},
		"x/base.Label": baseImports["x/base.Label"],
	}
	_, errs := generateFiles(t, imports, "package demo\n\nimport (\n\t\"ecs\"\n\t\"x/base\"\n)\n\ntype Heir entity { base.Tile }\n")
	wantErrors(t, errs, "has the computed field XY; an entity of another package cannot inherit it")
}

// A computed field is not saved: adding one changes no version.
func TestComputedNotInSchema(t *testing.T) {
	with := []descField{{name: "Model", typ: "*Model", flags: flagSave}, {name: "xy", typ: "Position", flags: flagComputed}}
	if descriptorHash("E", kindArchetype, with) != descriptorHash("E", kindArchetype, with[:1]) {
		t.Error("the computed field is in the hash")
	}
}

// ecs.hasColumn finds the field of a component by its place among those that are
// not parts of others: Components lists them in the order of Fields.
func TestDescComponentOrder(t *testing.T) {
	out, errs := generateFiles(t, nil, tilePrelude+`
type Body struct { Position }
type Base entity {
	Model *Model
}
type Tile entity {
	Base
	xy   Position
	Body *Body `+"`ecs:\"a_\"`"+`
}
func (Tile) fill_xy(cell vector2.Int) Position { return Position{XY: cell} }
`)
	wantErrors(t, errs)
	for _, want := range []string{
		`{Name: "Model", Type: "*Model", Flags: 0},
		{Name: "xy", Type: "Position", Flags: 4096},
		{Name: "Body", Type: "*Body", Flags: 0}}, Base: "demo.Base"`,
		`{Component: "demo.Model", Write: true, Part: false},
		{Component: "demo.Position", Write: true, Part: false},
		{Component: "demo.Body", Write: true, Part: false},
		{Component: "demo.Position", Write: true, Part: true}}`,
	} {
		if !hasCode(out, want) {
			t.Errorf("no %s in\n%s", want, out)
		}
	}
}
