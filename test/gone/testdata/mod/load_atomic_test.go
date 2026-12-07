package demo

import (
	"bytes"
	"errors"
	"testing"

	"ecs"
	"goex/gobex"
)

// DF6: a save that breaks off in the middle leaves every world as it was.
// The demo world is read in full before the link world fails, so before
// the fix the demo world was already replaced and the link world reset.
func TestLoadBrokenSaveChangesNothing(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d, l := NewDemoWorld(), NewLinkWorld()
	for range 3 {
		d.DemoEntity.Make().Data.Gold = 1
	}
	link := l.Linker.Make()
	link.Link.To = d.DemoEntity.Make().Ref()

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d, l); err != nil {
		t.Fatalf("Save: %v", err)
	}
	saved := buf.Bytes()

	d.Destroy()
	l.Destroy()
	ld, ll := NewDemoWorld(), NewLinkWorld()
	keep := ld.DemoEntity.Make()
	keep.Data.Gold = 42
	keepLink := ll.Linker.Make()

	for _, cut := range []int{len(saved) - 1, len(saved) - 8, len(saved) * 3 / 4} {
		err := ecs.Load(gobex.NewDecoder(bytes.NewReader(saved[:cut])), ld, ll)
		if err == nil {
			t.Fatalf("Load of %d of %d bytes succeeded", cut, len(saved))
		}
		if n := ld.DemoEntity.EntitiesCount(); n != 1 {
			t.Fatalf("cut %d: demo world has %d entities after a failed load, want 1", cut, n)
		}
		if got, ok := ecs.MakeRef[DemoEntity](keep.Id).Load(); !ok || got.Data.Gold != 42 {
			t.Fatalf("cut %d: the demo entity did not survive a failed load: %+v, %v", cut, got.Data, ok)
		}
		if n := ll.Linker.EntitiesCount(); n != 1 || !ll.Linker.IsCurrent(keepLink.Id) {
			t.Fatalf("cut %d: link world changed by a failed load (%d entities)", cut, n)
		}
	}

	if err := ecs.Load(gobex.NewDecoder(bytes.NewReader(saved)), ld, ll); err != nil {
		t.Fatalf("Load of the whole save: %v", err)
	}
	if n := ld.DemoEntity.EntitiesCount(); n != 4 {
		t.Fatalf("demo world has %d entities after the load, want 4", n)
	}
}

// DF6: an entity number far above the entities in the save is
// ErrInvalidSave, not an allocation sized by that number: a save is dense
// (D61).
func TestLoadRejectsHugeEntityNumber(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewOverlayWorld()
	keep := w.Overlay.Make()

	var buf bytes.Buffer
	enc := gobex.NewEncoder(&buf)
	huge := ecs.MakeIdGen(1<<36, w.Overlay.TypeId(), 1, 0).Allocate()
	for _, v := range []any{[]ecs.Id{huge}, []int(nil), []DemoComponentDto{{}}} {
		if err := enc.Encode(v); err != nil {
			t.Fatalf("Encode: %v", err)
		}
	}
	// The storage section alone, as ecs.Load reads it (D68).
	if _, err := w.Overlay.EcsLoadPrepareNamed(gobex.NewDecoder(&buf), nil, ecs.SaveStorage{}); !errors.Is(err, ecs.ErrInvalidSave) {
		t.Fatalf("EcsLoadPrepareNamed = %v, want ErrInvalidSave", err)
	}
	if !w.Overlay.IsCurrent(keep.Id) || w.Overlay.EntitiesCount() != 1 {
		t.Fatal("a rejected storage load changed the storage")
	}
}

// A save whose header names a world twice, or two worlds under one id, is
// ErrInvalidSave before any world is read: the duplicate would be loaded
// twice and the other passed world left as it was.
func TestLoadRejectsRepeatedWorld(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d, l := NewDemoWorld(), NewLinkWorld()
	d.DemoEntity.Make()

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d, l); err != nil {
		t.Fatalf("Save: %v", err)
	}
	var header ecs.SaveHeader
	if err := gobex.NewDecoder(bytes.NewReader(buf.Bytes())).Decode(&header); err != nil {
		t.Fatalf("Decode header: %v", err)
	}
	if len(header.Worlds) != 2 {
		t.Fatalf("header has %d worlds, want 2", len(header.Worlds))
	}

	sameName := header
	sameName.Worlds = []ecs.SaveWorld{header.Worlds[0], header.Worlds[0]}
	sameId := header
	sameId.Worlds = []ecs.SaveWorld{header.Worlds[0], header.Worlds[1]}
	sameId.Worlds[1].Id = sameId.Worlds[0].Id
	for name, h := range map[string]ecs.SaveHeader{"same name": sameName, "same id": sameId} {
		var bad bytes.Buffer
		if err := gobex.NewEncoder(&bad).Encode(h); err != nil {
			t.Fatalf("Encode: %v", err)
		}
		before := d.DemoEntity.EntitiesCount()
		if err := ecs.Load(gobex.NewDecoder(&bad), d, l); !errors.Is(err, ecs.ErrInvalidSave) {
			t.Errorf("%s: Load = %v, want ErrInvalidSave", name, err)
		}
		if n := d.DemoEntity.EntitiesCount(); n != before {
			t.Errorf("%s: demo world changed by a rejected load: %d entities, want %d", name, n, before)
		}
	}
}

// Load into a destroyed or replaced world instance is an error: the
// storages registered for the world belong to the live instance, so refs
// read from the save would resolve there.
func TestLoadRejectsDeadWorld(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewOverlayWorld()
	d.Overlay.Make()
	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d); err != nil {
		t.Fatalf("Save: %v", err)
	}
	saved := buf.Bytes()

	d.Destroy()
	if err := ecs.Save(gobex.NewEncoder(new(bytes.Buffer)), d); err == nil {
		t.Error("Save of a destroyed world succeeded")
	}
	if err := ecs.Load(gobex.NewDecoder(bytes.NewReader(saved)), d); err == nil {
		t.Error("Load into a destroyed world succeeded")
	}
	live := NewOverlayWorld()
	if err := ecs.Load(gobex.NewDecoder(bytes.NewReader(saved)), d); err == nil {
		t.Error("Load into a replaced world succeeded")
	}
	if n := live.Overlay.EntitiesCount(); n != 0 {
		t.Errorf("live world has %d entities after a load into the old one, want 0", n)
	}
	if err := ecs.Load(gobex.NewDecoder(bytes.NewReader(saved)), live); err != nil {
		t.Fatalf("Load into the live world: %v", err)
	}
	if n := live.Overlay.EntitiesCount(); n != 1 {
		t.Errorf("live world has %d entities after the load, want 1", n)
	}
}
