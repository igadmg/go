package demo

import (
	"bytes"
	"slices"
	"testing"

	"ecs"
	"goex/gobex"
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
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewDemoWorld()

	e := w.DemoEntity.Make()
	e.Data.Gold = 5

	rows := slices.Collect(w.DemoQuery())
	if got, want := len(rows), 1; got != want {
		t.Fatalf("query Len() = %d, want %d", got, want)
	}
	for _, row := range rows {
		if row.Id != e.Id {
			t.Fatalf("query row Id = %v, want %v", row.Id, e.Id)
		}
		if row.Data == nil || row.Data.Gold != 5 {
			t.Fatalf("query row Data = %+v, want Gold=5", row.Data)
		}
		if row.When == nil {
			t.Fatal("imported component time.Time was not allocated")
		}
	}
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
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewDemoWorld()

	e := w.DemoEntity.Make()
	e.Data.Gold = 5

	ref := e.Ref()
	if _, ok := ref.Load(); !ok {
		t.Fatal("fresh ref did not resolve")
	}
	if !(DemoEntity{}).EcsRelease(ref.Id) {
		t.Fatal("Release returned false for a current ref")
	}
	if _, ok := ref.Load(); ok {
		t.Fatal("stale ref resolved after Release")
	}
	if (DemoEntity{}).EcsRelease(ref.Id) {
		t.Fatal("second Release returned true")
	}

	e2 := w.DemoEntity.Make()
	if _, ok := e2.Ref().Load(); !ok {
		t.Fatal("new ref did not resolve")
	}
	if e2.Data.Gold != 0 {
		t.Fatalf("reused component = %d, want 0", e2.Data.Gold)
	}
	if _, ok := ref.Load(); ok {
		t.Fatal("stale ref resolved after id reuse")
	}
	if got, want := w.DemoEntity.Len(), 1; got != want {
		t.Fatalf("Len = %d, want %d", got, want)
	}

	rows := slices.Collect(w.DemoQuery())
	if got, want := len(rows), 1; got != want {
		t.Fatalf("query Len = %d, want %d", got, want)
	}

	e3 := w.DemoEntity.Make()
	ref3 := e3.Ref()
	if got, ok := ref3.Load(); !ok || got.Id != e3.Id {
		t.Fatalf("Get() = (%v, %v), want id %v", got, ok, e3.Id)
	}
	if !(DemoEntity{}).EcsRelease(ref3.Id) {
		t.Fatal("Release() returned false")
	}
	if (DemoEntity{}).EcsRelease(ref3.Id) {
		t.Fatal("second Release() returned true")
	}
}

func TestPackageDescriptors(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	RegisterWorld()

	if EcsPackage == nil {
		t.Fatal("EcsPackage is nil")
	}
	if got, want := EcsPackage.Name(), "gone.test/demo"; got != want {
		t.Fatalf("package Name() = %q, want %q", got, want)
	}
	if got, want := EcsPackage.EntityTypeNames(), []string{"gone.test/demo.Alpha", "gone.test/demo.Beta", "gone.test/demo.Button", "gone.test/demo.DeepScreen", "gone.test/demo.DemoEntity", "gone.test/demo.ImportedData", "gone.test/demo.Knob", "gone.test/demo.Linker", "gone.test/demo.Overlay", "gone.test/demo.PairEntity", "gone.test/demo.PlainScreen", "gone.test/demo.ShadowEntity", "gone.test/demo.Squaddie", "gone.test/demo.SubScreen", "gone.test/demo.TempEntity", "gone.test/demo.Watcher"}; !slices.Equal(got, want) {
		t.Fatalf("EntityTypeNames() = %v, want %v", got, want)
	}

	d, ok := EcsPackage.TypeDescByName("gone.test/demo.DemoEntity")
	if !ok {
		t.Fatal("DemoEntity descriptor missing")
	}
	if d.Kind != ecs.KindArchetype {
		t.Fatalf("DemoEntity kind = %v, want archetype", d.Kind)
	}
	if len(d.Fields) != 2 || d.Fields[0].Name != "Data" || d.Fields[0].Type != "*DemoComponent" {
		t.Fatalf("DemoEntity fields = %+v", d.Fields)
	}
	if !d.Fields[0].Flags.Has(ecs.FlagRef|ecs.FlagSave) || d.Fields[1].Flags != 0 {
		t.Fatalf("DemoEntity flags = %+v", d.Fields)
	}

	comp, ok := EcsPackage.TypeDescByName("gone.test/demo.DemoComponent")
	if !ok {
		t.Fatal("DemoComponent descriptor missing")
	}
	if len(comp.Fields) != 2 || !comp.Fields[0].Flags.Has(ecs.FlagA) || !comp.Fields[0].Flags.Has(ecs.FlagDto) {
		t.Fatalf("DemoComponent flags = %+v", comp.Fields)
	}

	q, ok := EcsPackage.TypeDescByName("gone.test/demo.DemoQuery")
	if !ok {
		t.Fatal("DemoQuery descriptor missing")
	}
	if q.Kind != ecs.KindQuery {
		t.Fatalf("DemoQuery kind = %v, want query", q.Kind)
	}
	if len(q.Fields) != 2 || !q.Fields[1].Flags.Has(ecs.FlagOptional) {
		t.Fatalf("DemoQuery fields = %+v", q.Fields)
	}

	w := NewDemoWorld()
	e := w.DemoEntity.Make()
	if got := len(e.EcsFields()); got != 2 {
		t.Fatalf("EcsFields() len = %d, want 2", got)
	}
	if w.DemoEntity.EcsDesc() != d {
		t.Fatal("storage EcsDesc() is not the package descriptor")
	}
}

