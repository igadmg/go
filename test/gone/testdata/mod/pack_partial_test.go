package demo

import (
	"bytes"
	"testing"

	"ecs"
	"goex/gobex"
)

// Save packs only the worlds it saves (D87). A game saves while it runs: its
// ui and systems hold ids into the temporary worlds outside world data, and
// a pack of those worlds would leave every such id stale. The temporary
// world keeps its ids; its refs into the saved world follow the pack.
func TestSavePacksOnlySavedWorlds(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	dead := d.DemoEntity.Make()
	alive := d.DemoEntity.Make()
	alive.Data.Gold = 7
	l := NewLinkWorld()
	hole := l.Linker.Make() // freed: a pack of LinkWorld would move the next one
	held := l.Linker.Make()
	held.Link.To = alive.Ref()
	heldId := held.Id
	if !d.DemoEntity.Free(dead) || !l.Linker.Free(hole) {
		t.Fatal("Free failed")
	}

	for round := range 3 { // the packs of DemoEntity alternate generations
		var buf bytes.Buffer
		if err := ecs.Save(gobex.NewEncoder(&buf), d); err != nil {
			t.Fatalf("round %d: Save: %v", round, err)
		}
		// The temporary world is not packed: the id held outside world
		// data still names its entity.
		got, ok := ecs.MakeRef[Linker](heldId).Load()
		if !ok {
			t.Fatalf("round %d: id %v of the unsaved world is stale after Save", round, heldId)
		}
		// Its ref into the saved world follows the pack.
		to, ok := got.Link.To.Load()
		if !ok || to.Data.Gold != 7 || got.Link.To.Id.GetId() != 1 {
			t.Fatalf("round %d: ref into the saved world after Save = %v (ok %v), want the packed entity #1", round, got.Link.To.Id, ok)
		}
	}

	// Saved too, LinkWorld is packed: the held id is stale.
	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d, l); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, ok := ecs.MakeRef[Linker](heldId).Load(); ok {
		t.Fatalf("id %v resolves after its world was packed", heldId)
	}
	n := 0
	for e := range l.Linker.Enum() {
		if to, ok := e.Link.To.Load(); !ok || to.Data.Gold != 7 {
			t.Fatalf("ref after the pack of both worlds = %v", e.Link.To.Id)
		}
		n++
	}
	if n != 1 {
		t.Fatalf("%d linkers, want 1", n)
	}
}

// A new instance of a destroyed world goes on with the pack generations of
// the old one (R42, D76). It started over, so its first pack gave the
// generation the last pack of the old instance had given: a ref of another
// world into the destroyed instance looked rewritten already and named an
// entity of the new one.
func TestPackAfterDestroyKeepsRefsStale(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	for packs := range 4 { // each parity of the packs before and after
		save := func(w *DemoWorld) {
			t.Helper()
			var buf bytes.Buffer
			if err := ecs.Save(gobex.NewEncoder(&buf), w); err != nil {
				t.Fatalf("Save: %v", err)
			}
		}
		d := NewDemoWorld()
		old := d.DemoEntity.Make()
		old.Data.Gold = 111
		l := NewLinkWorld()
		link := l.Linker.Make()
		link.Link.To = old.Ref()
		for range packs {
			save(d)
		}
		d.Destroy()

		d = NewDemoWorld()
		d.DemoEntity.Make().Data.Gold = 999
		for round := range 3 {
			if to, ok := link.Link.To.Load(); ok {
				t.Fatalf("%d packs, destroy, %d packs: the ref resolves to gold %d", packs, round, to.Data.Gold)
			}
			save(d)
		}
		ecs.DestroyAllWorlds()
	}
}
