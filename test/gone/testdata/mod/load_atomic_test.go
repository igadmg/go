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
		if got, ok := (DemoEntityRef{Id: keep.Id}).Get(); !ok || got.Data.Gold != 42 {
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
// ErrInvalidSave, not an allocation sized by that number.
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
	if err := w.Overlay.Load(gobex.NewDecoder(&buf)); !errors.Is(err, ecs.ErrInvalidSave) {
		t.Fatalf("Load = %v, want ErrInvalidSave", err)
	}
	if !w.Overlay.IsCurrent(keep.Id) || w.Overlay.EntitiesCount() != 1 {
		t.Fatal("a rejected storage load changed the storage")
	}
}