func TestSaveLoad(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewDemoWorld()
	e := w.DemoEntity.Make()
	e.Data.Gold = 42
	e.When = nil // not needed for this storage round-trip

	var buf bytes.Buffer
	if err := w.Save(gobex.NewEncoder(&buf)); err != nil {
		t.Fatalf("Save: %v", err)
	}

	w.Destroy()
	loaded := NewDemoWorld()
	if err := loaded.Load(gobex.NewDecoder(&buf)); err != nil {
		t.Fatalf("Load: %v", err)
	}

	rows := slices.Collect(loaded.DemoQuery())
	if got, want := len(rows), 1; got != want {
		t.Fatalf("query Len = %d, want %d", got, want)
	}
	for _, row := range rows {
		// A load reissues ids (D61): the one entity is #1 of the pack
		// generation, 14 or 15 (D76).
		if want := e.Id.SetId(1).SetGeneration(row.Id.GetGeneration()); row.Id != want || row.Id.GetGeneration() < 14 {
			t.Fatalf("loaded id = %v, want #1 of a pack generation (%v)", row.Id, want)
		}
		if row.Data == nil || row.Data.Gold != 42 {
			t.Fatalf("loaded Data = %+v, want Gold=42", row.Data)
		}
	}

	// A ref decoded from a save has only its Id (store is not serialized).
	// Get and Release both resolve the storage from the Id's world and type.
	ref := ecs.MakeRef[DemoEntity](rows[0].Id)
	if got, ok := ref.Load(); !ok || got.Data.Gold != 42 {
		t.Fatalf("Get on a store-less ref = %+v, %v", got, ok)
	}
	if !(DemoEntity{}).EcsRelease(ref.Id) {
		t.Fatal("Release on a store-less ref returned false")
	}
	if n := loaded.DemoEntity.Len(); n != 0 {
		t.Fatalf("Len after Release = %d, want 0", n)
	}
}

func TestWorldRegistry(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewDemoWorld()
	e := w.DemoEntity.Make()
	if got := e.Id.GetWorld(); got != _DemoWorldId {
		t.Fatalf("entity world = %d, want %d", got, _DemoWorldId)
	}
	if name, ok := ecs.WorldName(_DemoWorldId); !ok || name != "gone.test/demo.DemoWorld" {
		t.Fatalf("WorldName(%d) = %q, %v", _DemoWorldId, name, ok)
	}
}

func TestLocalCrossEntityQuery(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewMultiWorld()
	w.Alpha.Make()
	w.Beta.Make()

	n := 0
	for range w.SharedQuery() {
		n++
	}
	if n != 2 {
		t.Fatalf("SharedQuery rows = %d, want 2", n)
	}
}

func TestDemoFlags(t *testing.T) {
	var f DemoFlags
	f = f.SetVisible(true).SetLevel(9).SetCount(1<<56 + 5) // Count is 56 bits wide: truncated
	if !f.GetVisible() || f.GetLevel() != 9 || f.GetCount() != 5 {
		t.Fatalf("got visible=%v level=%d count=%d", f.GetVisible(), f.GetLevel(), f.GetCount())
	}
	if want := uint64(1)<<63 | 9<<56 | 5; f.Value != want {
		t.Fatalf("Value = %#x, want %#x", f.Value, want)
	}
	if DemoFlags_Level_Bits != 4 || DemoFlags_Level_Shift != 56 || DemoFlags_Level_Mask != 0xF<<56 {
		t.Fatal("unexpected Level constants")
	}
	f = f.SetLevel(0x1F) // truncated to 4 bits, neighbours untouched
	if f.GetLevel() != 0xF || !f.GetVisible() || f.GetCount() != 5 {
		t.Fatalf("SetLevel leaked: %#x", f.Value)
	}
	if f.SetVisible(false).Value != f.Value&^DemoFlags_Visible_Mask {
		t.Fatal("SetVisible(false) changed other bits")
	}
}
