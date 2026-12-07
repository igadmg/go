// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// Block pages (D63).
//
// The components of a block live apart from those of the ordinary
// entities: every live block has a page of its own in every column, one
// contiguous slice of its length. The ordinary entities take the pages of
// the column's deque by their state slot (StateIndex), which skips the
// numbers of blocks, so a block leaves no hole there and the pack moves
// ordinary components only. A free window (a freed block) has no page.
//
// The page number of a live block is the same in every column of the
// storage: BaseStorage hands it out (allocPage) and takes it back when the
// block is freed (releasePage), and generated code frees the column page
// with the same Loc.

// Loc is where the components of one entity are in every column of its
// storage: for an ordinary entity (Page 0) the state slot Index; for a
// member of a block the block's page Page (1-based), the member's offset
// Index in it and the block length Len.
type Loc struct {
	Page  int
	Index int
	Len   int
}

// Loc returns where the components of id are, or a Loc with Index -1 for
// a null id or a member of a free window. It is called on every entity
// access, so the common case, a storage without blocks, is small enough to
// inline: the state slot is the id number minus one (-1 for the null id,
// whose number is 0). Otherwise loc searches the blocks.
func (s *BaseStorage) Loc(id Id) Loc {
	if len(s.blocks) != 0 {
		return s.loc(id)
	}
	return Loc{Index: int(id.Value&Id_Id_Mask) - 1} // GetId, two cost units cheaper
}

// loc is Loc for a storage with blocks: one search of the blocks (locate)
// finds both a block member and the state slot of an ordinary number.
func (s *BaseStorage) loc(id Id) Loc {
	n := int(id.GetId())
	if n <= 0 {
		return Loc{Index: -1}
	}
	b, slot := s.locate(n)
	if b == nil {
		return Loc{Index: slot}
	}
	if b.page == 0 {
		return Loc{Index: -1}
	}
	return Loc{Page: b.page, Index: n - b.start, Len: b.length}
}

// allocPage returns a free page number for a new live block.
func (s *BaseStorage) allocPage() int {
	if l := len(s.freePages); l > 0 {
		p := s.freePages[l-1]
		s.freePages = s.freePages[:l-1]
		return p
	}
	s.pages++
	return s.pages
}

// releasePage takes back the page of the block b, which is freed.
func (s *BaseStorage) releasePage(b *block) {
	if b.page != 0 {
		s.freePages = append(s.freePages, b.page)
		b.page = 0
	}
}
