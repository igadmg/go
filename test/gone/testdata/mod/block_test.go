package demo

import (
	"bytes"
	"testing"

	"ecs"
	"goex/gobex"
)

// TestMakeBlock checks the block form of Make: Make(n) allocates n contiguous
// entities in one storage record, and the whole block is enumerated as normal
// entities.
func TestMakeBlock(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	const n = 8
	w := NewDemoWorld()
	start := w.DemoEntity.Make(n)
	if start.Id.IsNull() {
		t.Fatal("Make(8) returned a null id")
	}

	count := 0
	for e := range w.DemoEntity.Enum() {
		if e.Data == nil {
			t.Fatal("block member has no component")
		}
		e.Data.Gold = count + 1
		count++
	}
	if count != n {
		t.Fatalf("enumerated %d block members, want %d", count, n)
	}
	if got := w.DemoEntity.Len(); got != n {
		t.Fatalf("Len() = %d, want %d", got, n)
	}

	base := start.Id.GetIndex()
	for i := range n {
		e := w.DemoEntity.entityAt(start.Id.MakeId(start.Id.GetId() + uint64(i)))
		if e.Data == nil || e.Data.Gold != i+1 {
			t.Fatalf("member %d: Data = %+v", i, e.Data)
		}
		if got := e.Id.GetIndex(); got != base+i {
			t.Fatalf("member %d index = %d, want %d", i, got, base+i)
		}
	}
}

func TestMakeBlockSize(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewDemoWorld()
	defer func() {
		if recover() == nil {
			t.Fatal("Make(0) did not panic")
		}
	}()
	w.DemoEntity.Make(0)
}

// TestFreeBlock checks that a block is freed through its first entity: the
// whole block leaves Enum/Len, its components are cleared, refs to any member
// go stale, and other members or a second Free free nothing.
func TestFreeBlock(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	const n = 4
	w := NewDemoWorld()
	single := w.DemoEntity.Make()
	// The test checks reuse of the freed range: no free delay.
	w.DemoEntity.SetFreeDelay(0)
	start := w.DemoEntity.Make(n)
	second := w.DemoEntity.entityAt(start.Id.MakeId(start.Id.GetId() + 1))
	second.Data.Gold = 42
	secondRef := second.Ref()

	if w.DemoEntity.Free(second) {
		t.Fatal("Free of a block member other than the first succeeded")
	}
	if _, ok := secondRef.Load(); !ok {
		t.Fatal("block member ref went stale after a rejected Free")
	}

	if !w.DemoEntity.Free(start) {
		t.Fatal("Free of the first block member failed")
	}
	if w.DemoEntity.Free(start) {
		t.Fatal("double Free of a block succeeded")
	}
	if _, ok := secondRef.Load(); ok {
		t.Fatal("ref to a member of a freed block still resolves")
	}
	if got := w.DemoEntity.Len(); got != 1 {
		t.Fatalf("Len() = %d after freeing the block, want 1", got)
	}
	for e := range w.DemoEntity.Enum() {
		if e.Id != single.Id {
			t.Fatalf("Enum yields %v from a freed block", e.Id)
		}
	}
	if got := second.Data.Gold; got != 0 {
		t.Fatalf("component of a freed block member = %d, want cleared", got)
	}

	// The freed range is reused by the next block of the same size; old refs
	// stay stale.
	again := w.DemoEntity.Make(n)
	if again.Id.GetId() != start.Id.GetId() {
		t.Fatalf("block range not reused: %v, freed %v", again.Id, start.Id)
	}
	if _, ok := secondRef.Load(); ok {
		t.Fatal("ref to the old block resolves into the reused block")
	}
}

