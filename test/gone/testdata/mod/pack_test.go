package demo

import (
	"bytes"
	"errors"
	"testing"

	"ecs"
	"goex/gobex"
)

// A save is packed: live entities are renumbered without holes, refs follow
// them, and a ref to a freed entity is saved as InvalidId. Before packing, a
// freed slot came back from a load with generation 0, so the first Make
// after the load revived stale refs to it.
func TestSavePacksIdsAndRefs(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	dead := d.DemoEntity.Make()
	alive := d.DemoEntity.Make()
	alive.Data.Gold = 7
	l := NewLinkWorld()
	toDead := l.Linker.Make()
	toDead.Link.To = dead.Ref()
	toAlive := l.Linker.Make()
	toAlive.Link.To = alive.Ref()
	if !d.DemoEntity.Free(dead) {
		t.Fatal("Free failed")
	}

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d, l); err != nil {
		t.Fatalf("Save: %v", err)
	}
	// Save packs the live worlds in place (D60): the entity left is number
	// 1 and the refs follow it; the ref to the freed one is InvalidId.
	// Entity values taken before Save (toAlive, alive) are stale now.
	var live []ecs.Id
	for e := range d.DemoEntity.Enum() {
		live = append(live, e.Id)
	}
	if len(live) != 1 || live[0].GetId() != 1 || live[0].GetGeneration() != alive.Id.GetGeneration() {
		t.Fatalf("live DemoEntity ids after Save %v, want one entity packed to number 1", live)
	}
	liveRefs, liveInvalid := 0, 0
	for e := range l.Linker.Enum() {
		switch got, ok := e.Link.To.Load(); {
		case e.Link.To.Id == ecs.InvalidId:
			liveInvalid++
		case ok && got.Data.Gold == 7 && e.Link.To.Id == live[0]:
			liveRefs++
		default:
			t.Fatalf("live ref after Save = %v", e.Link.To.Id)
		}
	}
	if liveRefs != 1 || liveInvalid != 1 {
		t.Fatalf("live refs after Save: %d resolved, %d InvalidId; want 1 and 1", liveRefs, liveInvalid)
	}
	_ = toAlive

	d.Destroy()
	l.Destroy()
	ld, ll := NewDemoWorld(), NewLinkWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), ld, ll); err != nil {
		t.Fatalf("Load: %v", err)
	}
	var ids []ecs.Id
	for e := range ld.DemoEntity.Enum() {
		ids = append(ids, e.Id)
	}
	if len(ids) != 1 || ids[0].GetId() != 1 {
		t.Fatalf("loaded DemoEntity ids %v, want one entity packed to number 1", ids)
	}

	// Spawn into the loaded world: the freed slot must not come back.
	ld.DemoEntity.SetFreeDelay(0)
	for range 4 {
		ld.DemoEntity.Make()
	}

	resolved, invalid := 0, 0
	for e := range ll.Linker.Enum() {
		if e.Link.To.Id == ecs.InvalidId {
			invalid++
			continue
		}
		got, ok := e.Link.To.Load()
		if !ok || got.Data.Gold != 7 {
			t.Fatalf("ref to the live entity = %+v, %v; want Gold 7", got, ok)
		}
		resolved++
	}
	if resolved != 1 || invalid != 1 {
		t.Fatalf("resolved %d refs, %d InvalidId; want 1 and 1", resolved, invalid)
	}
}

// A storage saved on its own is packed as well.
func TestStorageSavePacks(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewDemoWorld()
	a := w.DemoEntity.Make()
	b := w.DemoEntity.Make()
	b.Data.Gold = 3
	w.DemoEntity.Free(a)

	var buf bytes.Buffer
	if err := w.DemoEntity.Save(gobex.NewEncoder(&buf)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	w.Destroy()
	lw := NewDemoWorld()
	if err := lw.DemoEntity.Load(gobex.NewDecoder(&buf)); err != nil {
		t.Fatalf("Load: %v", err)
	}
	n := 0
	for e := range lw.DemoEntity.Enum() {
		n++
		if e.Id.GetId() != 1 || e.Data.Gold != 3 {
			t.Fatalf("loaded %v Gold %d; want number 1, Gold 3", e.Id, e.Data.Gold)
		}
	}
	if n != 1 {
		t.Fatalf("loaded %d entities, want 1", n)
	}
}

// onLoadCalls counts MultiWorld.OnLoad calls; onLoadErr is what it returns.
var (
	onLoadCalls int
	onLoadErr   error
	onLoadLen   int
)

// OnLoad makes MultiWorld an ecs.LoadHook.
func (w *MultiWorld) OnLoad() error {
	onLoadCalls++
	onLoadLen = w.Alpha.Len()
	return onLoadErr
}

func TestLoadHook(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewMultiWorld()
	w.Alpha.Make()
	w.Alpha.Make()
	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), w); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data := buf.Bytes()
	w.Destroy()
	lm := NewMultiWorld()

	onLoadCalls, onLoadErr, onLoadLen = 0, nil, 0
	if err := ecs.Load(gobex.NewDecoder(bytes.NewReader(data)), lm); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if onLoadCalls != 1 || onLoadLen != 2 {
		t.Fatalf("OnLoad calls %d, saw %d alphas; want 1 call after the data is loaded (2)", onLoadCalls, onLoadLen)
	}

	onLoadErr = errors.New("hook failed")
	defer func() { onLoadErr = nil }()
	if err := ecs.Load(gobex.NewDecoder(bytes.NewReader(data)), lm); !errors.Is(err, onLoadErr) {
		t.Fatalf("Load error = %v, want the OnLoad error", err)
	}
}

// Save packs every world in place, the temporary ones too (D60): a world
// that is not saved keeps working refs into the packed world, and its own
// storages are packed as well.
func TestSavePacksTemporaryWorlds(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	l := NewLinkWorld()
	dead := d.DemoEntity.Make()
	alive := d.DemoEntity.Make()
	alive.Data.Gold = 9
	gap := l.Linker.Make()
	keep := l.Linker.Make()
	keep.Link.To = alive.Ref()
	keep.Link.Gens = []ecs.Ref[DemoEntity]{alive.Ref(), dead.Ref()}
	d.DemoEntity.Free(dead)
	l.Linker.Free(gap)

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d); err != nil {
		t.Fatalf("Save: %v", err)
	}
	n := 0
	for e := range l.Linker.Enum() {
		n++
		if e.Id.GetId() != 1 {
			t.Errorf("temporary Linker id %v, want number 1", e.Id)
		}
		got, ok := e.Link.To.Load()
		if !ok || got.Data.Gold != 9 || e.Link.To.Id.GetId() != 1 {
			t.Errorf("temporary ref after Save = %v (%v); want the live entity, number 1", e.Link.To.Id, ok)
		}
		if len(e.Link.Gens) != 2 || e.Link.Gens[0] != e.Link.To || e.Link.Gens[1].Id != ecs.InvalidId {
			t.Errorf("temporary ref slice after Save = %v", e.Link.Gens)
		}
	}
	if n != 1 {
		t.Fatalf("%d Linkers after Save, want 1", n)
	}
}
