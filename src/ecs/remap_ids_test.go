// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "testing"

type remapOwn struct{ to Id }

func (c *remapOwn) EcsRemapIds(fn func(Id) Id) { c.to = fn(c.to) }

type remapPlain struct {
	To   Id
	ById map[Id]int
}

// RemapValue uses the type's own EcsRemapIds, unexported fields included,
// and falls back to reflection; a key that dies is dropped.
func TestRemapValue(t *testing.T) {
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
	RemapValue(&own, fn)
	if own.to != b {
		t.Errorf("own EcsRemapIds: to = %v, want %v", own.to, b)
	}

	p := remapPlain{To: a, ById: map[Id]int{a: 1, gone: 2}}
	RemapValue(&p, fn)
	if p.To != b || len(p.ById) != 1 || p.ById[b] != 1 {
		t.Errorf("reflection: got %+v", p)
	}

	if _, ok := RemapKey(gone, fn); ok {
		t.Error("RemapKey keeps a key that died")
	}
	if n, ok := RemapKey(InvalidId, fn); !ok || n != InvalidId {
		t.Error("RemapKey drops the null key")
	}
}

type remapEvent struct{ To Id }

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
