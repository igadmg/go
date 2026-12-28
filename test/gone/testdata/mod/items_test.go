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

// ecs.Interface takes the entity of an id from its storage by EcsItem.
func TestInterface(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewDemoWorld()

	a, b := w.DemoEntity.Make(), w.DemoEntity.Make()
	b.Data.Gold = 2
	type reffer interface{ Ref() ecs.Ref[DemoEntity] }
	r, ok := ecs.Interface[reffer](b.Id)
	if !ok || r.Ref().Get().Data.Gold != 2 {
		t.Errorf("Interface = %v, %v; want the entity %v", r, ok, b.Id)
	}
	if e, ok := ecs.Interface[DemoEntity](b.Id.Store()); !ok || e.Id != b.Id {
		t.Errorf("Interface of a stored id = %v, %v; want the entity %v", e, ok, b.Id)
	}
	if _, ok := ecs.Interface[error](b.Id); ok {
		t.Error("Interface of a type that the entity does not implement")
	}
	w.DemoEntity.Free(a)
	if _, ok := ecs.Interface[reffer](a.Id); ok {
		t.Error("Interface of a freed entity")
	}
	n := testing.AllocsPerRun(100, func() { ecs.Interface[reffer](b.Id) })
	for range 1000 {
		w.DemoEntity.Make()
	}
	if m := testing.AllocsPerRun(100, func() { ecs.Interface[reffer](b.Id) }); m > n {
		t.Errorf("Interface allocates %v times among 1000 entities, %v among one", m, n)
	}
}
