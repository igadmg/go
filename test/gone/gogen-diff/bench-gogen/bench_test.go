package bench

import "testing"

const benchEntities = 10000

func newStore() {
	Mover_S.ClearAll()
	for i := 0; i < benchEntities; i++ {
		e := Mover{}.Allocate()
		e.Name.Value = "mover"
		e.Pos.X = i
		e.Vel.DX = 1
		e.Vel.DY = 1
	}
}

var benchSink int

// BenchmarkMoverIterate is the pure id iteration: no entity, no components.
func BenchmarkMoverIterate(b *testing.B) {
	newStore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		n := 0
		for range Mover_S.EntityIds() {
			n++
		}
		benchSink = n
	}
}

// BenchmarkMoverUpdateComponents is BenchmarkMoverUpdate without the entity
// value: the id iterator plus Item for the two touched components.
func BenchmarkMoverUpdateComponents(b *testing.B) {
	newStore()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for id := range Mover_S.EntityIds() {
			index := id.GetIndex()
			p := Mover_S.S_Pos.Item(index)
			v := Mover_S.S_Vel.Item(index)
			p.X += v.DX
			p.Y += v.DY
		}
	}
}

func BenchmarkMoverUpdate(b *testing.B) {
	newStore()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for id := range Mover_S.EntityIds() {
			e := Mover_S.MoverItem(id)
			e.Pos.X += e.Vel.DX
			e.Pos.Y += e.Vel.DY
		}
	}
}
