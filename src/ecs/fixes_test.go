// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"errors"
	"testing"
	"time"
)

// ForgeId after ForgeBlock used to index States with a 0-based index while
// StateIndex expects 1-based id numbers, and panicked with index -1.
func TestForgeIdAfterBlock(t *testing.T) {
	var s BaseStorage
	a := s.ForgeId()
	s.ForgeBlock(20)
	b := s.ForgeId()
	c := s.ForgeId()
	s.ForgeId()
	s.ForgeId()

	if got, want := b.GetId(), uint64(22); got != want {
		t.Fatalf("id after block = %d, want %d", got, want)
	}
	for _, id := range []Id{a, b, c, c.Next(), c.Next().Next()} {
		if !s.IsCurrent(id) {
			t.Errorf("IsCurrent(%v) = false, want true", id)
		}
	}
	// a, b and the three ids after them: blocks have no state slots.
	if got, want := len(s.States), 5; got != want {
		t.Fatalf("len(States) = %d, want %d", got, want)
	}

	if freed := s.Free(b); freed.IsAllocated() {
		t.Fatalf("Free(%v) did not free", b)
	}
	if s.IsCurrent(b) {
		t.Fatalf("IsCurrent(%v) after Free = true", b)
	}
	if !s.IsCurrent(a) || !s.IsCurrent(c) {
		t.Fatal("Free freed a different slot")
	}

	// The freed slot is reused with the next generation.
	d := s.ForgeId()
	if d.GetId() != b.GetId() || d.GetGeneration() != b.GetGeneration()+1 {
		t.Fatalf("reused id = %v, want id %d generation %d", d, b.GetId(), b.GetGeneration()+1)
	}
}

// Free with a stale id (older generation) must not free the entity that now
// owns the slot.
func TestFreeStaleIdKeepsLiveEntity(t *testing.T) {
	var s BaseStorage
	old := s.ForgeId()
	s.Free(old)
	live := s.ForgeId()
	if live.GetId() != old.GetId() {
		t.Fatalf("slot was not reused: old %v, live %v", old, live)
	}

	if got := s.Free(old); got != old {
		t.Fatalf("Free(stale) = %v, want the stale id back unchanged", got)
	}
	if !s.IsCurrent(live) {
		t.Fatal("Free(stale) freed the live entity")
	}
	if got, want := s.EntitiesCount(), int64(1); got != want {
		t.Fatalf("EntitiesCount = %d, want %d", got, want)
	}

	// Double free is a no-op as well.
	s.Free(live)
	s.Free(live)
	if got, want := s.EntitiesCount(), int64(0); got != want {
		t.Fatalf("EntitiesCount after double free = %d, want %d", got, want)
	}
	if got, want := len(s.id_pool), 1; got != want {
		t.Fatalf("pool size after double free = %d, want %d", got, want)
	}
}

func TestRestoreIDRebindsAndRebuildsPool(t *testing.T) {
	src := MakeBaseStorageWorld(3, 1)
	a := src.ForgeId()
	b := src.ForgeId()
	c := src.ForgeId()
	src.Free(b)

	// The loading process assigned different type and world ids.
	dst := MakeBaseStorageWorld(7, 2)
	for _, id := range []Id{a, c} {
		got, err := dst.RestoreID(id)
		if err != nil {
			t.Fatalf("RestoreID(%v): %v", id, err)
		}
		if got.GetType() != 7 || got.GetWorld() != 2 {
			t.Fatalf("RestoreID(%v) = %v, want type 7 world 2", id, got)
		}
		if got.GetId() != id.GetId() || got.GetGeneration() != id.GetGeneration() {
			t.Fatalf("RestoreID(%v) = %v changed index or generation", id, got)
		}
	}
	dst.FinishRestore()

	if got, want := dst.EntitiesCount(), int64(2); got != want {
		t.Fatalf("EntitiesCount = %d, want %d", got, want)
	}
	// The gap left by b is reused first.
	if got := dst.ForgeId(); got.GetId() != b.GetId() {
		t.Fatalf("ForgeId after restore = %v, want index %d", got, b.GetId())
	}
	if got := dst.ForgeId(); got.GetId() != 4 {
		t.Fatalf("second ForgeId after restore = %v, want index 4", got)
	}
}

