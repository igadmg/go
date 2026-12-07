package demo

import (
	"bytes"
	"testing"

	"ecs"
	"goex/gobex"
)

// A storage saved on its own keeps its references into other storages as
// they are: those storages are not in the save, so after a load the
// references must still name the live entities. They used to be packed
// against the other storage (renumbered as if it were saved too), and
// with a hole before the target they named another entity after the load.
func TestStorageSaveKeepsOutsideRefs(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	d.DemoEntity.SetFreeDelay(0)
	hole := d.DemoEntity.Make()
	hole.Data.Gold = 1
	wrong := d.DemoEntity.Make()
	wrong.Data.Gold = 2
	target := d.DemoEntity.Make()
	target.Data.Gold = 3
	if !d.DemoEntity.Free(hole) {
		t.Fatal("Free failed")
	}

	l := NewLinkWorld()
	link := l.Linker.Make()
	link.Link.To = target.Ref()
	link.Link.Gen = ecs.MakeRef[DemoEntity](wrong.Id)
	l.Linker.Make() // an entity with no refs, after the linker

	var buf bytes.Buffer
	if err := l.Linker.Save(gobex.NewEncoder(&buf)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := l.Linker.Load(gobex.NewDecoder(&buf)); err != nil {
		t.Fatalf("Load: %v", err)
	}

	var got Linker
	n := 0
	for e := range l.Linker.Enum() {
		if !e.Link.To.Id.IsNull() {
			got = e
		}
		n++
	}
	if n != 2 {
		t.Fatalf("loaded %d linkers, want 2", n)
	}
	gold := func(e DemoEntity, ok bool) int {
		if !ok {
			return -1 // not a live entity
		}
		return e.Data.Gold
	}
	if g := gold(got.Link.To.Load()); g != 3 {
		t.Errorf("To after load names Gold %d, want the entity with Gold 3", g)
	}
	if g := gold(got.Link.Gen.Load()); g != 2 {
		t.Errorf("Gen after load names Gold %d, want the entity with Gold 2", g)
	}
}
