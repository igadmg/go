// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"cmp"
	"fmt"
	"iter"
	"maps"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// wantPanic runs f and returns the text it panics with.
func wantPanic(t *testing.T, what string, f func()) string {
	t.Helper()
	var got any
	func() {
		defer func() { got = recover() }()
		f()
	}()
	if got == nil {
		t.Fatalf("%s does not panic", what)
	}
	return fmt.Sprint(got)
}

// The block a loop is in cannot be freed: the rest of its members would be
// gone. Free panics and changes nothing (D101).
func TestFreeOfBlockInLoop(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	var firsts []Id
	for range 3 {
		firsts = append(firsts, s.ForgeBlock(4))
	}
	n := 0
	for id := range s.EntityIds() {
		n++
		first := firsts[(n-1)/4]
		for what, free := range map[string]func(){
			"FreeEntity": func() { s.FreeEntity(first) },
			"Free":       func() { s.Free(first) },
			"FreeAll":    func() { s.FreeAll() },
		} {
			if msg := wantPanic(t, what, free); !strings.Contains(msg, "inside a loop over its members") {
				t.Fatalf("%s panics with %q", what, msg)
			}
		}
		if !s.IsCurrent(id) || !s.IsCurrent(first) {
			t.Fatal("a refused Free freed the block")
		}
	}
	if n != 12 {
		t.Fatalf("the loop yields %d members, want 12", n)
	}
	// Free works again once the loop is over, however it ended.
	for range s.EntityIds() {
		break
	}
	wantPanic(t, "the body", func() {
		for range s.EntityIds() {
			panic("body")
		}
	})
	next, stop := iter.Pull(s.EntityIds())
	next()
	wantPanic(t, "Free between two calls of next", func() { s.FreeEntity(firsts[0]) })
	stop()
	if s.FreeEntity(firsts[0]) != 4 {
		t.Fatal("the block cannot be freed after the loops")
	}
}

// Ref.Defer panics before it calls the Defer of the entity: that one
// releases what the entity owns, and would run again after the loop.
func TestDeferOfBlockInLoop(t *testing.T) {
	s := newStaleStorage(t, 7031, 3)
	first := s.ForgeBlock(2)
	for _, stored := range []bool{false, true} {
		r := MakeRef[sleepThing](first)
		if stored {
			r.Id = r.Id.Store()
		}
		sleepCalls = nil
		for range s.EntityIds() {
			msg := wantPanic(t, "Defer", func() { r.Defer() })
			if !strings.Contains(msg, "inside a loop over its members") {
				t.Fatalf("Defer panics with %q", msg)
			}
		}
		if len(sleepCalls) != 0 || !s.IsCurrent(first) {
			t.Fatalf("stored %v: a refused Defer called %v, block current: %v", stored, sleepCalls, s.IsCurrent(first))
		}
	}
	MakeRef[sleepThing](first).Defer()
	if want := []string{"Defer"}; !equalCalls(sleepCalls, want) || s.IsCurrent(first) {
		t.Fatalf("after the loop Defer called %v, block current: %v", sleepCalls, s.IsCurrent(first))
	}
}

// A loop inside a loop holds its own block.
func TestFreeOfBlockInNestedLoops(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	a, b := s.ForgeBlock(2), s.ForgeBlock(2)
	for x := range s.EntityIds() {
		if x != a {
			break
		}
		for y := range s.EntityIds() {
			if y != b {
				continue
			}
			wantPanic(t, "Free of the outer block", func() { s.FreeEntity(a) })
			wantPanic(t, "Free of the inner block", func() { s.FreeEntity(b) })
			break
		}
		wantPanic(t, "Free of the outer block", func() { s.FreeEntity(a) })
		if s.FreeEntity(b) != 2 {
			t.Fatal("a block that no loop is in cannot be freed")
		}
	}
}

// Blocks made in the loop do not change it, wherever their numbers are
// (D101).
func TestForgeBlockInLoop(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	a, free, c := s.ForgeBlock(2), s.ForgeBlock(6), s.ForgeBlock(2)
	s.FreeEntity(free) // a window between a and c, to be cut
	want := []Id{a, a.Next(), c, c.Next()}
	var got []Id
	for id := range s.EntityIds() {
		got = append(got, id)
		s.ForgeBlock(1)
		s.ForgeBlock(3)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("EntityIds = %v, want the blocks from before the loop %v", got, want)
	}
}

