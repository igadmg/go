// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"bytes"
	"reflect"
	"testing"

	"goex/gobex"
)

func TestDecodeMigrated(t *testing.T) {
	const name = "ecs.test/mig.T"
	RegisterPackage("ecs.test/mig", []*TypeId{{Name: name, Version: 2}},
		[]*TypeDesc{{Name: name, Kind: KindComponent, Version: 2}})

	calls := 0
	RegisterMigration(name, func(dec Decoder, from int, into any) error {
		calls++
		if from != 1 {
			t.Fatalf("fromVersion = %d, want 1", from)
		}
		var old []string
		if err := dec.Decode(&old); err != nil {
			return err
		}
		p := into.(*[]string)
		*p = append([]string{"migrated"}, old...)
		return nil
	})

	var buf bytes.Buffer
	if err := gobex.NewEncoder(&buf).Encode([]string{"old"}); err != nil {
		t.Fatal(err)
	}
	saved := Schema{Format: SchemaFormat, Types: map[string]TypeSchema{
		name: {Name: name, Kind: KindComponent, Version: 1},
	}}
	prev := setLoadSchema(newLoadSchemas(saved))
	defer setLoadSchema(prev)

	var out []string
	if err := DecodeMigrated(gobex.NewDecoder(&buf), name, &out); err != nil {
		t.Fatalf("DecodeMigrated: %v", err)
	}
	if calls != 1 || !reflect.DeepEqual(out, []string{"migrated", "old"}) {
		t.Fatalf("migration calls=%d out=%v", calls, out)
	}

	// A registered migration makes Check accept the older version.
	if err := CurrentSchema().Check(saved); err != nil {
		t.Fatalf("Check with migration: %v", err)
	}
}

func TestDecodeMigratedNeedsMigration(t *testing.T) {
	const name = "ecs.test/mig.T2"
	RegisterPackage("ecs.test/mig2", []*TypeId{{Name: name, Version: 2}},
		[]*TypeDesc{{Name: name, Kind: KindComponent, Version: 2}})
	var buf bytes.Buffer
	if err := gobex.NewEncoder(&buf).Encode([]string{"old"}); err != nil {
		t.Fatal(err)
	}
	saved := Schema{Format: SchemaFormat, Types: map[string]TypeSchema{
		name: {Name: name, Kind: KindComponent, Version: 1},
	}}
	prev := setLoadSchema(newLoadSchemas(saved))
	defer setLoadSchema(prev)

	var out []string
	err := DecodeMigrated(gobex.NewDecoder(&buf), name, &out)
	if _, ok := err.(*MigrationNeeded); !ok {
		t.Fatalf("error = %v, want MigrationNeeded", err)
	}
}

type nopDecoder struct{}

func (nopDecoder) Decode(any) error { return nil }

// A component section does not build the schema of the program again: that
// made Load quadratic in the number of types (R90).
func TestDecodeMigratedUsesOneSchema(t *testing.T) {
	const name = "ecs.test/mig.Same"
	RegisterPackage("ecs.test/migsame", []*TypeId{{Name: name, Version: 1}},
		[]*TypeDesc{{Name: name, Kind: KindComponent, Version: 1}})
	saved := Schema{Format: SchemaFormat, Types: map[string]TypeSchema{
		name: {Name: name, Kind: KindComponent, Version: 1},
	}}
	defer setLoadSchema(setLoadSchema(newLoadSchemas(saved)))

	var into []string
	n := testing.AllocsPerRun(10, func() {
		if err := DecodeMigrated(nopDecoder{}, name, &into); err != nil {
			t.Fatal(err)
		}
	})
	if n != 0 {
		t.Errorf("DecodeMigrated makes %v allocations, want 0", n)
	}
}
