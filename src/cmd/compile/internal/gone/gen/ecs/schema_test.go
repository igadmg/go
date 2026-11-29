// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "testing"

func TestSchemaVersionBump(t *testing.T) {
	f := parse(t, "package x\n")
	s := newSchemaState(f)

	compFields := []descField{{name: "Gold", typ: "int"}}
	compV, compH := s.add("x.Comp", kindComponent, compFields, nil)
	entFields := []descField{{name: "Data", typ: "*Comp"}}
	entV, _ := s.add("x.Ent", kindArchetype, entFields, map[string][16]byte{"Data": compH})
	if compV != 1 || entV != 1 {
		t.Fatalf("first versions = %d, %d; want 1, 1", compV, entV)
	}
	s.write()

	s2 := newSchemaState(f)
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
