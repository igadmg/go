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

func writeSource(t *testing.T, dir, name, src string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o666); err != nil {
		t.Fatal(err)
	}
}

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
	// The tool reads the file only next to a declaration (R69).
	writeSource(t, dir, "decl.gone", "package "+name+"\n\ntype Any query {\n}\n")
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
	// The tool reads the file only next to a declaration (R69).
	writeSource(t, dir, "decl.gone", "package "+name+"\n\ntype Any query {\n}\n")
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
	writeSource(t, lib, "decl.gone", "package lib\n\ntype PosQuery query {\n}\n")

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
	writeSource(t, lib, "decl.gone", "package lib\n\ntype PosQuery query {\n}\n")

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
		problem    string
	}{
		{"required", []metaComponent{column("Vel")}, []metaField{pos}, "", ""},
		{"optional missing", []metaComponent{column("Pos")}, []metaField{pos, vel}, "e.Pos,", ""},
		{"optional there", []metaComponent{column("Pos"), column("Vel")}, []metaField{pos, vel}, "e.Pos,e.Vel", ""},
		{"group missing", []metaComponent{column("Pos")}, []metaField{pos, velMove, accMove}, "", ""},
		{"group there", []metaComponent{column("Pos"), column("Acc")}, []metaField{pos, velMove, accMove}, "e.Pos,,e.Acc", ""},
		{"embedded", []metaComponent{column("A", embedsPos)}, []metaField{pos}, "&e.A.Pos", ""},
		{"problem", []metaComponent{column("A", embedsPos), column("B", embedsPos)}, []metaField{pos}, "", "several fields embed the component of Pos"},
	} {
		_, exprs, ok, problem := matchEntity(metaEnt{Name: "m.E", Components: tt.components}, metaQuery{Fields: tt.fields}, "m")
		if got := strings.Join(exprs, ","); ok != (tt.exprs != "") || got != tt.exprs || problem != tt.problem {
			t.Errorf("%s: matchEntity = %q, %v, problem %q; want %q, problem %q", tt.name, got, ok, problem, tt.exprs, tt.problem)
		}
	}

	var b strings.Builder
	renderRow(&b, "", metaQuery{Fields: []metaField{pos, vel}}, "Q", []string{"Pos", ""}, []string{"e.Pos", ""})
	if src := b.String(); !strings.Contains(src, "Vel: nil") || strings.Contains(src, "e.Vel") || strings.Contains(src, "e. ") {
		t.Errorf("the row of a missing optional field:\n%s", src)
	}
}

