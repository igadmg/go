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
		"ecs: method Defer of the entity Unit is called Dispose now, and nothing calls Defer: rename it (D139)",
		"ecs: method AfterDefer of the entity Rock is called AfterDispose now, and nothing calls AfterDefer: rename it (D139)",
		"ecs: method AfterDefer of the component Base is called AfterDispose now, and nothing calls AfterDefer: rename it (D139)",
		"ecs: method DeferTransient of the component HP is called DisposeTransient now, and nothing calls DeferTransient: rename it (D139)",
	}
	if !slices.Equal(sink.errs, want) {
		t.Errorf("errors %q, want %q", sink.errs, want)
	}
}
