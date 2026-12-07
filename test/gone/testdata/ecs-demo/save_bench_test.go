package main

import (
	"bytes"
	"ecs"
	"testing"

	"goex/gobex"

	"gone.test/ecsdemo/enemy"
)

// newSaveBenchWorld fills a world with 10k movers targeting 1k soldiers and
// frees every 10th mover, so the save has holes to pack.
func newSaveBenchWorld() *MainWorld {
	w := NewMainWorld()
	soldiers := make([]enemy.Enemy, 1000)
	for i := range soldiers {
		soldiers[i] = w.Soldier.Make()
		soldiers[i].Health.HP = i
	}
	var freed []Mover
	for i := 0; i < benchEntities; i++ {
		m := w.Mover.Make()
		m.Name.Value = "mover"
		m.Pos.X = i
		m.Target.Enemy = soldiers[i%len(soldiers)].Ref()
		if i%10 == 0 {
			freed = append(freed, m)
		}
	}
	for _, m := range freed {
		w.Mover.Free(m)
	}
	return w
}

func BenchmarkWorldSave(b *testing.B) {
	w := newSaveBenchWorld()
	defer w.Destroy()
	var buf bytes.Buffer
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		if err := w.Save(gobex.NewEncoder(&buf)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWorldLoad(b *testing.B) {
	var buf bytes.Buffer
	src := newSaveBenchWorld()
	if err := src.Save(gobex.NewEncoder(&buf)); err != nil {
		b.Fatal(err)
	}
	src.Destroy()
	data := buf.Bytes()
	w := NewMainWorld()
	defer func() { w.Destroy() }()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Destroying the previous instance is bookkeeping, not part of
		// the load: keep New+Load measured like the D39 baseline.
		b.StopTimer()
		w.Destroy()
		b.StartTimer()
		w = NewMainWorld()
		if err := w.Load(gobex.NewDecoder(bytes.NewReader(data))); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
}

// BenchmarkMoverMakeFreeNoDelay is BenchmarkMoverMakeFree with freed ids
// reused at once (SetFreeDelay(0)), the pre-5s-default behaviour.
func BenchmarkMoverMakeFreeNoDelay(b *testing.B) {
	store := NewMoverStorage()
	Mover{}.EcsRelease(store.Make().Id) // creates the base storage
	store.SetFreeDelay(0)
	refs := make([]ecs.Ref[Mover], benchEntities)
	cycle := func() {
		for j := range refs {
			refs[j] = store.Make().Ref()
		}
		for _, r := range refs {
			Mover{}.EcsRelease(r.Id)
		}
	}
	cycle()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cycle()
	}
}
