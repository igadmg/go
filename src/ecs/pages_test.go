// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "testing"

// A block has a page of its own in a column; the ordinary entities take
// the deque by state slot, without holes for the block (D63). A pack moves
// the ordinary components only.
func TestBlockPagesAndPack(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	var col ComponentStorage[int]
	make1 := func(v int) Id {
		id := s.ForgeId()
		l := s.Loc(id)
		col.ReserveAt(l)
		*col.At(l) = v
		return id
	}
	a := make1(1)
	b := make1(2)
	blk := s.ForgeBlock(3)
	bl := s.Loc(blk)
	if bl.Page != 1 || bl.Index != 0 || bl.Len != 3 {
		t.Fatalf("Loc(block) = %+v, want page 1, index 0, len 3", bl)
	}
	col.NewBlock(bl)
	for k := range 3 {
		*col.At(s.Loc(blk.MakeId(blk.GetId() + uint64(k)))) = 10 + k
	}
	c := make1(3)
	if l := s.Loc(c); l.Page != 0 || l.Index != 2 {
		t.Fatalf("Loc(c) = %+v, want ordinary slot 2 (the block takes no slot)", l)
	}
	if col.Len() != 3 {
		t.Fatalf("ordinary slots = %d, want 3", col.Len())
	}

	col.FreeAt(s.Loc(a))
	s.FreeEntity(a)
	p := s.planPack()
	CompactColumn(&col, p.perm)
	s.commitPack(p)
	s.pack = nil

	var ords []int
	for id := range s.EntityIds() {
		if l := s.Loc(id); l.Page == 0 {
			ords = append(ords, *col.At(l))
		}
	}
	if len(ords) != 2 || ords[0] != 2 || ords[1] != 3 || col.Len() != 2 {
		t.Fatalf("ordinary components after pack = %v (%d slots), want [2 3] in 2 slots", ords, col.Len())
	}
	_ = b
	for k := range 3 {
		l := s.Loc(blk.MakeId(blk.GetId() + uint64(k)))
		if l.Page != 1 || *col.At(l) != 10+k {
			t.Fatalf("block member %d after pack: %+v = %v, want page 1 and %d", k, l, col.At(l), 10+k)
		}
	}

	// A freed block gives its page back; the next block takes it, zero.
	first := s.blockId(s.blockAt(int(blk.GetId())), int(blk.GetId()))
	l := s.Loc(first)
	if s.FreeEntity(first) != 3 {
		t.Fatal("the block was not freed")
	}
	col.FreeAt(l)
	if col.At(l) != nil {
		t.Fatal("the page of a freed block is kept")
	}
	nb := s.ForgeBlock(2)
	nl := s.Loc(nb)
	col.NewBlock(nl)
	if nl.Page != 1 || *col.At(nl) != 0 {
		t.Fatalf("new block: %+v, want page 1 reused with zero components", nl)
	}
	n := 0
	for range col.All() {
		n++
	}
	if n != 4 {
		t.Fatalf("All yields %d components, want 2 ordinary and 2 of the block", n)
	}
}
