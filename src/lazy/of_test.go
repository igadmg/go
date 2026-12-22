// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file at the root of the
// GONE source tree.

package lazy

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestOfFnPublishOrder checks that the value is not marked as done
// before New has returned and the value has been stored. A fast-path
// reader that saw done before the store would read a zero or partially
// written value.
func TestOfFnPublishOrder(t *testing.T) {
	var of OfFn[int]
	of.New = func(...any) int {
		if of.done.Load() == stateDone {
			t.Errorf("done is set while New is running")
		}
		return 42
	}
	if got := of.Value(); got != 42 {
		t.Fatalf("Value() = %d, want 42", got)
	}
	if of.done.Load() != stateDone {
		t.Fatalf("done = %d after Value, want %d", of.done.Load(), stateDone)
	}

	var of2 Of2Fn[int, string]
	of2.New = func(...any) (int, string) {
		if of2.of.done.Load() == stateDone {
			t.Errorf("Of2Fn: done is set while New is running")
		}
		return 1, "a"
	}
	if a, b := of2.Value(); a != 1 || b != "a" {
		t.Fatalf("Of2Fn.Value() = %d, %q", a, b)
	}
}

func TestOfFnConcurrent(t *testing.T) {
	type big struct{ a, b, c, d int }
	var calls atomic.Int32
	of := MakeFn(func() big {
		calls.Add(1)
		time.Sleep(time.Millisecond)
		return big{1, 2, 3, 4}
	})

	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 100 {
				v := of.Value()
				if v != (big{}) && v != (big{1, 2, 3, 4}) {
					t.Errorf("Value() = %v: partially written value", v)
				}
			}
		})
	}
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Errorf("New called %d times, want 1", n)
	}
	if v := of.Value(); v != (big{1, 2, 3, 4}) {
		t.Errorf("Value() = %v after init", v)
	}
}

// TestOfFnRunningDoesNotBlock checks that a Value call made while New is
// running in another goroutine returns instead of deadlocking.
func TestOfFnRunningDoesNotBlock(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	of := MakeFn(func() int {
		close(started)
		<-release
		return 7
	})
	done := make(chan int)
	go func() { done <- of.Value() }()
	<-started
	if got := of.Value(); got != 0 {
		t.Errorf("Value() during New = %d, want 0", got)
	}
	close(release)
	if got := <-done; got != 7 {
		t.Errorf("initializing Value() = %d, want 7", got)
	}
	if got := of.Value(); got != 7 {
		t.Errorf("Value() after New = %d, want 7", got)
	}
}

func TestOfFnReentrant(t *testing.T) {
	var of OfFn[int]
	of.New = func(...any) int {
		if v := of.Value(); v != 0 {
			t.Errorf("re-entrant Value() = %d, want 0", v)
		}
		if p := of.ValueRef(); p == nil || *p != 0 {
			t.Errorf("re-entrant ValueRef() = %v", p)
		}
		of.SetValue(5) // must not deadlock; the result of New wins
		return 3
	}
	if got := of.Value(); got != 3 {
		t.Fatalf("Value() = %d, want 3", got)
	}

	// Reset from inside New: the result is returned but not cached.
	calls := 0
	var of2 OfFn[int]
	of2.New = func(...any) int {
		calls++
		if calls == 1 {
			of2.Reset()
		}
		return calls
	}
	if got := of2.Value(); got != 1 {
		t.Fatalf("Value() = %d, want 1", got)
	}
	if got := of2.Value(); got != 2 {
		t.Fatalf("Value() after Reset in New = %d, want 2", got)
	}
	if got := of2.Value(); got != 2 {
		t.Fatalf("Value() = %d, want cached 2", got)
	}
}

func TestOfFnSetValueReset(t *testing.T) {
	calls := 0
	of := MakeRefFn(func(r int) int { calls++; return r * 10 })
	of.SetValue(9)
	if got := of.Value(1); got != 9 || calls != 0 {
		t.Fatalf("Value() after SetValue = %d (calls %d), want 9 (0)", got, calls)
	}
	of.Reset()
	if got := of.Value(2); got != 20 || calls != 1 {
		t.Fatalf("Value() after Reset = %d (calls %d), want 20 (1)", got, calls)
	}
	p := of.ValueRef(3)
	if *p != 20 {
		t.Fatalf("ValueRef() = %d, want 20", *p)
	}
	*p = 21
	if got := of.Value(); got != 21 {
		t.Fatalf("Value() after write through ValueRef = %d, want 21", got)
	}
}

