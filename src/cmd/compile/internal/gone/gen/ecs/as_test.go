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

// generatedSource generates the package and dumps all generated declarations
// as Go source, so a test can look for the accessors.
func generatedSource(t *testing.T, src string, sink gone.Sink) string {
	t.Helper()
	f := parse(t, src)
	plan := gone.NewPlan([]*syntax.File{f})
	plan.Lower(sink)
	outs, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, DumpOnly: true}, sink)
	gone.ResolveOutputs(outs)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var b strings.Builder
	for _, out := range outs {
		if err := gone.DumpGenerated(&b, out.Decls); err != nil {
			t.Fatalf("DumpGenerated: %v", err)
		}
	}
	return b.String()
}

const asPackage = `package demo

import "ecs"

type Position struct {
	X int ` + "`ecs:\"a\"`" + `
	Y int ` + "`ecs:\"a: Vert\"`" + `
	Z int ` + "`ecs:\"a_\"`" + `
	w int ` + "`ecs:\"a\"`" + `
}

type Tags struct {
	Names []string ` + "`ecs:\"a\"`" + `
}

type Link struct {
	To   ecs.Ref[Unit] ` + "`ecs:\"a\"`" + `
	Next ecs.Ref[Unit] ` + "`ecs:\"a: Nxt\"`" + `
}

type Links struct {
	Many []ecs.Ref[Unit] ` + "`ecs:\"a\"`" + `
}

type Partner struct {
	Peer ecs.Ref[Unit] ` + "`ecs:\"a\"`" + `
}

type Unit entity {
	Pos  *Position
	Tags *Tags
	Link *Link
	Ones *Links
	Mate *Partner
}

type UnitQuery query {
	Pos *Position
}

type MainWorld world {
	Unit
}
`

func TestGenerateAsAccessors(t *testing.T) {
	src := generatedSource(t, asPackage, new(testSink))

	for _, want := range []string{
		// plain field and the a:"Name" alias
		"func (e Unit) X() int",
		"func (e Unit) SetX(v int)",
		"func (e Unit) Vert() int",
		"func (e Unit) SetVert(v int)",
		// an unexported field gets exported accessors, as in gogen-ecs
		"func (e Unit) W() int",
		"func (e Unit) SetW(v int)",
		// a_ disables the accessors
		// slice of plain values
		"func (e Unit) Names() []string",
		"func (e Unit) GetNames(i int) string",
		"func (e Unit) SetNames(i int, v string)",
		"func (e Unit) AppendNames(v string)",
		"func (e Unit) DeleteNames(v string) bool",
		"func (e Unit) ResetNames(v []string)",
		// ecs.Ref[T]
		"func (e Unit) To() Unit",
		"func (e Unit) ToRef() ecs.Ref[Unit]",
		"func (e Unit) WithTo(fn func(Unit)) bool",
		"func (e Unit) SetTo(v ecs.Ref[Unit])",
		"func (e *Unit) DisposeTo()",
		"func (e Unit) ResetTo()",
		"func (e Unit) Nxt() Unit",
		// []ecs.Ref[T]
		"func (e Unit) Many() []ecs.Ref[Unit]",
		"func (e Unit) ManySeq() ecs.Seq[Unit]",
		"func (e Unit) GetManyRef(i int) ecs.Ref[Unit]",
		"func (e Unit) DeleteMany(v ecs.Ref[Unit]) bool",
		// ecs.Ref[T] field
		"func (e Unit) Peer() Unit",
		"func (e Unit) PeerRef() ecs.Ref[Unit]",
		"func (e Unit) WithPeer(fn func(Unit)) bool",
		"func (e Unit) SetPeer(v ecs.Ref[Unit])",
		"func (e *Unit) DisposePeer()",
		"func (e Unit) ResetPeer()",
		// query rows get the same accessors
		"func (q UnitQuery) X() int",
		"func (q UnitQuery) SetX(v int)",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated source does not contain %q:\n%s", want, src)
		}
	}
	if strings.Contains(src, "Z()") || strings.Contains(src, "SetZ(") {
		t.Errorf("a_ field got accessors:\n%s", src)
	}
}

func TestGenerateAsUserMethodWins(t *testing.T) {
	src := asPackage + `
func (u Unit) X() int { return 42 }
`
	src = generatedSource(t, src, new(testSink))
	if strings.Contains(src, "func (e Unit) X() int") {
		t.Errorf("generated accessor shadows the user method:\n%s", src)
	}
	if !strings.Contains(src, "func (e Unit) SetX(v int)") {
		t.Errorf("the setter of an overridden getter is missing:\n%s", src)
	}
}

