// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package deque

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// check compares d with the reference contents want.
func check(t *testing.T, step string, d Of[int64], want []int64) {
	t.Helper()
	if got := d.Len(); got != len(want) {
		t.Fatalf("%s: Len() = %d, want %d", step, got, len(want))
	}
	if got := d.Empty(); got != (len(want) == 0) {
		t.Fatalf("%s: Empty() = %v, want %v", step, got, len(want) == 0)
	}
	if got := slices.Collect(d.Each()); !slices.Equal(got, want) && !(len(got) == 0 && len(want) == 0) {
		t.Fatalf("%s: Each() = %v, want %v", step, got, want)
	}
	for i, w := range want {
		if p := d.Item(i); p == nil || *p != w {
			t.Fatalf("%s: Item(%d) = %v, want %d", step, i, p, w)
		}
	}
	if p := d.Item(len(want)); p != nil {
		t.Fatalf("%s: Item(%d) = %d, want nil (out of range)", step, len(want), *p)
	}
	if p := d.Item(-1); p != nil {
		t.Fatalf("%s: Item(-1) = %d, want nil", step, *p)
	}
	last := d.Last()
	switch {
	case len(want) == 0 && last != nil:
		t.Fatalf("%s: Last() = %d, want nil", step, *last)
	case len(want) > 0 && (last == nil || *last != want[len(want)-1]):
		t.Fatalf("%s: Last() = %v, want %d", step, last, want[len(want)-1])
	}
}

type op struct {
	name string
	arg  int64
}

func TestDequeOps(t *testing.T) {
	push := func(v int64) op { return op{"push", v} }
	pop := op{"pop", 0}
	popFront := op{"popfront", 0}
	clr := op{"clear", 0}

	tests := []struct {
		name string
		ops  []op
	}{
		{"empty", nil},
		{"push within page", []op{push(1)}},
		{"push across pages", []op{push(1), push(2), push(3), push(4), push(5)}},
		{"popfront then len", []op{push(1), push(2), push(3), popFront}},
		{"popfront whole page", []op{push(1), push(2), push(3), popFront, popFront}},
		{"popfront everything", []op{push(1), push(2), push(3), popFront, popFront, popFront, popFront}},
		{"pop after popfront", []op{push(1), push(2), push(3), popFront, pop, pop, pop}},
		{"pop last item of popped-front page", []op{push(1), push(2), popFront, pop, push(7), push(8), push(9)}},
		{"pop across pages", []op{push(1), push(2), push(3), push(4), push(5), pop, pop, pop}},
		{"pop empty", []op{pop, popFront, push(1)}},
		{"clear resets offset", []op{push(1), push(2), push(3), popFront, clr, push(4), push(5), push(6)}},
		{"popfront single page then push", []op{push(1), popFront, push(2), push(3), push(4)}},
		{"interleaved", []op{push(1), push(2), push(3), push(4), push(5), popFront, popFront, popFront, push(6), pop, popFront, push(7), push(8)}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := Make[int64](16) // 2 items per page
			if d.items_per_page != 2 {
				t.Fatalf("items_per_page = %d, want 2", d.items_per_page)
			}
			var want []int64
			check(t, "start", d, want)
			for i, o := range tt.ops {
				switch o.name {
				case "push":
					d.Push(o.arg)
					want = append(want, o.arg)
				case "pop":
					var w int64
					if len(want) > 0 {
						w = want[len(want)-1]
						want = want[:len(want)-1]
					}
					if got := d.Pop(); got != w {
						t.Fatalf("op %d: Pop() = %d, want %d", i, got, w)
					}
				case "popfront":
					var w int64
					if len(want) > 0 {
						w = want[0]
						want = want[1:]
					}
					if got := d.PopFront(); got != w {
						t.Fatalf("op %d: PopFront() = %d, want %d", i, got, w)
					}
				case "clear":
					d.Clear()
					want = nil
				}
				check(t, o.name, d, want)
			}
		})
	}
}

