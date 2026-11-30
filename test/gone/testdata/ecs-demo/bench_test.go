package main

import "testing"

const benchEntities = 10000

func newBenchStore() *MoverStorage {
	store := NewMoverStorage()
	for i := 0; i < benchEntities; i++ {
		e := store.Make()
		e.Name.Value = "mover"
		e.Pos.X = i
		e.Vel.DX = 1
		e.Vel.DY = 1
	}
	return store
}

func BenchmarkMoverStorage(b *testing.B) {
	store := newBenchStore()
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		store.Each(func(e Mover) {
			e.Pos.X += e.Vel.DX
			e.Pos.Y += e.Vel.DY
		})
		n := 0
		for range EachMoverQuery(store) {
			n++
		}
		if n != benchEntities {
			b.Fatalf("query Len() = %d, want %d", n, benchEntities)
		}
	}
}

func BenchmarkMoverUpdate(b *testing.B) {
	store := newBenchStore()
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		store.Each(func(e Mover) {
			e.Pos.X += e.Vel.DX
			e.Pos.Y += e.Vel.DY
		})
	}
}

func BenchmarkMoverQuery(b *testing.B) {
	store := newBenchStore()
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		n := 0
		for range EachMoverQuery(store) {
			n++
		}
		if n != benchEntities {
			b.Fatalf("query Len() = %d, want %d", n, benchEntities)
		}
	}
}

func BenchmarkMoverRefs(b *testing.B) {
	store := newBenchStore()
	refs := make([]MoverRef, 0, benchEntities)
	for e := range store.Enum() {
		refs = append(refs, e.Ref())
	}
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		for _, r := range refs {
			e, ok := r.Get()
			if !ok {
				b.Fatal("ref did not resolve")
			}
			e.Pos.X += e.Vel.DX
		}
	}
}

// BenchmarkMoverMake spawns 10k entities into a fresh storage, so it covers
// page growth, id slots and one-time storage registration.
func BenchmarkMoverMake(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		store := NewMoverStorage()
		for j := 0; j < benchEntities; j++ {
			store.Make()
		}
	}
}

// BenchmarkMoverMakeFree is the steady-state spawn/despawn cycle: pages and
// id slots are already allocated, freed ids are reused.
func BenchmarkMoverMakeFree(b *testing.B) {
	store := NewMoverStorage()
	refs := make([]MoverRef, benchEntities)
	cycle := func() {
		for j := range refs {
			refs[j] = store.Make().Ref()
		}
		for _, r := range refs {
			r.Release()
		}
	}
	cycle() // warm pages and the id pool
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cycle()
	}
}

// BenchmarkMoverStaleRefs measures Get on refs of freed entities: the
// generation check must reject all of them.
func BenchmarkMoverStaleRefs(b *testing.B) {
	store := NewMoverStorage()
	refs := make([]MoverRef, benchEntities)
	for j := range refs {
		refs[j] = store.Make().Ref()
	}
	for _, r := range refs {
		r.Release()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, r := range refs {
			if _, ok := r.Get(); ok {
				b.Fatal("stale ref resolved")
			}
		}
	}
}

// BenchmarkMoverRefRegistry measures Get when the store is not cached in the
// ref, so every call resolves it through ecs.StorageFor: the fallback used by
// refs decoded from a save and by refs of imported base entities (D35).
func BenchmarkMoverRefRegistry(b *testing.B) {
	store := newBenchStore()
	refs := make([]MoverRef, 0, benchEntities)
	for e := range store.Enum() {
		refs = append(refs, MoverRef{Id: e.Id})
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, r := range refs {
			if _, ok := r.Get(); !ok {
				b.Fatal("ref did not resolve")
			}
		}
	}
}