func TestGenerateAsConflicts(t *testing.T) {
	const twoComponents = `package demo

import "ecs"

type A struct {
	N int ` + "`ecs:\"a\"`" + `
}

type B struct {
	N int ` + "`ecs:\"a\"`" + `
}

type Unit entity {
	A *A
	B *B
}
`
	sink := new(testSink)
	generatedSource(t, twoComponents, sink)
	if sink.err == "" || !strings.Contains(sink.err, "already generated") {
		t.Fatalf("sink error = %q, want a conflict between the two N accessors", sink.err)
	}

	const shadowsField = `package demo

import "ecs"

type Pos struct {
	Pos int ` + "`ecs:\"a\"`" + `
}

type Unit entity {
	Pos *Pos
}
`
	sink = new(testSink)
	generatedSource(t, shadowsField, sink)
	if sink.err == "" || !strings.Contains(sink.err, "clashes") {
		t.Fatalf("sink error = %q, want a clash with the entity field", sink.err)
	}
}

// TestGenerateAsOffOnField checks ecs:"a_" on a field of an entity or a query:
// two components of one shape, declared as D107 asks, do not clash (D112). The
// override of a base field keeps the tag of the base.
func TestGenerateAsOffOnField(t *testing.T) {
	src := strings.ReplaceAll(`package demo

import "ecs"

type Position struct {
	X int 'ecs:"a"'
}

type Goal struct{ Position }

type FarGoal struct{ Goal }

type Unit entity {
	Pos  *Position
	Goal *Goal 'ecs:"a_, virtual"'
}

type Scout entity {
	Unit
	Goal *FarGoal
}

type UnitQuery query {
	Goal *Goal
	Pos  *Position 'ecs:"a_"'
}
`, "'", "`")
	sink := new(testSink)
	src = generatedSource(t, src, sink)
	if sink.err != "" {
		t.Fatalf("sink error = %q", sink.err)
	}
	for _, want := range []string{
		"return e.Pos.X",
		"return q.Goal.Position.X",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated source does not contain %q:\n%s", want, src)
		}
	}
	for _, bad := range []string{"e.Goal.X", "e.Goal.Position", "e.Goal.Goal.Position", "q.Pos.X"} {
		if strings.Contains(src, bad) {
			t.Errorf("an a_ field got accessors (%s):\n%s", bad, src)
		}
	}
}

// A world in a file that does not import ecs is reported, wherever the
// entities are: nothing of the world can be generated there.
func TestWorldFileWithoutImport(t *testing.T) {
	_, errs := generateFiles(t, nil, "package demo\n\nimport \"ecs\"\n\ntype A struct{ N int }\n\ntype Unit entity { A *A }\n\nvar _ ecs.Id\n",
		"package demo\n\ntype W world { Unit }\n")
	if len(errs) != 1 || !strings.Contains(errs[0], `world W: add import "ecs"`) {
		t.Fatalf("errors = %q, want the missing import", errs)
	}
}

// TestGenerateAsThroughAlias checks that a field whose type is an alias of a
// ref or of a slice gets the accessors of what the alias stands for, like
// the shared Id classifier (D64), and a defined type keeps the plain ones.
func TestGenerateAsThroughAlias(t *testing.T) {
	src := generatedSource(t, `package demo

import "ecs"

type UnitRef = ecs.Ref[Unit]
type UnitRefs = []UnitRef
type Names = []string
type OwnRefs []ecs.Ref[Unit]

type Links struct {
	To    UnitRef  `+"`ecs:\"a\"`"+`
	Many  UnitRefs `+"`ecs:\"a\"`"+`
	Some  []UnitRef `+"`ecs:\"a\"`"+`
	Names Names    `+"`ecs:\"a\"`"+`
	Own   OwnRefs  `+"`ecs:\"a\"`"+`
}

type Unit entity {
	Links *Links
}

type MainWorld world {
	Unit
}
`, new(testSink))

	for _, want := range []string{
		"func (e Unit) To() Unit",
		"func (e Unit) ToRef() ecs.Ref[Unit]",
		"func (e Unit) ManySeq() ecs.Seq[Unit]",
		"func (e Unit) GetMany(i int) Unit",
		"func (e Unit) SomeSeq() ecs.Seq[Unit]",
		"func (e Unit) GetNames(i int) string",
		"func (e Unit) AppendNames(v string)",
		"func (e Unit) Own() OwnRefs",
		"func (e Unit) SetOwn(v OwnRefs)",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated source does not contain %q:\n%s", want, src)
		}
	}
}

func TestAsNameable(t *testing.T) {
	a := parse(t, "package demo\n\nimport m \"gamemath\"\n\ntype R = m.Vec\n")
	b := parse(t, "package demo\n\nimport m \"other/m\"\n")
	c := parse(t, "package demo\n\nimport m \"gamemath\"\n")
	typ := a.DeclList[1].(*syntax.TypeDecl).Type
	if asNameable(typ, a, b) {
		t.Error("m.Vec of gamemath is nameable where m is other/m")
	}
	if !asNameable(typ, a, c) {
		t.Error("m.Vec is not nameable where m is gamemath too")
	}
	local := parse(t, "package demo\n\ntype R = []Unit\n").DeclList[0].(*syntax.TypeDecl).Type
	if !asNameable(local, a, b) {
		t.Error("a type of the package is not nameable in another file")
	}
}
