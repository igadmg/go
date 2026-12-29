// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"iter"
	"slices"

	"gamemath/vector2"
)

type Grid[T Entity[T]] struct {
	Size  vector2.Int
	Start Ref[T]
}

func MakeGrid[T Entity[T]](size vector2.Int, start Ref[T]) Grid[T] {
	return Grid[T]{
		Size:  size,
		Start: start,
	}
}

// GridOf returns the grid of the block of s whose first entity is start, with
// the sizes the block was made with (D131). It panics if start is not the first
// entity of a live block of two sizes.
func GridOf[T Entity[T]](s *BaseStorage, start Ref[T]) Grid[T] {
	shape := s.BlockShape(start.Id)
	if len(shape) != 2 || !s.IsCurrent(start.Id.Restore()) || s.Loc(start.Id).Index != 0 {
		panic(fmt.Sprintf("ecs: GridOf: %v is not the first entity of a live block of two sizes", start.Id))
	}
	return MakeGrid(vector2.Int{X: shape[0], Y: shape[1]}, start)
}

func (g Grid[T]) IsValid(xy vector2.Int) bool {
	return vector2.GreaterEq(xy, vector2.Zero[int]()) && vector2.Less(xy, g.Size)
}

func (g Grid[T]) Clamp(xy vector2.Int) vector2.Int {
	return xy.Clamp0V(g.Size.AddXY(-1, -1))
}

// ReadGrid returns a copy of the components C of the cells of g, a block
// of base, read from its column: the block's page (D63). It is nil when the
// grid does not lie in a live block of base, the grid of a freed block
// included, even when a new block took its numbers (R26).
func ReadGrid[T Entity[T], C any](g Grid[T], base *BaseStorage, column *ComponentStorage[C]) []C {
	if !base.IsCurrent(g.Start.Id.Restore()) {
		return nil
	}
	l := base.Loc(g.Start.Id)
	page := column.Block(l)
	n := g.Size.Product()
	if page == nil || l.Index+n > len(page) {
		return nil
	}
	return slices.Clone(page[l.Index : l.Index+n])
}

// Deprecated
type CellGrid[T any] struct {
	size  vector2.Int
	Cells []T
}

func MakeCellGrid[T any](size vector2.Int) CellGrid[T] {
	return CellGrid[T]{
		size:  size,
		Cells: make([]T, size.Product()),
	}
}

func (g CellGrid[T]) Size() vector2.Int {
	return g.size.SubXY(2, 2)
}

func (g CellGrid[T]) IsValid(xy vector2.Int) bool {
	return vector2.GreaterEq(xy, vector2.Zero[int]()) && vector2.Less(xy, g.Size())
}

func (g CellGrid[T]) XY(i int) vector2.Int {
	return vector2.Make(
		i%g.size.X,
		i/g.size.X,
	)
}

func (g CellGrid[T]) Tile(xy vector2.Int) T {
	return g.Cells[g.size.X*(xy.Y+1)+(xy.X+1)]
}

func (g CellGrid[T]) SetTile(xy vector2.Int, v T) {
	g.Cells[g.size.X*(xy.Y+1)+(xy.X+1)] = v
}

func (g CellGrid[T]) TileClamped(xy vector2.Int) T {
	xy = xy.AddXY(1, 1).Clamp0V(g.size.AddXY(-1, -1))
	return g.Cells[g.size.X*(xy.Y)+(xy.X)]
}

func (g *CellGrid[T]) CellGridRegion(xy vector2.Int) CellGridRegion[T] {
	return CellGridRegion[T]{
		XY:   xy,
		grid: g,
	}
}

// Deprecated
type CellGridRegion[T any] struct {
	XY   vector2.Int
	grid *CellGrid[T]
}

func MakeCellGridRegion[T any](grid *CellGrid[T], xy vector2.Int) CellGridRegion[T] {
	return CellGridRegion[T]{
		XY:   xy,
		grid: grid,
	}
}

func (r CellGridRegion[T]) Center() T {
	if !r.grid.IsValid(r.XY) {
		return r.grid.TileClamped(r.XY)
	}
	return r.grid.Tile(r.XY)
}

func (r CellGridRegion[T]) Tile(xy vector2.Int) T {
	gxy := r.XY.Add(xy)
	if !r.grid.IsValid(r.XY) {
		return r.grid.TileClamped(gxy)
	}
	return r.grid.Tile(gxy)
}

func (r CellGridRegion[T]) TileXY(x, y int) T {
	return r.Tile(vector2.Make(x, y))
}

func (r CellGridRegion[T]) SetTile(xy vector2.Int, v T) {
	if !r.grid.IsValid(r.XY) {
		return
	}
	gxy := r.XY.Add(xy)
	r.grid.SetTile(gxy, v)
}

func (g Grid[T]) Cell(xy vector2.Int) T {
	id := g.Start.Id.MakeId(g.Start.Id.GetId() + uint64(g.Size.X*xy.Y+xy.X)).Allocate()
	var zero T
	t, _ := zero.EcsLoad(id)
	return t
}

func (g Grid[T]) CellIndex(i int) T {
	id := g.Start.Id.MakeId(g.Start.Id.GetId() + uint64(i)).Allocate()
	var zero T
	t, _ := zero.EcsLoad(id)
	return t
}

func (g Grid[T]) Region(xy vector2.Int) GridRegion[T] {
	return GridRegion[T]{XY: xy, grid: g}
}

type GridRegion[T Entity[T]] struct {
	XY   vector2.Int
	grid Grid[T]
}

func (r GridRegion[T]) Center() T {
	xy := r.XY
	if !r.grid.IsValid(xy) {
		xy = r.grid.Clamp(xy)
	}
	return r.grid.Cell(xy)
}

func (r GridRegion[T]) Cell(xy vector2.Int) T {
	gxy := r.XY.Add(xy)
	if !r.grid.IsValid(gxy) {
		gxy = r.grid.Clamp(gxy)
	}
	return r.grid.Cell(gxy)
}

func (r GridRegion[T]) CellXY(x, y int) T {
	return r.Cell(vector2.MakeInt(x, y))
}

func (g Grid[T]) CellsSeq() iter.Seq[T] {
	return func(yield func(T) bool) {
		for i := range g.Size.Product() {
			if !yield(g.CellIndex(i)) {
				return
			}
		}
	}
}
