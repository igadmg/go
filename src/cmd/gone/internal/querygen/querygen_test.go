// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package querygen

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cmd/internal/gonemeta"
	"cmd/internal/gonetest"
)

func generate(root, out string) error {
	_, err := Run(root, out)
	return err
}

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
func writeMeta(t *testing.T, dir, pkg, name, e string, extra ...gonemeta.Query) {
	t.Helper()
	key := pkg + ".Pos"
	m := gonemeta.Package{
		Package:     pkg,
		PackageName: name,
		Entities: []gonemeta.Entity{{
			Name:       pkg + "." + e + "Ent",
			LocalName:  e + "Ent",
			Storage:    e + "EntStorage",
			Components: []gonemeta.Component{{Field: "Pos", Key: key, Type: "*Pos"}},
		}},
		Queries: append([]gonemeta.Query{{
			Name:    e + "Query",
			Package: pkg,
			Fields:  []gonemeta.Field{{Name: "Pos", Key: key, Type: "*Pos"}},
		}}, extra...),
		Worlds: []gonemeta.World{{
			Name:     e + "World",
			Entities: []gonemeta.WorldEntity{{Field: e + "Ent", Name: e + "Ent"}},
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
	root := gonetest.TempDir(t)
	a, b := filepath.Join(root, "cmd", "a"), filepath.Join(root, "cmd", "b")
	writeMeta(t, a, "main", "main", "A")
	writeMeta(t, b, "main", "main", "B")

	if err := generate(root, root); err != nil {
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
	root := gonetest.TempDir(t)
	lib, app := filepath.Join(root, "lib"), filepath.Join(root, "app")
	writeMeta(t, lib, "example.test/lib", "lib", "L")
	// The program's entity has the library's component, so the library
	// query matches it.
	writeMeta(t, app, "main", "main", "M")
	var m gonemeta.Package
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

	if err := generate(root, root); err != nil {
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
	m := gonemeta.Package{
		Package:     pkg,
		PackageName: name,
		Entities: []gonemeta.Entity{{
			Name:       pkg + "." + entity,
			LocalName:  entity,
			Storage:    storage,
			Components: []gonemeta.Component{{Field: "Pos", Key: posKey, Type: "*Pos"}},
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
	root := gonetest.TempDir(t)
	lib, app := filepath.Join(root, "lib"), filepath.Join(root, "app")

	// lib declares the query over its own component, no entity.
	libMeta := gonemeta.Package{
		Package:     "example.test/lib",
		PackageName: "lib",
		Queries: []gonemeta.Query{{
			Name:    "PosQuery",
			Package: "example.test/lib",
			Fields:  []gonemeta.Field{{Name: "Pos", Key: "example.test/lib.Pos", Type: "*Pos"}},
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
	var appMeta gonemeta.Package
	data, _ = os.ReadFile(filepath.Join(app, "0.gone_meta.json"))
	if err := json.Unmarshal(data, &appMeta); err != nil {
		t.Fatal(err)
	}
	appMeta.Queries = []gonemeta.Query{{
		Name:    "LocalQuery",
		Package: "example.test/app",
		Fields:  []gonemeta.Field{{Name: "Pos", Key: "example.test/lib.Pos", Type: "*Pos"}},
	}}
	data, _ = json.Marshal(appMeta)
	if err := os.WriteFile(filepath.Join(app, "0.gone_meta.json"), data, 0o666); err != nil {
		t.Fatal(err)
	}

	if err := generate(root, root); err != nil {
		t.Fatal(err)
	}

	src := readGenerated(t, app)
	for _, want := range []string{
		"func RegisterQueries() bool",
		"ecs.RegisterQueryPackage(RegisterQueries)",
		"ecs.StorageFor(w, AEnt_Type.Id).(*AEntStorage)",
		"ecs.RegisterQueryPart(AEnt_Type.Id, querySource_AEnt_q0_PosQuery)",
		"ecs.RegisterQueryPart(AEnt_Type.Id, querySource_AEnt_local_LocalQuery)",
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
	root := gonetest.TempDir(t)
	lib, app := filepath.Join(root, "lib"), filepath.Join(root, "app")

	libMeta := gonemeta.Package{
		Package:     "example.test/lib",
		PackageName: "lib",
		Queries: []gonemeta.Query{{
			Name:    "PosQuery",
			Package: "example.test/lib",
			Fields:  []gonemeta.Field{{Name: "Pos", Key: "example.test/lib.Pos", Type: "*Pos"}},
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
	var appMeta gonemeta.Package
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

	if err := generate(root, root); err != nil {
		t.Fatal(err)
	}

	src := readGenerated(t, app)
	for _, want := range []string{
		"func (w *AWorld) AQuery() ecs.Seq[AQuery]",
		"func (w *AWorld) PosQuery() ecs.Seq[q0.PosQuery]",
		"func RegisterQueries() bool",
		"ecs.RegisterQueryPart(AEnt_Type.Id, querySource_AEnt_q0_PosQuery)",
		"ecs.RegisterQueryPart(AEnt_Type.Id, querySource_AEnt_local_AQuery)",
		"ecs.RegisterQueryPackage(RegisterQueries)",
		`q0 "example.test/lib"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("app: generated code lacks %q:\n%s", want, src)
		}
	}
}

// The generated files go to the output directory only: the driver keeps them
// in its cache and adds them to the build through an overlay.
func TestOutDirectory(t *testing.T) {
	root := gonetest.TempDir(t)
	dir := filepath.Join(root, "pkg")
	writeMetaWithoutWorld(t, dir, "example.test/pkg", "pkg", "PEnt", "PEntStorage", "example.test/pkg.Pos")
	var m gonemeta.Package
	data, _ := os.ReadFile(filepath.Join(dir, "0.gone_meta.json"))
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	m.Queries = []gonemeta.Query{{
		Name:    "PosQuery",
		Package: "example.test/pkg",
		Fields:  []gonemeta.Field{{Name: "Pos", Key: "example.test/pkg.Pos", Type: "*Pos"}},
	}}
	data, _ = json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, "0.gone_meta.json"), data, 0o666); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(root, "build", "queries")
	if err := generate(root, out); err != nil {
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

// writePackage writes a package m/<name> of the module m: a world and an
// entity with a column of the component comp.Pos of another package, and a
// query for it. edit changes the metadata.
func writePackage(t *testing.T, root, name string, edit func(*gonemeta.Package), imports ...string) string {
	t.Helper()
	pkg, dir := "m/"+name, filepath.Join(root, filepath.FromSlash(name))
	last := name[strings.LastIndexByte(name, '/')+1:]
	up := strings.ToUpper(last[:1]) + last[1:]
	m := gonemeta.Package{
		Package:     pkg,
		PackageName: last,
		Entities: []gonemeta.Entity{{
			Name:       pkg + "." + up + "Ent",
			LocalName:  up + "Ent",
			Storage:    up + "EntStorage",
			Components: []gonemeta.Component{{Field: "Pos", Key: "m/comp.Pos", Type: "*comp.Pos"}},
		}},
		Queries: []gonemeta.Query{{Name: up + "Query", Package: pkg, Fields: []gonemeta.Field{{Name: "Pos", Key: "m/comp.Pos", Type: "*comp.Pos"}}}},
		Worlds:  []gonemeta.World{{Name: up + "World", Entities: []gonemeta.WorldEntity{{Field: up + "Ent", Name: up + "Ent"}}}},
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
	root := gonetest.TempDir(t)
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
	if err := generate(root, root); err != nil {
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
	writePackage(t, root, "x/internal/hidden", func(m *gonemeta.Package) { m.Entities, m.Worlds = nil, nil })
	near := writePackage(t, root, "x/near", nil)
	far := writePackage(t, root, "zfar", nil)
	writePackage(t, root, "lower", func(m *gonemeta.Package) { m.Queries[0].Fields[0].Name = "pos" })
	// zemb.Unit embeds zemb.base, which embeds comp.Pos.
	embedded := func(m *gonemeta.Package) {
		m.Entities[0].Components = []gonemeta.Component{{Field: "Unit", Key: "m/zemb.Unit", Type: "*zemb.Unit",
			Supers: []gonemeta.Super{{Key: "m/zemb.base", Path: ".base"}, {Key: "m/comp.Pos", Path: ".base.Pos"}}}}
	}
	own := writePackage(t, root, "zemb", embedded)
	other := writePackage(t, root, "zother", embedded)
	if err := generate(root, root); err != nil {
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
	if err := generate(root, root); err != nil {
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
	query := func(m *gonemeta.Package, name string) {
		q := m.Queries[0]
		q.Name = name
		m.Queries = append(m.Queries, q)
	}
	a := writePackage(t, root, "a", func(m *gonemeta.Package) {
		for _, name := range []string{"Destroy", "EcsStorages", "Tick", "Free"} {
			query(m, name)
		}
	})
	writeSource(t, a, "tick.go", "package a\n\nfunc (w *AWorld) Tick() {}\n\nfunc (w *Other) Free() {}\n")
	if err := generate(root, root); err != nil {
		t.Fatal(err)
	}
	src := generated(t, a)
	for name, want := range map[string]bool{"Destroy": false, "EcsStorages": false, "Tick": false, "Free": true} {
		if got := strings.Contains(src, "func (w *AWorld) "+name+"("); got != want {
			t.Errorf("a query method %s: %v, want %v", name, got, want)
		}
	}
}

// An absent field is not set in a row, so code of another package needs no
// access to its name.
func TestAbsentFieldOfOtherPackage(t *testing.T) {
	root := newModule(t)
	writePackage(t, root, "lib", func(m *gonemeta.Package) {
		m.Entities, m.Worlds = nil, nil
		m.Queries[0].Fields = append(m.Queries[0].Fields, gonemeta.Field{Name: "_", Key: "m/comp.HP", Type: "*comp.HP", Absent: true})
	})
	app := writePackage(t, root, "zapp", func(m *gonemeta.Package) {
		dead := m.Entities[0]
		dead.Name, dead.LocalName, dead.Storage = "m/zapp.Dead", "Dead", "DeadStorage"
		dead.Components = append(slices.Clone(dead.Components), gonemeta.Component{Field: "HP", Key: "m/comp.HP", Type: "*comp.HP"})
		m.Entities = append(m.Entities, dead)
		m.Worlds[0].Entities = append(m.Worlds[0].Entities, gonemeta.WorldEntity{Field: "Dead", Name: "Dead"})
	})
	if err := generate(root, root); err != nil {
		t.Fatal(err)
	}
	src := generated(t, app)
	_, method, _ := strings.Cut(src, ") LibQuery() ")
	method, _, _ = strings.Cut(method, "\n}\n")
	if !strings.Contains(method, "w.ZappEnt.Enum()") || strings.Contains(method, "w.Dead.Enum()") || strings.Contains(method, "_:") {
		t.Errorf("LibQuery:\n%s", method)
	}
	if strings.Contains(src, "querySource_Dead_q0_LibQuery") || !strings.Contains(src, "querySource_ZappEnt_q0_LibQuery") {
		t.Errorf("wrong query sources:\n%s", src)
	}
}

// D135: an entity of an imported package cannot name the queries of the packages
// above it, so they register it. A package names all its entities, also those
// that no query finds.
func TestImportedEntities(t *testing.T) {
	root := newModule(t)
	low := writePackage(t, root, "low", func(m *gonemeta.Package) {
		hidden := m.Entities[0]
		hidden.Name, hidden.LocalName, hidden.Storage = "m/low.unit", "unit", "unitStorage"
		m.Entities = append(m.Entities, hidden)
	})
	bare := writePackage(t, root, "bare", func(m *gonemeta.Package) { m.Entities[0].Components, m.Queries, m.Worlds = nil, nil, nil })
	top := writePackage(t, root, "top", nil, "m/plain")
	writeSource(t, filepath.Join(root, "plain"), "plain.go", "package plain\n\nimport _ \"m/low\"\n")
	if err := generate(root, root); err != nil {
		t.Fatal(err)
	}
	src := generated(t, top)
	for _, want := range []string{
		`q0 "m/low"`,
		"ecs.StorageFor(w, q0.LowEnt_Type.Id).(*q0.LowEntStorage)",
		"q0.LowEnt{}.EcsLoad(id)",
		"ecs.RegisterQueryPart(q0.LowEnt_Type.Id, querySource_q0_LowEnt_local_TopQuery)",
		"ecs.RegisterQueryRow(q0.LowEnt_Type.Id, queryRow_q0_LowEnt_local_TopQuery)",
		"ecs.RegisterQueryEntity(TopEnt_Type.Id)",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("top lacks %q", want)
		}
	}
	for _, not := range []string{"q0.unit", "RegisterQueryEntity(q0."} {
		if strings.Contains(src, not) {
			t.Errorf("top has %q", not)
		}
	}
	if t.Failed() {
		t.Log(src)
	}
	if src := generated(t, low); strings.Contains(src, "m/top") || !strings.Contains(src, "ecs.RegisterQueryEntity(unit_Type.Id)") {
		t.Errorf("low:\n%s", src)
	}
	if src := generated(t, bare); !strings.Contains(src, "ecs.RegisterQueryEntity(BareEnt_Type.Id)") {
		t.Errorf("bare:\n%s", src)
	}
}