func TestRestoreIDRejectsBadIds(t *testing.T) {
	s := MakeBaseStorage(1)
	ok := MakeIdGen(2, 1, 1, 0).Allocate()
	tests := []struct {
		name string
		id   Id
	}{
		{"null", InvalidId},
		{"not allocated", MakeIdGen(1, 1, 1, 0)},
		{"index zero", Id{}.Allocate().SetType(1)},
		{"remote", ok.Remote(1)},
	}
	for _, tt := range tests {
		if _, err := s.RestoreID(tt.id); err != ErrInvalidSave {
			t.Errorf("%s: RestoreID(%v) error = %v, want ErrInvalidSave", tt.name, tt.id, err)
		}
	}
	if _, err := s.RestoreID(ok); err != nil {
		t.Fatalf("RestoreID(%v): %v", ok, err)
	}
	if _, err := s.RestoreID(ok); err != ErrInvalidSave {
		t.Fatalf("restoring the same id twice: error = %v, want ErrInvalidSave", err)
	}
}

type poolEnt struct{ id Id }

const poolEntType TypeT = 9

func (poolEnt) TypeId() TypeT                 { return poolEntType }
func (poolEnt) TypeName() string              { return "poolEnt" }
func (e poolEnt) Allocate() poolEnt           { return e }
func (e poolEnt) Ref() Ref[poolEnt]           { return Ref[poolEnt]{Id: e.id} }
func (poolEnt) RefFromId(id Id) Ref[poolEnt]  { return Ref[poolEnt]{Id: id} }
func (poolEnt) EcsLoad(id Id) (poolEnt, bool) { return poolEnt{id: id}, true }
func (poolEnt) EcsRelease(Id) bool            { return false }
func (poolEnt) EcsHeldBy(any) bool            { return true }

func TestTakeFromPoolMiss(t *testing.T) {
	p := MakeRefPool()
	in := MakeIdGen(1, poolEntType, 1, 0).Allocate()
	p = p.Store(in)

	if _, ok := TakeFromPool[poolEnt](&p, MakeIdGen(2, poolEntType, 1, 0).Allocate()); ok {
		t.Fatal("TakeFromPool reported a hit for an id that is not pooled")
	}
	r, ok := TakeFromPool[poolEnt](&p, in)
	if !ok || r.Id != in {
		t.Fatalf("TakeFromPool = %v, %v; want %v, true", r.Id, ok, in)
	}
}

// Package walls must cover types registered through RegisterPackage, whose
// ids are plain ordinals without package bits.
func TestPackageWallsWithRegisteredTypes(t *testing.T) {
	var a, b TypeId
	a.Name = "example.test/walls.A"
	b.Name = "example.test/other.B"
	pa := RegisterPackage("example.test/walls", []*TypeId{&a}, nil)
	pb := RegisterPackage("example.test/other", []*TypeId{&b}, nil)

	if pa.Id == 0 || pb.Id == 0 || pa.Id == pb.Id {
		t.Fatalf("package ids = %d, %d; want distinct non-zero ids", pa.Id, pb.Id)
	}
	if got := PackageOf(a.Id); got != pa.Id {
		t.Fatalf("PackageOf(%d) = %d, want %d", a.Id, got, pa.Id)
	}

	q := TaskQueue{}
	q = q.Schedule(MakeTask(0, func() {}).WallBlock(pa.Id))
	q = q.Schedule(MakeTask(0, func() {}).Read(a.Id))
	q = q.Schedule(MakeTask(0, func() {}).Read(b.Id))
	batches := 0
	for range q.BatchTasks() {
		batches++
	}
	// The reader of A must wait for the wall; the reader of B may run with it.
	if batches != 2 {
		t.Fatalf("batches = %d, want 2", batches)
	}

	if got := FindTypeIdByName(a.Name); got != a.Id {
		t.Fatalf("FindTypeIdByName(%q) = %d, want %d", a.Name, got, a.Id)
	}
}

func TestWorldAddRemoveSystemInOneFrame(t *testing.T) {
	w := MakeWorld()
	s := &worldTestSystem{}
	w.AddSystem(s)
	w.RemoveSystem(s)

	w.Update(16 * time.Millisecond)
	w.Update(16 * time.Millisecond)
	if s.updates != 0 {
		t.Fatalf("system removed in the frame it was added ran %d times", s.updates)
	}
}

func TestSchemaIgnoresQueries(t *testing.T) {
	comp := &TypeDesc{Name: "x.C", Kind: KindComponent, Version: 1}
	q1 := &TypeDesc{Name: "x.Q", Kind: KindQuery, Version: 1, Fields: []FieldDesc{{Name: "A", Type: "*C"}}}
	q2 := &TypeDesc{Name: "x.Q", Kind: KindQuery, Version: 1, Fields: []FieldDesc{{Name: "B", Type: "*C"}}}

	p1 := &Package{Path: "x"}
	p1.SetDescs([]*TypeDesc{comp, q1})
	p2 := &Package{Path: "x"}
	p2.SetDescs([]*TypeDesc{comp, q2})

	s1, s2 := schemaOf([]PackageI{p1}), schemaOf([]PackageI{p2})
	if _, ok := s1.Types["x.Q"]; ok {
		t.Fatal("query is part of the save schema")
	}
	if err := s2.Check(s1); err != nil {
		t.Fatalf("changing a query broke the save: %v", err)
	}
	if err := s2.Check(Schema{}); err == nil {
		t.Fatal("Check accepted a save without a schema format")
	}
}

