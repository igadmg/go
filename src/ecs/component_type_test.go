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

type usesQuery []Access

func (q usesQuery) EcsAccess() []Access { return q }

// D114: the barriers of a task come from the queries it runs, for components
// without an id of their own too.
func TestTaskUses(t *testing.T) {
	const pkg = "example.test/uses"
	reader := func(names ...string) Task {
		var q usesQuery
		for _, n := range names {
			q = append(q, Access{Component: pkg + "." + n})
		}
		return MakeTask(0, nil).Uses(q)
	}
	writer := func(name string) Task {
		return MakeTask(0, nil).Uses(usesQuery{{Component: pkg + "." + name, Write: true}})
	}
	conflict := func(what string, a, b Task, want bool) {
		t.Helper()
		if got := a.barriers.conflictsWith(b.barriers); got != want {
			t.Errorf("%s: conflict %v, want %v", what, got, want)
		}
	}
	conflict("two readers", reader("Pos", "Vel"), reader("Vel"), false)
	conflict("reader and writer", reader("Pos", "Vel"), writer("Vel"), true)
	conflict("two writers", writer("Vel"), writer("Vel"), true)
	conflict("writers of different components", writer("Pos"), writer("Vel"), false)

	with := func(name string, write bool) Task {
		return MakeTask(0, nil).Uses(usesQuery{
			{Component: pkg + "." + name, Write: write},
			{Component: pkg + ".Place", Write: write, Part: true},
		})
	}
	conflict("a component and its written part", with("Goal", true), reader("Place"), true)
	conflict("a written component and what embeds it", writer("Place"), with("Goal", false), true)
	conflict("readers of a component and its part", with("Goal", false), reader("Place"), false)
	conflict("two components with the same part", with("Goal", true), with("Dest", true), false)

	// The package comes later: the ids stay, and its wall covers them.
	early := writer("Pos")
	pos := &TypeId{Name: pkg + ".Pos"}
	p := RegisterPackage(pkg, nil, nil)
	RegisterComponents(p, []*TypeId{pos})
	conflict("X_Type and a query", early, MakeTask(0, nil).ReadType(pos), true)
	conflict("wall and a component with X_Type", early, MakeTask(0, nil).WallRead(p.Id), true)
	conflict("wall and a component without one", writer("Vel"), MakeTask(0, nil).WallRead(p.Id), true)
}

func TestQueryTask(t *testing.T) {
	var got []WorldT
	seq := func(w WorldT) Seq[usesQuery] {
		return func(yield func(usesQuery) bool) {
			got = append(got, w)
			_ = yield(nil) && yield(nil)
		}
	}
	rows := 0
	task := QueryTask(3, 2, seq, func(usesQuery) { rows++ })
	task.fn()
	if task.phase != 3 || rows != 2 || len(got) != 1 || got[0] != 2 {
		t.Errorf("phase %d, rows %d, worlds %v", task.phase, rows, got)
	}
}