// writePackage writes a package m/<name> of the module m: a world and an
// entity with a column of the component comp.Pos of another package, and a
// query for it. edit changes the metadata.
func writePackage(t *testing.T, root, name string, edit func(*meta), imports ...string) string {
	t.Helper()
	pkg, dir := "m/"+name, filepath.Join(root, filepath.FromSlash(name))
	last := name[strings.LastIndexByte(name, '/')+1:]
	up := strings.ToUpper(last[:1]) + last[1:]
	m := meta{
		Package:     pkg,
		PackageName: last,
		Entities: []metaEnt{{
			Name:       pkg + "." + up + "Ent",
			LocalName:  up + "Ent",
			Storage:    up + "EntStorage",
			Components: []metaComponent{{Field: "Pos", Key: "m/comp.Pos", Type: "*comp.Pos"}},
		}},
		Queries: []metaQuery{{Name: up + "Query", Package: pkg, Fields: []metaField{{Name: "Pos", Key: "m/comp.Pos", Type: "*comp.Pos"}}}},
		Worlds:  []metaWorld{{Name: up + "World", Entities: []metaWorldEntity{{Field: up + "Ent", Name: up + "Ent"}}}},
	}
	if edit != nil {
		edit(&m)
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	writeSource(t, dir, "0.gone_meta.json", string(data))
	src := "package " + last + "\n\n"
	for _, i := range imports {
		src += "import _ \"" + i + "\"\n"
	}
	writeSource(t, dir, last+".gone", src+"\ntype "+up+"Query query {\n}\n")
	return dir
}

func newModule(t *testing.T) string {
	root := t.TempDir()
	writeSource(t, root, "go.mod", "module m // the module\n")
	return root
}

func generated(t *testing.T, dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "zz_gone_queries.go"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

// R66: the files of this tool make no import cycle, neither between two
// packages with a query for one component nor through a package without
// metadata.
func TestNoImportCycle(t *testing.T) {
	root := newModule(t)
	a := writePackage(t, root, "a", nil)
	b := writePackage(t, root, "b", nil)
	c := writePackage(t, root, "c", nil, "m/plain")
	d := writePackage(t, root, "d", nil)
	writeSource(t, filepath.Join(root, "plain"), "plain.go", "package plain\n\nimport _ \"m/d\"\n")
	if err := run(root, ""); err != nil {
		t.Fatal(err)
	}
	uses := func(dir, pkg string) bool { return strings.Contains(generated(t, dir), `"m/`+pkg+`"`) }
	if !uses(a, "b") || uses(b, "a") {
		t.Errorf("a uses b: %v, b uses a: %v; want the first by path alone", uses(a, "b"), uses(b, "a"))
	}
	if uses(d, "c") || !uses(c, "d") {
		t.Errorf("d uses c: %v, though c imports it through a plain package; c uses d: %v", uses(d, "c"), uses(c, "d"))
	}
	for _, dir := range []string{a, b, c, d} {
		if !strings.Contains(generated(t, dir), "RegisterQueries") {
			t.Errorf("%s: its own query is lost", dir)
		}
	}
}

// R67: a query that code of the package cannot name or fill is left out.
func TestQueriesOutOfReach(t *testing.T) {
	root := newModule(t)
	writePackage(t, root, "x/internal/hidden", func(m *meta) { m.Entities, m.Worlds = nil, nil })
	near := writePackage(t, root, "x/near", nil)
	far := writePackage(t, root, "zfar", nil)
	writePackage(t, root, "lower", func(m *meta) { m.Queries[0].Fields[0].Name = "pos" })
	// zemb.Unit embeds zemb.base, which embeds comp.Pos.
	embedded := func(m *meta) {
		m.Entities[0].Components = []metaComponent{{Field: "Unit", Key: "m/zemb.Unit", Type: "*zemb.Unit",
			Supers: []metaSuper{{Key: "m/zemb.base", Path: ".base"}, {Key: "m/comp.Pos", Path: ".base.Pos"}}}}
	}
	own := writePackage(t, root, "zemb", embedded)
	other := writePackage(t, root, "zother", embedded)
	if err := run(root, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(generated(t, far), "internal/hidden") {
		t.Error("zfar uses a query of x/internal/hidden")
	}
	if !strings.Contains(generated(t, near), "internal/hidden") {
		t.Error("code below x cannot use a query of x/internal/hidden")
	}
	for _, dir := range []string{near, far, own} {
		if strings.Contains(generated(t, dir), "LowerQuery") {
			t.Errorf("%s fills a query with an unexported field", dir)
		}
	}
	if !strings.Contains(generated(t, own), "&e.Unit.base.Pos") {
		t.Error("zemb does not reach its own embedded component")
	}
	if strings.Contains(generated(t, other), ".base") {
		t.Error("zother goes through an unexported field of zemb.Unit")
	}
}

// R68, R69: other modules below the root and metadata whose declarations are
// gone are left out; a directory gen is one like any other.
func TestScannedPackages(t *testing.T) {
	root := newModule(t)
	a := writePackage(t, root, "a", nil)
	gen := writePackage(t, root, "gen", nil)
	nested := writePackage(t, root, "nested/n", nil)
	writeSource(t, filepath.Join(root, "nested"), "go.mod", "module nested\n")
	gone := writePackage(t, root, "old", nil)
	writeSource(t, gone, "old.gone", "package old\n")
	if err := run(root, ""); err != nil {
		t.Fatal(err)
	}
	src := generated(t, a)
	if !strings.Contains(src, `"m/gen"`) || strings.Contains(src, "nested") || strings.Contains(src, "m/old") {
		t.Errorf("a uses the wrong packages:\n%s", src)
	}
	if generated(t, gen) == "" || generated(t, nested) != "" || generated(t, gone) != "" {
		t.Error("files are generated for the wrong packages")
	}
}

// R76: a query does not replace a method of the world.
func TestQueryNamedAsWorldMethod(t *testing.T) {
	root := newModule(t)
	query := func(m *meta, name string) {
		q := m.Queries[0]
		q.Name = name
		m.Queries = append(m.Queries, q)
	}
	a := writePackage(t, root, "a", func(m *meta) {
		for _, name := range []string{"Destroy", "EcsStorages", "Tick", "Free"} {
			query(m, name)
		}
	})
	writeSource(t, a, "tick.go", "package a\n\nfunc (w *AWorld) Tick() {}\n\nfunc (w *Other) Free() {}\n")
	if err := run(root, ""); err != nil {
		t.Fatal(err)
	}
	src := generated(t, a)
	for name, want := range map[string]bool{"Destroy": false, "EcsStorages": false, "Tick": false, "Free": true} {
		if got := strings.Contains(src, "func (w *AWorld) "+name+"("); got != want {
			t.Errorf("a query method %s: %v, want %v", name, got, want)
		}
	}
}
