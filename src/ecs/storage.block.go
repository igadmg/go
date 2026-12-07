// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"slices"
	"time"
)

// block is a run of entities created by one Make(n) call. Its ids have no
// state slots: the block holds the allocation state and generation for all
// of them. A block is freed as a whole, through its first entity.
//
// A freed block is a window of id numbers, not memory: its component slots
// were cleared when it was freed. ForgeBlock takes a new block from the
// front of a free window at least as long (the rest stays a free window),
// and adjacent free windows are merged when one is freed (DF13). Live
// blocks are never merged: each is freed through its own first entity.
// Cutting and merging keep the sum of block lengths before every ordinary
// id, so shift and the state slots of ordinary ids do not move.
type block struct {
	start  int // virtual start index.  Ex 105
	length int // virtual length
	shift  int // total previous blocks length

	gen     uint8     // generation of every id in the block (4 bits used)
	free    bool      // freed through its first entity; ids are not current
	freedAt time.Time // when it was freed, for SetFreeDelay; the latest one for a merged window
	stale   uint16    // generations that stale ids into these numbers may have; only grows (16 set bits: wrap, as for ordinary ids)
	page    int       // the components page of a live block in every column (1-based, D63); 0 for a free window
}

func (b block) contain(i int) bool {
	return b.start <= i && i <= b.end()
}

func (b block) end() int {
	return b.start + b.length - 1
}

// blockAt returns the block that contains the 1-based id number n, or nil.
func (s *BaseStorage) blockAt(n int) *block {
	if len(s.blocks) == 0 {
		return nil
	}
	bi := s.BlockIndex(n)
	if bi >= 0 && bi < len(s.blocks) && s.blocks[bi].contain(n) {
		return &s.blocks[bi]
	}
	return nil
}

// blockId returns the current id of the member n of block b.
func (s *BaseStorage) blockId(b *block, n int) Id {
	return MakeIdGenWorld(n, s.typeId, s.world, b.gen, 0).Allocate().Restore()
}

// reuseBlock takes length entities from the front of the shortest free
// window that holds them and whose free delay has passed, and returns them
// as a live block, or returns nil. The rest of a longer window stays free.
// The block gets a generation that no stale id into the window has, so
// those ids stay stale.
func (s *BaseStorage) reuseBlock(length int) *block {
	if s.freedBlockLen < length {
		return nil
	}
	now := time.Now()
	best := -1
	for i := range s.blocks {
		b := &s.blocks[i]
		if !b.free || b.length < length {
			continue
		}
		if s.freeDelay > 0 && now.Sub(b.freedAt) < s.freeDelay {
			continue
		}
		if best < 0 || b.length < s.blocks[best].length {
			best = i
			if b.length == length {
				break
			}
		}
	}
	if best < 0 {
		return nil
	}
	if w := s.blocks[best]; w.length > length {
		rest := w
		rest.start += length
		rest.length -= length
		rest.shift += length
		s.blocks[best].length = length
		s.blocks = slices.Insert(s.blocks, best+1, rest)
	}
	b := &s.blocks[best]
	b.free = false
	b.page = s.allocPage()
	// stale is kept: ids from every earlier generation of these numbers
	// stay stale while the block is live and after it is freed again.
	b.gen = nextBlockGen(b.gen, b.stale)
	s.freedBlockLen -= length
	return b
}

// nextBlockGen returns the generation after gen that is not in stale, or
// gen+1 if every generation is (4 bits wrap, as for ordinary ids).
func nextBlockGen(gen uint8, stale uint16) uint8 {
	g := gen
	for range 16 {
		g = Id{}.SetGeneration(g + 1).GetGeneration()
		if stale&(1<<g) == 0 {
			return g
		}
	}
	return Id{}.SetGeneration(gen + 1).GetGeneration()
}

// mergeFree merges the free window at i with the free windows right before
// and after it, if their id numbers are adjacent. Live blocks are never
// merged.
func (s *BaseStorage) mergeFree(i int) {
	if i+1 < len(s.blocks) && s.adjacentFree(i, i+1) {
		s.absorb(i, i+1)
	}
	if i > 0 && s.adjacentFree(i-1, i) {
		s.absorb(i-1, i)
	}
}

func (s *BaseStorage) adjacentFree(a, b int) bool {
	x, y := &s.blocks[a], &s.blocks[b]
	return x.free && y.free && x.end()+1 == y.start
}

// absorb merges the free window at j = i+1 into the one at i.
func (s *BaseStorage) absorb(i, j int) {
	a, b := &s.blocks[i], s.blocks[j]
	a.length += b.length
	a.stale |= b.stale | 1<<b.gen
	if b.freedAt.After(a.freedAt) {
		a.freedAt = b.freedAt
	}
	s.blocks = slices.Delete(s.blocks, j, j+1)
}

// freeBlock frees the block that contains id. Only the first entity of a
// block frees it; any other member, a stale id or an already freed block
// frees nothing. It returns the number of entities freed.
func (s *BaseStorage) freeBlock(id Id) int {
	n := int(id.GetId())
	b := s.blockAt(n)
	if b == nil || b.free || n != b.start || id != s.blockId(b, n) {
		return 0
	}
	length := b.length
	b.free = true
	s.releasePage(b)
	b.stale |= 1 << b.gen // accumulate: a reset lets a 2-cycle-old id become current again
	if s.freeDelay > 0 {
		b.freedAt = time.Now()
	}
	s.freedBlockLen += length
	s.age++
	s.mergeFree(s.BlockIndex(n))
	return length
}