func TestOfFnPanicRetries(t *testing.T) {
	calls := 0
	of := MakeFn(func() int {
		calls++
		if calls == 1 {
			panic("boom")
		}
		return calls
	})
	func() {
		defer func() { recover() }()
		of.Value()
	}()
	if got := of.Value(); got != 2 {
		t.Fatalf("Value() after panic = %d, want 2", got)
	}
}

func TestOfFnCached(t *testing.T) {
	calls := 0
	of := OfFnCached[int]{OfFn: MakeRefFn(func(r int) int { calls++; return r * 10 })}
	steps := []struct {
		ref, want, calls int
	}{
		{1, 10, 1},
		{1, 10, 1}, // same key: cached
		{2, 20, 2}, // new key: recomputed right away
		{2, 20, 2},
		{1, 10, 3},
	}
	for i, s := range steps {
		if got := of.Value(s.ref); got != s.want || calls != s.calls {
			t.Fatalf("step %d: Value(%d) = %d (calls %d), want %d (%d)", i, s.ref, got, calls, s.want, s.calls)
		}
	}
	if got := *of.ValueRef(3); got != 30 || calls != 4 {
		t.Fatalf("ValueRef(3) = %d (calls %d), want 30 (4)", got, calls)
	}
	// No ref: keep whatever is cached.
	if got := of.Value(); got != 30 || calls != 4 {
		t.Fatalf("Value() = %d (calls %d), want 30 (4)", got, calls)
	}
}

func TestOf2FnCached(t *testing.T) {
	calls := 0
	of := Of2FnCached[int, int]{Of2Fn: Make2RefFn(func(r int) (int, int) { calls++; return r, -r })}
	for i, s := range []struct{ ref, calls int }{{1, 1}, {1, 1}, {2, 2}, {2, 2}} {
		a, b := of.Value(s.ref)
		if a != s.ref || b != -s.ref || calls != s.calls {
			t.Fatalf("step %d: Value(%d) = %d, %d (calls %d)", i, s.ref, a, b, calls)
		}
	}
}

func TestOf2Fn(t *testing.T) {
	calls := 0
	var of Of2Fn[int, string]
	of.New = func(...any) (int, string) {
		calls++
		if a, b := of.Value(); a != 0 || b != "" {
			t.Errorf("re-entrant Value() = %d, %q", a, b)
		}
		return calls, "x"
	}
	for range 2 {
		if a, b := of.Value(); a != 1 || b != "x" {
			t.Fatalf("Value() = %d, %q, want 1, x", a, b)
		}
	}
	of.SetValue(5, "y")
	if a, b := of.Value(); a != 5 || b != "y" {
		t.Fatalf("Value() after SetValue = %d, %q", a, b)
	}
	of.Reset()
	if a, b := of.Value(); a != 2 || b != "x" {
		t.Fatalf("Value() after Reset = %d, %q", a, b)
	}
}

// A New that Reset has overtaken publishes nothing, whether it ends before
// or after the New of the next Value (R88).
func TestResetDuringNew(t *testing.T) {
	test := func(t *testing.T, value func() string, reset func(), step chan string) {
		old := make(chan string)
		go func() { old <- value() }() // runs the first New
		<-step                         // it is running
		reset()
		if got := value(); got != "new" {
			t.Fatalf("Value() after Reset = %q, want new", got)
		}
		step <- "old" // the first New ends last
		if got := <-old; got != "old" {
			t.Fatalf("the first Value() = %q, want its own result", got)
		}
		if got := value(); got != "new" {
			t.Fatalf("finally Value() = %q, want new", got)
		}
	}
	newFunc := func(step chan string) func() string {
		var calls atomic.Int32
		return func() string {
			if calls.Add(1) > 1 {
				return "new"
			}
			step <- ""
			return <-step
		}
	}
	t.Run("Of", func(t *testing.T) {
		step := make(chan string)
		of := NewFn(newFunc(step))
		test(t, func() string { return of.Value() }, of.Reset, step)
	})
	t.Run("Of2", func(t *testing.T) {
		step := make(chan string)
		f := newFunc(step)
		of := Make2Fn(func() (string, int) { return f(), 0 })
		test(t, func() string { s, _ := of.Value(); return s }, of.Reset, step)
	})
}
