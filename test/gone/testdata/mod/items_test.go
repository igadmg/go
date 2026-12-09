package demo

import (
	"testing"

	"ecs"
)

// EcsItems walks a storage known only as any, as a debug tool does: the
// live entities of Enum, each with its id.
func TestEcsItems(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewDemoWorld()

	a := w.DemoEntity.Make()
	b := w.DemoEntity.Make()
	c := w.DemoEntity.Make()
	a.Data.Gold, b.Data.Gold, c.Data.Gold = 1, 2, 3
	w.DemoEntity.Free(b)

	var st any = ecs.StorageFor(a.Id.GetWorld(), DemoEntity_Type.Id)
	items, ok := st.(interface {
		EcsItems() func(yield func(ecs.Id, any) bool)
	})
	if !ok {
		t.Fatalf("%T has no EcsItems", st)
	}

	gold := map[ecs.Id]int{}
	for id, item := range items.EcsItems() {
		e, ok := item.(DemoEntity)
		if !ok {
			t.Fatalf("item %T, want DemoEntity", item)
		}
		if e.Id != id {
			t.Errorf("id %v, entity id %v", id, e.Id)
		}
		gold[id] = e.Data.Gold
	}
	want := map[ecs.Id]int{a.Id: 1, c.Id: 3}
	if len(gold) != len(want) || gold[a.Id] != 1 || gold[c.Id] != 3 {
		t.Errorf("EcsItems = %v, want %v", gold, want)
	}
}
