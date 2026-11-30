// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"testing"
	"time"
)

func TestBlock_Contain(t *testing.T) {
	b := block{start: 10, length: 5, shift: 0}

	assert.True(t, b.contain(10))
	assert.True(t, b.contain(11))
	assert.True(t, b.contain(14))
	assert.False(t, b.contain(9))
	assert.False(t, b.contain(15))
}

func TestBlock_End(t *testing.T) {
	b := block{start: 10, length: 5, shift: 0}

	assert.Equal(t, int(14), b.end())
}

func TestMakeBaseStorage(t *testing.T) {
	typeId := TypeT(42)
	storage := MakeBaseStorage(typeId)

	assert.Equal(t, typeId, storage.TypeId())
	assert.Equal(t, AgeT(0), storage.Age())
	assert.Empty(t, storage.States)
	assert.Empty(t, storage.blocks)
	assert.Equal(t, int(0), storage.id_last)
	assert.Empty(t, storage.id_pool)
}

func TestBaseStorage_TypeId(t *testing.T) {
	typeId := TypeT(123)
	storage := MakeBaseStorage(typeId)

	assert.Equal(t, typeId, storage.TypeId())
}

func TestBaseStorage_Age(t *testing.T) {
	storage := MakeBaseStorage(1)

	assert.Equal(t, AgeT(0), storage.Age())

	// Age increases with ForgeId
	storage.ForgeId()
	assert.Equal(t, AgeT(1), storage.Age())
}

func TestBaseStorage_ForgeId(t *testing.T) {
	storage := MakeBaseStorage(1)

	id := storage.ForgeId()

	assert.True(t, id.IsAllocated())
	assert.Equal(t, TypeT(1), id.GetType())
	assert.Equal(t, uint64(1), id.GetId())
	assert.Equal(t, AgeT(1), storage.Age())
	assert.Len(t, storage.States, 1)
	assert.Equal(t, id, storage.States[0])
}

func TestBaseStorage_ForgeId_Multiple(t *testing.T) {
	storage := MakeBaseStorage(2)

	id1 := storage.ForgeId()
	id2 := storage.ForgeId()

	assert.Equal(t, uint64(1), id1.GetId())
	assert.Equal(t, uint64(2), id2.GetId())
	assert.Equal(t, AgeT(2), storage.Age())
	assert.Len(t, storage.States, 2)
}

func TestBaseStorage_Free(t *testing.T) {
	storage := MakeBaseStorage(1)
	id := storage.ForgeId()

	assert.True(t, id.IsAllocated())

	freedId := storage.Free(id)

	assert.False(t, freedId.IsAllocated())
	assert.Len(t, storage.id_pool, 1)
	assert.Equal(t, freedId, storage.id_pool[0])
	assert.Equal(t, AgeT(2), storage.Age())
}

func TestBaseStorage_EntitiesCount(t *testing.T) {
	storage := MakeBaseStorage(1)

	assert.Equal(t, int64(0), storage.EntitiesCount())

	storage.ForgeId()
	assert.Equal(t, int64(1), storage.EntitiesCount())

	storage.ForgeId()
	assert.Equal(t, int64(2), storage.EntitiesCount())

	id := storage.ForgeId()
	storage.Free(id)
	assert.Equal(t, int64(2), storage.EntitiesCount()) // freed but still counted? Wait, let's check the logic.

	// EntitiesCount returns id_last - len(id_pool), so 3 - 1 = 2, but actually 2 allocated.
	// The comment says "wastefull index section is recomputed from dat index"
	// Perhaps it's not accurate. But according to code, it's id_last - len(id_pool)
	// After 3 ForgeId, id_last=3, after free, id_pool has 1, so 3-1=2, but only 2 allocated.
	// Actually, EntitiesCount seems to count total ids ever created minus pooled.
	// But pooled are freed, so total allocated = id_last - len(id_pool)
	// Yes, that makes sense.
}

func TestBaseStorage_EntityIds(t *testing.T) {
	storage := MakeBaseStorage(1)

	id1 := storage.ForgeId()
	id2 := storage.ForgeId()
	id3 := storage.ForgeId()

	storage.Free(id2) // id2 is freed

	ids := make([]Id, 0)
	for id := range storage.EntityIds() {
		ids = append(ids, id)
	}

	assert.Len(t, ids, 2)
	assert.Contains(t, ids, id1)
	assert.Contains(t, ids, id3)
	assert.NotContains(t, ids, id2)
}

func TestBaseStorage_PrePack_Repack(t *testing.T) {
	storage := MakeBaseStorage(1)

	id1 := storage.ForgeId() // id=1
	id2 := storage.ForgeId() // id=2
	id3 := storage.ForgeId() // id=3

	storage.Free(id2) // free id2, pool=[id2]

	storage.PrePack() // sort pool

	repacked1 := storage.Repack(id1)
	repacked3 := storage.Repack(id3)

	// Since pool has id2 (index 1), repack subtracts 1 from indices >1
	// id1 index=0, remains 0
	// id3 index=2, becomes 2-1=1
	assert.Equal(t, 0, repacked1.GetIndex())
	assert.Equal(t, 1, repacked3.GetIndex())
}

