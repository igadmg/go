// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"errors"
	"testing"
)

// DF6: a save is packed, so a number above len(ids) cannot come from Save.
// It is rejected before States is sized by it.
func TestRestoreIDsRejectsNumbersAboveCount(t *testing.T) {
	for _, tt := range []struct {
		name   string
		ids    []Id
		blocks []int
	}{
		{"huge", []Id{MakeIdGen(1<<36, 1, 1, 0).Allocate()}, nil},
		{"one above", []Id{MakeIdGen(1, 1, 1, 0).Allocate(), MakeIdGen(3, 1, 1, 0).Allocate()}, nil},
		{"block above", []Id{MakeIdGen(5, 1, 1, 0).Allocate(), MakeIdGen(6, 1, 1, 0).Allocate()}, []int{2}},
	} {
		s := MakeBaseStorage(1)
		if err := s.RestoreIDs(tt.ids, tt.blocks); !errors.Is(err, ErrInvalidSave) {
			t.Errorf("%s: RestoreIDs = %v, want ErrInvalidSave", tt.name, err)
		}
		if len(s.States) != 0 {
			t.Errorf("%s: RestoreIDs reserved %d states before failing", tt.name, len(s.States))
		}
	}
}

// DF6: PrepareRestore does not touch the storage; CommitRestore replaces
// its ids, and keeps its type, world and free delay.
func TestPrepareCommitRestore(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	old := s.ForgeId()

	bad := []Id{MakeIdGen(1, 3, 1, 0).Allocate(), MakeIdGen(1, 3, 1, 0).Allocate()}
	if _, err := s.PrepareRestore(bad, nil); !errors.Is(err, ErrInvalidSave) {
		t.Fatalf("PrepareRestore of a repeated id = %v, want ErrInvalidSave", err)
	}
	if !s.IsCurrent(old) || s.EntitiesCount() != 1 {
		t.Fatal("a failed PrepareRestore changed the storage")
	}

	ids := []Id{MakeIdGen(1, 9, 2, 0).Allocate(), MakeIdGen(2, 9, 5, 0).Allocate()}
	r, err := s.PrepareRestore(ids, nil)
	if err != nil {
		t.Fatalf("PrepareRestore: %v", err)
	}
	if !s.IsCurrent(old) || s.EntitiesCount() != 1 {
		t.Fatal("PrepareRestore changed the storage before CommitRestore")
	}
	s.CommitRestore(r)
	if s.EntitiesCount() != 2 || s.IsCurrent(old) {
		t.Fatalf("after CommitRestore: %d entities, old id current %v", s.EntitiesCount(), s.IsCurrent(old))
	}
	for _, id := range ids {
		if !s.IsCurrent(id) || id.GetType() != 3 || id.GetWorld() != 1 {
			t.Fatalf("restored id %v is not current in the storage", id)
		}
	}
	if s.freeDelay != 0 {
		t.Fatal("CommitRestore reset the free delay")
	}
}

// keyedMaps holds maps keyed by ids, with the methods the generator emits
// for it (D62): a key is rebuilt, and dropped when one of its ids dies.
type keyedMaps struct {
	ById     map[Id]int
	ByStruct map[keyed]int
}

type keyed struct{ R filterRef }

func (c *keyed) EcsRemapIds(fn func(Id) Id) { c.R.EcsRemapIds(fn) }
func (c *keyed) EcsCloneIds()               {}

func (c *keyedMaps) EcsRemapIds(fn func(Id) Id) {
	if len(c.ById) > 0 {
		m0 := make(map[Id]int, len(c.ById))
		for k0, v0 := range c.ById {
			var ok bool
			if k0, ok = RemapKey(k0, fn); !ok {
				continue
			}
			m0[k0] = v0
		}
		c.ById = m0
	}
	if len(c.ByStruct) > 0 {
		m0 := make(map[keyed]int, len(c.ByStruct))
		for k0, v0 := range c.ByStruct {
			if !RemapKeyFunc(fn, func(fn func(Id) Id) { k0.EcsRemapIds(fn) }) {
				continue
			}
			m0[k0] = v0
		}
		c.ByStruct = m0
	}
}

func (c *keyedMaps) EcsCloneIds() {
	if c.ById != nil {
		m0 := make(map[Id]int, len(c.ById))
		for k0, v0 := range c.ById {
			m0[k0] = v0
		}
		c.ById = m0
	}
	if c.ByStruct != nil {
		m0 := make(map[keyed]int, len(c.ByStruct))
		for k0, v0 := range c.ByStruct {
			m0[k0] = v0
		}
		c.ByStruct = m0
	}
}

// DF12: map keys that a save writes as InvalidId are dropped with their
// values instead of becoming one key.
func TestSaveFilterDropsDeadMapKeys(t *testing.T) {
	saved := RegisterWorld("example.test/df12.Saved")
	temp := RegisterWorld("example.test/df12.Temp")
	in := MakeIdGenWorld(1, 1, saved, 1, 0).Allocate()
	gone1 := MakeIdGenWorld(1, 1, temp, 1, 0).Allocate()
	gone2 := MakeIdGenWorld(2, 1, temp, 1, 0).Allocate()

	live := keyedMaps{
		ById:     map[Id]int{in: 1, gone1: 2, gone2: 3, InvalidId: 4},
		ByStruct: map[keyed]int{{filterRef{in}}: 1, {filterRef{gone1}}: 2},
	}
	f := &SaveFilter{saved: map[WorldT]bool{saved: true}}

	vals := []keyedMaps{live}
	FilterSaved(vals, f)
	got := vals[0]
	if len(got.ById) != 2 || got.ById[in] != 1 || got.ById[InvalidId] != 4 {
		t.Fatalf("filtered = %v, want the live key and the key that was InvalidId already", got.ById)
	}
	if len(live.ById) != 4 || len(live.ByStruct) != 2 {
		t.Fatal("FilterSaved modified the live maps")
	}
	if len(got.ByStruct) != 1 || got.ByStruct[keyed{filterRef{in}}] != 1 {
		t.Fatalf("filtered struct keys = %v", got.ByStruct)
	}
	if n := f.dropped[temp]; n != 3 {
		t.Fatalf("dropped[temp] = %d, want 3", n)
	}
}

// DF12 on load: keys of a type or world this process does not know become
// InvalidId, and are dropped the same way.
func TestIdRemapDropsDeadMapKeys(t *testing.T) {
	var a TypeId
	a.Name = "example.test/df12remap.A"
	RegisterPackage("example.test/df12remap", []*TypeId{&a}, nil)
	world := RegisterWorld("example.test/df12remap.World")
	const savedWorld WorldT = 7
	m := NewIdRemap(
		[]SaveTypeId{{Name: a.Name, Id: a.Id + 1}, {Name: "example.test/df12remap.Gone", Id: 500}},
		[]SaveWorldId{{Name: "example.test/df12remap.World", Id: savedWorld}},
	)
	known := MakeIdGenWorld(1, a.Id+1, savedWorld, 1, 0).Allocate()
	lost1 := MakeIdGenWorld(1, 500, savedWorld, 1, 0).Allocate()
	lost2 := MakeIdGenWorld(2, 500, savedWorld, 1, 0).Allocate()

	vals := []keyedMaps{{ById: map[Id]int{known: 1, lost1: 2, lost2: 3}}}
	RemapLoaded(vals, m)
	want := MakeIdGenWorld(1, a.Id, world, 1, 0).Allocate()
	if got := vals[0].ById; len(got) != 1 || got[want] != 1 {
		t.Fatalf("remapped = %v, want only %v", got, want)
	}
}
