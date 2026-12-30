// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
	"cmd/internal/gonetest"
)

func TestAccessorFlagNotInSchemaHash(t *testing.T) {
	f := parse(t, "package x\n")
	plain := []descField{{name: "X", typ: "int"}}
	withA := []descField{{name: "X", typ: "int", flags: flagA}}

	s := newSchemaState("", f)
	plainV, plainH := s.add("x.Comp", kindComponent, plain, nil)
	s.write()

	// Adding ecs:"a" must neither change the hash nor bump the version: the
	// flag generates accessors and says nothing about the stored data (D38).
	s2 := newSchemaState("", f)
	withAV, withAH := s2.add("x.Comp", kindComponent, withA, nil)
	if withAV.Version != plainV.Version {
		t.Fatalf("ecs:\"a\" bumped the version: %d -> %d", plainV.Version, withAV.Version)
	}
	if withAH != plainH {
		t.Fatalf("ecs:\"a\" changed the structural hash")
	}

	// Persistence flags still take part.
	withSave := []descField{{name: "X", typ: "int", flags: flagSave}}
	saveV, saveH := s2.add("x.Comp", kindComponent, withSave, nil)
	if saveV.Version != plainV.Version+1 || saveH == plainH {
		t.Fatalf("ecs:\"save\" did not change the hash/version: version %d, same hash %v", saveV.Version, saveH == plainH)
	}
}

func TestMetaTagNotInComponentDesc(t *testing.T) {
	f := parse(t, "package x\n\nimport \"ecs\"\n\n"+
		"type Plain struct {\n\tX int `ecs:\"a\"`\n}\n\n"+
		"type Tagged struct {\n\tecs.MetaTag `ecs:\"component\"`\n\n\tX int `ecs:\"a\"`\n}\n\n"+
		"type Query struct{}\n\n"+
		"type Embeds struct {\n\tQuery\n}\n")
	decls := map[string]*syntax.TypeDecl{}
	for _, d := range f.DeclList {
		if td, ok := d.(*syntax.TypeDecl); ok {
			decls[td.Name.Value] = td
		}
	}
	plain := componentDescFields(decls["Plain"], f)
	tagged := componentDescFields(decls["Tagged"], f)
	// The marker holds no data and is never saved: writing or removing it
	// must change neither the descriptor nor the schema hash.
	if !slices.Equal(plain, tagged) {
		t.Fatalf("MetaTag in the descriptor: %v vs %v", tagged, plain)
	}
	if descriptorHash("x.C", kindComponent, plain) != descriptorHash("x.C", kindComponent, tagged) {
		t.Fatal("MetaTag changed the schema hash")
	}
	// Only MetaTag is dropped: an embedded local type stays.
	if got := componentDescFields(decls["Embeds"], f); len(got) != 1 {
		t.Fatalf("embedded Query dropped: %v", got)
	}
}

func TestRefFieldFlagged(t *testing.T) {
	f := parse(t, "package x\n\nimport e \"ecs\"\n\n"+
		"type Ref[T any] struct{}\n\n"+
		"type C struct {\n\tA e.Ref[C]\n\tB Ref[C]\n\tD []e.Ref[C]\n}\n")
	var td *syntax.TypeDecl
	for _, d := range f.DeclList {
		if d, ok := d.(*syntax.TypeDecl); ok && d.Name.Value == "C" {
			td = d
		}
	}
	fields := componentDescFields(td, f)
	// Only a field of type ecs.Ref[T], under any import name, is FlagRef: a
	// local Ref and a slice of refs are not (D86).
	want := []bool{true, false, false}
	for i, w := range want {
		if got := fields[i].flags&flagRef != 0; got != w {
			t.Errorf("%s: FlagRef %v, want %v", fields[i].name, got, w)
		}
	}
	// The type is hashed already: the flag must not change the hash.
	plain := slices.Clone(fields)
	plain[0].flags &^= flagRef
	if descriptorHash("x.C", kindComponent, plain) != descriptorHash("x.C", kindComponent, fields) {
		t.Fatal("FlagRef changed the schema hash")
	}
}

func TestSchemaVersionBump(t *testing.T) {
	f := parse(t, "package x\n")
	s := newSchemaState("", f)

	compFields := []descField{{name: "Gold", typ: "int"}}
	compV, compH := s.add("x.Comp", kindComponent, compFields, nil)
	entFields := []descField{{name: "Data", typ: "*Comp"}}
	entV, _ := s.add("x.Ent", kindArchetype, entFields, map[string]typeHash{"Data": compH})
	if compV.Version != 1 || entV.Version != 1 {
		t.Fatalf("first versions = %d, %d; want 1, 1", compV.Version, entV.Version)
	}
	s.write()

	s2 := newSchemaState("", f)
	compV2, compH2 := s2.add("x.Comp", kindComponent, compFields, nil)
	entV2, _ := s2.add("x.Ent", kindArchetype, entFields, map[string]typeHash{"Data": compH2})
	if compV2.Version != 1 || entV2.Version != 1 {
		t.Fatalf("unchanged versions = %d, %d; want 1, 1", compV2.Version, entV2.Version)
	}

	changedComp := []descField{{name: "Gold", typ: "int64"}}
	compV3, compH3 := s2.add("x.Comp", kindComponent, changedComp, nil)
	entV3, _ := s2.add("x.Ent", kindArchetype, entFields, map[string]typeHash{"Data": compH3})
	if compV3.Version != 2 {
		t.Fatalf("changed component version = %d, want 2", compV3.Version)
	}
	if entV3.Version != 2 {
		t.Fatalf("entity referencing changed component version = %d, want 2", entV3.Version)
	}
}