// Loops over one storage may run at the same time.
func TestEntityIdsConcurrent(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	for range 50 {
		s.ForgeBlock(4)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				n := 0
				for range s.EntityIds() {
					n++
				}
				if n != 200 {
					t.Errorf("%d members, want 200", n)
				}
			}
		})
	}
	wg.Wait()
}

// An entity freed before its turn is not yielded, even when the state slice
// was replaced by a longer one meanwhile (R80).
func TestEntityIdsFreedWhileGrowing(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	a, b := s.ForgeId(), s.ForgeId()
	var got []Id
	for id := range s.EntityIds() {
		got = append(got, id)
		if id == a {
			for range 100 {
				s.ForgeId()
			}
			s.Free(b)
		}
	}
	if slices.Contains(got, b) {
		t.Fatal("EntityIds yields an entity freed before its turn")
	}
}

// The rules of EntityIds under random changes inside the loop: what lives
// from the start to its turn is yielded once, what is yielded is live, and
// the loop ends.
func TestEntityIdsRandomChanges(t *testing.T) {
	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 1))
		s := MakeBaseStorageWorld(3, 1)
		s.SetFreeDelay(0)
		live := map[Id]int{} // the first id of an entity or a block, and its length
		var current Id       // the member of a block the loop is at
		change := func() {
			switch n := r.IntN(10); {
			case n < 3:
				live[s.ForgeId()] = 1
			case n < 5:
				l := 1 + r.IntN(4)
				live[s.ForgeBlock(l)] = l
			default:
				firsts := slices.Collect(maps.Keys(live))
				if len(firsts) == 0 {
					return
				}
				slices.SortFunc(firsts, func(a, b Id) int { return cmp.Compare(a.GetId(), b.GetId()) })
				id := firsts[r.IntN(len(firsts))]
				if n := id.GetId(); n <= current.GetId() && current.GetId() < n+uint64(live[id]) && s.IsBlock(int(n)) {
					wantPanic(t, "Free of the current block", func() { s.FreeEntity(id) })
					return
				}
				if s.FreeEntity(id) != live[id] {
					t.Fatalf("seed %d: FreeEntity(%v) freed nothing", seed, id)
				}
				delete(live, id)
			}
		}
		for range 20 {
			live[s.ForgeId()] = 1
			change()
		}
		start := slices.Collect(s.EntityIds())
		inStart := map[Id]bool{}
		for _, id := range start {
			inStart[id] = true
		}
		died := map[Id]bool{}
		seen := map[Id]bool{}
		for id := range s.EntityIds() {
			if !s.IsCurrent(id) {
				t.Fatalf("seed %d: EntityIds yields the dead %v", seed, id)
			}
			if seen[id] {
				t.Fatalf("seed %d: EntityIds yields %v twice", seed, id)
			}
			seen[id] = true
			current = id
			if s.IsBlock(int(id.GetId())) && !inStart[id] {
				t.Fatalf("seed %d: EntityIds yields %v of a block made in the loop", seed, id)
			}
			if len(seen) > 10*len(start)+100 {
				t.Fatalf("seed %d: EntityIds does not end", seed)
			}
			for range r.IntN(3) {
				change()
			}
			for _, id := range start {
				if !s.IsCurrent(id) {
					died[id] = true
				}
			}
		}
		for _, id := range start {
			if !seen[id] && !died[id] {
				t.Fatalf("seed %d: EntityIds missed the live %v", seed, id)
			}
		}
	}
}

// The loop over 10,000 members of blocks: a search per member would make it
// a hundred times slower (D101). BenchmarkMoverIterate of the ecs-demo is
// the loop over ordinary entities.
func BenchmarkEntityIdsBlocks(b *testing.B) {
	for _, size := range []int{4, 1000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			s := MakeBaseStorageWorld(3, 1)
			for range 10_000 / size {
				s.ForgeBlock(size)
			}
			b.ResetTimer()
			for range b.N {
				n := 0
				for range s.EntityIds() {
					n++
				}
				if n != 10_000 {
					b.Fatalf("%d members, want 10000", n)
				}
			}
		})
	}
}
