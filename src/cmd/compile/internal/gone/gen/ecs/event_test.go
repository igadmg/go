// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"path/filepath"
	"strings"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
	"cmd/internal/gonetest"
)

// eventSource generates src with imports and dumps the generated code.
func eventSource(t *testing.T, imports gone.Imports, src string) (string, []string) {
	t.Helper()
	out, errs, _ := generateSource(t, imports, src)
	return out, errs
}

// generateSource is eventSource that returns the warnings too.
func generateSource(t *testing.T, imports gone.Imports, src string) (string, []string, []string) {
	t.Helper()
	f := parse(t, src)
	plan := gone.NewPlan([]*syntax.File{f})
	plan.Lower(new(allSink))
	sink := new(allSink)
	outs, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, Imports: imports, DumpOnly: true}, sink)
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
	return b.String(), sink.errs, sink.warns
}

// funcOf returns the generated function that starts with sig: the dump
// prints each declaration on a line of its own.
func funcOf(out, sig string) string {
	i := strings.Index(out, sig)
	if i < 0 {
		return ""
	}
	if j := strings.IndexByte(out[i:], '\n'); j >= 0 {
		return out[i : i+j]
	}
	return out[i:]
}

// An event type gets its queue type, and a world that lists it a queue that
// is neither registered nor saved; Destroy resets it.
func TestEventInWorld(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Pos struct{ X int }

type Mover entity {
	Pos *Pos
}

type Ping struct {
	ecs.MetaTag `+"`ecs:\"event\"`"+`
	N int
}

type W world {
	Mover
	Ping
}
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	if !strings.Contains(out, "type PingStorage = ecs.Events[Ping]") {
		t.Fatalf("no queue type for the event:\n%s", out)
	}
	for _, fn := range []string{"func NewW()", "func (w *W) EcsStorages()", "func (w *W) EcsSave(", "func (w *W) EcsLoadNamed("} {
		body := funcOf(out, fn)
		if body == "" {
			t.Fatalf("no %s:\n%s", fn, out)
		}
		if !strings.Contains(body, "w.Mover") {
			t.Errorf("%s does not handle the entity storage:\n%s", fn, body)
		}
		if strings.Contains(body, "w.Ping") {
			t.Errorf("%s handles the event queue as a storage:\n%s", fn, body)
		}
	}
	// A world is loaded by its storage names only (D68).
	if strings.Contains(out, "func (w *W) EcsLoad(") {
		t.Errorf("a positional EcsLoad is generated:\n%s", out)
	}
	if d := funcOf(out, "func (w *W) EcsRemapEvents("); !strings.Contains(d, "w.Ping.EcsRemapIds(fn)") || strings.Contains(d, "w.Mover") {
		t.Errorf("EcsRemapEvents does not rewrite just the event queue:\n%s", d)
	}
	if d := funcOf(out, "func (w *W) Destroy()"); !strings.Contains(d, "w.Ping.Reset()") || strings.Contains(d, "w.Ping.TypeId()") {
		t.Errorf("Destroy does not just reset the event queue:\n%s", d)
	}
}

// An event of another package is recognized by its MetaTag in the export
// data; lowering already named its queue type x/gfx.PreUpdateStorage.
func TestImportedEventInWorld(t *testing.T) {
	imports := fakeImports{
		"x/gfx.PreUpdate": {PkgName: "gfx", Fields: []gone.ImportedField{
			{Name: "MetaTag", Embedded: true, Exported: true, Tag: `ecs:"event"`, TypePath: "ecs", TypePkgName: "ecs", TypeName: "MetaTag"},
			{Name: "Action", Exported: true},
		}},
	}
	out, errs := eventSource(t, imports, `package demo

import (
	"ecs"
	"x/gfx"
)

type Pos struct{ X int }

type Mover entity {
	Pos *Pos
}

type W world {
	Mover
	gfx.PreUpdate
}
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	if body := funcOf(out, "func NewW()"); strings.Contains(body, "w.PreUpdate") {
		t.Errorf("NewW binds the imported event queue as a storage:\n%s", body)
	}
	if body := funcOf(out, "func (w *W) EcsStorages()"); strings.Contains(body, "w.PreUpdate") {
		t.Errorf("the imported event queue is saved:\n%s", body)
	}
	if d := funcOf(out, "func (w *W) EcsLoadNamed("); d == "" || strings.Contains(d, "w.PreUpdate") {
		t.Errorf("EcsLoadNamed reads the imported event queue as a storage:\n%s", d)
	}
	if d := funcOf(out, "func (w *W) Destroy()"); !strings.Contains(d, "w.PreUpdate.Reset()") {
		t.Errorf("Destroy does not reset the imported event queue:\n%s", d)
	}
}

// A package may declare only events: the generator runs on the annotation.
func TestEventOnlyPackage(t *testing.T) {
	src := `package gfx

import "ecs"

type PreUpdate struct {
	ecs.MetaTag ` + "`ecs:\"event\"`" + `
	Action func()
}
`
	f := parse(t, src)
	if !New().Applicable([]*syntax.File{f}) {
		t.Fatal("the generator does not apply to a package of events")
	}
	out, errs := eventSource(t, nil, src)
	if len(errs) != 0 || !strings.Contains(out, "type PreUpdateStorage = ecs.Events[PreUpdate]") {
		t.Fatalf("errors %v, output:\n%s", errs, out)
	}
}

// A .go file is plain Go: a struct tagged as an event there is an ordinary
// struct, and the generator adds nothing to it (D50, O10).
func TestEventInGoFileIgnored(t *testing.T) {
	f, err := syntax.Parse(
		syntax.NewFileBase(filepath.Join(gonetest.TempDir(t), "hit.go")),
		strings.NewReader("package demo\n\nimport \"ecs\"\n\ntype Hit struct {\n\tecs.MetaTag `ecs:\"event\"`\n\tN int\n}\n"),
		nil, nil, syntax.SaveComments,
	)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	g := New()
	if g.Applicable([]*syntax.File{f}) {
		t.Errorf("Applicable for an event in a .go file")
	}
	plan := gone.NewPlan([]*syntax.File{f})
	plan.Lower(new(allSink))
	sink := new(allSink)
	outs, err := g.Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, DumpOnly: true}, sink)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	gone.ResolveOutputs(outs)
	var b strings.Builder
	for _, out := range outs {
		gone.DumpGenerated(&b, out.Decls)
	}
	if strings.Contains(b.String(), "HitStorage") {
		t.Errorf("generated HitStorage for a .go event:\n%s", b.String())
	}
}
