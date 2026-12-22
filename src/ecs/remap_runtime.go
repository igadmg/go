// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// EcsRemapIds and EcsCloneIds of the types of this package that hold ids
// (D62). Package ecs is not lowered by the ECS generator, so they are
// written by hand; a component of a GONE package that holds one of these
// types calls them from its generated methods.

// EcsRemapIds rewrites the first entity of the grid. Its cells are a block,
// and a pack keeps a block in a row (D60), so the others follow it.
func (g *Grid[T]) EcsRemapIds(fn func(Id) Id) { g.Start.Id = fn(g.Start.Id) }

// EcsCloneIds does nothing: a Grid is a value.
func (g *Grid[T]) EcsCloneIds() {}

// EcsRemapIds rewrites the grid of the region.
func (r *GridRegion[T]) EcsRemapIds(fn func(Id) Id) { r.grid.EcsRemapIds(fn) }

// EcsCloneIds does nothing: a GridRegion is a value.
func (r *GridRegion[T]) EcsCloneIds() {}

// EcsRemapIds rewrites the cells, when T holds ids.
func (g *CellGrid[T]) EcsRemapIds(fn func(Id) Id) {
	for i := range g.Cells {
		RemapAny(&g.Cells[i], fn)
	}
}

// EcsCloneIds unshares the cells.
func (g *CellGrid[T]) EcsCloneIds() {
	g.Cells = CloneSlice(g.Cells)
	for i := range g.Cells {
		CloneAny(&g.Cells[i])
	}
}

// EcsRemapIds does nothing: the region points at a grid that its owner
// holds and rewrites; rewriting it through the region too would rewrite
// its ids twice.
func (r *CellGridRegion[T]) EcsRemapIds(fn func(Id) Id) {}

// EcsCloneIds does nothing, as EcsRemapIds.
func (r *CellGridRegion[T]) EcsCloneIds() {}

// EcsRemapIds rewrites the pooled ids and drops those that name an entity
// that is gone.
func (p *RefPool) EcsRemapIds(fn func(Id) Id) {
	for t, ids := range p.pool {
		kept := ids[:0]
		for _, id := range ids {
			if n := fn(id); n != InvalidId || id == InvalidId {
				kept = append(kept, n)
			}
		}
		if len(kept) == 0 {
			delete(p.pool, t)
			continue
		}
		p.pool[t] = kept
	}
}

// EcsCloneIds unshares the pool.
func (p *RefPool) EcsCloneIds() {
	if p.pool == nil {
		return
	}
	m := make(map[TypeT][]Id, len(p.pool))
	for t, ids := range p.pool {
		m[t] = CloneSlice(ids)
	}
	p.pool = m
}

// EcsCloneIds unshares the queue (Events.EcsRemapIds is in events.go).
func (q *Events[T]) EcsCloneIds() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.queue = CloneSlice(q.queue)
	for i := range q.queue {
		CloneAny(&q.queue[i])
	}
}