// TestBlockSaveLoad checks that a block made by Make(n) is still a block
// after ecs.Save/ecs.Load (save format 4): its members keep their data and
// the refs to them, and Free of its first entity frees the whole block.
// Ordinary entities before and after the block and a freed block are mixed
// in, so the packed layout is not trivial.
func TestBlockSaveLoad(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	d.DemoEntity.SetFreeDelay(0)
	before := d.DemoEntity.Make()
	before.Data.Gold = 100
	gone := d.DemoEntity.Make(3)
	const n = 4
	start := d.DemoEntity.Make(n)
	for i := range n {
		e := d.DemoEntity.entityAt(start.Id.MakeId(start.Id.GetId() + uint64(i)))
		e.Data.Gold = i + 1
	}
	after := d.DemoEntity.Make()
	after.Data.Gold = 200
	if !d.DemoEntity.Free(gone) {
		t.Fatal("Free of the first block failed")
	}

	l := NewLinkWorld()
	link := l.Linker.Make()
	third := d.DemoEntity.entityAt(start.Id.MakeId(start.Id.GetId() + 2))
	link.Link.To = third.Ref()

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d, l); err != nil {
		t.Fatalf("Save: %v", err)
	}
	d.Destroy()
	l.Destroy()
	ld, ll := NewDemoWorld(), NewLinkWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), ld, ll); err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got, want := ld.DemoEntity.Len(), n+2; got != want {
		t.Fatalf("loaded Len() = %d, want %d", got, want)
	}
	golds := map[int]bool{}
	var first DemoEntity
	for e := range ld.DemoEntity.Enum() {
		golds[e.Data.Gold] = true
		if e.Data.Gold == 1 {
			first = e
		}
	}
	for _, g := range []int{100, 200, 1, 2, 3, 4} {
		if !golds[g] {
			t.Fatalf("loaded entities miss Gold %d: %v", g, golds)
		}
	}

	var loadedLink Linker
	for e := range ll.Linker.Enum() {
		loadedLink = e
	}
	target, ok := loadedLink.Link.To.Load()
	if !ok || target.Data.Gold != 3 {
		t.Fatalf("ref to a block member after load: ok=%v target=%+v", ok, target.Data)
	}

	second := ld.DemoEntity.entityAt(first.Id.MakeId(first.Id.GetId() + 1))
	if ld.DemoEntity.Free(second) {
		t.Fatal("Free of a loaded block member other than the first succeeded")
	}
	if !ld.DemoEntity.Free(first) {
		t.Fatal("Free of the first loaded block member failed")
	}
	if got := ld.DemoEntity.Len(); got != 2 {
		t.Fatalf("Len() after freeing the loaded block = %d, want 2", got)
	}
	if _, ok := loadedLink.Link.To.Load(); ok {
		t.Fatal("ref to a member of a freed loaded block is still valid")
	}

	// New entities after a load do not collide with the restored ones.
	e := ld.DemoEntity.Make()
	b := ld.DemoEntity.Make(2)
	if e.Id == b.Id || ld.DemoEntity.Len() != 5 {
		t.Fatalf("Make after load: e=%v block=%v Len=%d", e.Id, b.Id, ld.DemoEntity.Len())
	}
}

// DF13: a freed block is a window of ids; smaller blocks are cut from it,
// and their members come with cleared components.
func TestMakeBlocksInFreedWindow(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewDemoWorld()
	w.DemoEntity.SetFreeDelay(0)
	big := w.DemoEntity.Make(10)
	for e := range w.DemoEntity.Enum() {
		e.Data.Gold = 9
	}
	if !w.DemoEntity.Free(big) {
		t.Fatal("Free(block) failed")
	}

	a := w.DemoEntity.Make(4)
	b := w.DemoEntity.Make(6)
	// Shortest fit: a new instance of the world inherits the free windows
	// of the instances other tests destroyed (D48), so the blocks may land
	// in one of those; where they are cut is covered by the ecs unit tests.
	// Wherever they land, they must not overlap, and their members come
	// with cleared components.
	if a0, b0 := a.Id.GetId(), b.Id.GetId(); a0 < b0+6 && b0 < a0+4 {
		t.Fatalf("blocks at %d (4) and %d (6) overlap", a0, b0)
	}
	count := 0
	for e := range w.DemoEntity.Enum() {
		if e.Data == nil || e.Data.Gold != 0 {
			t.Fatalf("member %v of a block in a freed window: Data = %+v, want cleared", e.Id, e.Data)
		}
		count++
	}
	if count != 10 || w.DemoEntity.Len() != 10 {
		t.Fatalf("enumerated %d, Len %d; want 10", count, w.DemoEntity.Len())
	}
	if _, ok := ecs.MakeRef[DemoEntity](big.Id).Load(); ok {
		t.Fatal("a ref to the freed block resolves to the new one")
	}
}
