package runs

import (
	"cmp"
	"iter"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"ecs"
)

// store is a generated storage of the entity E.
type store[E comparable] interface {
	Make(size ...int) E
	Free(E) bool
	Reset()
	Len() int
	Enum() func(func(E) bool)
	Each(func(E))
	EntityIds() iter.Seq[ecs.Id]
	IsBlock(int) bool
	IsCurrent(ecs.Id) bool
}

// The runs of Enum give the same entities, made of the same pointers, as a
// lookup of each of them, whatever the body of the loop does.
func TestEnumRuns(t *testing.T) {
	ecs.DefaultFreeDelay = 0
	t.Run("Mixed", func(t *testing.T) {
		s := NewMixedStorage()
		if a, b := s.compBig.PerPage(), s.compSmall.PerPage(); a >= b {
			t.Fatalf("pages of %d and %d components: the test wants different ones", a, b)
		}
		testRuns(t, func() (*MixedStorage, func(ecs.Id) Mixed) { s := NewMixedStorage(); return s, s.entityAt },
			func(e Mixed) ecs.Id { return e.Id })
	})
	t.Run("Heir", func(t *testing.T) {
		testRuns(t, func() (*HeirStorage, func(ecs.Id) Heir) { s := NewHeirStorage(); return s, s.entityAt },
			func(e Heir) ecs.Id { return e.Id })
	})
	t.Run("Lone", func(t *testing.T) {
		testRuns(t, func() (*LoneStorage, func(ecs.Id) Lone) { s := NewLoneStorage(); return s, s.entityAt },
			func(e Lone) ecs.Id { return e.Id })
	})
	t.Run("Bare", func(t *testing.T) {
		testRuns(t, func() (*BareStorage, func(ecs.Id) Bare) { s := NewBareStorage(); return s, s.entityAt },
			func(e Bare) ecs.Id { return e.Id })
	})
}

func testRuns[E comparable, S store[E]](t *testing.T, newStore func() (S, func(ecs.Id) E), idOf func(E) ecs.Id) {
	resets := 0
	for seed := range uint64(60) {
		r := rand.New(rand.NewPCG(seed, 2))
		s, at := newStore()
		live := map[ecs.Id]int{} // the first id of an entity or a block, and its length
		var current ecs.Id
		change := func(body bool) {
			switch n := r.IntN(200); {
			case n < 60:
				live[idOf(s.Make())] = 1
			case n < 80:
				l := 1 + r.IntN(20)
				live[idOf(s.Make(l))] = l
			case n == 80 && !s.IsBlock(int(current.GetId())):
				s.Reset()
				clear(live)
				resets++
			default:
				firsts := slices.SortedFunc(maps.Keys(live), func(a, b ecs.Id) int { return cmp.Compare(a.GetId(), b.GetId()) })
				if len(firsts) == 0 {
					return
				}
				id := firsts[r.IntN(len(firsts))]
				if n := id.GetId(); body && s.IsBlock(int(n)) && n <= current.GetId() && current.GetId() < n+uint64(live[id]) {
					return // the block of the loop cannot be freed
				}
				if !s.Free(at(id)) {
					t.Fatalf("seed %d: %v is not freed", seed, id)
				}
				delete(live, id)
			}
		}
		for range 300 {
			live[idOf(s.Make())] = 1
			change(false)
		}

		same := func(what string, got []E) {
			t.Helper()
			var want []E
			for id := range s.EntityIds() {
				want = append(want, at(id))
			}
			if !slices.Equal(got, want) || len(got) != s.Len() {
				t.Fatalf("seed %d: %s yields %d entities, not the %d of EntityIds", seed, what, len(got), len(want))
			}
		}
		same("Enum", slices.Collect(s.Enum()))
		var each []E
		s.Each(func(e E) { each = append(each, e) })
		same("Each", each)

		start := slices.Collect(s.EntityIds())
		seen, died := map[ecs.Id]bool{}, map[ecs.Id]bool{}
		for e := range s.Enum() {
			current = idOf(e)
			if !s.IsCurrent(current) || seen[current] {
				t.Fatalf("seed %d: Enum yields %v, dead or for the second time", seed, current)
			}
			if e != at(current) {
				t.Fatalf("seed %d: Enum yields %v with components of another place", seed, current)
			}
			seen[current] = true
			for range r.IntN(3) {
				change(true)
			}
			for _, id := range start {
				if !s.IsCurrent(id) {
					died[id] = true
				}
			}
		}
		for _, id := range start {
			if !seen[id] && !died[id] {
				t.Fatalf("seed %d: Enum missed the live %v", seed, id)
			}
		}
		current = ecs.Id{}
		same("Enum after the changes", slices.Collect(s.Enum()))
		// A loop left in a block does not hold it.
		n := 0
		for range s.Enum() {
			if n++; n == s.Len() {
				break
			}
		}
		s.Reset()
	}
	if resets == 0 {
		t.Fatal("no loop had a Reset in it")
	}
}

// Reset drops the pages a loop is in; the entities made after it are in new
// ones.
func TestResetInEnum(t *testing.T) {
	s := NewMixedStorage()
	s.SetFreeDelay(0)
	for range 100 {
		s.Make()
	}
	n := 0
	for e := range s.Enum() {
		if n++; n == 1 {
			s.Reset()
			for range 100 {
				s.Make()
			}
		} else if e != s.entityAt(e.Id) {
			t.Fatalf("Enum yields %v with components of a dropped page", e.Id)
		}
	}
}

// An id forged without Make has no components: the loop gives nil ones, as a
// lookup does, and goes on.
func TestEnumWithoutComponents(t *testing.T) {
	s := NewMixedStorage()
	s.Make()
	id := s.ForgeId()
	for range 100 {
		s.ForgeId()
	}
	n := 0
	for e := range s.Enum() {
		if n == 1 && (e.Id != id || e.Big != nil) {
			t.Fatalf("Enum yields %+v", e)
		}
		if e != s.entityAt(e.Id) {
			t.Fatalf("Enum yields %+v, want %+v", e, s.entityAt(e.Id))
		}
		n++
	}
	if n != 102 {
		t.Fatalf("Enum yields %d entities, want 102", n)
	}
}

// A loop allocates nothing.
func TestEnumAllocs(t *testing.T) {
	s := NewHeirStorage()
	for range 100 {
		s.Make()
	}
	s.Make(10)
	n := 0
	if a := testing.AllocsPerRun(100, func() {
		for e := range s.Enum() {
			n += e.Small.V
		}
	}); a != 0 {
		t.Fatalf("a loop allocates %v times", a)
	}
}