// TestDequeRandom runs random operations against a slice model.
func TestDequeRandom(t *testing.T) {
	seed := uint64(time.Now().UnixNano())
	r := rand.New(rand.NewPCG(seed, 1))
	for _, pageSize := range []int{0, 8, 16, 24, 64} {
		d := Make[int64](pageSize)
		var want []int64
		next := int64(1)
		for i := range 2000 {
			switch n := r.IntN(10); {
			case n < 5:
				d.Push(next)
				want = append(want, next)
				next++
			case n < 7:
				var w int64
				if len(want) > 0 {
					w, want = want[len(want)-1], want[:len(want)-1]
				}
				if got := d.Pop(); got != w {
					t.Fatalf("seed %d page %d op %d: Pop() = %d, want %d", seed, pageSize, i, got, w)
				}
			case n < 9:
				var w int64
				if len(want) > 0 {
					w, want = want[0], want[1:]
				}
				if got := d.PopFront(); got != w {
					t.Fatalf("seed %d page %d op %d: PopFront() = %d, want %d", seed, pageSize, i, got, w)
				}
			default:
				if r.IntN(10) == 0 {
					d.Clear(r.IntN(8))
					want = nil
				} else if len(want) > 0 {
					j := r.IntN(len(want))
					var v int64
					d, v = d.RemoveSwapback(j)
					if v != want[j] {
						t.Fatalf("seed %d page %d op %d: RemoveSwapback(%d) = %d, want %d", seed, pageSize, i, j, v, want[j])
					}
					want[j] = want[len(want)-1]
					want = want[:len(want)-1]
				}
			}
			check(t, "random", d, want)
		}
	}
}

func TestDequeMakeZero(t *testing.T) {
	done := make(chan Of[int64])
	go func() { done <- Make[int64](0) }()
	select {
	case d := <-done:
		if d.items_per_page != 1 {
			t.Fatalf("Make(0): items_per_page = %d, want 1", d.items_per_page)
		}
		d.Push(1)
		d.Push(2)
		check(t, "Make(0)", d, []int64{1, 2})
	case <-time.After(10 * time.Second):
		t.Fatal("Make(0) did not return")
	}

	if d := Make[int64](4); d.items_per_page != 1 {
		t.Fatalf("Make(4): items_per_page = %d, want 1", d.items_per_page)
	}
	e := Make[struct{}](0)
	e.Push(struct{}{})
	if e.Len() != 1 {
		t.Fatalf("Make[struct{}](0): Len() = %d after Push, want 1", e.Len())
	}
	p := MakePerfect[struct{}]()
	p.Push(struct{}{})
	if p.Len() != 1 {
		t.Fatalf("MakePerfect[struct{}]: Len() = %d after Push, want 1", p.Len())
	}
}

func TestDequeReserve(t *testing.T) {
	d := Make[int64](16) // 2 items per page
	d = d.Reserve(1)
	check(t, "Reserve(1)", d, []int64{0})
	*d.Item(0) = 1
	d = d.Reserve(5) // grows a partial last page and adds pages
	check(t, "Reserve(5)", d, []int64{1, 0, 0, 0, 0})
	for i := range 5 {
		*d.Item(i) = int64(i + 1)
	}
	d = d.Reserve(3) // never shrinks
	check(t, "Reserve(3)", d, []int64{1, 2, 3, 4, 5})

	d.PopFront()
	d = d.Reserve(6)
	check(t, "Reserve after PopFront", d, []int64{2, 3, 4, 5, 0, 0})

	// Clear with a capacity keeps pages for reuse; reused slots are zero.
	d.Clear(4)
	check(t, "Clear(4)", d, nil)
	d = d.Reserve(3)
	check(t, "Reserve after Clear(4)", d, []int64{0, 0, 0})
	d.Push(9)
	check(t, "Push after Reserve", d, []int64{0, 0, 0, 9})

	p := MakePerfect[int64]()
	p = p.Reserve(100)
	if p.Len() != 100 {
		t.Fatalf("MakePerfect Reserve(100): Len() = %d", p.Len())
	}
}

func TestDequeTop(t *testing.T) {
	d := Make[int64](16)
	d.Push(1)
	d.Push(2)
	d.Push(3)
	if got := d.Top(); got != 3 {
		t.Fatalf("Top() = %d, want 3", got)
	}
	d = d.Append(4)
	if got := d.Top(); got != 4 {
		t.Fatalf("Top() after Append = %d, want 4", got)
	}
}
