// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package demo

import (
	"fmt"
	"strings"
	"testing"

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
	if got, ok := (DemoEntityRef{Id: e.Id}).Get(); !ok || got.Data.Gold != 7 {
		t.Fatalf("the live world changed after a rejected New: %+v, %v", got, ok)
	}

	w.Destroy()
	w.Destroy() // idempotent

	if ref.IsValid() {
		t.Fatal("a Ref to a destroyed world is still valid")
	}
	if _, ok := (DemoEntityRef{Id: e.Id}).Get(); ok {
		t.Fatal("a store-less ref to a destroyed world is still valid")
	}

	w2 := NewDemoWorld()
	if w2 == w {
		t.Fatal("NewDemoWorld returned the destroyed instance")
	}
	if w2.DemoEntity.Len() != 0 {
		t.Fatalf("new world has %d entities, want 0", w2.DemoEntity.Len())
	}
	if _, ok := (DemoEntityRef{Id: e.Id}).Get(); ok {
		t.Fatal("a ref to the old world resolves in the new one")
	}
}
