// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package demo

import (
	"testing"

	"ecs"
)

// Accessors in the style of gogen-ecs (D38): DemoComponent.Gold is tagged
// ecs:"a", so every entity with the component gets Gold/SetGold, and so does
// the query row. DemoLink.To is tagged a typed ref.
func TestEntityAccessors(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewDemoWorld()
	e := w.DemoEntity.Make()
	if got := e.Gold(); got != 0 {
		t.Fatalf("Gold() = %d, want 0 for a fresh entity", got)
	}
	e.SetGold(7)
	if e.Data.Gold != 7 {
		t.Fatalf("SetGold did not reach the component: %d", e.Data.Gold)
	}
	if got := e.Gold(); got != 7 {
		t.Fatalf("Gold() = %d, want 7", got)
	}
}

func TestTypedRefAccessors(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	dw := NewDemoWorld()
	linkWorld := NewLinkWorld()
	demo := dw.DemoEntity.Make()
	link := linkWorld.Linker.Make()

	link.SetTo(demo.Ref())
	if got := link.ToRef(); got.Id != demo.Id {
		t.Fatalf("ToRef().Id = %v, want %v", got.Id, demo.Id)
	}
	if _, ok := link.ToRef().Load(); !ok {
		t.Fatal("ToRef() reports a live entity as stale")
	}
	if got := link.To(); got.Id != demo.Id {
		t.Fatalf("To().Id = %v, want %v", got.Id, demo.Id)
	}

	seen := 0
	link.WithTo(func(DemoEntity) { seen++ })
	if seen != 1 {
		t.Fatalf("WithTo called the function %d times, want 1", seen)
	}

	link.ResetTo()
	if _, ok := link.ToRef().Load(); ok {
		t.Fatal("ToRef() resolves after ResetTo")
	}
	if link.ToRef().Id != ecs.InvalidId {
		t.Fatalf("ToRef().Id = %v after ResetTo, want InvalidId", link.ToRef().Id)
	}
}

// The generic ecs.Ref[T] reaches a GONE entity through ecs.Entity[T]
// (D40): the accessors load, visit and release it like the typed XRef does.
func TestGenericRefAccessors(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	dw := NewDemoWorld()
	linkWorld := NewLinkWorld()
	demo := dw.DemoEntity.Make()
	demo.SetGold(5)
	link := linkWorld.Linker.Make()

	link.SetGen(ecs.MakeRef[DemoEntity](demo.Id))
	if got := link.Gen(); got.Id != demo.Id || got.Gold() != 5 {
		t.Fatalf("Gen() = {Id: %v, Gold: %d}, want {Id: %v, Gold: 5}", got.Id, got.Gold(), demo.Id)
	}
	seen := 0
	if !link.WithGen(func(e DemoEntity) {
		if e.Id == demo.Id {
			seen++
		}
	}) || seen != 1 {
		t.Fatalf("WithGen visited the entity %d times, want 1", seen)
	}

	link.AppendGens(ecs.MakeRef[DemoEntity](demo.Id))
	if got := link.GetGens(0); got.Id != demo.Id {
		t.Fatalf("GetGens(0).Id = %v, want %v", got.Id, demo.Id)
	}
	for e := range link.GensSeq() {
		if e.Id != demo.Id {
			t.Fatalf("GensSeq yielded %v, want %v", e.Id, demo.Id)
		}
	}

	link.DeferGen()
	if link.GenRef().Id != ecs.InvalidId {
		t.Fatalf("GenRef().Id = %v after DeferGen, want InvalidId", link.GenRef().Id)
	}
	if _, ok := demo.Ref().Load(); ok {
		t.Fatal("DeferGen did not release the entity")
	}
	if got := link.GetGens(0); got.Id == demo.Id {
		t.Fatal("a stale generic ref still loads the released entity")
	}
	if link.WithGen(func(DemoEntity) {}) {
		t.Fatal("WithGen ran on a reset ref")
	}
}

func TestQueryAccessors(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewDemoWorld()
	e := w.DemoEntity.Make()
	e.SetGold(42)

	n := 0
	for row := range w.DemoQuery() {
		n++
		if got := row.Gold(); got != 42 {
			t.Fatalf("row.Gold() = %d, want 42", got)
		}
		row.SetGold(43)
	}
	if n != 1 {
		t.Fatalf("query returned %d rows, want 1", n)
	}
	if got := e.Gold(); got != 43 {
		t.Fatalf("row.SetGold did not reach the storage: %d", got)
	}
}
