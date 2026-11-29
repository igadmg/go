package demo

import (
	"testing"

	"ecs"
	"gone.test/demo/other"
)

func TestLazy(t *testing.T) {
	d := NewDemoLazy(5)

	if got, want := d.Name(), "demo"; got != want {
		t.Fatalf("Name() = %q, want %q", got, want)
	}
	if got, want := d.Count(), 5; got != want {
		t.Fatalf("Count() = %d, want %d", got, want)
	}

	d.SetCount(9)
	if got, want := d.Count(), 9; got != want {
		t.Fatalf("Count() after set = %d, want %d", got, want)
	}
	if ref := d.CountRef(); ref == nil || *ref != 9 {
		t.Fatalf("CountRef() = %v, want 9", ref)
	}

	d.ResetCount()
	if got, want := d.Count(), 5; got != want {
		t.Fatalf("Count() after reset = %d, want %d", got, want)
	}

	var items []string
	for v := range d.ItemsSeq() {
		items = append(items, v)
	}
	if len(items) != 2 || items[0] != "a" || items[1] != "b" {
		t.Fatalf("ItemsSeq() = %v, want [a b]", items)
	}

	s, n := d.Pair()
	if s != "pair" || n != 5 {
		t.Fatalf("Pair() = %q, %d; want pair, 5", s, n)
	}
	d.SetPair("x", 7)
	if s, n := d.Pair(); s != "x" || n != 7 {
		t.Fatalf("Pair() after set = %q, %d; want x, 7", s, n)
	}
}

func TestDemoQuery(t *testing.T) {
	w := new(DemoWorld)

	e := w.DemoEntity.Make()
	e.Data.Gold = 5

	q := NewDemoQueryStorage()
	q.CollectDemoEntity(w.DemoEntity)

	if got, want := q.Len(), 1; got != want {
		t.Fatalf("query Len() = %d, want %d", got, want)
	}
	q.Each(func(row DemoQuery) {
		if row.Id != e.Id {
			t.Fatalf("query row Id = %v, want %v", row.Id, e.Id)
		}
		if row.Data == nil || row.Data.Gold != 5 {
			t.Fatalf("query row Data = %+v, want Gold=5", row.Data)
		}
		if row.When == nil {
			t.Fatal("imported component time.Time was not allocated")
		}
	})
}

func TestRegisterWorld(t *testing.T) {
	RegisterWorld()

	demoID := ecs.FindTypeIdByName("gone.test/demo.DemoEntity")
	if demoID == ecs.InvalidType {
		t.Fatal("DemoEntity was not registered")
	}
	if got, want := ecs.RegisteredTypeName(demoID), "gone.test/demo.DemoEntity"; got != want {
		t.Fatalf("RegisteredTypeName(%d) = %q, want %q", demoID, got, want)
	}

	// Import other for its init; its entity must get a different global id.
	_ = other.NewThingStorage()
	otherID := ecs.FindTypeIdByName("gone.test/demo/other.Thing")
	if otherID == ecs.InvalidType {
		t.Fatal("other.Thing was not registered")
	}
	if otherID == demoID {
		t.Fatalf("type ids collide: DemoEntity=%d other.Thing=%d", demoID, otherID)
	}
}

func TestLifecycle(t *testing.T) {
	w := new(DemoWorld)

	e := w.DemoEntity.Make()
	e.Data.Gold = 5

	ref := w.DemoEntity.Ref(e)
	if !w.DemoEntity.IsCurrent(e) {
		t.Fatal("fresh entity is not current")
	}
	if !w.DemoEntity.Free(e) {
		t.Fatal("Free returned false for a current entity")
	}
	if w.DemoEntity.IsCurrent(e) {
		t.Fatal("freed entity is still current")
	}
	if _, ok := w.DemoEntity.Resolve(ref); ok {
		t.Fatal("stale ref resolved after Free")
	}
	if w.DemoEntity.Free(e) {
		t.Fatal("second Free returned true")
	}

	e2 := w.DemoEntity.Make()
	if !w.DemoEntity.IsCurrent(e2) {
		t.Fatal("new entity is not current")
	}
	if e2.Data.Gold != 0 {
		t.Fatalf("reused component = %d, want 0", e2.Data.Gold)
	}
	if _, ok := w.DemoEntity.Resolve(ref); ok {
		t.Fatal("stale ref resolved after id reuse")
	}
	if !w.DemoEntity.IsCurrent(e2) {
		t.Fatal("new entity became stale")
	}
	if got, want := w.DemoEntity.Len(), 1; got != want {
		t.Fatalf("Len = %d, want %d", got, want)
	}

	q := NewDemoQueryStorage()
	q.CollectDemoEntity(w.DemoEntity)
	if got, want := q.Len(), 1; got != want {
		t.Fatalf("query Len = %d, want %d", got, want)
	}

	e3 := w.DemoEntity.Make()
	ref3 := w.DemoEntity.Ref(e3)
	if got, ok := w.DemoEntity.Load(ref3); !ok || got.Id != e3.Id {
		t.Fatalf("Load(ref) = (%v, %v), want id %v", got, ok, e3.Id)
	}
	if !w.DemoEntity.Release(ref3) {
		t.Fatal("Release(ref) returned false")
	}
	if w.DemoEntity.Release(ref3) {
		t.Fatal("second Release(ref) returned true")
	}
}
