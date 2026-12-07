// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "slices"

// In-place pack (D60).
//
// Ids live only in world data: the components of the storages and the
// event queues of the worlds. PackWorlds renumbers the live entities of
// every registered storage 1..n, rewrites every id of world data to match
// and moves the components, so a storage has no free slots and its ids are
// what a save writes. A reference to an entity that is no longer alive
// becomes InvalidId, and a map entry keyed by one is dropped.
//
// The new numbers follow EntityIds: the ordinary entities first, then the
// members of each live block in a row. That is the layout Load restores
// (RestoreIDs), and the id state of a packed storage is built by the same
// code: no free slot, empty pools, no free delay pending. The delay guards
// against stale ids, and none are left.
//
// Entity values and component pointers taken before the pack point into the
// old slots: PackWorlds runs between frames, when no system holds one.

// packEntry is one row of a pack table: the current id of a live entity and
// its id number after packing.
type packEntry struct {
	cur Id
	n   uint64
}

// packPlan is the pack of one storage.
type packPlan struct {
	base   *BaseStorage
	owner  any   // the registered storage: EcsRemapIds, EcsCompact
	ids    []Id  // the new ids, in EntityIds order
	perm   []int // perm[j]: the old component index of new index j
	blocks []int // SavedBlocks
	dense  bool  // already packed: the ids do not change
}

// planPack builds the pack table of s and the plan to apply it.
func (s *BaseStorage) planPack() *packPlan {
	p := &packPlan{base: s, blocks: s.SavedBlocks(), dense: true}
	tab := make([]packEntry, s.id_last+1)
	var n uint64
	for id := range s.EntityIds() {
		n++
		k := id.GetId()
		if k < uint64(len(tab)) {
			tab[k] = packEntry{cur: id, n: n}
		}
		if k != n {
			p.dense = false
		}
		p.ids = append(p.ids, id.SetId(n))
		p.perm = append(p.perm, id.GetIndex())
	}
	if n != uint64(s.id_last) || len(s.id_pool) != 0 || len(s.delayed) != 0 || s.freedBlockLen != 0 {
		p.dense = false
	}
	s.pack = tab
	return p
}

// packedId returns the id after the pack, or InvalidId for an id that names
// no live entity: freed, of an older generation, or of a (world, type) that
// has no storage. Null and remote ids are kept; Stored is a flag of the
// reference and is kept too.
func packedId(id Id) Id {
	if id.IsNull() || id.IsRemote() {
		return id
	}
	b, ok := StorageFor(id.GetWorld(), id.GetType()).(interface{ EcsBase() *BaseStorage })
	if !ok {
		return InvalidId
	}
	tab := b.EcsBase().pack
	if k := id.GetId(); id.IsAllocated() && k < uint64(len(tab)) {
		if e := tab[k]; e.n != 0 && e.cur == id.Restore() {
			return id.SetId(e.n)
		}
	}
	return InvalidId
}

// apply moves the components and replaces the id state of the storage.
func (p *packPlan) apply() {
	if p.dense {
		return
	}
	if c, ok := p.owner.(interface{ EcsCompact(perm []int) }); ok {
		c.EcsCompact(p.perm)
	}
	r, err := p.base.PrepareRestore(slices.Clone(p.ids), p.blocks)
	if err != nil {
		// The ids come from the storage itself: 1..n, blocks at the tail.
		panic("ecs: internal error: pack: " + err.Error())
	}
	p.base.CommitRestore(r)
	p.base.age++
}

// PackWorlds packs every registered storage of every world in place and
// rewrites every id of world data, the event queues of the live worlds
// included (see above). Save calls it before it writes; it must run
// between frames, with no system running.
func PackWorlds() {
	var plans []*packPlan
	storageByWorldType.Range(func(_, v any) bool {
		if _, dead := v.(deadStorage); dead {
			return true
		}
		b, ok := v.(interface{ EcsBase() *BaseStorage })
		if !ok {
			return true
		}
		p := b.EcsBase().planPack()
		p.owner = v
		plans = append(plans, p)
		return true
	})
	defer func() {
		for _, p := range plans {
			p.base.pack = nil
		}
	}()

	// Every table is built before any id is rewritten: a component refers
	// into any storage.
	for _, p := range plans {
		if r, ok := p.owner.(IdRemapper); ok {
			r.EcsRemapIds(packedId)
		}
	}
	for _, w := range liveWorlds() {
		if r, ok := w.(interface{ EcsRemapEvents(fn func(Id) Id) }); ok {
			r.EcsRemapEvents(packedId)
		}
	}
	for _, p := range plans {
		p.apply()
	}
}

// liveWorlds returns the live world instances.
func liveWorlds() []any {
	worldMu.Lock()
	defer worldMu.Unlock()
	out := make([]any, 0, len(worldLive))
	for _, w := range worldLive {
		if w != nil {
			out = append(out, w)
		}
	}
	return out
}

// CompactColumn moves the components of a column to their packed slots:
// new slot j gets old slot perm[j], and the slots after len(perm) are gone.
// Generated EcsCompact calls it for every column of a storage.
func CompactColumn[T any](c *ComponentStorage[T], perm []int) {
	vals := make([]T, len(perm))
	for j, from := range perm {
		if p := c.Item(from); p != nil {
			vals[j] = *p
		}
	}
	c.Clear()
	c.Reserve(len(perm))
	for j := range vals {
		*c.Item(j) = vals[j]
	}
}
