// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "testing"

// DF13: a free window longer than the new block is cut: the block takes its
// front, the rest stays free and is taken by the next block.
func TestForgeBlockCutsFreeWindow(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	big := s.ForgeBlock(10)
	stale := big.Next().Next().Next().Next() // member 5
	if n := s.FreeEntity(big); n != 10 {
		t.Fatalf("FreeEntity(block) = %d, want 10", n)
	}
	last := s.id_last

	a := s.ForgeBlock(4)
	b := s.ForgeBlock(6)
	if s.id_last != last {
		t.Fatalf("id_last %d -> %d: the free window was not reused", last, s.id_last)
	}
	if a.GetId() != big.GetId() || b.GetId() != big.GetId()+4 {
		t.Fatalf("blocks at %d and %d, want %d and %d", a.GetId(), b.GetId(), big.GetId(), big.GetId()+4)
	}
	if s.IsCurrent(stale) || s.IsCurrent(big) {
		t.Fatal("an id of the freed block is current again")
	}
	for id, n := a, 0; n < 4; id, n = id.Next(), n+1 {
		if !s.IsCurrent(id) {
			t.Fatalf("member %d of the first new block is not current", n)
		}
	}
	if got := s.EntitiesCount(); got != 10 {
		t.Fatalf("EntitiesCount = %d, want 10", got)
	}
	// The blocks are freed separately, through their own first ids.
	if n := s.FreeEntity(b); n != 6 {
		t.Fatalf("FreeEntity(second block) = %d, want 6", n)
	}
	if !s.IsCurrent(a) {
		t.Fatal("freeing the second block freed the first")
	}
}

// DF13: adjacent free windows are merged, so a longer block fits where two
// shorter ones were freed; the new generation is new to both.
func TestFreeBlocksMerge(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	a := s.ForgeBlock(3)
	b := s.ForgeBlock(3)
	s.FreeEntity(b)
	// b's window now has generation 2, a's still 1.
	again := s.ForgeBlock(3)
	s.FreeEntity(again)
	s.FreeEntity(a)
	if len(s.blocks) != 1 || s.blocks[0].length != 6 || !s.blocks[0].free {
		t.Fatalf("blocks = %+v, want one free window of 6", s.blocks)
	}
	last := s.id_last
	c := s.ForgeBlock(5)
	if s.id_last != last || c.GetId() != a.GetId() {
		t.Fatalf("ForgeBlock(5) = %v, id_last %d -> %d: the merged window was not reused", c, last, s.id_last)
	}
	for _, old := range []Id{a, b, again} {
		if c.GetGeneration() == old.GetGeneration() {
			t.Fatalf("new block generation %d equals a stale one (%v)", c.GetGeneration(), old)
		}
	}
	for _, old := range []Id{a, a.Next(), b, again.Next()} {
		if s.IsCurrent(old) {
			t.Fatalf("stale id %v is current", old)
		}
	}
}

// DF13: live blocks are never merged, and free windows are merged only when
// their numbers are adjacent: an ordinary id between them keeps them apart.
func TestFreeBlocksDoNotMergeAcross(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	a := s.ForgeBlock(3)
	b := s.ForgeBlock(3)
	s.FreeEntity(a)
	last := s.id_last
	if s.ForgeBlock(5); s.id_last == last {
		t.Fatal("a block of 5 was placed over a free window of 3 and a live block")
	}
	if n := s.FreeEntity(b); n != 3 {
		t.Fatalf("FreeEntity(live block) = %d, want 3", n)
	}

	s2 := MakeBaseStorageWorld(3, 1)
	s2.SetFreeDelay(0)
	x := s2.ForgeBlock(3)
	plain := s2.ForgeId()
	y := s2.ForgeBlock(3)
	s2.FreeEntity(x)
	s2.FreeEntity(y)
	frees := 0
	for _, bl := range s2.blocks {
		if bl.free {
			frees++
		}
	}
	if frees != 2 {
		t.Fatalf("blocks = %+v, want two free windows around the ordinary id", s2.blocks)
	}
	if !s2.IsCurrent(plain) {
		t.Fatal("the ordinary id between the windows is not current")
	}
}

// DF13: making and freeing blocks of changing sizes does not grow the id
// space without bound.
func TestBlockChurnBounded(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	for i := range 1000 {
		id := s.ForgeBlock(i%7 + 1)
		if n := s.FreeEntity(id); n != i%7+1 {
			t.Fatalf("iteration %d: FreeEntity = %d", i, n)
		}
	}
	if s.id_last > 28 {
		t.Fatalf("id_last = %d after 1000 blocks of 1..7, want the windows reused", s.id_last)
	}
	if got := s.EntitiesCount(); got != 0 {
		t.Fatalf("EntitiesCount = %d, want 0", got)
	}
}

// A storage with cut windows saves and restores its live blocks.
func TestCutBlocksSaveRestore(t *testing.T) {
	src := MakeBaseStorageWorld(3, 1)
	src.SetFreeDelay(0)
	src.FreeEntity(src.ForgeBlock(8))
	plain := src.ForgeId()
	src.ForgeBlock(3)
	src.ForgeBlock(2)

	var ids []Id
	for id := range src.EntityIds() {
		ids = append(ids, id)
	}
	packed := make([]Id, len(ids))
	for i, id := range ids {
		packed[i] = id.SetId(uint64(i + 1))
	}
	dst := MakeBaseStorageWorld(3, 1)
	if err := dst.RestoreIDs(packed, src.SavedBlocks()); err != nil {
		t.Fatalf("RestoreIDs: %v", err)
	}
	if got := dst.EntitiesCount(); got != 6 || plain.GetId() == 0 {
		t.Fatalf("EntitiesCount = %d, want 6", got)
	}
}

// The stale mask of a window only grows: reusing a window kept it and
// freeing it again overwrote it, so an id two block cycles old became
// current again (instead of after 16 generations).
func TestBlockStaleMaskAccumulates(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	a := s.ForgeBlock(4)
	b := s.ForgeBlock(4)
	for range 2 { // b to generation 3
		s.FreeEntity(b)
		b = s.ForgeBlock(4)
	}
	refB := b
	s.FreeEntity(b)
	s.FreeEntity(a)
	// Generations 1-3 are stale in the merged window; the other 13 are
	// free. Only then does the 4-bit generation wrap, as for ordinary ids.
	var seen []Id
	for range 13 {
		c := s.ForgeBlock(8)
		seen = append(seen, c)
		if s.IsCurrent(refB) || s.IsCurrent(a) {
			t.Fatalf("after %d reuses a stale id is current again (block %v)", len(seen), c)
		}
		s.FreeEntity(c)
	}
}

// FreeAll keeps numbers and generations: no id issued before it is current
// for the entities made after it.
func TestFreeAllKeepsIdsStale(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	var old []Id
	for range 5 {
		old = append(old, s.ForgeId())
	}
	blk := s.ForgeBlock(4)
	old = append(old, blk, blk.Next())
	age := s.Age()
	s.FreeAll()
	if s.Age() == age {
		t.Fatal("FreeAll did not change Age")
	}
	if n := s.EntitiesCount(); n != 0 {
		t.Fatalf("EntitiesCount after FreeAll = %d, want 0", n)
	}
	for _, id := range old {
		if s.IsCurrent(id) {
			t.Fatalf("id %v is current after FreeAll", id)
		}
	}
	for range 5 {
		s.ForgeId()
	}
	s.ForgeBlock(4)
	for _, id := range old {
		if s.IsCurrent(id) {
			t.Fatalf("old id %v is current for a new entity", id)
		}
	}
}
