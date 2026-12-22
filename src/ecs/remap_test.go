// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "testing"

type remapRef struct {
	Id    Id
	store *int
}

// The methods below are what the generator emits for these types (D62).
func (c *remapRef) EcsRemapIds(fn func(Id) Id) { c.Id = fn(c.Id) }
func (c *remapRef) EcsCloneIds()               {}

type remapComp struct {
	Target  remapRef
	Targets []remapRef
	ByName  map[string]Id
	Ptr     *remapRef
	Arr     [2]Id
	Plain   int
}

func (c *remapComp) EcsRemapIds(fn func(Id) Id) {
	c.Target.EcsRemapIds(fn)
	for i0 := range c.Targets {
		c.Targets[i0].EcsRemapIds(fn)
	}
	for k0, v0 := range c.ByName {
		v0 = fn(v0)
		c.ByName[k0] = v0
	}
	if c.Ptr != nil {
		c.Ptr.EcsRemapIds(fn)
	}
	for i0 := range c.Arr {
		c.Arr[i0] = fn(c.Arr[i0])
	}
}

func (c *remapComp) EcsCloneIds() {
	c.Targets = CloneSlice(c.Targets)
	if c.ByName != nil {
		m0 := make(map[string]Id, len(c.ByName))
		for k0, v0 := range c.ByName {
			m0[k0] = v0
		}
		c.ByName = m0
	}
	if c.Ptr != nil {
		p0 := *c.Ptr
		c.Ptr = &p0
	}
}

func TestIdRemap(t *testing.T) {
	var mover, enemy TypeId
	mover.Name = "example.test/remap.Mover"
	enemy.Name = "example.test/remap.Enemy"
	RegisterPackage("example.test/remap", []*TypeId{&mover, &enemy}, nil)
	world := RegisterWorld("example.test/remap.World")

	// The process that wrote the save registered the types in the other
	// order and the world under another id.
	const savedWorld WorldT = 5
	savedMover, savedEnemy := enemy.Id, mover.Id
	m := NewIdRemap(
		[]SaveTypeId{
			{Name: mover.Name, Id: savedMover},
			{Name: enemy.Name, Id: savedEnemy},
			{Name: "example.test/remap.Gone", Id: 999},
		},
		[]SaveWorldId{{Name: "example.test/remap.World", Id: savedWorld}},
	)
	if m.IsIdentity() {
		t.Fatal("remap with swapped ids reports identity")
	}

	saved := func(typ TypeT, index int) Id {
		return MakeIdGenWorld(index, typ, savedWorld, 3, 0).Allocate()
	}
	want := func(typ TypeT, index int) Id {
		return MakeIdGenWorld(index, typ, world, 3, 0).Allocate()
	}

	if got := m.Id(saved(savedEnemy, 4)); got != want(enemy.Id, 4) {
		t.Fatalf("Id(enemy) = %v, want %v", got, want(enemy.Id, 4))
	}
	if got := m.Id(saved(999, 1)); got != InvalidId {
		t.Fatalf("id of a removed type = %v, want InvalidId", got)
	}
	if got := m.Id(MakeIdGenWorld(1, savedMover, 9, 1, 0)); got != InvalidId {
		t.Fatalf("id of an unknown world = %v, want InvalidId", got)
	}
	if got := m.Id(InvalidId); got != InvalidId {
		t.Fatalf("Id(null) = %v", got)
	}

	store := 1
	c := remapComp{
		Target:  remapRef{Id: saved(savedEnemy, 1), store: &store},
		Targets: []remapRef{{Id: saved(savedMover, 2)}, {Id: saved(savedEnemy, 3)}},
		ByName:  map[string]Id{"a": saved(savedMover, 5)},
		Ptr:     &remapRef{Id: saved(savedEnemy, 6)},
		Arr:     [2]Id{saved(savedMover, 7), {}},
		Plain:   42,
	}
	vals := []remapComp{c}
	RemapLoaded(vals, m)
	got := vals[0]

	checks := []struct {
		name      string
		got, want Id
	}{
		{"Target", got.Target.Id, want(enemy.Id, 1)},
		{"Targets[0]", got.Targets[0].Id, want(mover.Id, 2)},
		{"Targets[1]", got.Targets[1].Id, want(enemy.Id, 3)},
		{"ByName", got.ByName["a"], want(mover.Id, 5)},
		{"Ptr", got.Ptr.Id, want(enemy.Id, 6)},
		{"Arr[0]", got.Arr[0], want(mover.Id, 7)},
		{"Arr[1]", got.Arr[1], InvalidId},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if got.Plain != 42 || got.Target.store != &store {
		t.Error("RemapLoaded changed fields that hold no ids")
	}
}

func TestIdRemapIdentity(t *testing.T) {
	var a TypeId
	a.Name = "example.test/remapid.A"
	RegisterPackage("example.test/remapid", []*TypeId{&a}, nil)
	w := RegisterWorld("example.test/remapid.W")

	m := NewIdRemap(SavedTypeIds(), SavedWorldIds())
	id := MakeIdGenWorld(1, a.Id, w, 1, 0).Allocate()
	if got := m.Id(id); got != id {
		t.Fatalf("identity Id(%v) = %v", id, got)
	}

	var nilRemap *IdRemap
	if !nilRemap.IsIdentity() || !nilRemap.OrLocal().IsIdentity() {
		t.Fatal("a mapping without tables is not the identity")
	}
	vals := []Id{id}
	RemapLoaded(vals, nilRemap)
	if vals[0] != id {
		t.Fatal("nil remap changed an id")
	}
}

// An id of a type or world that the tables of the save do not name comes
// from no Save. It became InvalidId only if some other id moved: with every
// id in its place it was let through and named whatever has its numbers in
// this process (R91).
func TestIdRemapUnknownIdInUnmovedTables(t *testing.T) {
	var a, b TypeId
	a.Name, b.Name = "example.test/remapunknown.A", "example.test/remapunknown.B"
	RegisterPackage("example.test/remapunknown", []*TypeId{&a, &b}, nil)
	w := RegisterWorld("example.test/remap.World")
	m := NewIdRemap([]SaveTypeId{{Name: a.Name, Id: a.Id}}, []SaveWorldId{{Name: "example.test/remap.World", Id: w}})

	known := MakeIdGenWorld(1, a.Id, w, 1, 0).Allocate()
	if got := m.Id(known); got != known {
		t.Errorf("Id(%v) = %v, want it unchanged", known, got)
	}
	vals := []Id{
		MakeIdGenWorld(1, b.Id, w, 1, 0).Allocate(),
		MakeIdGenWorld(1, a.Id, w+1, 1, 0).Allocate(),
	}
	for _, id := range vals {
		if got := m.Id(id); got != InvalidId {
			t.Errorf("Id(%v) = %v, want InvalidId", id, got)
		}
	}
}
