// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

type testSink struct {
	err string
}

func (s *testSink) Errorf(pos syntax.Pos, format string, args ...any) {
	if s.err == "" {
		s.err = fmt.Sprintf(format, args...)
	}
}

// parse parses src as a file in a fresh temporary directory. Tests run the
// generator with DumpOnly, so it writes no schema/meta files there: on
// Windows a just-written file (scanned by antivirus) could make the
// t.TempDir cleanup fail with "directory is not empty".
func parse(t *testing.T, src string) *syntax.File {
	t.Helper()
	var firstErr error
	f, err := syntax.Parse(
		syntax.NewFileBase(filepath.Join(t.TempDir(), "demo.gone")),
		strings.NewReader(src),
		func(err error) {
			if firstErr == nil {
				firstErr = err
			}
		},
		nil,
		syntax.SaveComments|syntax.Gone,
	)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if firstErr != nil {
		t.Fatalf("parse: %v", firstErr)
	}
	return f
}

func TestGenerateWorldQueries(t *testing.T) {
	f := parse(t, `package demo

import "ecs"

type Position struct {
	X int
}

type Demo entity {
	Pos *Position
}

type DemoQuery query {
	Pos *Position
}

type MainWorld world {
	Demo
}
`)

	plan := gone.NewPlan([]*syntax.File{f})
	plan.Lower(new(testSink))
	outs, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, DumpOnly: true}, new(testSink))
	gone.ResolveOutputs(outs)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	var names []string
	for _, out := range outs {
		for _, d := range out.Decls {
			switch d := d.(type) {
			case *syntax.TypeDecl:
				names = append(names, "type "+d.Name.Value)
			case *syntax.FuncDecl:
				names = append(names, "func "+d.Name.Value)
			case *syntax.VarDecl:
				for _, n := range d.NameList {
					names = append(names, "var "+n.Value)
				}
			}
		}
	}
	joined := strings.Join(names, "\n")

	for _, want := range []string{
		"type DemoStorage",
		"func NewDemoStorage",
		"func New",
		"func Enum",
		"func EachDemoQuery",
		"func EachDemoQueryIn",
		"func DemoStorageIn",
		"func DemoStorageInOrCreate",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("generated declarations do not contain %q:\n%s", want, joined)
		}
	}
}

// Generated code is positioned at the declaration it comes from: every
// node in the source file is on the line of an entity, query or world
// declaration. The lines of a chunk used to count on from its directive.
func TestGeneratedPositions(t *testing.T) {
	src := `package demo

import "ecs"

type Position struct {
	X int
}

type Demo entity {
	Pos *Position
}

type DemoQuery query {
	Pos *Position
}

type MainWorld world {
	Demo
}
`
	f := parse(t, src)
	decls := map[uint]bool{9: true, 13: true, 17: true}
	plan := gone.NewPlan([]*syntax.File{f})
	plan.Lower(new(testSink))
	outs, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, DumpOnly: true}, new(testSink))
	gone.ResolveOutputs(outs)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	inSource := 0
	for _, out := range outs {
		for _, d := range out.Decls {
			syntax.Inspect(d, func(n syntax.Node) bool {
				if n == nil {
					return false
				}
				pos := n.Pos()
				if filepath.Base(pos.RelFilename()) != "demo.gone" {
					return true
				}
				inSource++
				if !decls[pos.RelLine()] {
					t.Errorf("%T at demo.gone:%d, not on a declaration line (9, 13, 17)", n, pos.RelLine())
					return false
				}
				return true
			})
		}
	}
	if inSource == 0 {
		t.Fatal("no generated node is positioned in demo.gone")
	}
}

type posSink struct{ lines []uint }

func (s *posSink) Errorf(pos syntax.Pos, format string, args ...any) {
	s.lines = append(s.lines, pos.RelLine())
}

