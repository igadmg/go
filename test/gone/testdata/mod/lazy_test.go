package demo

import (
	"testing"

	"ecs"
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
	e.Data = &DemoComponent{Gold: 5}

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

	id := ecs.FindTypeIdByName("demo.DemoEntity")
	if id == ecs.InvalidType {
		t.Fatal("DemoEntity was not registered")
	}
	if got, want := ecs.RegisteredTypeName(id), "demo.DemoEntity"; got != want {
		t.Fatalf("RegisteredTypeName(%d) = %q, want %q", id, got, want)
	}
}
