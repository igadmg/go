// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"math"
	"slices"
)

// The shape of a block (D131).
//
// A block made with several sizes, Make(w, h), remembers them, so that the
// place of a member in the block is a cell of a grid: the first size varies
// fastest. The storage of an entity with a computed field, one declared by
// value, gives the cell to the fill_ method of the field whenever it hands
// out the entity. Nothing about the cell is stored per entity.

// ForgeBlockShape allocates a block of shape[0]*shape[1]*... entities that
// have cells and returns the first id. Like ForgeBlock, it panics, leaving the
// storage as it was, for a size that is not positive and for a block whose ids
// would not fit in the Id field.
func (s *BaseStorage) ForgeBlockShape(shape ...int) Id {
	length := 1
	for _, n := range shape {
		if n <= 0 {
			panic(fmt.Sprintf("ecs: ForgeBlockShape: block of %v, want positive sizes", shape))
		}
		if int64(length) > min(maxIdNumber, math.MaxInt)/int64(n) { // an int may have 32 bits
			panic(fmt.Sprintf("ecs: ForgeBlockShape: a block of %v overflows the %d-bit id", shape, Id_Id_Bits))
		}
		length *= n
	}
	id := s.ForgeBlock(length)
	if len(shape) > 1 { // the only size of a row is its length
		s.blockAt(int(id.GetId())).shape = slices.Clone(shape)
	}
	return id
}

// BlockShape returns the sizes of the block that id is a member of: its length
// if it was made with one size, and nil if id is in no live block.
func (s *BaseStorage) BlockShape(id Id) []int {
	b := s.blockAt(int(id.GetId()))
	if b == nil || b.free {
		return nil
	}
	if b.shape == nil {
		return []int{b.length}
	}
	return slices.Clone(b.shape)
}

// SetBlockShape gives the block that id is a member of the sizes shape. It is
// for the blocks of a save written before their entity had a computed field:
// such a save knows only their lengths. It panics if id is in no live block or
// shape is not one of a block of that length.
func (s *BaseStorage) SetBlockShape(id Id, shape ...int) {
	b := s.blockAt(int(id.GetId()))
	if b == nil || b.free {
		panic(fmt.Sprintf("ecs: SetBlockShape: %v is not in a live block", id))
	}
	if !shapeFits(b.length, shape) {
		panic(fmt.Sprintf("ecs: SetBlockShape: a block of %d entities cannot be %v", b.length, shape))
	}
	b.shape = nil
	if len(shape) > 1 {
		b.shape = slices.Clone(shape)
	}
}

// shapeFits reports whether shape is one of a block of length entities.
func shapeFits(length int, shape []int) bool {
	if len(shape) == 0 {
		return false
	}
	for _, n := range shape {
		if n <= 0 || length%n != 0 {
			return false
		}
		length /= n
	}
	return length == 1
}

// hasCells reports whether the members of b have cells of dims dimensions.
// Every block is a row.
func (b *block) hasCells(dims int) bool {
	return dims == 1 || len(b.shape) == dims
}

// BlockLoc is Loc for an entity with a cell of dims dimensions, by the same
// one search of the blocks, and the shape of its block: nil if dims is 1. The
// shape is not to be changed. It panics if id has no such cell.
func (s *BaseStorage) BlockLoc(id Id, dims int) (Loc, []int) {
	n := int(id.GetId())
	b, _ := s.locate(n)
	if b == nil || b.page == 0 || !b.hasCells(dims) {
		s.panicNoCell(id, b, dims)
	}
	return Loc{Page: b.page, Index: n - b.start, Len: b.length}, b.shape
}

// Shape is the shape of the block that the run is in, as BlockLoc returns it.
// It panics if the entities of the run have no cells of dims dimensions.
func (r *Runs) Shape(dims int) []int {
	if r.loop == nil {
		// Free slots are no entities: the loop yields nothing for them.
		for _, id := range r.s.States {
			if id.IsAllocated() {
				r.s.panicNoCell(id, nil, dims)
			}
		}
		return slices.Repeat([]int{1}, dims)
	}
	b := r.s.blockAt(r.start)
	if !b.hasCells(dims) {
		r.s.panicNoCell(r.first, b, dims)
	}
	return b.shape
}

// panicNoCell reports the entity id of the block b, or of none if b is nil,
// which was made or loaded without the cell its computed fields need.
func (s *BaseStorage) panicNoCell(id Id, b *block, dims int) {
	name := shortName(RegisteredTypeName(s.typeId))
	if b == nil || b.page == 0 {
		panic(fmt.Sprintf("ecs: %s %v is not in a live block, so it has no cell for its computed fields (D131)", name, id))
	}
	shape := b.shape
	if shape == nil {
		shape = []int{b.length}
	}
	panic(fmt.Sprintf("ecs: %s %v is in a block of %v, but its computed fields need a cell of %d dimensions; for a save written before the entity had them call SetBlockShape after Load (D131)", name, id, shape, dims))
}

// appendSaved appends what a save has of the block b: its length and, for a
// block with a shape, its sizes but the last one, which follows from them,
// with a minus. The saves of a storage without shapes stay as they were.
func (b *block) appendSaved(out []int) []int {
	out = append(out, b.length)
	if len(b.shape) > 1 {
		for _, n := range b.shape[:len(b.shape)-1] {
			out = append(out, -n)
		}
	}
	return out
}

// splitSaved returns the lengths and the shapes of the saved blocks, or false
// for what appendSaved cannot have written.
func splitSaved(saved []int) (lens []int, shapes [][]int, ok bool) {
	for i := 0; i < len(saved); {
		length := saved[i]
		if length <= 0 {
			return nil, nil, false
		}
		var shape []int
		rest := length
		for i++; i < len(saved) && saved[i] < 0; i++ {
			n := -saved[i]
			if n <= 0 || rest%n != 0 {
				return nil, nil, false
			}
			shape = append(shape, n)
			rest /= n
		}
		if shape != nil {
			shape = append(shape, rest)
		}
		lens, shapes = append(lens, length), append(shapes, shape)
	}
	return lens, shapes, true
}
