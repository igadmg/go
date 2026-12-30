package main

import (
	"testing"

	ecs "ecs"
)

const benchEntities = 10000

// newRegisteredStore returns an empty storage registered for the default
// world id the generated Make uses, so EcsRelease and Ref.Load reach it. An
// unregistered storage is invisible to them: EcsRelease would free nothing.
func newRegisteredStore() *MoverStorage {
	store := NewMoverStorage()
	ecs.RegisterStorage(0, store)
	return store
}

// release frees id through the registry and fails the benchmark if nothing
// was freed.
func release(b *testing.B, id ecs.Id) {
	if !(Mover{}).EcsRelease(id) {
		b.Fatal("EcsRelease freed nothing: the storage is not registered")
	}
}

func newBenchStore() *MoverStorage {
	store := NewMoverStorage()
	for i := 0; i < benchEntities; i++ {
		e := store.Make()
		e.Name.Value = "mover"
		e.Pos.X = i
		e.Vel.DX = 1
		e.Vel.DY = 1
	}
	// Registry-fallback benchmarks need the storage registered for the
	// default world id the generated Make uses.
	ecs.RegisterStorage(0, store)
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

var benchSink int

// BenchmarkMoverIterate is the pure id iteration: no entity, no components.
func BenchmarkMoverIterate(b *testing.B) {
	store := newBenchStore()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		n := 0
		for range store.EntityIds() {
			n++
		}
		benchSink = n
	}
}

// BenchmarkMoverUpdateComponents is BenchmarkMoverUpdate without the entity
// value: the id iterator plus Loc/At for the two touched components. It
// is the price of looking up every component, which Enum does not pay (D115).
func BenchmarkMoverUpdateComponents(b *testing.B) {
	store := newBenchStore()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		for id := range store.EntityIds() {
			loc := store.Loc(id)
			p := store.compPosition.At(loc)
			v := store.compVelocity.At(loc)
			p.X += v.DX
			p.Y += v.DY
		}
	}
}

// BenchmarkMoverUpdateEnum is BenchmarkMoverUpdate with the storage iterator
// instead of Each's callback: the same loop over the pages of the columns
// without one indirect call per entity (D115).
func BenchmarkMoverUpdateEnum(b *testing.B) {
	store := newBenchStore()
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		for e := range store.Enum() {
			e.Pos.X += e.Vel.DX
			e.Pos.Y += e.Vel.DY
		}
	}
}

// BenchmarkMoverUpdateEnumHalfFree is BenchmarkMoverUpdateEnum with a free slot
// after every entity.
func BenchmarkMoverUpdateEnumHalfFree(b *testing.B) {
	store := NewMoverStorage()
	var free []Mover
	for range benchEntities {
		store.Make().Vel.DX = 1
		free = append(free, store.Make())
	}
	for _, e := range free {
		store.Free(e)
	}
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		for e := range store.Enum() {
			e.Pos.X += e.Vel.DX
			e.Pos.Y += e.Vel.DY
		}
	}
}

// BenchmarkMoverUpdateAccessors is BenchmarkMoverUpdate through the
// ecs:"a" accessors (D38): they are thin wrappers and must inline into the
// same field access, so the two benchmarks should match.
func BenchmarkMoverUpdateAccessors(b *testing.B) {
	store := newBenchStore()
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		store.Each(func(e Mover) {
			e.SetX(e.X() + e.DX())
			e.SetY(e.Y() + e.DY())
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
	refs := make([]ecs.Ref[Mover], 0, benchEntities)
	for e := range store.Enum() {
		refs = append(refs, e.Ref())
	}
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		for _, r := range refs {
			e, ok := r.Load()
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

// BenchmarkMoverMakeFree is the steady-state spawn/despawn cycle with the
// default free delay (D37): pages are already allocated, but freed ids are
// not reused within the 5s window, so the storage keeps growing.
// BenchmarkMoverMakeFreeNoDelay (save_bench_test.go) measures the reuse.
func BenchmarkMoverMakeFree(b *testing.B) {
	store := newRegisteredStore()
	refs := make([]ecs.Ref[Mover], benchEntities)
	cycle := func() {
		for j := range refs {
			refs[j] = store.Make().Ref()
		}
		for _, r := range refs {
			release(b, r.Id)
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
	store := newRegisteredStore()
	refs := make([]ecs.Ref[Mover], benchEntities)
	for j := range refs {
		refs[j] = store.Make().Ref()
	}
	for _, r := range refs {
		release(b, r.Id)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, r := range refs {
			if _, ok := r.Load(); ok {
				b.Fatal("stale ref resolved")
			}
		}
	}
}

// BenchmarkMoverRefRegistry measures Load of refs made from ids: every call
// resolves the storage through ecs.StorageFor, as refs decoded from a save
// and refs of imported base entities do (D35).
func BenchmarkMoverRefRegistry(b *testing.B) {
	store := newBenchStore()
	refs := make([]ecs.Ref[Mover], 0, benchEntities)
	for e := range store.Enum() {
		refs = append(refs, ecs.MakeRef[Mover](e.Id))
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, r := range refs {
			if _, ok := r.Load(); !ok {
				b.Fatal("ref did not resolve")
			}
		}
	}
}