// TestRestoreIDsBlocks checks the save layout of blocks: ordinary ids first,
// then the members of each live block, with SavedBlocks giving the lengths.
// RestoreIDs rebuilds the blocks, so they are freed as a whole again.
func TestRestoreIDsBlocks(t *testing.T) {
	src := MakeBaseStorageWorld(3, 1)
	src.SetFreeDelay(0)
	a := src.ForgeId()
	dead := src.ForgeBlock(2)
	blk := src.ForgeBlock(3)
	c := src.ForgeId()
	src.FreeEntity(dead)

	var ids []Id
	for id := range src.EntityIds() {
		ids = append(ids, id)
	}
	blocks := src.SavedBlocks()
	if len(blocks) != 1 || blocks[0] != 3 {
		t.Fatalf("SavedBlocks = %v, want [3]", blocks)
	}
	// Pack the way Save does: 1..n in EntityIds order.
	packed := make([]Id, len(ids))
	for i, id := range ids {
		packed[i] = id.SetId(uint64(i + 1))
	}

	dst := MakeBaseStorageWorld(7, 2)
	if err := dst.RestoreIDs(packed, blocks); err != nil {
		t.Fatalf("RestoreIDs: %v", err)
	}
	if got := dst.EntitiesCount(); got != 5 {
		t.Fatalf("EntitiesCount = %d, want 5", got)
	}
	for i, id := range packed {
		if !dst.IsCurrent(id) || id.GetType() != 7 || id.GetWorld() != 2 {
			t.Fatalf("restored id %d = %v is not current in the new storage", i, id)
		}
	}
	first := packed[2]
	if first.GetGeneration() != blk.GetGeneration() || a.GetGeneration() != packed[0].GetGeneration() || c.GetGeneration() != packed[1].GetGeneration() {
		t.Fatal("RestoreIDs changed a generation")
	}
	if n := dst.FreeEntity(packed[3]); n != 0 {
		t.Fatalf("FreeEntity of a block member freed %d", n)
	}
	if n := dst.FreeEntity(first); n != 3 {
		t.Fatalf("FreeEntity of the first block member freed %d, want 3", n)
	}
	if got := dst.EntitiesCount(); got != 2 {
		t.Fatalf("EntitiesCount after freeing the block = %d, want 2", got)
	}
}

func TestRestoreIDsRejectsBadBlocks(t *testing.T) {
	ids := func(gens ...uint8) []Id {
		out := make([]Id, len(gens))
		for i, g := range gens {
			out[i] = MakeIdGen(i+1, 1, g, 0).Allocate()
		}
		return out
	}
	tests := []struct {
		name   string
		ids    []Id
		blocks []int
	}{
		{"zero length", ids(1, 1), []int{0}},
		{"longer than ids", ids(1, 1), []int{3}},
		{"mixed generations", ids(1, 1, 2), []int{3}},
		{"gap", []Id{MakeIdGen(1, 1, 1, 0).Allocate(), MakeIdGen(3, 1, 1, 0).Allocate()}, []int{2}},
		{"ordinary id inside a block", []Id{MakeIdGen(2, 1, 1, 0).Allocate(), MakeIdGen(1, 1, 1, 0).Allocate(), MakeIdGen(2, 1, 1, 0).Allocate()}, []int{2}},
	}
	for _, tt := range tests {
		s := MakeBaseStorage(1)
		if err := s.RestoreIDs(tt.ids, tt.blocks); !errors.Is(err, ErrInvalidSave) {
			t.Errorf("%s: RestoreIDs = %v, want ErrInvalidSave", tt.name, err)
		}
	}
}

// GetFromPoolOf takes ids of the given type in order, without a TypeId
// method on T (GONE entities have none).
func TestGetFromPoolOf(t *testing.T) {
	a := MakeIdGen(1, poolEntType, 1, 0).Allocate()
	b := MakeIdGen(2, poolEntType, 1, 0).Allocate()
	p := MakeRefPool().Store(a).Store(b)
	for _, want := range []Id{a, b} {
		r, ok := GetFromPoolOf[poolEnt](&p, poolEntType)
		if !ok || r.Id != want {
			t.Fatalf("GetFromPoolOf = %v, %v; want %v, true", r.Id, ok, want)
		}
	}
	if _, ok := GetFromPoolOf[poolEnt](&p, poolEntType); ok {
		t.Fatal("GetFromPoolOf reported a hit for an empty pool")
	}
}
