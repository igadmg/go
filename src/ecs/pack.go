// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"slices"
	"time"
)

// In-place pack (D60, D61).
//
// Ids live only in world data: the components of the storages and the
// event queues of the worlds. PackWorlds renumbers the live ordinary
// entities of every registered storage, rewrites every id of world data to
// match and moves the components. A reference to an entity that is no
// longer alive becomes InvalidId, and a map entry keyed by one is dropped.
//
// Save packs only the worlds it saves (D87): their storages are renumbered,
// and the ids into them are rewritten in the data of every world, the
// unsaved ones too. The storages of the other worlds keep their ids, so a
// game that saves while it runs keeps the ids its ui and its systems hold
// into the temporary worlds; only the ids into the saved worlds change.
//
// Blocks do not move: a block, live or free, keeps its numbers. The
// ordinary entities take the ordinary numbers (those of no block) from the
// lowest one up, in the order of their old numbers; a live block between
// them stays where it is.
//
// A pack keeps no generation history (D61): every live id gets the pack
// generation of its storage, the free ordinary numbers and the free windows
// start over (their next use gets generation 1), and the free delay is
// dropped. So a save, written right after the pack, carries no history.
//
// The packs of a storage alternate two generations that no other id gets,
// packGenA and packGenB (D76): ordinary ids and blocks cycle through
// 0..packGenA-1. Each storage keeps its own (D87), since a pack may leave it
// out. Before a pack of a storage no id of world data into it has the
// generation the pack gives: its last pack or Load gave the other one, and
// rewrote every id into it of world data. So an id that has it was
// rewritten already: rewriting is idempotent, and a ref reached twice (a
// slice or map shared by two components) keeps its entity (R21). An id
// kept outside world data is not rewritten and is invalid after the pack:
// it may name no entity or another one. That is the program's error (D60);
// a network peer is not told, but its call with an id of an older epoch is
// refused (IdEpoch, D80).
//
// Entity values and component pointers taken before the pack point into the
// old slots: PackWorlds runs between frames, when no system holds one.

// packEntry is one row of a pack table: the current id of a live entity and
// its id after packing.
type packEntry struct {
	cur  Id
	next Id
}

// packPlan is the pack of one storage.
type packPlan struct {
	base  *BaseStorage
	gen   uint8 // the generation the pack gives
	owner any   // the registered storage: EcsRemapIds, EcsCompact
	plain []Id  // the new ids of the ordinary entities, in state slot order
	perm  []int // perm[j]: the old state slot of new slot j (blocks keep their pages, D63)
	nums  []int // the ordinary numbers: state slot i has nums[i]
	moved bool  // some entity changes its number: the components move
}

// The pack generations (D76). No ordinary id or block gets them.
const (
	packGenA = 14
	packGenB = 15
)

// packGen is the generation of the live ids of s after its last pack, and
// of the ids a Load gives it. A Load does not switch it: the ids into s
// that other worlds hold are not rewritten by a Load, and its next pack
// must give a generation that none of them has. A storage never packed or
// loaded has packGenB. Like the pack itself, it changes between frames
// only (D87).
func (s *BaseStorage) packGen() uint8 {
	if s.packedGen == 0 {
		return packGenB
	}
	return s.packedGen
}

// nextPackGen is the generation the next pack of s gives.
func (s *BaseStorage) nextPackGen() uint8 { return packGenA + packGenB - s.packGen() }

// nextGeneration is the generation after g for an ordinary id or a block:
// it wraps before the pack generations.
func nextGeneration(g uint8) uint8 {
	if g+1 >= packGenA {
		return 0
	}
	return g + 1
}

// ordinaryNumbers returns the id numbers 1..id_last of no block, in
// ascending order: the number of state slot i is the i-th of them. A pack
// computes them once (planPack) and keeps them for commitPack: the blocks
// do not change in between.
func (s *BaseStorage) ordinaryNumbers() []int {
	inBlocks := 0
	for i := range s.blocks {
		inBlocks += s.blocks[i].length
	}
	nums := make([]int, 0, max(0, s.id_last-inBlocks))
	bi := 0
	for n := 1; n <= s.id_last; n++ {
		for bi < len(s.blocks) && s.blocks[bi].end() < n {
			bi++
		}
		if bi < len(s.blocks) && s.blocks[bi].contain(n) {
			n = s.blocks[bi].end()
			continue
		}
		nums = append(nums, n)
	}
	return nums
}

// planPack builds the pack table of s and the plan to apply it. It reads
// the id state of s only; apply changes it.
func (s *BaseStorage) planPack() *packPlan {
	packGen := s.nextPackGen() // no live id of s has it (D76)
	p := &packPlan{base: s, gen: packGen}
	tab := make([]packEntry, s.id_last+1)
	nums := s.ordinaryNumbers()
	p.nums = nums
	k := 0
	for slot, id := range s.States { // the ordinary entities, by old number
		if !id.IsAllocated() || id.IsStored() {
			continue
		}
		if id.GetGeneration() == packGen {
			panic(fmt.Sprintf("ecs: pack: live %v already has the pack generation %d (D76)", id, packGen))
		}
		n := nums[k]
		k++
		if int(id.GetId()) != n {
			p.moved = true
		}
		next := id.SetId(uint64(n)).SetGeneration(packGen)
		tab[id.GetId()] = packEntry{cur: id, next: next}
		p.plain = append(p.plain, next)
		p.perm = append(p.perm, slot)
	}
	for b := range s.liveBlocks() { // the live blocks keep their numbers
		if b.gen == packGen {
			panic(fmt.Sprintf("ecs: pack: a live block of type %d at %d already has the pack generation %d (D76)", s.typeId, b.start, packGen))
		}
		for n := b.start; n <= b.end(); n++ {
			cur := s.blockId(b, n)
			tab[n] = packEntry{cur: cur, next: cur.SetGeneration(packGen)}
		}
	}
	s.pack = tab
	s.packingGen = packGen
	return p
}

