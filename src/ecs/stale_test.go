// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"testing"
	"time"
)

// staleStorage is a minimal registered storage: RegisterStorage needs
// HasTypeId, Ref[T] needs IsCurrent (promoted from *BaseStorage).
type staleStorage struct {
	*BaseStorage
}

func (staleStorage) TypeName() string { return "ecs.staleTest" }

func newStaleStorage(t *testing.T, typ TypeT, world WorldT) staleStorage {
	t.Helper()
	b := MakeBaseStorageWorld(typ, world)
	s := staleStorage{&b}
	RegisterStorage(world, s)
	t.Cleanup(func() { storageByWorldType.Delete(storageKey{world: world, typ: typ}) })
	return s
}

type staleThing struct{ n int }

func TestRefIsValidChecksGeneration(t *testing.T) {
	s := newStaleStorage(t, 7001, 3)

	id := s.ForgeId()
	r := MakeRef[staleThing](id)
	assert.True(t, r.IsValid())

	s.Free(id)
	assert.False(t, r.IsValid(), "ref to a freed entity")

	reused := s.ForgeId()
	assert.Equal(t, id.GetId(), reused.GetId(), "slot is reused")
	assert.False(t, r.IsValid(), "stale ref after the slot is reused")
	assert.True(t, MakeRef[staleThing](reused).IsValid())

	// Stored is a ref flag; a stored ref to a live entity stays valid.
	stored := MakeRef[staleThing](reused)
	stored.Id = stored.Id.Store()
	assert.True(t, stored.IsValid())
}

func TestRefWithoutStorageFallsBackToAllocated(t *testing.T) {
	// No storage is registered for this (world, type): only the Allocated
	// bit can be checked.
	id := MakeIdWorld(1, 7002, 4, 0).Allocate()
	assert.True(t, MakeRef[staleThing](id).IsValid())
	assert.False(t, MakeRef[staleThing](id.Free()).IsValid())
	assert.False(t, Ref[staleThing]{}.IsValid())
}

func TestRefGetStaleIsZero(t *testing.T) {
	s := newStaleStorage(t, 7003, 3)
	id := s.ForgeId()
	s.Free(id)
	s.ForgeId()
	if got := MakeRef[staleThing](id).Get(); got != (staleThing{}) {
		t.Fatalf("Get on a stale ref = %+v, want zero", got)
	}
	called := false
	r := MakeRef[staleThing](id)
	r.With(func(staleThing) { called = true })
	assert.False(t, called, "With must not run for a stale ref")
}

func TestBlockFreeThroughFirstEntity(t *testing.T) {
	s := MakeBaseStorage(7004)
	single := s.ForgeId()
	first := s.ForgeBlock(4)
	second := first.MakeId(first.GetId() + 1)
	assert.Equal(t, int64(5), s.EntitiesCount())

	assert.Equal(t, 0, s.FreeEntity(second), "only the first member frees a block")
	assert.True(t, s.IsCurrent(second))

	assert.Equal(t, 4, s.FreeEntity(first))
	for i := range 4 {
		assert.False(t, s.IsCurrent(first.MakeId(first.GetId()+uint64(i))), "member after free")
	}
	assert.Equal(t, int64(1), s.EntitiesCount())
	assert.Equal(t, 0, s.FreeEntity(first), "double free")

	n := 0
	for id := range s.EntityIds() {
		assert.Equal(t, single, id)
		n++
	}
	assert.Equal(t, 1, n)

	// A block of the same length reuses the range with the next generation,
	// so ids of the old block stay stale.
	again := s.ForgeBlock(4)
	assert.Equal(t, first.GetId(), again.GetId())
	assert.True(t, first.GetGeneration() != again.GetGeneration())
	assert.False(t, s.IsCurrent(first))
	assert.True(t, s.IsCurrent(again))
	assert.Equal(t, int64(5), s.EntitiesCount())

	// A block of another length takes a fresh range.
	other := s.ForgeBlock(2)
	assert.True(t, other.GetId() > again.GetId()+3)

	// Free returns the freed id for the first member of a block.
	assert.False(t, s.Free(again).IsAllocated())
	assert.False(t, s.IsCurrent(again))
}

func TestBlockReuseRespectsFreeDelay(t *testing.T) {
	s := MakeBaseStorage(7005)
	s.SetFreeDelay(time.Hour)
	first := s.ForgeBlock(3)
	s.Free(first)
	next := s.ForgeBlock(3)
	assert.True(t, first.GetId() != next.GetId(), "freed block reused before its delay")
}

func TestBlockRefIsValid(t *testing.T) {
	s := newStaleStorage(t, 7006, 3)
	first := s.ForgeBlock(2)
	member := MakeRef[staleThing](first.MakeId(first.GetId() + 1))
	assert.True(t, member.IsValid())
	s.Free(first)
	assert.False(t, member.IsValid())
}

func TestDefaultFreeDelay(t *testing.T) {
	old := DefaultFreeDelay
	DefaultFreeDelay = 5 * time.Second
	defer func() { DefaultFreeDelay = old }()

	s := MakeBaseStorage(7007)
	id := s.ForgeId()
	s.Free(id)
	next := s.ForgeId()
	assert.True(t, next.GetId() != id.GetId(), "freed id reused before DefaultFreeDelay")
	assert.Equal(t, int64(1), s.EntitiesCount())
}
