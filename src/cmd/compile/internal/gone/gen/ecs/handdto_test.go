// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"

	"cmd/compile/internal/gone"
)

const handPos = `package demo

import "ecs"

type Pos struct{ X int }

type PosDto struct{ X int }

func (p *Pos) Dto() PosDto      { return PosDto{p.X} }
func (p *Pos) FromDto(d PosDto) { p.X = d.X }

`

// D108: a component with a DTO written by hand has a descriptor as one with a
// generated DTO, which Load looks up.
func TestHandDto(t *testing.T) {
	out, errs := eventSource(t, nil, handPos+"type Goal struct {\n\tPos\n\tN int `ecs:\"dto\"`\n}\n\ntype E entity {\n\tPos *Pos `ecs:\"save\"`\n\tGoal *Goal `ecs:\"save\"`\n}\n")
	wantErrors(t, errs)
	for _, want := range []string{
		"var _PosDesc = &ecs.TypeDesc{", "var Pos_Type = &ecs.TypeId{", "[]PosDto",
		"Pos PosDto", "Pos: c.Pos.Dto()",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "type PosDto struct") {
		t.Error("the DTO written by hand is generated too")
	}
}

// A package of components only: nothing in it is tagged.
func TestHandDtoOnly(t *testing.T) {
	out, errs := eventSource(t, nil, handPos+"var _ ecs.Id\n")
	wantErrors(t, errs)
	if !strings.Contains(out, "_PosDesc") || !strings.Contains(out, "RegisterPackage") {
		t.Errorf("no descriptor is registered:\n%s", out)
	}
}

func TestHandDtoErrors(t *testing.T) {
	const entity = "type E entity { Pos *Pos `ecs:\"save\"` }\n"
	for _, tt := range []struct{ name, old, new, want string }{
		{"no FromDto", "func (p *Pos) FromDto(d PosDto) { p.X = d.X }", "", "a DTO written by hand needs both methods, func (c *Pos) Dto() PosDto and func (c *Pos) FromDto(d PosDto)"},
		{"FromDto of a copy", "(p *Pos) FromDto", "(p Pos) FromDto", "FromDto of Pos has a value receiver: Load would fill a copy"},
		{"Dto of another type", "Dto() PosDto      { return PosDto{p.X} }", "Dto() int { return 0 }", "Pos.Dto must be func (c *Pos) Dto() PosDto"},
		{"FromDto of another type", "FromDto(d PosDto) { p.X = d.X }", "FromDto(d *PosDto) {}", "Pos.FromDto must be func (c *Pos) FromDto(d PosDto)"},
		{"tags too", "type Pos struct{ X int }", "type Pos struct {\n\tX int `ecs:\"dto\"`\n}", "component Pos has a DTO written by hand and ecs:\"dto\" fields"},
		{"unexported field", "type PosDto struct{ X int }", "type PosDto struct{ X, y int }", "PosDto field y is unexported; a save cannot write it"},
		{"raw id", "type PosDto struct{ X int }", "type PosDto struct {\n\tX int\n\tTo ecs.Id\n}", "a raw ecs.Id in world data"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := strings.Replace(handPos, tt.old, tt.new, 1)
			if src == handPos {
				t.Fatal("nothing replaced")
			}
			_, errs := eventSource(t, nil, src+entity)
			wantErrors(t, errs, tt.want)
		})
	}
	// Encoded by its own methods: the codec does not look at the fields.
	_, errs := eventSource(t, nil, strings.Replace(handPos, "struct{ X int }\n\nfunc", "struct{ X, y int }\n\nfunc (PosDto) GobEncode() ([]byte, error) { return nil, nil }\n\nfunc", 1)+entity)
	wantErrors(t, errs)
}

// Refs in the DTO are rewritten as those of a generated one.
func TestHandDtoRefs(t *testing.T) {
	out, errs := eventSource(t, nil, "package demo\n\nimport \"ecs\"\n\ntype Link struct{ to ecs.Ref[E] }\n\ntype LinkDto struct{ To ecs.Ref[E] }\n\nfunc (l *Link) Dto() LinkDto { return LinkDto{l.to} }\nfunc (l *Link) FromDto(d LinkDto) { l.to = d.To }\n\ntype E entity { Link *Link `ecs:\"save\"` }\n")
	wantErrors(t, errs)
	for _, want := range []string{"func (c *LinkDto) EcsRemapIds(", "func (c *LinkDto) EcsCloneIds("} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

// The package of the component does not register it: a save would be written
// and never read.
func TestImportedDtoWithoutDescriptor(t *testing.T) {
	src := "package demo\n\nimport (\n\t\"ecs\"\n\t\"x/base\"\n)\n\ntype E entity { P *base.Pos `ecs:\"save\"` }\n"
	imports := fakeImports{
		"x/base.Pos":    {PkgName: "base", Fields: []gone.ImportedField{{Name: "X", Exported: true, Type: "int"}}, Methods: []string{"Dto", "FromDto"}},
		"x/base.PosDto": {PkgName: "base", Fields: []gone.ImportedField{{Name: "X", Exported: true, Type: "int"}}},
	}
	_, errs := eventSource(t, imports, src)
	wantErrors(t, errs, "entity E saves component base.Pos (ecs:\"save\"), but package x/base does not register it, and Load could not read it: add a .gone file that imports \"ecs\" to the package")
	imports["x/base.Pos"].Registered = true
	_, errs = eventSource(t, imports, src)
	wantErrors(t, errs)
}
