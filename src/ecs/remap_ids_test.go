// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "testing"

type remapOwn struct{ to Id }

func (c *remapOwn) EcsRemapIds(fn func(Id) Id) { c.to = fn(c.to) }

// The helpers for type parameters are type switches (D62): a value with
// EcsRemapIds (an ecs.Ref has it); anything else, a raw Id too (D64), is
// left as it is.
func TestRemapAny(t *testing.T) {
	a := MakeIdGenWorld(1, 1, 0, 1, 0).Allocate()
	b := MakeIdGenWorld(2, 1, 0, 1, 0).Allocate()
	gone := MakeIdGenWorld(3, 1, 0, 1, 0).Allocate()
	fn := func(id Id) Id {
		switch id {
		case a:
			return b
		case gone:
			return InvalidId
		}
		return id
	}

	own := remapOwn{to: a}
	RemapAny(&own, fn)
	if own.to != b {
		t.Errorf("own EcsRemapIds: to = %v, want %v", own.to, b)
	}
	id := a
	RemapAny(&id, fn)
	if id != a {
		t.Errorf("RemapAny(*Id) = %v, want %v: a raw id is not rewritten", id, a)
	}
	ref := Ref[poolEnt]{Id: a}
	RemapAny(&ref, fn)
	if ref.Id != b {
		t.Errorf("RemapAny(*Ref) = %v, want %v", ref.Id, b)
	}
	n := 5
	RemapAny(&n, fn) // holds no id
	if n != 5 {
		t.Error("RemapAny changed an int")
	}

	if _, ok := RemapKey(gone, fn); ok {
		t.Error("RemapKey keeps a key that died")
	}
	if n, ok := RemapKey(InvalidId, fn); !ok || n != InvalidId {
		t.Error("RemapKey drops the null key")
	}
	k := [2]Id{a, gone}
	if RemapKeyFunc(fn, func(fn func(Id) Id) { k[0], k[1] = fn(k[0]), fn(k[1]) }) {
		t.Error("RemapKeyFunc keeps a key with an id that died")
	}
	k = [2]Id{a, InvalidId}
	if !RemapKeyFunc(fn, func(fn func(Id) Id) { k[0], k[1] = fn(k[0]), fn(k[1]) }) || k[0] != b {
		t.Errorf("RemapKeyFunc: ok false or key %v not rewritten", k)
	}

	if CloneSlice([]Id(nil)) != nil {
		t.Error("CloneSlice(nil) is not nil")
	}
	s := []Id{a}
	if c := CloneSlice(s); &c[0] == &s[0] || c[0] != a {
		t.Error("CloneSlice shares or changes the slice")
	}
}

// The hand-written methods of package ecs types (D62).
func TestRuntimeTypesRemapIds(t *testing.T) {
	a := MakeIdGenWorld(1, 1, 0, 1, 0).Allocate()
	b := MakeIdGenWorld(2, 1, 0, 1, 0).Allocate()
	gone := MakeIdGenWorld(3, 1, 0, 1, 0).Allocate()
	fn := func(id Id) Id {
		switch id {
		case a:
			return b
		case gone:
			return InvalidId
		}
		return id
	}

	g := Grid[poolEnt]{Start: Ref[poolEnt]{Id: a}}
	r := GridRegion[poolEnt]{grid: g}
	g.EcsRemapIds(fn)
	r.EcsRemapIds(fn)
	if g.Start.Id != b || r.grid.Start.Id != b {
		t.Errorf("grid start %v, region grid start %v, want %v", g.Start.Id, r.grid.Start.Id, b)
	}

	cg := CellGrid[Ref[poolEnt]]{Cells: []Ref[poolEnt]{{Id: a}, {Id: gone}}}
	shared := cg.Cells
	cg.EcsCloneIds()
	cg.EcsRemapIds(fn)
	if cg.Cells[0].Id != b || cg.Cells[1].Id != InvalidId || shared[0].Id != a {
		t.Errorf("cell grid %v (shared %v)", cg.Cells, shared)
	}
	raw := CellGrid[Id]{Cells: []Id{a}}
	raw.EcsRemapIds(fn)
	if raw.Cells[0] != a {
		t.Errorf("cell grid of raw ids = %v, want %v: a raw id is not rewritten (D64)", raw.Cells, a)
	}

	p := MakeRefPool()
	p.pool[1] = []Id{a, gone}
	p.EcsRemapIds(fn)
	if got := p.pool[1]; len(got) != 1 || got[0] != b {
		t.Errorf("ref pool = %v, want [%v]", got, b)
	}
}

type remapEvent struct{ To Id }

// EcsRemapIds is what the generator emits for an event type (D62).
func (e *remapEvent) EcsRemapIds(fn func(Id) Id) { e.To = fn(e.To) }

// An event queue rewrites the ids of the events it holds.
func TestEventsRemapIds(t *testing.T) {
	a := MakeIdGenWorld(1, 1, 0, 1, 0).Allocate()
	b := MakeIdGenWorld(2, 1, 0, 1, 0).Allocate()
	var q Events[remapEvent]
	q.Schedule(remapEvent{To: a})
	q.EcsRemapIds(func(id Id) Id {
		if id == a {
			return b
		}
		return id
	})
	for e := range q.Do() {
		if e.To != b {
			t.Errorf("queued event id = %v, want %v", e.To, b)
		}
	}
}

// A type whose pooled entities are all gone after a pack has no entry left
// (R82): GetFromPoolOf took the first of none.
func TestRefPoolEmptyAfterRemap(t *testing.T) {
	id := MakeIdGenWorld(1, 7105, 3, 1, 0).Allocate()
	p := MakeRefPool().Store(id)
	p.EcsRemapIds(func(Id) Id { return InvalidId })
	if r, ok := GetFromPoolOf[staleThing](&p, 7105); ok {
		t.Fatalf("GetFromPoolOf = %v from an empty pool", r.Id)
	}

	// The zero pool is an empty one.
	var zero RefPool
	if _, ok := GetFromPoolOf[staleThing](&zero, 7105); ok {
		t.Fatal("GetFromPoolOf of the zero pool found an entity")
	}
	zero = zero.Store(id)
	if r, ok := GetFromPoolOf[staleThing](&zero, 7105); !ok || r.Id != id {
		t.Fatalf("GetFromPoolOf after Store into the zero pool = %v, %v", r.Id, ok)
	}
	zero = RefPool{}.StoreSeq(func(yield func(Id) bool) { _ = yield(InvalidId) && yield(id) })
	if r, ok := GetFromPoolOf[staleThing](&zero, 7105); !ok || r.Id != id {
		t.Fatalf("GetFromPoolOf after StoreSeq into the zero pool = %v, %v", r.Id, ok)
	}
}
