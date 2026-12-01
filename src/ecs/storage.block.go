// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "time"

// block is a run of entities created by one Make(n) call. Its ids have no
// state slots: the block holds the allocation state and generation for all
// of them. A block is freed as a whole, through its first entity.
type block struct {
	start  int // virtual start index.  Ex 105
	length int // virtual length
	shift  int // total previous blocks length

	gen     uint8     // generation of every id in the block (4 bits used)
	free    bool      // freed through its first entity; ids are not current
	freedAt time.Time // when it was freed, for SetFreeDelay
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

// reuseBlock takes a freed block of exactly length entities whose free delay
// has passed, bumps its generation and returns it, or returns nil.
func (s *BaseStorage) reuseBlock(length int) *block {
	if s.freedBlockLen == 0 {
		return nil
	}
	now := time.Now()
	for i := range s.blocks {
		b := &s.blocks[i]
		if !b.free || b.length != length {
			continue
		}
		if s.freeDelay > 0 && now.Sub(b.freedAt) < s.freeDelay {
			continue
		}
		b.free = false
		b.gen = Id{}.SetGeneration(b.gen + 1).GetGeneration()
		s.freedBlockLen -= b.length
		return b
	}
	return nil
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
	b.free = true
	if s.freeDelay > 0 {
		b.freedAt = time.Now()
	}
	s.freedBlockLen += b.length
	s.age++
	return b.length
}
