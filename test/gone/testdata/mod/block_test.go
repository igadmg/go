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
