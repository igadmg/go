// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// generate runs the ECS generator on src and returns the printed
// declarations and the first error the generator reported.
func generate(t *testing.T, src string) (string, string) {
	t.Helper()
	f := parse(t, src)
	plan := gone.NewPlan([]*syntax.File{f})
	plan.Lower(new(testSink))
	sink := new(testSink)
	outs, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, DumpOnly: true}, sink)
	gone.ResolveOutputs(outs)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var b strings.Builder
	for _, out := range outs {
		for _, d := range out.Decls {
			b.WriteString(syntax.String(d))
			b.WriteString("\n")
		}
	}
	return b.String(), sink.err
}

// D39: a saved component is written as its DTO, the ecs:"dto" fields only;
// an embedded component with a DTO is nested.
func TestGenerateDto(t *testing.T) {
	out, errMsg := generate(t, `package demo

import "ecs"

type Base struct {
	Name string `+"`ecs:\"dto\"`"+`
}

type Position struct {
	Base
	X, Y  int `+"`ecs:\"dto\"`"+`
	Cache []int
}

type Mover entity {
	Pos *Position `+"`ecs:\"save\"`"+`
}
`)
	if errMsg != "" {
		t.Fatalf("generator error: %s", errMsg)
	}
	for _, want := range []string{
		"type PositionDto struct",
		"Base BaseDto",
		"type BaseDto struct",
		"func (c *Position) Dto() PositionDto",
		"func (c *Position) FromDto(d PositionDto)",
		"c.Base.FromDto(d.Base)",
		"[]PositionDto",
		// The component fill and RemapLoaded are in the commit
		// closure, which syntax.String elides; the golden files show
		// them.
		"PrepareRestore(ids, blocks, remap)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated code does not contain %q", want)
		}
	}
	if strings.Contains(out, "Cache:") {
		t.Error("a field without ecs:\"dto\" is in the DTO")
	}
}

// A component without ecs:"save" is not written at all.
func TestGenerateUnsavedComponent(t *testing.T) {
	out, errMsg := generate(t, `package demo

import "ecs"

type Position struct {
	X int `+"`ecs:\"dto\"`"+`
}

type Mover entity {
	Pos *Position
}
`)
	if errMsg != "" {
		t.Fatalf("generator error: %s", errMsg)
	}
	if strings.Contains(out, "vals0") {
		t.Error("an unsaved component is written by SaveFiltered")
	}
}

func TestGenerateSavedComponentWithoutDto(t *testing.T) {
	_, errMsg := generate(t, `package demo

import "ecs"

type Position struct {
	X int
}

type Mover entity {
	Pos *Position `+"`ecs:\"save\"`"+`
}
`)
	if !strings.Contains(errMsg, "has no DTO") {
		t.Fatalf("error = %q, want a missing DTO error", errMsg)
	}
}

// A transient field is never saved (D59): it cannot be dto or save.
func TestGenerateTransientDtoField(t *testing.T) {
	_, errMsg := generate(t, `package demo

import "ecs"

type Position struct {
	X int `+"`ecs:\"dto, transient\"`"+`
}

type Mover entity {
	Pos *Position
}
`)
	if !strings.Contains(errMsg, "both ecs:\"dto\" and ecs:\"transient\"") {
		t.Fatalf("error = %q, want a dto+transient error", errMsg)
	}
}

func TestGenerateTransientSaveField(t *testing.T) {
	_, errMsg := generate(t, `package demo

import "ecs"

type Position struct {
	X int `+"`ecs:\"dto\"`"+`
}

type Mover entity {
	Pos *Position `+"`ecs:\"save, transient\"`"+`
}
`)
	if !strings.Contains(errMsg, "both ecs:\"save\" and ecs:\"transient\"") {
		t.Fatalf("error = %q, want a save+transient error", errMsg)
	}
}

func TestGenerateUnexportedDtoField(t *testing.T) {
	_, errMsg := generate(t, `package demo

import "ecs"

type Position struct {
	x int `+"`ecs:\"dto\"`"+`
}

type Mover entity {
	Pos *Position
}
`)
	if !strings.Contains(errMsg, "unexported") {
		t.Fatalf("error = %q, want an unexported field error", errMsg)
	}
}

// R43, R44: an embedded component is saved whatever its name looks like: of
// an unexported type (the codec skips unexported fields, so the DTO field is
// exported), through an alias, and one without a DTO tagged ecs:"dto".
func TestGenerateDtoEmbedded(t *testing.T) {
	out, errMsg := generate(t, `package demo

import "ecs"

type base struct {
	HP int `+"`ecs:\"dto\"`"+`
}

type Core struct {
	MP int `+"`ecs:\"dto\"`"+`
}

type CoreAl = Core

type Plain struct{ V int }

type Unit struct {
	base
	CoreAl
	Plain `+"`ecs:\"dto\"`"+`
}

type Mover entity {
	Unit *Unit `+"`ecs:\"save\"`"+`
}
`)
	if errMsg != "" {
		t.Fatalf("generator error: %s", errMsg)
	}
	// syntax.String elides the literals of Dto(); test/gone/testdata/mod
	// saves and loads such components.
	for _, want := range []string{
		"Base baseDto", "c.base.FromDto(d.Base)",
		"CoreAl CoreDto", "c.CoreAl.FromDto(d.CoreAl)",
		"Plain Plain", "c.Plain = d.Plain",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("generated code does not contain %q", want)
		}
	}
}

func TestGenerateDtoEmbeddedErrors(t *testing.T) {
	for _, tt := range []struct{ name, decls, want string }{
		{"clash", "type base struct{ HP int `ecs:\"dto\"` }\ntype Unit struct {\n\tbase\n\tBase int `ecs:\"dto\"`\n}", "are both Base in the DTO"},
		{"no exported form", "type _base struct{ HP int `ecs:\"dto\"` }\ntype Unit struct{ _base }", "no exported form"},
		{"alias of a struct type", "type Unit = struct{ HP int `ecs:\"dto\"` }", "without = (D39)"},
		{"transient", "type Plain struct{ V int }\ntype Unit struct {\n\tPlain `ecs:\"dto,transient\"`\n}", "both ecs:\"dto\" and ecs:\"transient\""},
	} {
		_, errMsg := generate(t, "package demo\n\nimport \"ecs\"\n\n"+tt.decls+"\n\ntype Mover entity { Unit *Unit }\n")
		if !strings.Contains(errMsg, tt.want) {
			t.Errorf("%s: error = %q, want %q", tt.name, errMsg, tt.want)
		}
	}
}

// R46: an alias of a struct type has no methods, so a pack could not rewrite
// its refs. Without refs it stays a component.
func TestAliasComponentWithRefs(t *testing.T) {
	const src = "package demo\n\nimport \"ecs\"\n\ntype T struct{ N int }\ntype E entity { T *T }\ntype Al = struct{ %s }\ntype H entity { Al *Al }\n"
	if _, errMsg := generate(t, strings.Replace(src, "%s", "To []ecs.Ref[E]", 1)); !strings.Contains(errMsg, "component Al holds refs but is an alias") {
		t.Errorf("error = %q, want the alias component with refs reported", errMsg)
	}
	if _, errMsg := generate(t, strings.Replace(src, "%s", "N int", 1)); errMsg != "" {
		t.Errorf("an alias component without refs: %s", errMsg)
	}
}
