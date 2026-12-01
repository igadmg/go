package demo

import "testing"

// TestMakeBlock checks the block form of Make: Make(n) allocates n contiguous
// entities in one storage record, and the whole block is enumerated as normal
// entities.
func TestMakeBlock(t *testing.T) {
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
	if _, ok := secondRef.Get(); !ok {
		t.Fatal("block member ref went stale after a rejected Free")
	}

	if !w.DemoEntity.Free(start) {
		t.Fatal("Free of the first block member failed")
	}
	if w.DemoEntity.Free(start) {
		t.Fatal("double Free of a block succeeded")
	}
	if _, ok := secondRef.Get(); ok {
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
	if _, ok := secondRef.Get(); ok {
		t.Fatal("ref to the old block resolves into the reused block")
	}
}
