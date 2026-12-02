// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"os"
	"path/filepath"
	"testing"

	"cmd/compile/internal/gone"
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
	if withAV != plainV {
		t.Fatalf("ecs:\"a\" bumped the version: %d -> %d", plainV, withAV)
	}
	if withAH != plainH {
		t.Fatalf("ecs:\"a\" changed the structural hash")
	}

	// Persistence flags still take part.
	withSave := []descField{{name: "X", typ: "int", flags: flagSave}}
	saveV, saveH := s2.add("x.Comp", kindComponent, withSave, nil)
	if saveV != plainV+1 || saveH == plainH {
		t.Fatalf("ecs:\"save\" did not change the hash/version: version %d, same hash %v", saveV, saveH == plainH)
	}
}

func TestSchemaVersionBump(t *testing.T) {
	f := parse(t, "package x\n")
	s := newSchemaState("", f)

	compFields := []descField{{name: "Gold", typ: "int"}}
	compV, compH := s.add("x.Comp", kindComponent, compFields, nil)
	entFields := []descField{{name: "Data", typ: "*Comp"}}
	entV, _ := s.add("x.Ent", kindArchetype, entFields, map[string][16]byte{"Data": compH})
	if compV != 1 || entV != 1 {
		t.Fatalf("first versions = %d, %d; want 1, 1", compV, entV)
	}
	s.write()

	s2 := newSchemaState("", f)
	compV2, compH2 := s2.add("x.Comp", kindComponent, compFields, nil)
	entV2, _ := s2.add("x.Ent", kindArchetype, entFields, map[string][16]byte{"Data": compH2})
	if compV2 != 1 || entV2 != 1 {
		t.Fatalf("unchanged versions = %d, %d; want 1, 1", compV2, entV2)
	}

	changedComp := []descField{{name: "Gold", typ: "int64"}}
	compV3, compH3 := s2.add("x.Comp", kindComponent, changedComp, nil)
	entV3, _ := s2.add("x.Ent", kindArchetype, entFields, map[string][16]byte{"Data": compH3})
	if compV3 != 2 {
		t.Fatalf("changed component version = %d, want 2", compV3)
	}
	if entV3 != 2 {
		t.Fatalf("entity referencing changed component version = %d, want 2", entV3)
	}
}

// DF14: with the package directory from cmd/go (-gone-pkgdir) the manifest
// lives there, not next to a file cmd/go copied to its work directory.
func TestSchemaStatePkgDir(t *testing.T) {
	dir := t.TempDir()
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
