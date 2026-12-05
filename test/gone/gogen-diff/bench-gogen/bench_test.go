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
