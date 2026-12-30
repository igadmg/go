// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"runtime"
	"slices"
	"sync"
	"time"
	"weak"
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
	serial  uint32    // idState.blockSerial when it was made: a loop leaves out the newer ones
	freedAt time.Time // when it was freed, for SetFreeDelay; the latest one for a merged window
	stale   uint16    // generations that stale ids into these numbers may have; only grows until a pack (all of 0..13 set: wrap, as for ordinary ids)
	shape   []int     // the sizes of a block made with several (D131), or nil; never changed in place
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
		rest.shape = nil
		s.blocks[best].length = length
		s.blocks = slices.Insert(s.blocks, best+1, rest)
	}
	b := &s.blocks[best]
	b.free = false
	b.shape = nil
	s.blockSerial++
	b.serial = s.blockSerial
	b.page = s.allocPage()
	// stale is kept: ids from every earlier generation of these numbers
	// stay stale while the block is live and after it is freed again.
	b.gen = nextBlockGen(b.gen, b.stale)
	s.freedBlockLen -= length
	return b
}

// nextBlockGen returns the generation after gen that is not in stale, or
// the next one if every generation is. Like ordinary ids, blocks never get
// the pack generations (D76).
func nextBlockGen(gen uint8, stale uint16) uint8 {
	g := gen
	for range packGenA {
		g = nextGeneration(g)
		if stale&(1<<g) == 0 {
			return g
		}
	}
	return nextGeneration(gen)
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
// frees nothing. It returns the number of entities freed. It panics when a
// loop is in the block.
func (s *BaseStorage) freeBlock(id Id) int {
	n := int(id.GetId())
	b := s.blockAt(n)
	if b == nil || b.free || n != b.start || id != s.blockId(b, n) {
		return 0
	}
	s.checkNotInLoop(id)
	length := b.length
	b.free = true
	s.releasePage(b)
	b.stale |= 1 << b.gen // accumulate: a reset lets a 2-cycle-old id become current again
	if s.freeDelay > 0 {
		b.freedAt = time.Now()
	}
	s.freedBlockLen += length
	s.mergeFree(s.BlockIndex(n))
	return length
}

// blockLoops holds the running loops over the blocks of a storage
// (blockMembers), so that the block a loop is in cannot be freed (D101).
//
// A loop whose body panics never calls leave: a defer would keep the
// compiler from inlining the loop, which makes every loop over a storage up
// to 3.6 times slower. So a running loop is held weakly, only its own frame
// keeps it, and Free makes sure that the frame is still there before it
// refuses.
type blockLoops struct {
	mu      sync.Mutex // loops may start and end in several goroutines
	running []weak.Pointer[blockLoop]
	idle    []*blockLoop // used again: a loop allocates nothing
}

type blockLoop struct {
	self  weak.Pointer[blockLoop]
	start int // the first number of the block the loop is in; 0: none yet
}

func (l *blockLoops) enter() *blockLoop {
	l.mu.Lock()
	defer l.mu.Unlock()
	var p *blockLoop
	if n := len(l.idle); n > 0 {
		p = l.idle[n-1]
		l.idle[n-1] = nil // or the array keeps a loop that a panic ends
		l.idle = l.idle[:n-1]
	} else {
		p = new(blockLoop)
		p.self = weak.Make(p)
	}
	l.running = append(l.running, p.self)
	return p
}

func (l *blockLoops) leave(p *blockLoop) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p.start = 0
	l.running = slices.DeleteFunc(l.running, func(w weak.Pointer[blockLoop]) bool { return w == p.self })
	l.idle = append(l.idle, p)
}

// in returns the start of a block that a loop is in: of the one that starts
// at the number start or, for 0, of any block. It returns 0 if there is none.
func (l *blockLoops) in(start int) int {
	found := l.find(start)
	if found != 0 {
		// Rare: a mistake of the program, or a loop that a panic ended.
		// A collection tells them apart.
		runtime.GC()
		found = l.find(start)
	}
	return found
}

func (l *blockLoops) find(start int) (found int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.running = slices.DeleteFunc(l.running, func(w weak.Pointer[blockLoop]) bool {
		p := w.Value()
		if p != nil && p.start != 0 && (start == 0 || p.start == start) {
			found = p.start
		}
		return p == nil
	})
	return found
}

// checkNotInLoop panics if freeing id, a current id, would free a block that
// a loop is in. Ref.Dispose calls it before the OnDispose of the entity.
func (s *BaseStorage) checkNotInLoop(id Id) {
	if len(s.blocks) == 0 {
		return
	}
	n := int(id.GetId())
	if b := s.blockAt(n); b != nil && n == b.start && s.loops.in(n) != 0 {
		s.panicFreeInLoop(n)
	}
}

func (s *BaseStorage) panicFreeInLoop(start int) {
	panic(fmt.Sprintf("ecs: the block %v is freed inside a loop over its members: free it after the loop", s.blockId(s.blockAt(start), start)))
}
