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

	if err := run(root); err != nil {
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

	if err := run(root); err != nil {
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
