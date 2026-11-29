package main

import "testing"

const benchEntities = 10000

func BenchmarkMoverStorage(b *testing.B) {
	store := NewMoverStorage()
	for i := 0; i < benchEntities; i++ {
		e := store.Create()
		e.Name = &Name{Value: "mover"}
		e.Pos = &Position{X: i}
		e.Vel = &Velocity{DX: 1, DY: 1}
	}

	query := NewMoverQueryStorage()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		store.Each(func(e *Mover) {
			e.Pos.X += e.Vel.DX
			e.Pos.Y += e.Vel.DY
		})
		query.CollectMover(store)
		if query.Len() != benchEntities {
			b.Fatalf("query Len() = %d, want %d", query.Len(), benchEntities)
		}
	}
}
