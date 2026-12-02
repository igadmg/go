// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"math/rand/v2"
	"testing"
)

// Component stores of several sizes: below, at and above a cache line, and
// a big one. The entity count matches the ecs-demo benchmarks.

const benchComponents = 10_000

type (
	comp16   struct{ a [2]int64 }
	comp48   struct{ a [6]int64 }
	comp72   struct{ a [9]int64 }
	comp128  struct{ a [16]int64 }
	comp200  struct{ a [25]int64 }
	comp1024 struct{ a [128]int64 }
)

func benchComponentSizes(b *testing.B, run func(b *testing.B, s componentBench)) {
	b.Run("16", func(b *testing.B) { run(b, newComponentBench[comp16](func(c *comp16) *int64 { return &c.a[0] })) })
	b.Run("48", func(b *testing.B) { run(b, newComponentBench[comp48](func(c *comp48) *int64 { return &c.a[0] })) })
	b.Run("72", func(b *testing.B) { run(b, newComponentBench[comp72](func(c *comp72) *int64 { return &c.a[0] })) })
	b.Run("128", func(b *testing.B) { run(b, newComponentBench[comp128](func(c *comp128) *int64 { return &c.a[0] })) })
	b.Run("200", func(b *testing.B) { run(b, newComponentBench[comp200](func(c *comp200) *int64 { return &c.a[0] })) })
	b.Run("1024", func(b *testing.B) { run(b, newComponentBench[comp1024](func(c *comp1024) *int64 { return &c.a[0] })) })
}

// componentBench hides the component type from the benchmark bodies. The
// loops live inside the generic closures, so Item is called directly.
type componentBench struct {
	grow   func(n int)     // a fresh store, Reserve(i+1) for every i < n
	fill   func(n int)     // a fresh store of n items, kept for the visits
	iter   func(n int)     // increments a field of items 0..n-1
	random func(idx []int) // increments a field of items idx
}

func newComponentBench[T any](field func(*T) *int64) componentBench {
	var s ComponentStorage[T]
	return componentBench{
		grow: func(n int) {
			g := MakeComponentStorage[T]()
			for i := range n {
				g.Reserve(i + 1)
			}
		},
		fill: func(n int) {
			s = MakeComponentStorage[T]()
			s.Reserve(n)
		},
		iter: func(n int) {
			for i := range n {
				*field(s.Item(i))++
			}
		},
		random: func(idx []int) {
			for _, i := range idx {
				*field(s.Item(i))++
			}
		},
	}
}

// BenchmarkComponentGrow is Make of n entities: one Reserve per entity.
func BenchmarkComponentGrow(b *testing.B) {
	benchComponentSizes(b, func(b *testing.B, s componentBench) {
		b.ReportAllocs()
		for b.Loop() {
			s.grow(benchComponents)
		}
	})
}

// BenchmarkComponentIter visits every item in index order, as a query does.
func BenchmarkComponentIter(b *testing.B) {
	benchComponentSizes(b, func(b *testing.B, s componentBench) {
		s.fill(benchComponents)
		for b.Loop() {
			s.iter(benchComponents)
		}
	})
}

// BenchmarkComponentRandom visits every item in a random order, as
// references do.
func BenchmarkComponentRandom(b *testing.B) {
	order := rand.New(rand.NewPCG(1, 2)).Perm(benchComponents)
	benchComponentSizes(b, func(b *testing.B, s componentBench) {
		s.fill(benchComponents)
		for b.Loop() {
			s.random(order)
		}
	})
}

func TestComponentPageSize(t *testing.T) {
	check := func(name string, got, want int) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %d per page, want %d", name, got, want)
		}
	}
	s16 := MakeComponentStorage[comp16]()
	check("16 B", s16.PerPage(), 256)
	s72 := MakeComponentStorage[comp72]()
	check("72 B", s72.PerPage(), 32)
	s1024 := MakeComponentStorage[comp1024]()
	check("1024 B: at least componentPageMin", s1024.PerPage(), componentPageMin)
	var zero ComponentStorage[struct{}]
	check("empty struct", zero.PerPage(), componentPageMax)

	var r ComponentStorage[comp72]
	r.SetRare(1)
	check("rare", r.PerPage(), 1)
	r.SetRare(3)
	check("rare: 3", r.PerPage(), 4)
	r.SetRare(1 << 20)
	check("rare above a page", r.PerPage(), 32)

	r.Reserve(5)
	*r.Item(4) = comp72{a: [9]int64{7}}
	r.SetRare(1)
	check("SetRare after Reserve is ignored", r.PerPage(), 32)
	if r.Item(4).a[0] != 7 {
		t.Fatal("SetRare after Reserve dropped the items")
	}
}
