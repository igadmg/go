// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "testing"

// RemapLoaded and FilterSaved allocate nothing per element, only a few
// closures per call: the method value they hand to EcsRemapIds is made once,
// not on every element.
func TestRemapLoadedAllocs(t *testing.T) {
	var a, b TypeId
	a.Name = "example.test/remapallocs.A"
	b.Name = "example.test/remapallocs.B"
	RegisterPackage("example.test/remapallocs", []*TypeId{&a, &b}, nil)
	// Worlds are few (MaxWorlds) and registered for good: reuse the ones of
	// TestIdRemap and TestFilterSaved, registering a name again is a no-op.
	const world = "example.test/remap.World"
	RegisterWorld(world)
	m := NewIdRemap(
		[]SaveTypeId{{Name: a.Name, Id: b.Id}, {Name: b.Name, Id: a.Id}},
		[]SaveWorldId{{Name: world, Id: 7}},
	)
	if m.IsIdentity() {
		t.Fatal("remap with swapped ids reports identity")
	}
	vals := make([]remapRef, 1000)
	for i := range vals {
		vals[i].Id = MakeIdGenWorld(i+1, b.Id, 7, 1, 0).Allocate()
	}
	n := testing.AllocsPerRun(10, func() { RemapLoaded(vals, m) })
	if n > 1 {
		t.Errorf("RemapLoaded of %d values: %v allocations, want at most 1", len(vals), n)
	}
}

func TestFilterSavedAllocs(t *testing.T) {
	saved := RegisterWorld("example.test/savefilter.Saved")
	temp := RegisterWorld("example.test/savefilter.Temp")
	src := make([]filterRef, 1000)
	for i := range src {
		src[i].Id = MakeIdGenWorld(i+1, 1, temp, 1, 0).Allocate()
	}
	vals := make([]filterRef, len(src))
	f := &SaveFilter{saved: map[WorldT]bool{saved: true}}
	FilterSaved(append(vals[:0], src...), f) // the dropped counter's map
	n := testing.AllocsPerRun(10, func() {
		copy(vals, src)
		FilterSaved(vals, f)
	})
	if n > 4 {
		t.Errorf("FilterSaved of %d values: %v allocations, want at most 4", len(vals), n)
	}
	if vals[0].Id != InvalidId {
		t.Errorf("ref into the unsaved world = %v, want InvalidId", vals[0].Id)
	}
}
