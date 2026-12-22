// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeMeta writes the metadata the compiler would write for a package in
// dir: entity <E>Ent with a *Pos column, query <E>Query on *Pos, world
// <E>World holding the entity. pkg is the path the compiler records,
// "main" for every main package.
func writeMeta(t *testing.T, dir, pkg, name, e string, extra ...metaQuery) {
	t.Helper()
	key := pkg + ".Pos"
	m := meta{
		Package:     pkg,
		PackageName: name,
		Entities: []metaEnt{{
			Name:       pkg + "." + e + "Ent",
			LocalName:  e + "Ent",
			Storage:    e + "EntStorage",
			Components: []metaComponent{{Field: "Pos", Key: key, Type: "*Pos"}},
		}},
		Queries: append([]metaQuery{{
			Name:    e + "Query",
			Package: pkg,
			Fields:  []metaField{{Name: "Pos", Key: key, Type: "*Pos"}},
		}}, extra...),
		Worlds: []metaWorld{{
			Name:     e + "World",
			Entities: []metaWorldEntity{{Field: e + "Ent", Name: e + "Ent", StorageName: e + "EntStorage"}},
		}},
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "0.gone_meta.json"), data, 0o666); err != nil {
		t.Fatal(err)
	}
}

func readGenerated(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "zz_gone_queries.go"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Two programs of one module are both package "main" in the metadata, and
// their components both have the key main.Pos. Each world must get only
// its own program's query: AWorld got BQuery() too, and the build failed
// with "undefined: BQuery".
func TestSeveralMainPackages(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "cmd", "a"), filepath.Join(root, "cmd", "b")
	writeMeta(t, a, "main", "main", "A")
	writeMeta(t, b, "main", "main", "B")

	if err := run(root, ""); err != nil {
		t.Fatal(err)
	}
	for dir, own := range map[string][2]string{a: {"AQuery", "BQuery"}, b: {"BQuery", "AQuery"}} {
		src := readGenerated(t, dir)
		if !strings.Contains(src, ") "+own[0]+"() ecs.Seq["+own[0]+"]") {
			t.Errorf("%s: no method for its own query %s:\n%s", dir, own[0], src)
		}
		if strings.Contains(src, own[1]) {
			t.Errorf("%s: has the query %s of the other program:\n%s", dir, own[1], src)
		}
		if strings.Contains(src, "main@") {
			t.Errorf("%s: the internal package id leaked into the code:\n%s", dir, src)
		}
	}
}

// A main package still gets the exported queries of a library package it
// can use, and a library never gets a main package's query.
func TestMainAndLibrary(t *testing.T) {
	root := t.TempDir()
	lib, app := filepath.Join(root, "lib"), filepath.Join(root, "app")
	writeMeta(t, lib, "example.test/lib", "lib", "L")
	// The program's entity has the library's component, so the library
	// query matches it.
	writeMeta(t, app, "main", "main", "M")
	var m meta
	data, _ := os.ReadFile(filepath.Join(app, "0.gone_meta.json"))
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	m.Entities[0].Components[0].Key = "example.test/lib.Pos"
	m.Queries[0].Fields[0].Key = "example.test/lib.Pos"
	data, _ = json.Marshal(m)
	if err := os.WriteFile(filepath.Join(app, "0.gone_meta.json"), data, 0o666); err != nil {
		t.Fatal(err)
	}

	if err := run(root, ""); err != nil {
		t.Fatal(err)
	}
	src := readGenerated(t, app)
	for _, want := range []string{") MQuery() ecs.Seq[MQuery]", ") LQuery() ecs.Seq[q0.LQuery]", `q0 "example.test/lib"`} {
		if !strings.Contains(src, want) {
			t.Errorf("app: generated code lacks %q:\n%s", want, src)
		}
	}
	if src := readGenerated(t, lib); strings.Contains(src, "MQuery") {
		t.Errorf("lib: has the query of a main package:\n%s", src)
	}
}

// writeMetaWithoutWorld writes the metadata of a package that owns an entity
// but declares no world: the dynamic-world case the registrations exist for.
func writeMetaWithoutWorld(t *testing.T, dir, pkg, name, entity, storage, posKey string) {
	t.Helper()
	m := meta{
		Package:     pkg,
		PackageName: name,
		Entities: []metaEnt{{
			Name:       pkg + "." + entity,
			LocalName:  entity,
			Storage:    storage,
			Components: []metaComponent{{Field: "Pos", Key: posKey, Type: "*Pos"}},
		}},
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "0.gone_meta.json"), data, 0o666); err != nil {
		t.Fatal(err)
	}
}

