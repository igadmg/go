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
	query := NewMoverQueryStorage()
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		store.Each(func(e Mover) {
			e.Pos.X += e.Vel.DX
			e.Pos.Y += e.Vel.DY
		})
		query.CollectMover(*store)
		if query.Len() != benchEntities {
			b.Fatalf("query Len() = %d, want %d", query.Len(), benchEntities)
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
	query := NewMoverQueryStorage()
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		query.CollectMover(*store)
		if query.Len() != benchEntities {
			b.Fatalf("query Len() = %d, want %d", query.Len(), benchEntities)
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
