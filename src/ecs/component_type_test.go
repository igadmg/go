// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "testing"

func TestRegisterComponents(t *testing.T) {
	// No entity type is registered here: tests that print ids expect type
	// 1 to be unknown. Any id an Id can hold stands for an entity type.
	ent := TypeId{Id: ComponentTypeBase - 1}
	pos := &TypeId{Name: "example.test/comptype.Pos"}
	vel := &TypeId{Name: "example.test/comptype.Vel"}
	p := RegisterPackage("example.test/comptype", nil, nil)
	RegisterComponents(p, []*TypeId{pos, vel})

	if !IsComponentType(pos.Id) || !IsComponentType(vel.Id) || pos.Id == vel.Id {
		t.Fatalf("component ids %d, %d", pos.Id, vel.Id)
	}
	if IsComponentType(ent.Id) || pos.Id == ent.Id {
		t.Fatalf("entity id %d is a component id", ent.Id)
	}
	id := pos.Id
	RegisterComponents(p, []*TypeId{pos})
	if pos.Id != id {
		t.Fatalf("registering again changed the id: %d -> %d", id, pos.Id)
	}
	if PackageOf(pos.Id) != p.Id {
		t.Errorf("PackageOf(component) = %d, want %d", PackageOf(pos.Id), p.Id)
	}
	if got := RegisteredTypeName(vel.Id); got != vel.Name {
		t.Errorf("RegisteredTypeName = %q", got)
	}
	if got := FindTypeIdByName(vel.Name); got != vel.Id {
		t.Errorf("FindTypeIdByName = %d, want %d", got, vel.Id)
	}
	for _, s := range SavedTypeIds() {
		if s.Name == pos.Name || s.Name == vel.Name {
			t.Errorf("component %s is in the saved type table", s.Name)
		}
	}

	// A writer of a component conflicts with its readers, and with nothing
	// that touches only other types; a package wall covers its components.
	w := MakeTask(0, nil).BlockType(pos)
	if !w.barriers.conflictsWith(MakeTask(0, nil).ReadType(pos).barriers) {
		t.Error("writer and reader of a component do not conflict")
	}
	if w.barriers.conflictsWith(MakeTask(0, nil).ReadType(vel).Read(ent.Id).barriers) {
		t.Error("writer of a component conflicts with other types")
	}
	if !w.barriers.conflictsWith(MakeTask(0, nil).WallRead(p.Id).barriers) {
		t.Error("the package wall does not cover the component")
	}
}
