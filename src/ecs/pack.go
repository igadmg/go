// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "slices"

// In-place pack (D60, D61).
//
// Ids live only in world data: the components of the storages and the
// event queues of the worlds. PackWorlds renumbers the live entities of
// every registered storage 1..n, rewrites every id of world data to match
// and moves the components, so the live ids of a storage are what a save
// writes. A reference to an entity that is no longer alive becomes
// InvalidId, and a map entry keyed by one is dropped.
//
// The new numbers follow EntityIds: the ordinary entities first, then the
// members of each live block in a row. That is the layout Load restores
// (RestoreIDs).
//
// An id kept outside world data is not rewritten; the pack keeps it stale
// instead (D61). An entity that changes its number gets it the way a reuse
// of that number would: with a generation that no id issued for the number
// before the pack has (the one after the number's last generation; for a
// block, one outside the stale generations of all its new numbers). An
// entity that keeps its number keeps its id. The numbers after the packed
// ones keep their last generations, all free: ordinary numbers go to the
// pool and are reused with the next generation, block numbers become free
// windows with their stale generations. So no id from before the pack names
// another entity after it, within the 4-bit generation limit (D25).
//
// Entity values and component pointers taken before the pack point into the
// old slots: PackWorlds runs between frames, when no system holds one.

// packEntry is one row of a pack table: the current id of a live entity and
// its id after packing.
type packEntry struct {
	cur  Id
	next Id
}

// packBlock is a live block after packing.
type packBlock struct {
	start, length int
	gen           uint8
	stale         uint16
}

// packPlan is the pack of one storage.
type packPlan struct {
	base   *BaseStorage
	owner  any         // the registered storage: EcsRemapIds, EcsCompact
	plain  []Id        // the new ids of the ordinary entities: numbers 1..len
	blocks []packBlock // the live blocks, right after the ordinary entities
	end    int         // the last packed number
	perm   []int       // perm[j]: the old component index of new index j
	dense  bool        // already packed: no id changes
}

// numberHistory returns the last generation issued for the id number n and
// the set of generations that ids of n issued so far may have.
func (s *BaseStorage) numberHistory(n int) (gen uint8, issued uint16) {
	if b := s.blockAt(n); b != nil {
		return b.gen, b.stale | 1<<b.gen
	}
	if n > s.id_last {
		return 0, 0 // never issued: the next generation is 1, as for a fresh number
	}
	if i := s.StateIndex(n) - 1; i >= 0 && i < len(s.States) {
		g := s.States[i].GetGeneration()
		return g, 1 << g
	}
	return 0, 1
}

// planPack builds the pack table of s and the plan to apply it. It reads
// the id state of s only; apply changes it.
func (s *BaseStorage) planPack() *packPlan {
	p := &packPlan{base: s, dense: true}
	tab := make([]packEntry, s.id_last+1)
	n := 0
	for _, id := range s.States { // EntityIds: the ordinary entities first
		if !id.IsAllocated() || id.IsStored() {
			continue
		}
		n++
		next := id
		if int(id.GetId()) != n {
			p.dense = false
			gen, issued := s.numberHistory(n)
			next = id.SetId(uint64(n)).SetGeneration(nextBlockGen(gen, issued))
		}
		if k := id.GetId(); k < uint64(len(tab)) {
			tab[k] = packEntry{cur: id, next: next}
		}
		p.plain = append(p.plain, next)
		p.perm = append(p.perm, id.GetIndex())
	}
	for i := range s.blocks { // then the members of each live block
		b := &s.blocks[i]
		if b.free {
			continue
		}
		nb := packBlock{start: n + 1, length: b.length, gen: b.gen, stale: b.stale}
		if b.start != nb.start {
			p.dense = false
			var issued uint16
			for m := nb.start; m < nb.start+nb.length; m++ {
				_, h := s.numberHistory(m)
				issued |= h
			}
			nb.gen = nextBlockGen(b.gen, issued)
			nb.stale = issued
		}
		for j := range b.length {
			cur := s.blockId(b, b.start+j)
			next := MakeIdGenWorld(nb.start+j, s.typeId, s.world, nb.gen, 0).Allocate().Restore()
			if k := cur.GetId(); k < uint64(len(tab)) {
				tab[k] = packEntry{cur: cur, next: next}
			}
			p.perm = append(p.perm, cur.GetIndex())
		}
		p.blocks = append(p.blocks, nb)
		n += b.length
	}
	p.end = n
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
		if e := tab[k]; !e.next.IsNull() && e.cur == id.Restore() {
			if id.IsStored() {
				return e.next.Store()
			}
			return e.next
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
	p.base.commitPack(p)
	p.base.age++
}

// commitPack replaces the id state of s with the packed one: the ordinary
// entities and the live blocks of p, then the numbers after them with the
// history they had, all free (see above). id_last does not change. No free
// delay is pending: a reused number gets a generation no stale id of it has.
func (s *BaseStorage) commitPack(p *packPlan) {
	states := make([]Id, 0, len(p.plain)+max(0, s.id_last-p.end))
	states = append(states, p.plain...)
	var blocks []block
	shift := 0
	for _, nb := range p.blocks {
		blocks = append(blocks, block{start: nb.start, length: nb.length, shift: shift, gen: nb.gen, stale: nb.stale})
		shift += nb.length
	}
	var pool []Id
	freed := 0
	for n := p.end + 1; n <= s.id_last; {
		if b := s.blockAt(n); b != nil {
			// The rest of an old block, live or free: a free window.
			w := block{start: n, length: b.end() - n + 1, shift: shift, gen: b.gen, stale: b.stale | 1<<b.gen, free: true}
			if last := len(blocks) - 1; last >= 0 && blocks[last].free && blocks[last].end()+1 == n {
				blocks[last].length += w.length
				blocks[last].stale |= w.stale
			} else {
				blocks = append(blocks, w)
			}
			shift += w.length
			freed += w.length
			n += w.length
			continue
		}
		gen, _ := s.numberHistory(n)
		id := MakeIdGenWorld(n, s.typeId, s.world, gen, 0) // free
		states = append(states, id)
		pool = append(pool, id)
		n++
	}
	// PopId takes from the end: the lowest number is reused first.
	slices.Reverse(pool)
	s.States = states
	s.blocks = blocks
	s.id_pool = pool
	s.delayed = nil
	s.freedBlockLen = freed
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
