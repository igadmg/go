// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package demo

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ecs"
)

// D48: a world id has one live instance. A second New<World> panics before
// it touches the registry, Destroy releases the name for a new instance, and
// a store-less reference to a destroyed world is invalid rather than
// "unknown, therefore valid".
func TestWorldSingleInstance(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)

	w := NewDemoWorld()
	e := w.DemoEntity.Make()
	e.Data.Gold = 7
	ref := ecs.MakeRef[DemoEntity](e.Id)
	if !ref.IsValid() {
		t.Fatal("a ref to a live entity is not valid")
	}

	func() {
		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("a second NewDemoWorld did not panic")
			}
			if s := fmt.Sprint(r); !strings.Contains(s, "already alive") {
				t.Fatalf("panic = %q, want an already-alive message", s)
			}
		}()
		NewDemoWorld()
	}()

	// The rejected constructor must not have overwritten the live storage.
	if got, ok := ecs.MakeRef[DemoEntity](e.Id).Load(); !ok || got.Data.Gold != 7 {
		t.Fatalf("the live world changed after a rejected New: %+v, %v", got, ok)
	}

	w.Destroy()
	w.Destroy() // idempotent

	if ref.IsValid() {
		t.Fatal("a Ref to a destroyed world is still valid")
	}
	if _, ok := ecs.MakeRef[DemoEntity](e.Id).Load(); ok {
		t.Fatal("a store-less ref to a destroyed world is still valid")
	}

	w2 := NewDemoWorld()
	if w2 == w {
		t.Fatal("NewDemoWorld returned the destroyed instance")
	}
	if w2.DemoEntity.Len() != 0 {
		t.Fatalf("new world has %d entities, want 0", w2.DemoEntity.Len())
	}
	if _, ok := ecs.MakeRef[DemoEntity](e.Id).Load(); ok {
		t.Fatal("a ref to the old world resolves in the new one")
	}
}

// D48: a new instance of a destroyed world inherits the id state of the old
// one, so a ref into the old instance does not resolve to the first entity
// of the new one, with or without a free delay.
func TestWorldRecreateKeepsOldRefsStale(t *testing.T) {
	defer func(d time.Duration) { ecs.DefaultFreeDelay = d }(ecs.DefaultFreeDelay)
	for _, delay := range []time.Duration{5 * time.Second, 0} {
		ecs.DefaultFreeDelay = delay
		func() {
			t.Cleanup(ecs.DestroyAllWorlds)
			w := NewDemoWorld()
			e := w.DemoEntity.Make()
			old := ecs.MakeRef[DemoEntity](e.Id)
			w.Destroy()

			for range 3 {
				w = NewDemoWorld()
				n := w.DemoEntity.Make()
				n.Data.Gold = 99
				if old.IsValid() {
					t.Fatalf("delay %v: a Ref into the destroyed world is valid again (new id %v, old %v)", delay, n.Id, e.Id)
				}
				if got, ok := ecs.MakeRef[DemoEntity](e.Id).Load(); ok {
					t.Fatalf("delay %v: an old ref resolves to a new entity: %+v", delay, got)
				}
				w.Destroy()
			}
		}()
	}
}

// A storage made outside any world (New<X>Storage) is not registered: it
// must not take over the binding of a live world (world 0 is a real world).
func TestStandaloneStorageDoesNotTakeOverWorld(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewDemoWorld()
	e := w.DemoEntity.Make()
	e.Data.Gold = 7
	ref := ecs.MakeRef[DemoEntity](e.Id)

	tmp := NewDemoEntityStorage()
	tmp.Make()
	if !ref.IsValid() {
		t.Fatal("a standalone storage made a ref into the live world invalid")
	}
	if got, ok := ecs.MakeRef[DemoEntity](e.Id).Load(); !ok || got.Data.Gold != 7 {
		t.Fatalf("a store-less ref resolved outside the live world: %+v, %v", got, ok)
	}
	w.Destroy()
	if ref.IsValid() {
		t.Fatal("a ref into the destroyed world is valid")
	}
}