func TestBaseStorage_PopId(t *testing.T) {
	storage := MakeBaseStorage(1)

	id1 := storage.ForgeId()
	storage.Free(id1) // pool=[id1]

	popped := storage.PopId()

	assert.Equal(t, id1.GetId(), popped.GetId())
	assert.True(t, popped.IsAllocated())
	assert.Empty(t, storage.id_pool)
}

func TestBaseStorage_StateIndex(t *testing.T) {
	storage := MakeBaseStorage(1)

	index := storage.StateIndex(1)
	assert.Equal(t, 1, index)
	index = storage.StateIndex(2)
	assert.Equal(t, 2, index)
	index = storage.StateIndex(3)
	assert.Equal(t, 3, index)
	index = storage.StateIndex(21)
	assert.Equal(t, 21, index)
	index = storage.StateIndex(22)
	assert.Equal(t, 22, index)

	storage.ForgeId()
	index = storage.StateIndex(1)
	assert.Equal(t, 1, index)

	storage.ForgeBlock(20)
	index = storage.StateIndex(2)
	assert.Equal(t, -1, index)
	index = storage.StateIndex(3)
	assert.Equal(t, -1, index)
	index = storage.StateIndex(21)
	assert.Equal(t, -1, index)
	index = storage.StateIndex(22)
	assert.Equal(t, 2, index)

	index = storage.StateIndex(100)
	assert.Equal(t, 80, index)
}

func TestBaseStorage_ForgeBlock(t *testing.T) {
	storage := MakeBaseStorage(1)

	id := storage.ForgeBlock(3)

	assert.True(t, id.IsAllocated())
	assert.Equal(t, TypeT(1), id.GetType())
	assert.Equal(t, uint64(1), id.GetId())
	assert.Len(t, storage.blocks, 1)
	assert.Equal(t, int(1), storage.blocks[0].start)
	assert.Equal(t, 3, storage.blocks[0].length)
	assert.Equal(t, 0, storage.blocks[0].shift)
}

func TestBaseStorage_ForgeBlock_Multiple(t *testing.T) {
	storage := MakeBaseStorage(1)

	storage.ForgeBlock(2)        // block 1-2, shift 0
	id2 := storage.ForgeBlock(3) // block 3-5, shift 2

	assert.Equal(t, uint64(3), id2.GetId())
	assert.Len(t, storage.blocks, 2)
	assert.Equal(t, 2, storage.blocks[1].shift) // previous block length 2
}

func TestBaseStorage_IsBlock(t *testing.T) {
	storage := MakeBaseStorage(1)

	// No blocks: should return false
	assert.False(t, storage.IsBlock(0))
	assert.False(t, storage.IsBlock(1))
	assert.False(t, storage.IsBlock(100))

	// Forge a block: start=1, length=3, so ids 1,2,3 are in block
	storage.ForgeBlock(3)

	assert.True(t, storage.IsBlock(1))
	assert.True(t, storage.IsBlock(2))
	assert.True(t, storage.IsBlock(3))
	assert.False(t, storage.IsBlock(0))
	assert.False(t, storage.IsBlock(4))
	assert.False(t, storage.IsBlock(100))

	// Forge another block: start=5, length=2, so ids 5,6 are in block
	storage.ForgeBlock(2)

	assert.True(t, storage.IsBlock(4))
	assert.True(t, storage.IsBlock(5))
	assert.False(t, storage.IsBlock(6))
	assert.False(t, storage.IsBlock(7))
}

func TestBaseStorage_ReusedIdGeneration(t *testing.T) {
	storage := MakeBaseStorage(1)

	id := storage.ForgeId()
	if !storage.IsCurrent(id) {
		t.Fatal("fresh id is not current")
	}
	gen := id.GetGeneration()

	storage.Free(id)
	if storage.IsCurrent(id) {
		t.Fatal("freed id is still current")
	}

	id2 := storage.ForgeId()
	if id2.GetId() != id.GetId() {
		t.Fatalf("expected id reuse, got %d and %d", id.GetId(), id2.GetId())
	}
	if id2.GetGeneration() == gen {
		t.Fatalf("reused id kept generation %d", gen)
	}
	if storage.IsCurrent(id) {
		t.Fatal("stale id became current after reuse")
	}
	if !storage.IsCurrent(id2) {
		t.Fatal("new id is not current")
	}
}

func TestBaseStorage_DelayedFree(t *testing.T) {
	storage := MakeBaseStorage(1)
	storage.SetFreeDelay(time.Hour)

	id := storage.ForgeId()
	storage.Free(id)
	id2 := storage.ForgeId()

	if id2.GetId() == id.GetId() {
		t.Fatalf("id %d was reused before the free delay elapsed", id.GetId())
	}
	if storage.IsCurrent(id) {
		t.Fatal("freed id is current")
	}
	if got, want := storage.EntitiesCount(), int64(1); got != want {
		t.Fatalf("EntitiesCount = %d, want %d", got, want)
	}
}
