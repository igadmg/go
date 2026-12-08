package demo

import (
	"bytes"
	"errors"
	"testing"

	"ecs"
	"goex/gobex"
)

func newLinked(t *testing.T) (*DemoWorld, *LinkWorld, DemoEntity, Linker) {
	t.Helper()
	d := NewDemoWorld()
	target := d.DemoEntity.Make()
	target.Data.Gold = 7
	l := NewLinkWorld()
	link := l.Linker.Make()
	link.Link.To = target.Ref()
	return d, l, target, link
}

// Only the worlds passed to ecs.Save are saved. A reference into a world
// that is not saved is written as InvalidId; the live world keeps it (the
// pack before the save rewrites it to the target's new id).
func TestSaveTemporaryWorld(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d, l, _, link := newLinked(t)

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), l); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if e, ok := link.Link.To.Load(); !ok || e.Data.Gold != 7 {
		t.Fatal("Save lost the reference in the live world")
	}

	d.Destroy()
	l.Destroy()
	loaded := NewLinkWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), loaded); err != nil {
		t.Fatalf("Load: %v", err)
	}
	n := 0
	for e := range loaded.Linker.Enum() {
		n++
		if e.Link.To.Id != ecs.InvalidId {
			t.Fatalf("ref into the unsaved DemoWorld loaded as %v, want InvalidId", e.Link.To.Id)
		}
		if _, ok := e.Link.To.Load(); ok {
			t.Fatal("ref into the unsaved DemoWorld resolved after load")
		}
	}
	if n != 1 {
		t.Fatalf("loaded %d linkers, want 1", n)
	}
	_ = d
}

// Worlds saved together keep the references between them, and Load takes
// the worlds in any order.
func TestSaveWorldsTogether(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d, l, _, _ := newLinked(t)

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d, l); err != nil {
		t.Fatalf("Save: %v", err)
	}

	d.Destroy()
	l.Destroy()
	ld, ll := NewDemoWorld(), NewLinkWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), ll, ld); err != nil {
		t.Fatalf("Load: %v", err)
	}
	for e := range ll.Linker.Enum() {
		got, ok := e.Link.To.Load()
		if !ok || got.Data.Gold != 7 {
			t.Fatalf("ref between saved worlds = %+v, %v; want Gold 7", got, ok)
		}
	}
	if ld.DemoEntity.Len() != 1 {
		t.Fatalf("DemoEntity.Len = %d, want 1", ld.DemoEntity.Len())
	}
}

func TestSaveLoadWorldMismatch(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d, l, _, _ := newLinked(t)

	if err := ecs.Save(gobex.NewEncoder(new(bytes.Buffer)), l, l); err == nil {
		t.Error("Save with the same world twice succeeded")
	}

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d, l); err != nil {
		t.Fatalf("Save: %v", err)
	}
	saved := buf.Bytes()

	// Fewer worlds than saved, or a world that was not saved: rejected
	// before any world is touched.
	d.Destroy()
	l.Destroy()
	ll := NewLinkWorld()
	keep := ll.Linker.Make()
	if err := ecs.Load(gobex.NewDecoder(bytes.NewReader(saved)), ll); !errors.Is(err, ecs.ErrInvalidSave) {
		t.Fatalf("Load into a subset of the saved worlds: error %v, want ErrInvalidSave", err)
	}
	if ll.Linker.Len() != 1 || !(Linker{}).EcsRelease(keep.Id) {
		t.Fatal("rejected Load modified the world")
	}
	if err := ecs.Load(gobex.NewDecoder(bytes.NewReader(saved)), ll, NewMultiWorld()); !errors.Is(err, ecs.ErrInvalidSave) {
		t.Fatalf("Load into a world that was not saved: error %v, want ErrInvalidSave", err)
	}
}

// New<World>() creates every storage of the world, so a storage that has
// never had Make called on it enumerates, queries, saves and loads as empty.
func TestEmptyStorageInWorld(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewMultiWorld()
	if w.Beta.Len() != 0 {
		t.Fatalf("Beta.Len() = %d, want 0", w.Beta.Len())
	}
	for range w.Beta.Enum() {
		t.Fatal("Beta.Enum() yielded an entity of an empty storage")
	}
	w.Alpha.Make()
	n := 0
	for range w.SharedQuery() {
		n++
	}
	if n != 1 {
		t.Fatalf("SharedQuery rows = %d, want 1", n)
	}

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), w); err != nil {
		t.Fatalf("Save: %v", err)
	}
	w.Destroy()
	loaded := NewMultiWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), loaded); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Alpha.Len() != 1 || loaded.Beta.Len() != 0 {
		t.Fatalf("loaded Alpha/Beta = %d/%d, want 1/0", loaded.Alpha.Len(), loaded.Beta.Len())
	}

	s := NewBetaStorage()
	for range s.Enum() {
		t.Fatal("NewBetaStorage().Enum() yielded an entity")
	}
}

// A world has the storages it declares and no other (D65): LinkWorld does
// not declare DemoEntity, so it has no storage of it, and saves only Linker
// and Squaddie.
func TestUndeclaredEntityHasNoStorage(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	l := NewLinkWorld()
	if s := ecs.StorageFor(l.EcsWorldId(), _DemoEntityType.Id); s != nil {
		t.Fatalf("LinkWorld has a storage of DemoEntity (%T), which it does not declare", s)
	}
	storages := l.EcsStorages()
	if len(storages) != 2 {
		t.Fatalf("LinkWorld saves %d storages, want 2 (Linker, Squaddie)", len(storages))
	}
}