// D130: a query that takes a copy of a component in place of a pointer to it keeps
// its version, also if the manifest is from before D102.
func TestQueryHashOfValueField(t *testing.T) {
	fields := func(value bool) []descField {
		return queryDescFields("x", []queryField{{name: "Pos", expr: "geo.Pos", key: "far/geo.Pos", value: value}})
	}
	pointer, value := descriptorHash("x.Q", kindQuery, fields(false)), descriptorHash("x.Q", kindQuery, fields(true))
	if pointer != value {
		t.Errorf("the hashes of a pointer field are %x, of a value %x", pointer, value)
	}
	s := newSchemaState("", parse(t, "package x\n"))
	s.loaded["x.Q"] = schemaEntry{Version: 3, Hash: hex.EncodeToString(pointer.old[:])}
	if e, _ := s.add("x.Q", kindQuery, fields(true), nil); e.Version != 3 {
		t.Errorf("the version is %d, want 3", e.Version)
	}
	// Only a query may have either: that of a component is another type.
	a, b := []descField{{name: "P", typ: "*int"}}, []descField{{name: "P", typ: "int"}}
	if descriptorHash("x.C", kindComponent, a).old == descriptorHash("x.C", kindComponent, b).old {
		t.Error("a component with *int and one with int have the same old hash")
	}
}

// DF14: with the package directory from cmd/go (-gone-pkgdir) the manifest
// lives there, not next to a file cmd/go copied to its work directory.
func TestSchemaStatePkgDir(t *testing.T) {
	dir := gonetest.TempDir(t)
	f := parse(t, "package x\n")
	s := newSchemaState(stateDir(&gone.Context{PkgDir: dir}, f), f)
	s.add("x.Comp", kindComponent, []descField{{name: "X", typ: "int"}}, nil)
	s.write()
	if _, err := os.Stat(filepath.Join(dir, schemaManifestName)); err != nil {
		t.Fatalf("manifest not written to the package directory: %v", err)
	}
	if got := stateDir(&gone.Context{}, f); got == dir {
		t.Fatal("stateDir without PkgDir returned the package directory")
	}
}

// A type this build does not see (behind a build tag, a GOOS file, or
// removed for a while) keeps its manifest entry: when it comes back, it
// gets its next version, not version 1 with another hash.
func TestSchemaKeepsUnseenTypes(t *testing.T) {
	dir := gonetest.TempDir(t)
	f := parse(t, "package x\n")
	other := []descField{{name: "X", typ: "int"}}

	s := newSchemaState(dir, f)
	s.add("x.Comp", kindComponent, []descField{{name: "A", typ: "int"}}, nil)
	s.add("x.Other", kindComponent, other, nil)
	s.write()
	s = newSchemaState(dir, f)
	s.add("x.Comp", kindComponent, []descField{{name: "A", typ: "int"}}, nil)
	if v, _ := s.add("x.Other", kindComponent, []descField{{name: "Y", typ: "int"}}, nil); v.Version != 2 {
		t.Fatalf("changed x.Other version = %d, want 2", v.Version)
	}
	s.write()

	// A build without x.Other (a build tag) must not drop it.
	s = newSchemaState(dir, f)
	s.add("x.Comp", kindComponent, []descField{{name: "A", typ: "int"}}, nil)
	s.write()

	// x.Other comes back changed once more: version 3, not 1.
	s = newSchemaState(dir, f)
	if v, _ := s.add("x.Other", kindComponent, []descField{{name: "Z", typ: "int"}}, nil); v.Version != 3 {
		t.Fatalf("x.Other after a build without it: version %d, want 3", v.Version)
	}
}

// R47: a manifest that cannot be read (a merge conflict) is an error and
// stays as it is. It was taken for an empty one, and every type started over
// at version 1.
func TestSchemaKeepsBrokenManifest(t *testing.T) {
	dir := gonetest.TempDir(t)
	name := filepath.Join(dir, schemaManifestName)
	for _, broken := range []string{"<<<<<<< HEAD\n{\"types\": {}}\n=======\n", ""} {
		if err := os.WriteFile(name, []byte(broken), 0o644); err != nil {
			t.Fatal(err)
		}
		s := newSchemaState(dir, parse(t, "package x\n"))
		if s.err == nil {
			t.Errorf("no error for the manifest %q", broken)
		}
		s.add("x.Comp", kindComponent, []descField{{name: "X", typ: "int"}}, nil)
		s.write()
		if data, err := os.ReadFile(name); err != nil || string(data) != broken {
			t.Errorf("the manifest %q was rewritten: %q, %v", broken, data, err)
		}
	}
}
