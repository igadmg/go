// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"bytes"
	"testing"

	"goex/gobex"
)

func testPackage(fieldType string, version int) *Package {
	return &Package{
		Path: "example.test/game",
		Descs: []*TypeDesc{{
			Name:    "example.test/game.Player",
			Kind:    KindArchetype,
			Version: version,
			Fields:  []FieldDesc{{Name: "Name", Type: fieldType}},
		}},
	}
}

func TestSchemaFingerprintAndVersion(t *testing.T) {
	oldSchema := schemaOf([]PackageI{testPackage("string", 1)})
	sameSchema := schemaOf([]PackageI{testPackage("string", 1)})
	if oldSchema.Hash != sameSchema.Hash {
		t.Fatal("identical descriptors produced different hashes")
	}

	// Version alone must not change the structural hash.
	versionOnly := schemaOf([]PackageI{testPackage("string", 2)})
	if oldSchema.Hash != versionOnly.Hash {
		t.Fatal("version leaked into the structural hash")
	}

	changedSchema := schemaOf([]PackageI{testPackage("int", 1)})
	changed := changedSchema.Changed(oldSchema)
	if len(changed) != 1 || changed[0] != "example.test/game.Player" {
		t.Fatalf("Changed() = %v", changed)
	}
	bumped := changedSchema.BumpChanged(oldSchema)
	if len(bumped) != 1 || bumped[0] != "example.test/game.Player" {
		t.Fatalf("BumpChanged() = %v", bumped)
	}
	if got := changedSchema.Types["example.test/game.Player"].Version; got != 2 {
		t.Fatalf("bumped version = %d, want 2", got)
	}

	// Unchanged structures must adopt the saved version, not reset to 1.
	saved := schemaOf([]PackageI{testPackage("string", 7)})
	current := schemaOf([]PackageI{testPackage("string", 1)})
	current.Reconcile(saved)
	if got := current.Types["example.test/game.Player"].Version; got != 7 {
		t.Fatalf("adopted version = %d, want 7", got)
	}
}

func TestFingerprintIgnoresCodegenFlags(t *testing.T) {
	plain := &TypeDesc{
		Name:   "example.test/game.Player",
		Kind:   KindArchetype,
		Fields: []FieldDesc{{Name: "Name", Type: "string"}},
	}
	withA := &TypeDesc{
		Name:   "example.test/game.Player",
		Kind:   KindArchetype,
		Fields: []FieldDesc{{Name: "Name", Type: "string", Flags: FlagA}},
	}
	if plain.Fingerprint() != withA.Fingerprint() {
		t.Fatal(`ecs:"a" (codegen-only accessors) changed the fingerprint`)
	}

	withSave := &TypeDesc{
		Name:   "example.test/game.Player",
		Kind:   KindArchetype,
		Fields: []FieldDesc{{Name: "Name", Type: "string", Flags: FlagSave}},
	}
	if plain.Fingerprint() == withSave.Fingerprint() {
		t.Fatal(`ecs:"save" did not change the fingerprint`)
	}
}

// A transient field is never saved, so it is not part of the save schema
// (D59): adding one leaves the fingerprint as it was.
func TestFingerprintIgnoresTransientFields(t *testing.T) {
	plain := &TypeDesc{
		Name:   "example.test/game.Player",
		Kind:   KindArchetype,
		Fields: []FieldDesc{{Name: "Name", Type: "string"}},
	}
	withTransient := &TypeDesc{
		Name: "example.test/game.Player",
		Kind: KindArchetype,
		Fields: []FieldDesc{
			{Name: "Name", Type: "string"},
			{Name: "Cache", Type: "[]int", Flags: FlagTransient},
		},
	}
	if plain.Fingerprint() != withTransient.Fingerprint() {
		t.Fatal("a transient field changed the fingerprint")
	}
}

func TestSchemaGobexRoundTrip(t *testing.T) {
	s := schemaOf([]PackageI{testPackage("string", 1)})
	var buf bytes.Buffer
	enc := gobex.NewEncoder(&buf)
	if err := s.Save(enc); err != nil {
		t.Fatal(err)
	}
	dec := gobex.NewDecoder(&buf)
	got, err := LoadSchema(dec)
	if err != nil {
		t.Fatal(err)
	}
	if got.Hash != s.Hash {
		t.Fatalf("hash = %x, want %x", got.Hash, s.Hash)
	}
	if got.Types["example.test/game.Player"].Version != 1 {
		t.Fatalf("version = %d, want 1", got.Types["example.test/game.Player"].Version)
	}
}

func TestSchemaCheckDirection(t *testing.T) {
	old := schemaOf([]PackageI{testPackage("string", 1)})
	newer := schemaOf([]PackageI{testPackage("string", 2)})
	if err := newer.Check(old); err == nil {
		t.Fatal("older save did not request migration")
	} else if _, ok := err.(*MigrationNeeded); !ok {
		t.Fatalf("error = %v, want MigrationNeeded", err)
	}
	if err := old.Check(newer); err == nil {
		t.Fatal("newer save was accepted by an older build")
	}

	same := schemaOf([]PackageI{testPackage("string", 1)})
	if err := same.Check(old); err != nil {
		t.Fatalf("same schema rejected: %v", err)
	}

	changedSameVersion := schemaOf([]PackageI{testPackage("int", 1)})
	if err := changedSameVersion.Check(old); err == nil {
		t.Fatal("same-version structure change was accepted")
	}
}