// A package with an entity and no world registers a source for every query
// the entity satisfies: its own and the imported ones.
func TestRegistrationsWithoutWorld(t *testing.T) {
	root := t.TempDir()
	lib, app := filepath.Join(root, "lib"), filepath.Join(root, "app")

	// lib declares the query over its own component, no entity.
	libMeta := meta{
		Package:     "example.test/lib",
		PackageName: "lib",
		Queries: []metaQuery{{
			Name:    "PosQuery",
			Package: "example.test/lib",
			Fields:  []metaField{{Name: "Pos", Key: "example.test/lib.Pos", Type: "*Pos"}},
		}},
	}
	data, _ := json.Marshal(libMeta)
	if err := os.MkdirAll(lib, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "0.gone_meta.json"), data, 0o666); err != nil {
		t.Fatal(err)
	}

	// app owns an entity with that component and a query of its own.
	writeMetaWithoutWorld(t, app, "example.test/app", "app", "AEnt", "AEntStorage", "example.test/lib.Pos")
	var appMeta meta
	data, _ = os.ReadFile(filepath.Join(app, "0.gone_meta.json"))
	if err := json.Unmarshal(data, &appMeta); err != nil {
		t.Fatal(err)
	}
	appMeta.Queries = []metaQuery{{
		Name:    "LocalQuery",
		Package: "example.test/app",
		Fields:  []metaField{{Name: "Pos", Key: "example.test/lib.Pos", Type: "*Pos"}},
	}}
	data, _ = json.Marshal(appMeta)
	if err := os.WriteFile(filepath.Join(app, "0.gone_meta.json"), data, 0o666); err != nil {
		t.Fatal(err)
	}

	if err := run(root, ""); err != nil {
		t.Fatal(err)
	}

	src := readGenerated(t, app)
	for _, want := range []string{
		"func RegisterQueries() bool",
		"ecs.RegisterQueryPackage(RegisterQueries)",
		"ecs.StorageFor(w, AEnt_Type.Id).(*AEntStorage)",
		"ecs.RegisterQuery(querySource_AEnt_q0_PosQuery)",
		"ecs.RegisterQuery(querySource_AEnt_local_LocalQuery)",
		"q0.PosQuery",
		"Query: ecs.Query{Id: e.Id}",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("app: generated code lacks %q:\n%s", want, src)
		}
	}

	// lib has no entities and no world: nothing to register there.
	if _, err := os.Stat(filepath.Join(lib, "zz_gone_queries.go")); !os.IsNotExist(err) {
		t.Errorf("lib: a package without entities or a world got a generated file")
	}
}

