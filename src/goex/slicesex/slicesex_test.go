// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package slicesex

import (
	"cmp"
	"slices"
	"testing"
)

func TestTakeFunc(t *testing.T) {
	for i := range 4 {
		x := []int{10, 11, 12, 13}
		s, e, ok := TakeFunc(x, func(v int) bool { return v == 10+i })
		want := slices.Delete([]int{10, 11, 12, 13}, i, i+1)
		if !ok || e != 10+i || !slices.Equal(s, want) {
			t.Errorf("TakeFunc(%d) = %v, %d, %v; want %v, %d, true", 10+i, s, e, ok, want, 10+i)
		}
	}
	s, _, ok := TakeFunc([]int{1, 2}, func(v int) bool { return v == 3 })
	if ok || !slices.Equal(s, []int{1, 2}) {
		t.Errorf("TakeFunc(missing) = %v, %v", s, ok)
	}
}

func TestBinarySearchInsertTake(t *testing.T) {
	var x []int
	for _, v := range []int{5, 1, 4, 2, 3} {
		x = BinarySearchInsert(x, v, cmp.Compare[int])
	}
	if !slices.Equal(x, []int{1, 2, 3, 4, 5}) {
		t.Fatalf("BinarySearchInsert = %v", x)
	}
	x = BinarySearchTake(x, 4, cmp.Compare[int])
	if !slices.Equal(x, []int{1, 2, 3, 5}) {
		t.Fatalf("BinarySearchTake(4) = %v", x)
	}
	x = BinarySearchTake(x, 1, cmp.Compare[int])
	if !slices.Equal(x, []int{2, 3, 5}) {
		t.Fatalf("BinarySearchTake(1) = %v", x)
	}
	x = BinarySearchTake(x, 4, cmp.Compare[int]) // not present
	if !slices.Equal(x, []int{2, 3, 5}) {
		t.Fatalf("BinarySearchTake(missing) = %v", x)
	}
}

func TestReserveSet(t *testing.T) {
	x := Reserve([]int{1}, 3)
	if !slices.Equal(x, []int{1, 0, 0}) {
		t.Fatalf("Reserve = %v", x)
	}
	x = ReserveFill(x, 7, 5)
	if !slices.Equal(x, []int{1, 0, 0, 7, 7}) {
		t.Fatalf("ReserveFill = %v", x)
	}
	x = Set(x, 6, 9)
	if !slices.Equal(x, []int{1, 0, 0, 7, 7, 0, 9}) {
		t.Fatalf("Set = %v", x)
	}
}

func TestRangeRepeat(t *testing.T) {
	r := Range(3, 4)
	for range 2 { // the Seq can be iterated more than once
		if got := slices.Collect(r); !slices.Equal(got, []int{3, 4, 5, 6}) {
			t.Fatalf("Range(3, 4) = %v", got)
		}
	}
	if got := slices.Collect(Range(0, 0)); len(got) != 0 {
		t.Fatalf("Range(0, 0) = %v, want empty", got)
	}
	if got := RepeatFunc(0, func(i int) int { return i }); len(got) != 0 {
		t.Fatalf("RepeatFunc(0) = %v, want empty", got)
	}
	if got := RepeatFunc(3, func(i int) int { return i * i }); !slices.Equal(got, []int{0, 1, 4}) {
		t.Fatalf("RepeatFunc(3) = %v", got)
	}
	if got := slices.Collect(Split(1, 3, 1)); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("Split(1, 3, 1) = %v", got)
	}
}

func TestStepEvenOdd(t *testing.T) {
	x := []int{0, 1, 2, 3, 4, 5, 6}
	if got := Even(x); !slices.Equal(got, []int{0, 2, 4, 6}) {
		t.Errorf("Even = %v", got)
	}
	if got := Odd(x); !slices.Equal(got, []int{1, 3, 5}) {
		t.Errorf("Odd = %v", got)
	}
	if got := Step(x, 2, 2); !slices.Equal(got, []int{2, 4, 6}) {
		t.Errorf("Step(2, 2) = %v", got)
	}
	if got := Step(x, 3, 2); !slices.Equal(got, []int{3, 5}) {
		t.Errorf("Step(3, 2) = %v", got)
	}
}

func TestMisc(t *testing.T) {
	x := []int{1, 2, 3, 4}
	if got := Filter(x, func(v int) bool { return v%2 == 0 }); !slices.Equal(got, []int{2, 4}) {
		t.Errorf("Filter = %v", got)
	}
	if got := Map(x, func(v int) int { return v * 10 }); !slices.Equal(got, []int{10, 20, 30, 40}) {
		t.Errorf("Map = %v", got)
	}
	if got := Reduce(x, 0, func(a, v int) int { return a + v }); got != 10 {
		t.Errorf("Reduce = %d", got)
	}
	if !Any(x, func(v int) bool { return v == 3 }) || All(x, func(v int) bool { return v < 4 }) {
		t.Errorf("Any/All")
	}
	if got := First(x); got != 1 {
		t.Errorf("First = %d", got)
	}
	if got := First([]int(nil)); got != 0 {
		t.Errorf("First(nil) = %d", got)
	}
	y, e := RemoveSwapback([]int{1, 2, 3, 4}, 1)
	if e != 2 || !slices.Equal(y, []int{1, 4, 3}) {
		t.Errorf("RemoveSwapback = %v, %d", y, e)
	}
	if got := Prepend([]int{3, 4}, 1, 2); !slices.Equal(got, []int{1, 2, 3, 4}) {
		t.Errorf("Prepend = %v", got)
	}
	if got := Top(Push([]int{1}, 2)); got != 2 {
		t.Errorf("Top/Push = %d", got)
	}
	if got := Pop([]int{1, 2}); !slices.Equal(got, []int{1}) {
		t.Errorf("Pop = %v", got)
	}
	if got := Cast[any]([]int{1, 2}); len(got) != 2 || got[1] != 2 {
		t.Errorf("Cast = %v", got)
	}
}
