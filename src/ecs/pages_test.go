// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"testing"

	"gamemath/vector2"
)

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
	if col.Slots() != 3 {
		t.Fatalf("ordinary slots = %d, want 3", col.Slots())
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
	if len(ords) != 2 || ords[0] != 2 || ords[1] != 3 || col.Slots() != 2 {
		t.Fatalf("ordinary components after pack = %v (%d slots), want [2 3] in 2 slots", ords, col.Slots())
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

// Loc finds a block member and the state slot of an ordinary number with
// one search; it agrees with blockAt and StateIndex for every number.
func TestLocOneSearch(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	// The layout is recorded from what Forge* return, not read back from
	// the storage: the expectations do not share Loc's search (R40).
	type span struct{ start, n int }
	var blocks []span
	for i := range 40 {
		switch i % 5 {
		case 1, 3:
			size := 1 + i%4
			blocks = append(blocks, span{int(s.ForgeBlock(size).GetId()), size})
		default:
			s.ForgeId()
		}
	}
	window := blocks[2]
	s.FreeEntity(MakeIdGenWorld(window.start, s.typeId, s.world, 1, 0).Allocate()) // a free window

	blockOf := func(n int) (span, bool) {
		for _, b := range blocks {
			if n >= b.start && n < b.start+b.n {
				return b, true
			}
		}
		return span{}, false
	}
	pages := map[int]int{} // page -> block start: one page per live block
	for n := 1; n <= s.id_last; n++ {
		id := MakeIdGenWorld(n, s.typeId, s.world, 1, 0).Allocate()
		got := s.Loc(id)
		b, inBlock := blockOf(n)
		switch {
		case !inBlock:
			// An ordinary number's slot: the ordinary numbers below it.
			below := n - 1
			for _, b := range blocks {
				below -= max(0, min(b.start+b.n, n)-b.start)
			}
			if want := (Loc{Index: below}); got != want {
				t.Fatalf("Loc(%d), ordinary = %+v, want %+v", n, got, want)
			}
		case b == window:
			if want := (Loc{Index: -1}); got != want {
				t.Fatalf("Loc(%d), free window = %+v, want %+v", n, got, want)
			}
		default:
			if got.Page <= 0 || got.Index != n-b.start || got.Len != b.n {
				t.Fatalf("Loc(%d), block at %d of %d = %+v", n, b.start, b.n, got)
			}
			if start, ok := pages[got.Page]; ok && start != b.start {
				t.Fatalf("Loc(%d): page %d is shared by the blocks at %d and %d", n, got.Page, start, b.start)
			}
			pages[got.Page] = b.start
		}
	}
	if len(pages) != len(blocks)-1 {
		t.Fatalf("%d pages for %d live blocks", len(pages), len(blocks)-1)
	}
}

// A freed block page is zeroed and its memory goes to the next block with
// that page number; ReadGrid reads a grid from the page.
func TestBlockPageReuseAndReadGrid(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	var col ComponentStorage[int]
	blk := s.ForgeBlock(6)
	l := s.Loc(blk)
	col.NewBlock(l)
	for i := range col.Block(l) {
		col.Block(l)[i] = i + 1
	}

	g := Grid[poolEnt]{Size: vector2.Make(2, 2), Start: Ref[poolEnt]{Id: blk.MakeId(blk.GetId() + 1)}}
	if got := ReadGrid(g, &s, &col); len(got) != 4 || got[0] != 2 || got[3] != 5 {
		t.Fatalf("ReadGrid = %v, want [2 3 4 5]", got)
	}
	if got := ReadGrid(Grid[poolEnt]{Size: vector2.Make(3, 3), Start: Ref[poolEnt]{Id: blk}}, &s, &col); got != nil {
		t.Fatalf("ReadGrid past the block = %v, want nil", got)
	}

	held := &col.Block(l)[0]
	s.FreeEntity(blk)
	col.FreeAt(l)
	if *held != 0 || col.Block(l) != nil {
		t.Fatalf("freed page: held = %d, Block = %v; want zero and no page", *held, col.Block(l))
	}
	nb := s.ForgeBlock(4)
	nl := s.Loc(nb)
	col.NewBlock(nl)
	page := col.Block(nl)
	if nl.Page != l.Page || &page[0] != held {
		t.Fatal("the next block did not reuse the page memory")
	}
	for _, v := range page {
		if v != 0 {
			t.Fatalf("reused page = %v, want zero", page)
		}
	}
}

// R26: a grid of a freed block reads nothing, even when a new block took
// its numbers and its page; a page larger than maxKeptPage is let go on
// free, a small one is kept for the next block of its number.
func TestStaleGridAndBigPage(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	var col ComponentStorage[int]
	blk := s.ForgeBlock(4)
	l := s.Loc(blk)
	col.NewBlock(l)
	g := Grid[poolEnt]{Size: vector2.Make(2, 2), Start: Ref[poolEnt]{Id: blk}}
	s.FreeEntity(blk)
	col.FreeAt(l)

	nb := s.ForgeBlock(4)
	if nb.GetId() != blk.GetId() {
		t.Fatalf("the new block got #%d, want the freed #%d", nb.GetId(), blk.GetId())
	}
	nl := s.Loc(nb)
	col.NewBlock(nl)
	for i := range col.Block(nl) {
		col.Block(nl)[i] = 9
	}
	if got := ReadGrid(g, &s, &col); got != nil {
		t.Fatalf("ReadGrid of the freed block = %v, want nil", got)
	}
	if got := ReadGrid(Grid[poolEnt]{Size: vector2.Make(2, 2), Start: Ref[poolEnt]{Id: nb}}, &s, &col); len(got) != 4 || got[0] != 9 {
		t.Fatalf("ReadGrid of the new block = %v, want four 9s", got)
	}

	big := s.ForgeBlock(maxKeptPage + 1)
	bl := s.Loc(big)
	col.NewBlock(bl)
	s.FreeEntity(big)
	col.FreeAt(bl)
	if p := col.blocks[bl.Page-1]; p != nil {
		t.Fatalf("a freed page of %d components is kept (cap %d), want it let go", maxKeptPage+1, cap(p))
	}
	s.FreeEntity(nb)
	col.FreeAt(nl)
	if p := col.blocks[nl.Page-1]; p == nil || cap(p) < 4 {
		t.Fatalf("a freed small page is let go, want it kept")
	}
}