// Errors about one field of an entity or one entry of a world are reported
// at that field, not at the declaration.
func TestErrorsAtField(t *testing.T) {
	for _, tc := range []struct {
		src  string
		line uint
	}{
		{"package demo\n\nimport \"ecs\"\n\ntype Plain int\n\ntype E entity {\n\tA *Plain2\n\tB Plain\n}\n\ntype Plain2 struct{}\n", 9},
		{"package demo\n\nimport \"ecs\"\n\ntype C struct{}\n\ntype E entity {\n\tA *C\n\tB C\n}\n", 9},
		{"package demo\n\nimport \"ecs\"\n\ntype C struct{}\n\ntype E entity {\n\tA *C\n}\n\ntype W world {\n\tE\n\tMissing\n}\n", 13},
	} {
		f := parse(t, tc.src)
		plan := gone.NewPlan([]*syntax.File{f})
		plan.Lower(new(testSink))
		sink := &posSink{}
		New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, DumpOnly: true}, sink)
		if len(sink.lines) == 0 || sink.lines[0] != tc.line {
			t.Errorf("error lines = %v, want first at line %d for\n%s", sink.lines, tc.line, tc.src)
		}
	}
}

// An entity without components still has Make/Make(n), but no component
// columns to reserve; an unused index used to break the generated code.
func TestGenerateEmptyEntity(t *testing.T) {
	out, errMsg := generate(t, `package demo

import "ecs"

type Empty entity {
}
`)
	if errMsg != "" {
		t.Fatalf("generator error: %s", errMsg)
	}
	for _, fn := range []string{"func (s *EmptyStorage) Make("} {
		body := funcOf(out, fn)
		if body == "" {
			t.Fatalf("no %s:\n%s", fn, out)
		}
		if strings.Contains(body, "index :=") {
			t.Errorf("%s reserves a component index:\n%s", fn, body)
		}
	}
}

// An optional query field does not make its component required: the row is
// emitted with nil instead. Fields sharing an optional group are optional
// together, but at least one of them must be present (the old gogen rule
// the input module relies on).
func TestQueryOptionalFields(t *testing.T) {
	src := `package demo

import "ecs"

type Pos struct{ X int }
type Name struct{ S string }
type Extra struct{}

type WithName entity {
	Pos  *Pos
	Name *Name
}

type Plain entity {
	Pos *Pos
}

type WithExtra entity {
	Pos   *Pos
	Extra *Extra
}

type OptionalQuery query {
	Pos  *Pos
	Name *Name ` + "`ecs:\"optional\"`" + `
}

type AnyQuery query {
	Pos   *Pos
	Name  *Name  ` + "`ecs:\"optional: any\"`" + `
	Extra *Extra ` + "`ecs:\"optional: any\"`" + `
}
`
	f := parse(t, src)
	plan := gone.NewPlan([]*syntax.File{f})
	plan.Lower(new(testSink))
	sink := new(testSink)
	ctx := &gone.Context{Files: plan.Files, Specs: plan.Specs, DumpOnly: true}
	p := collectPackage(ctx, sink)
	if sink.err != "" {
		t.Fatalf("collect: %s", sink.err)
	}

	find := func(name string) *queryMeta {
		for _, q := range p.queries {
			if q.spec.Name() == name {
				return q
			}
		}
		t.Fatalf("query %s not found", name)
		return nil
	}

	matches := func(name string) map[string]queryMatch {
		qm := find(name)
		out := map[string]queryMatch{}
		for _, m := range matchQuery(qm.spec, qm.fields, p.entities, p.supers, sink) {
			out[m.entity.name] = m
		}
		return out
	}

	opt := matches("OptionalQuery")
	if len(opt) != 3 {
		t.Fatalf("OptionalQuery matched %d entities, want 3 (every entity with Pos)", len(opt))
	}
	if opt["WithName"].exprs[1] != "e.Name" {
		t.Errorf("WithName.Name expr = %q", opt["WithName"].exprs[1])
	}
	if opt["Plain"].exprs[1] != "" || opt["Plain"].fields[1] != "" {
		t.Errorf("Plain should have a nil Name: fields=%q exprs=%q", opt["Plain"].fields[1], opt["Plain"].exprs[1])
	}

	any := matches("AnyQuery")
	if len(any) != 2 {
		t.Fatalf("AnyQuery matched %d entities, want WithName+WithExtra", len(any))
	}
	if _, ok := any["Plain"]; ok {
		t.Error("Plain has neither Name nor Extra and must not match the optional group")
	}
	if any["WithName"].exprs[1] == "" || any["WithExtra"].exprs[2] == "" {
		t.Errorf("group fields were not filled: WithName=%q WithExtra=%q", any["WithName"].exprs[1], any["WithExtra"].exprs[2])
	}
}