// A package that declares a world registers its sources too (D88): gfx draws
// through ecs.QuerySeq[gfx.DrawQuery], and a game whose draw-call entities
// have storages of their own (a world package) drew none of them. The world
// query methods keep their imports next to the sources.
func TestRegistrationsWithWorld(t *testing.T) {
	root := t.TempDir()
	lib, app := filepath.Join(root, "lib"), filepath.Join(root, "app")

	libMeta := meta{
		Package:     "example.test/lib",
		PackageName: "lib",
		Queries: []metaQuery{{
			Name:    "PosQuery",
			Package: "example.test/lib",
			Fields:  []metaField{{Name: "Pos", Key: "example.test/lib.Pos", Type: "*Pos"}},
		}},
	}
	data, _ := json.Marshal(libMeta)
	if err := os.MkdirAll(lib, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "0.gone_meta.json"), data, 0o666); err != nil {
		t.Fatal(err)
	}

	// app: an entity with lib's component, its own query and a world.
	writeMeta(t, app, "example.test/app", "app", "A")
	var appMeta meta
	data, _ = os.ReadFile(filepath.Join(app, "0.gone_meta.json"))
	if err := json.Unmarshal(data, &appMeta); err != nil {
		t.Fatal(err)
	}
	appMeta.Entities[0].Components[0].Key = "example.test/lib.Pos"
	appMeta.Queries[0].Fields[0].Key = "example.test/lib.Pos"
	data, _ = json.Marshal(appMeta)
	if err := os.WriteFile(filepath.Join(app, "0.gone_meta.json"), data, 0o666); err != nil {
		t.Fatal(err)
	}

	if err := run(root, ""); err != nil {
		t.Fatal(err)
	}

	src := readGenerated(t, app)
	for _, want := range []string{
		"func (w *AWorld) AQuery() ecs.Seq[AQuery]",
		"func (w *AWorld) PosQuery() ecs.Seq[q0.PosQuery]",
		"func RegisterQueries() bool",
		"ecs.RegisterQuery(querySource_AEnt_q0_PosQuery)",
		"ecs.RegisterQuery(querySource_AEnt_local_AQuery)",
		"ecs.RegisterQueryPackage(RegisterQueries)",
		`q0 "example.test/lib"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("app: generated code lacks %q:\n%s", want, src)
		}
	}
}

// With -out the generated files stay out of the source tree: the gone driver
// keeps them in its cache and adds them to the build through an overlay.
func TestOutDirectory(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "pkg")
	writeMetaWithoutWorld(t, dir, "example.test/pkg", "pkg", "PEnt", "PEntStorage", "example.test/pkg.Pos")
	var m meta
	data, _ := os.ReadFile(filepath.Join(dir, "0.gone_meta.json"))
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	m.Queries = []metaQuery{{
		Name:    "PosQuery",
		Package: "example.test/pkg",
		Fields:  []metaField{{Name: "Pos", Key: "example.test/pkg.Pos", Type: "*Pos"}},
	}}
	data, _ = json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, "0.gone_meta.json"), data, 0o666); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(root, "build", "queries")
	if err := run(root, out); err != nil {
		t.Fatal(err)
	}

	generated := filepath.Join(out, "pkg", "zz_gone_queries.go")
	if _, err := os.Stat(generated); err != nil {
		t.Fatalf("no generated file under -out: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "zz_gone_queries.go")); !os.IsNotExist(err) {
		t.Fatalf("the source directory got a generated file")
	}

	src, err := os.ReadFile(generated)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "func RegisterQueries() bool") {
		t.Errorf("generated file has no RegisterQueries:\n%s", src)
	}
}

// R48: an optional field may be missing, a named group needs one of its
// fields, as in matchQuery of the compiler.
func TestMatchEntityOptional(t *testing.T) {
	pos := metaField{Name: "Pos", Key: "m.Pos", Type: "*Pos"}
	vel := metaField{Name: "Vel", Key: "m.Vel", Type: "*Vel", Optional: true}
	velMove := metaField{Name: "Vel", Key: "m.Vel", Type: "*Vel", Optional: true, Group: "move"}
	accMove := metaField{Name: "Acc", Key: "m.Acc", Type: "*Acc", Optional: true, Group: "move"}
	column := func(name string, supers ...metaSuper) metaComponent {
		return metaComponent{Field: name, Key: "m." + name, Type: "*" + name, Supers: supers}
	}
	embedsPos := metaSuper{Key: "m.Pos", Path: ".Pos"}
	for _, tt := range []struct {
		name       string
		components []metaComponent
		fields     []metaField
		exprs      string // "" for no match
		ambiguous  string
	}{
		{"required", []metaComponent{column("Vel")}, []metaField{pos}, "", ""},
		{"optional missing", []metaComponent{column("Pos")}, []metaField{pos, vel}, "e.Pos,", ""},
		{"optional there", []metaComponent{column("Pos"), column("Vel")}, []metaField{pos, vel}, "e.Pos,e.Vel", ""},
		{"group missing", []metaComponent{column("Pos")}, []metaField{pos, velMove, accMove}, "", ""},
		{"group there", []metaComponent{column("Pos"), column("Acc")}, []metaField{pos, velMove, accMove}, "e.Pos,,e.Acc", ""},
		{"embedded", []metaComponent{column("A", embedsPos)}, []metaField{pos}, "&e.A.Pos", ""},
		{"ambiguous", []metaComponent{column("A", embedsPos), column("B", embedsPos)}, []metaField{pos}, "", "Pos"},
	} {
		_, exprs, ok, ambiguous := matchEntity(metaEnt{Components: tt.components}, metaQuery{Fields: tt.fields}, false)
		if got := strings.Join(exprs, ","); ok != (tt.exprs != "") || got != tt.exprs || ambiguous != tt.ambiguous {
			t.Errorf("%s: matchEntity = %q, %v, ambiguous %q; want %q, ambiguous %q", tt.name, got, ok, ambiguous, tt.exprs, tt.ambiguous)
		}
	}

	var b strings.Builder
	renderRow(&b, "", metaQuery{Fields: []metaField{pos, vel}}, "Q", []string{"Pos", ""}, []string{"e.Pos", ""})
	if src := b.String(); !strings.Contains(src, "Vel: nil") || strings.Contains(src, "e.Vel") || strings.Contains(src, "e. ") {
		t.Errorf("the row of a missing optional field:\n%s", src)
	}
}