// packedId returns the id after the pack, or InvalidId for an id that names
// no live entity: freed, of an older generation, or of a (world, type) that
// has no storage. Null and remote ids are kept; Stored is a flag of the
// reference and is kept too. An id of a storage the pack leaves out is kept
// (D87). An id of the pack generation of its storage was rewritten already
// and is kept (D76): a ref reached twice is rewritten once.
func packedId(id Id) Id {
	if id.IsNull() || id.IsRemote() {
		return id
	}
	b, ok := StorageFor(id.GetWorld(), id.GetType()).(interface{ EcsBase() *BaseStorage })
	if !ok {
		return InvalidId
	}
	base := b.EcsBase()
	tab := base.pack
	if tab == nil || id.GetGeneration() == base.packingGen {
		return id
	}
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
	if p.moved {
		if c, ok := p.owner.(interface{ EcsCompact(perm []int) }); ok {
			c.EcsCompact(p.perm)
		}
	}
	p.base.commitPack(p)
}

// commitPack replaces the id state of s with the packed one (see above):
// the ordinary entities of p in the lowest ordinary numbers, the other
// ordinary numbers free with no generation, the live blocks in place with
// generation of the pack and the free windows with no generation and no
// stale ones. id_last does not change. No free delay is pending.
func (s *BaseStorage) commitPack(p *packPlan) {
	packGen := p.gen
	s.packedGen = packGen
	nums := p.nums
	states := make([]Id, 0, len(nums))
	states = append(states, p.plain...)
	var pool []Id
	for _, n := range nums[len(p.plain):] {
		id := MakeIdGenWorld(n, s.typeId, s.world, 0, 0) // free
		states = append(states, id)
		pool = append(pool, id)
	}
	// PopId takes from the end: the lowest number is reused first.
	slices.Reverse(pool)
	s.States = states
	s.id_pool = pool
	s.delayed = nil
	for i := range s.blocks {
		b := &s.blocks[i]
		b.stale = 0
		b.freedAt = time.Time{}
		if b.free {
			b.gen = 0
		} else {
			b.gen = packGen
		}
	}
}

// PackWorlds packs every registered storage of every world in place and
// rewrites every id of world data, the event queues of the live worlds
// included (see above). It runs only in a BetweenFrames window, with no
// system running, and panics outside one (D77).
func PackWorlds() {
	packWorlds(nil)
}

// packWorlds packs the storages of the worlds in only, or of every world
// for nil, and rewrites the ids into them in the data of every world (D87).
// Save calls it with the worlds it saves before it writes.
func packWorlds(only map[WorldT]bool) {
	if !IsBetweenFrames() {
		panic("ecs: PackWorlds called outside a BetweenFrames window; schedule it on the end of the frame (D77)")
	}
	if Processes() > 0 {
		panic("ecs: PackWorlds called while a process runs, which may hold entities (D120)")
	}
	var plans []*packPlan
	var all []any // every storage: a component of any world refers into the packed ones
	forEachStorage(func(v any) {
		if _, dead := v.(deadStorage); dead {
			return
		}
		all = append(all, v)
		b, ok := v.(interface{ EcsBase() *BaseStorage })
		if !ok {
			return
		}
		base := b.EcsBase()
		if only != nil && !only[base.world] {
			return
		}
		p := base.planPack()
		p.owner = v
		plans = append(plans, p)
	})
	defer func() {
		for _, p := range plans {
			p.base.pack = nil
			p.base.packingGen = 0
		}
	}()

	// Every table is built before any id is rewritten: a component refers
	// into any storage.
	for _, v := range all {
		if r, ok := v.(IdRemapper); ok {
			r.EcsRemapIds(packedId)
		}
	}
	for _, w := range liveWorlds() {
		if r, ok := w.(interface{ EcsRemapEvents(fn func(Id) Id) }); ok {
			r.EcsRemapEvents(packedId)
		}
	}
	remapCalls(packedId)
	for _, p := range plans {
		p.apply()
	}
	nextIdEpoch() // the live ids of the packed worlds changed (D80)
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

// CompactColumn moves the components of the ordinary entities of a column
// to their packed state slots: new slot j gets old slot perm[j], and the
// slots after len(perm) are gone. The pages of blocks do not move (D63).
// Generated EcsCompact calls it for every column of a storage.
func CompactColumn[T any](c *ComponentStorage[T], perm []int) {
	vals := make([]T, len(perm))
	for j, from := range perm {
		if p := c.Slot(from); p != nil {
			vals[j] = *p
		}
	}
	if c.d != nil {
		c.d.Clear()
	}
	c.Reserve(len(perm))
	for j := range vals {
		*c.Slot(j) = vals[j]
	}
}
