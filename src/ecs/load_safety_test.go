// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"errors"
	"slices"
	"testing"
)

// DF6: ids that cannot come from Save are rejected before States is sized
// by them.
func TestRestoreIDsRejectsBadIds(t *testing.T) {
	id := func(n int) Id { return MakeIdGen(n, 1, 1, 0).Allocate() }
	for _, tt := range []struct {
		name   string
		ids    []Id
		blocks []int
	}{
		{"zero", []Id{MakeIdGen(0, 1, 1, 0).Allocate()}, nil},
		{"not allocated", []Id{MakeIdGen(1, 1, 1, 0)}, nil},
		{"another type", []Id{id(1), MakeIdGen(2, 2, 1, 0).Allocate()}, nil},
		{"repeated", []Id{id(1), id(1)}, nil},
		{"descending", []Id{id(2), id(1)}, nil},
		{"a hole", []Id{id(1), id(3)}, nil},
		{"huge", []Id{MakeIdGen(1<<36, 1, 1, 0).Allocate()}, nil},
		{"block not consecutive", []Id{id(1), id(3)}, []int{2}},
		{"block after a hole", []Id{id(1), id(3), id(4)}, []int{2}},
		{"block of two generations", []Id{id(1), MakeIdGen(2, 1, 1, 0).SetGeneration(2).Allocate()}, []int{2}},
		{"blocks overlap", []Id{id(1), id(2), id(2)}, []int{2, 1}},
	} {
		s := MakeBaseStorage(1)
		if err := s.restoreIDs(tt.ids, tt.blocks); !errors.Is(err, ErrInvalidSave) {
			t.Errorf("%s: RestoreIDs = %v, want ErrInvalidSave", tt.name, err)
		}
		if len(s.States) != 0 {
			t.Errorf("%s: RestoreIDs reserved %d states before failing", tt.name, len(s.States))
		}
	}
}

// A save is dense (D61): the ordinary ids are 1..k, the blocks after them.
// A load restores them with generation 1, whatever generations the save
// had.
func TestRestoreIDsReissues(t *testing.T) {
	gen := func(n, g int) Id { return MakeIdGen(n, 1, 1, 0).SetGeneration(uint8(g)).Allocate() }
	s := MakeBaseStorage(1)
	ids := []Id{gen(1, 4), gen(2, 2), gen(3, 7), gen(4, 7)}
	if err := s.restoreIDs(ids, []int{2}); err != nil {
		t.Fatalf("RestoreIDs: %v", err)
	}
	for i, id := range ids {
		if id.GetId() != uint64(i+1) || id.GetGeneration() != s.packGen() || !s.IsCurrent(id) {
			t.Fatalf("id %d = %v, want #%d of generation %d, current", i, id, i+1, s.packGen())
		}
	}
	if len(s.States) != 2 || !s.IsBlock(3) || !s.IsBlock(4) || s.id_last != 4 {
		t.Fatalf("States %v, blocks %+v, id_last %d: want 2 slots and the block at 3..4", s.States, s.blocks, s.id_last)
	}
	if got := s.ForgeId().GetId(); got != 5 {
		t.Fatalf("ForgeId = #%d, want #5", got)
	}
}

// The references in loaded data follow the reissued ids: a reference to a
// saved entity names it, one to a number or a generation that is not saved
// is InvalidId, and the Stored flag is kept.
func TestPrepareRestoreRemapsReferences(t *testing.T) {
	gen := func(n, g int) Id { return MakeIdGenWorld(n, 3, 1, uint8(g), 0).Allocate() }
	s := MakeBaseStorageWorld(3, 1)
	ids := []Id{gen(1, 2), gen(2, 5)}
	remap := (*IdRemap)(nil).OrLocal()
	if _, err := s.PrepareRestore(slices.Clone(ids), nil, remap); err != nil {
		t.Fatalf("PrepareRestore: %v", err)
	}
	for _, tt := range []struct {
		ref, want Id
	}{
		{gen(1, 2), gen(1, int(s.packGen())).Restore()},
		{gen(2, 5).Store(), gen(2, int(s.packGen())).Restore().Store()},
		{gen(1, 1), InvalidId},
		{gen(3, 2), InvalidId},
		{MakeIdGenWorld(4, 2, 1, 2, 0).Allocate(), MakeIdGenWorld(4, 2, 1, 2, 0).Allocate()}, // another storage
		{InvalidId, InvalidId},
	} {
		if got := remap.Id(tt.ref); got != tt.want {
			t.Errorf("Id(%v) = %v, want %v", tt.ref, got, tt.want)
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
	if _, err := s.PrepareRestore(bad, nil, nil); !errors.Is(err, ErrInvalidSave) {
		t.Fatalf("PrepareRestore of a repeated id = %v, want ErrInvalidSave", err)
	}
	if !s.IsCurrent(old) || s.EntitiesCount() != 1 {
		t.Fatal("a failed PrepareRestore changed the storage")
	}

	ids := []Id{MakeIdGen(1, 9, 2, 0).Allocate(), MakeIdGen(2, 9, 2, 0).Allocate()}
	r, err := s.PrepareRestore(ids, nil, nil)
	if err != nil {
		t.Fatalf("PrepareRestore: %v", err)
	}
	if !s.IsCurrent(old) || s.EntitiesCount() != 1 {
		t.Fatal("PrepareRestore changed the storage before CommitRestore")
	}
	s.CommitRestore(r)
	if s.EntitiesCount() != 2 {
		t.Fatalf("after CommitRestore: %d entities, want 2", s.EntitiesCount())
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
