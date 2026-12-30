// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
	"cmd/internal/gonetest"
)

// The generator reads the tags of a component in a .go file, so an unknown key
// there is an error too; other structs of the file are none of its business
// (D132).
func TestUnknownKeyInGoComponent(t *testing.T) {
	goFile, err := syntax.Parse(
		syntax.NewFileBase(filepath.Join(gonetest.TempDir(t), "comp.go")),
		strings.NewReader("package demo\n\n"+
			"type Base struct {\n\tX int `ecs:\"trasient\"`\n}\n\n"+
			"type HP struct {\n\tBase\n\tV int `ecs:\"dtoo\"`\n}\n\n"+
			"type Other struct {\n\tV int `ecs:\"mine\"`\n}\n"),
		nil, nil, syntax.SaveComments,
	)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	plan := gone.NewPlan([]*syntax.File{parse(t, "package demo\n\nimport \"ecs\"\n\ntype Unit entity {\n\tHP *HP\n}\n"), goFile})
	plan.Lower(new(allSink))
	sink := new(allSink)
	if _, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, DumpOnly: true}, sink); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	want := []string{`ecs: unknown key "dtoo"`, `ecs: unknown key "trasient"`}
	if !slices.EqualFunc(sink.errs, want, strings.HasPrefix) {
		t.Errorf("errors %q, want %q", sink.errs, want)
	}
}

// Dispose, Store and Restore of an entity are what a ref does; its hooks have
// names of their own (D152). A method that nothing would call is an error.
func TestEntityHooks(t *testing.T) {
	plan := gone.NewPlan([]*syntax.File{parse(t, "package demo\n\nimport \"ecs\"\n\n"+
		"type HP struct{ N int }\n\nfunc (h *HP) Dispose() {}\n\nfunc (h *HP) Store() {}\n\nfunc (h *HP) OnDispose() {}\n\n"+
		"type Good entity {\n\tHP *HP\n}\n\nfunc (g Good) OnDispose() {}\n\nfunc (g Good) OnStore() {}\n\nfunc (g Good) OnRestore() {}\n\nfunc (g Good) Store(n int) {}\n\nfunc (g Good) Restore() bool { return true }\n\n"+
		"type Old entity {\n\tHP *HP\n}\n\nfunc (o Old) Dispose() {}\n\nfunc (o Old) Store() {}\n\nfunc (o Old) Restore() {}\n\nfunc (o Old) OnDispose(n int) {}\n\nfunc (o Old) OnStore() bool { return true }\n")})
	plan.Lower(new(allSink))
	sink := new(allSink)
	if _, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, DumpOnly: true}, sink); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	want := []string{
		"ecs: OnDispose is a hook of entities, and nothing calls that of the component HP: name it Dispose (D152)",
		"ecs: Dispose of the entity Old is generated and frees it: name what it does then OnDispose (D152)",
		"ecs: method Store of the entity Old is the hook OnStore now, and nothing calls Store: rename it (D152)",
		"ecs: method Restore of the entity Old is the hook OnRestore now, and nothing calls Restore: rename it (D152)",
		"ecs: OnDispose of the entity Old has parameters or results, so nothing calls it: the hook is func (e Old) OnDispose() (D152)",
		"ecs: OnStore of the entity Old has parameters or results, so nothing calls it: the hook is func (e Old) OnStore() (D152)",
	}
	if !slices.Equal(sink.errs, want) {
		t.Errorf("errors %q, want %q", sink.errs, want)
	}
}

// A ref finds a hook in the value of an entity: one with a pointer receiver would
// never be called (D152). A component is held by pointer, and a method that is no
// hook is the user's own.
func TestEntityHookPointerReceiver(t *testing.T) {
	plan := gone.NewPlan([]*syntax.File{parse(t, "package demo\n\nimport \"ecs\"\n\n"+
		"type HP struct{ N int }\n\nfunc (h *HP) Dispose() {}\n\nfunc (h *HP) DisposeTransient() {}\n\n"+
		"type Unit entity {\n\tHP *HP\n}\n\nfunc (u *Unit) OnDispose() {}\n\nfunc (u *Unit) OnStore() {}\n\nfunc (u *Unit) OnRestore() {}\n\n"+
		"func (u *Unit) DisposeTransient() {}\n\nfunc (u *Unit) DisposePersistent() {}\n\nfunc (u *Unit) ConstructTransient(rs ecs.ReentrySet) {}\n\nfunc (u *Unit) InitTransient(rs ecs.ReentrySet) {}\n\n"+
		"type Own entity {\n\tHP *HP\n}\n\nfunc (o *Own) Move() {}\n\nfunc (o *Own) InitTransient(rs ecs.ReentrySet, n int) {}\n\nfunc (o Own) DisposeTransient() {}\n")})
	plan.Lower(new(allSink))
	sink := new(allSink)
	if _, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, DumpOnly: true}, sink); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var want []string
	for _, name := range []string{"OnDispose", "OnStore", "OnRestore", "DisposeTransient", "DisposePersistent", "ConstructTransient", "InitTransient"} {
		want = append(want, "ecs: "+name+" of the entity Unit has a pointer receiver, so a ref to the entity does not call it: declare it on Unit (D152)")
	}
	if !slices.Equal(sink.errs, want) {
		t.Errorf("errors %q, want %q", sink.errs, want)
	}
}

// Nothing calls a method under the name it had before D139, so it is an error,
// also in a .go file; a method that never was one of them is not.
func TestRenamedMethods(t *testing.T) {
	goFile, err := syntax.Parse(
		syntax.NewFileBase(filepath.Join(gonetest.TempDir(t), "comp.go")),
		strings.NewReader("package demo\n\n"+
			"type Base struct{ X int }\n\nfunc (*Base) AfterDefer() {}\n\n"+
			"type HP struct {\n\tBase\n}\n\nfunc (h *HP) DeferTransient() {}\n\nfunc (h *HP) Dispose() {}\n\n"+
			"type Other struct{}\n\nfunc (Other) Defer() {}\n"),
		nil, nil, syntax.SaveComments,
	)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// What gog wrote before is written anew; an error in it would prevent that.
	genFile, err := syntax.Parse(syntax.NewFileBase(filepath.Join(gonetest.TempDir(t), "0.gen_gog.go")),
		strings.NewReader("package demo\n\nfunc (r Rock) Defer() {}\n"), nil, nil, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	plan := gone.NewPlan([]*syntax.File{parse(t, "package demo\n\nimport \"ecs\"\n\ntype Unit entity {\n\tHP *HP\n}\n\n"+
		"type Rock entity {\n\tHP *HP\n}\n\nfunc (u Unit) Defer() {}\n\nfunc (r Rock) Defer(n int) {}\n\nfunc (r Rock) BeforeDefer(n int) bool { return true }\n\nfunc (r Rock) AfterDefer() bool { return true }\n"), goFile, genFile})
	plan.Lower(new(allSink))
	sink := new(allSink)
	if _, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, DumpOnly: true}, sink); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	want := []string{
		"ecs: method Defer of the entity Unit is the hook OnDispose now, and nothing calls Defer: rename it (D152)",
		"ecs: method AfterDefer of the entity Rock is called AfterDispose now, and nothing calls AfterDefer: rename it (D139)",
		"ecs: method AfterDefer of the component Base is called AfterDispose now, and nothing calls AfterDefer: rename it (D139)",
		"ecs: method DeferTransient of the component HP is called DisposeTransient now, and nothing calls DeferTransient: rename it (D139)",
	}
	if !slices.Equal(sink.errs, want) {
		t.Errorf("errors %q, want %q", sink.errs, want)
	}
}
