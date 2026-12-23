// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"bytes"
	"encoding/hex"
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
	bumped := changedSchema.Reconcile(oldSchema)
	if len(bumped) != 1 || bumped[0] != "example.test/game.Player" {
		t.Fatalf("Reconcile() = %v", bumped)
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

// An entity whose components changed needs no migration of its own (D111);
// a component does.
func TestSchemaCheckEntity(t *testing.T) {
	saved := schemaOf([]PackageI{testPackage("string", 1)})
	if err := schemaOf([]PackageI{testPackage("int", 2)}).Check(saved); err != nil {
		t.Fatalf("Check of a changed entity: %v", err)
	}
	if err := saved.Check(schemaOf([]PackageI{testPackage("int", 2)})); err == nil {
		t.Fatal("newer save was accepted by an older build")
	}
}

func TestSchemaCheckDirection(t *testing.T) {
	component := func(fieldType string, version int) *Package {
		p := testPackage(fieldType, version)
		p.Descs[0].Kind = KindComponent
		return p
	}
	old := schemaOf([]PackageI{component("string", 1)})
	newer := schemaOf([]PackageI{component("string", 2)})
	if err := newer.Check(old); err == nil {
		t.Fatal("older save did not request migration")
	} else if _, ok := err.(*MigrationNeeded); !ok {
		t.Fatalf("error = %v, want MigrationNeeded", err)
	}
	if err := old.Check(newer); err == nil {
		t.Fatal("newer save was accepted by an older build")
	}

	same := schemaOf([]PackageI{component("string", 1)})
	if err := same.Check(old); err != nil {
		t.Fatalf("same schema rejected: %v", err)
	}

	changedSameVersion := schemaOf([]PackageI{component("int", 1)})
	if err := changedSameVersion.Check(old); err == nil {
		t.Fatal("same-version structure change was accepted")
	}
}

// The generator's hash is the fingerprint of a type (D102). A save from
// before it has the hash of the fields alone, which OldHash still accepts at
// the same version; anything else is a different structure.
func TestSchemaOldHash(t *testing.T) {
	desc := &TypeDesc{Name: "example.test/game.Pos", Kind: KindComponent, Version: 3, Fields: []FieldDesc{{Name: "K", Type: "Kind"}}}
	fields := desc.Fingerprint()
	old := schemaOf([]PackageI{&Package{Path: "example.test/game", Descs: []*TypeDesc{desc}}})

	desc.Hash = "000102030405060708090a0b0c0d0e0f"
	if h := desc.Fingerprint(); h == fields || h[15] != 15 {
		t.Fatalf("Fingerprint = %x, want the hash of the generator", h)
	}
	if err := schemaOf([]PackageI{&Package{Path: "example.test/game", Descs: []*TypeDesc{desc}}}).Check(old); err == nil {
		t.Error("a save with another hash of the same version loads")
	}
	desc.OldHash = hex.EncodeToString(fields[:])
	if err := schemaOf([]PackageI{&Package{Path: "example.test/game", Descs: []*TypeDesc{desc}}}).Check(old); err != nil {
		t.Errorf("a save from before the new hashes: %v", err)
	}
	desc.Version++
	if err := schemaOf([]PackageI{&Package{Path: "example.test/game", Descs: []*TypeDesc{desc}}}).Check(old); err == nil {
		t.Error("an old save of an older version loads without a migration")
	}
}
