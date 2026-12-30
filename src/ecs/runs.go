// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// Runs is a loop over the live entities of a storage by stretches, whose
// components lie in a row in every column. It is what the generated Enum is
// made of: a page of a column is looked up once per run, not once per entity
// (D115). It yields what EntityIds yields, in the same order and under the
// same rules.
//
//	for r := s.EntityRuns(); r.Next(); {
//		n, c0, c1 := pages of the columns from r.Loc()
//		for j := range r.Take(n) {
//			if id := r.Id(j); !id.IsNull() {
//				... PageItem(c0, j), PageItem(c1, j); r.Stop() before leaving the loop
//			}
//		}
//	}
type Runs struct {
	s      *BaseStorage
	loc    Loc        // the entities left from here on; Len is their number
	first  Id         // the first id of the block the loop is in
	len    int        // the length of the run
	resets uint32     // s.resets when the loop started
	serial uint32     // s.blockSerial when the loop started
	block  int        // the index in s.blocks of the next block
	start  int        // the first number of the block the loop is in
	loop   *blockLoop // nil before the blocks

	// Of a loop over a part of the storage.
	part bool
	skip int // the members of blocks to skip
	left int // and then to walk
}

// Part is some of the entities of a storage, by position: that of an ordinary
// entity is the index of its state, and the members of the live blocks follow.
// The positions change when an entity is made or freed. The zero Part is the
// whole storage.
type Part struct{ From, To int }

// positions is the end of the last position of s.
func (s *BaseStorage) positions() int {
	n := len(s.States)
	for i := range s.blocks {
		if !s.blocks[i].free {
			n += s.blocks[i].length
		}
	}
	return n
}

// EntityRunsOf starts a loop over the runs of a part of s. Its body may not
// make or free entities of s.
func (s *BaseStorage) EntityRunsOf(part Part) Runs {
	r := s.EntityRuns()
	if part != (Part{}) {
		n := len(s.States)
		r.loc.Index = min(part.From, n)
		r.loc.Len = min(part.To, n) - r.loc.Index
		r.part = true
		r.skip = max(part.From-n, 0)
		r.left = max(part.To-n, 0) - r.skip
	}
	return r
}

// EntityRuns starts a loop over the runs of s.
func (s *BaseStorage) EntityRuns() Runs {
	if checkTasks {
		s.checkUse()
	}
	return Runs{s: s, loc: Loc{Len: len(s.States)}, resets: s.resets, serial: s.blockSerial}
}

// Loc returns where the components of the first entity of the run are. Len
// is the largest length the run can have.
func (r *Runs) Loc() Loc { return r.loc }

// Take sets the length of the run to n, the number of entities from Loc on
// whose components lie in a row in every column, and returns it. An entity
// with no component reserved, n = 0, is a run of its own.
func (r *Runs) Take(n int) int {
	r.len = max(n, 1)
	return r.len
}

// Id returns the id of the entity j of the run, or a null one if there is
// no live entity. It is asked for right before the entity is yielded: the
// body of the loop may have freed it. It is written to be inlined: its cost
// is part of that of every Enum, which has a budget (07.performance.md).
func (r *Runs) Id(j int) Id {
	j += r.loc.Index
	if r.loop != nil { // the block is whole until the loop leaves it
		return Id{Value: r.first.Value + uint64(j)}
	}
	// States is read again every time: the body may replace it by a longer
	// slice (R80).
	if s := r.s; uint(j) < uint(len(s.States)) && s.resets == r.resets {
		id := s.States[j]
		// A conditional move, not a branch: the caller tests the id anyway, and
		// with a second branch per free slot the speed of the loop depended on
		// where the linker had put it. Measure a change here at many offsets
		// of the code (07.performance.md).
		if id.Value&(Id_Allocated_Mask|Id_Stored_Mask) != Id_Allocated_Mask {
			id.Value = 0
		}
		return id
	}
	return Id{}
}

// Next goes to the next run and reports whether there is one.
func (r *Runs) Next() bool {
	r.loc.Index += r.len
	r.loc.Len -= r.len
	r.len = 0
	if r.loc.Len > 0 && (r.loop != nil || r.s.resets == r.resets) {
		return true
	}
	return r.nextBlock()
}

// nextBlock goes to the next live block that is not newer than the loop, see
// blockMembers.
func (r *Runs) nextBlock() bool {
	s := r.s
	if r.loop == nil {
		if len(s.blocks) == 0 || r.part && r.left == 0 {
			return false
		}
		r.loop = s.loops.enter()
	} else if i := r.block - 1; i >= len(s.blocks) || s.blocks[i].start != r.start {
		// Other blocks the body made or freed moved this one in the list
		// (R79).
		r.block = s.BlockIndex(r.start) + 1
	}
	for ; r.block < len(s.blocks); r.block++ {
		b := &s.blocks[r.block]
		if b.free || int32(b.serial-r.serial) > 0 { // made by the body
			continue
		}
		loc := Loc{Page: b.page, Len: b.length}
		if r.part {
			if r.left == 0 {
				break
			}
			if r.skip >= b.length {
				r.skip -= b.length
				continue
			}
			loc.Index = r.skip
			loc.Len = min(b.length-r.skip, r.left)
			r.skip = 0
			r.left -= loc.Len
		}
		r.block++
		r.start = b.start
		r.loop.start = b.start
		r.first = s.blockId(b, b.start)
		r.loc = loc
		return true
	}
	r.Stop()
	return false
}

// Stop ends a loop that is left before Next returns false. A loop whose body
// panics needs no Stop, see blockLoops.
func (r *Runs) Stop() {
	if r.loop != nil {
		r.s.loops.leave(r.loop)
		r.loop = nil
	}
}

// Page returns the components from l to the end of its page, the one of l
// first; it is empty if l is not reserved.
func (s *ComponentStorage[T]) Page(l Loc) []T {
	if l.Page == 0 {
		if s.d == nil {
			return nil
		}
		return s.d.PageFrom(l.Index)
	}
	if p := l.Page - 1; p < len(s.blocks) && uint(l.Index) < uint(len(s.blocks[p])) {
		return s.blocks[p][l.Index:]
	}
	return nil
}

// PageItem returns the component i of a page (ComponentStorage.Page), or nil
// past its end: a component that is not reserved, as in ComponentStorage.At.
func PageItem[T any](page []T, i int) *T {
	if i < len(page) {
		return &page[i]
	}
	return nil
}
