// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package syncex

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func TestMapLoadOrStore(t *testing.T) {
	m := MakeMap[string, int]()
	if v, loaded := m.LoadOrStore("a", 1); v != 1 || loaded {
		t.Fatalf("LoadOrStore(a, 1) on empty map = %d, %v; want 1, false", v, loaded)
	}
	if v, loaded := m.LoadOrStore("a", 2); v != 1 || !loaded {
		t.Fatalf("LoadOrStore(a, 2) = %d, %v; want 1, true", v, loaded)
	}
	if v, ok := m.Load("a"); v != 1 || !ok {
		t.Fatalf("Load(a) = %d, %v; want 1, true", v, ok)
	}
}

func TestMapSwap(t *testing.T) {
	var m Map[string, int]
	if prev, loaded := m.Swap("a", 1); prev != 0 || loaded {
		t.Fatalf("Swap(a, 1) on empty map = %d, %v; want 0, false", prev, loaded)
	}
	if prev, loaded := m.Swap("a", 2); prev != 1 || !loaded {
		t.Fatalf("Swap(a, 2) = %d, %v; want 1, true", prev, loaded)
	}
	if v, _ := m.Load("a"); v != 2 {
		t.Fatalf("Load(a) after Swap = %d, want 2", v)
	}
}

func TestMapLoadAndDelete(t *testing.T) {
	var m Map[int, string]
	m.Store(1, "x")
	if v, loaded := m.LoadAndDelete(1); v != "x" || !loaded {
		t.Fatalf("LoadAndDelete(1) = %q, %v; want x, true", v, loaded)
	}
	if v, loaded := m.LoadAndDelete(1); v != "" || loaded {
		t.Fatalf("second LoadAndDelete(1) = %q, %v; want empty, false", v, loaded)
	}
	if _, ok := m.Load(1); ok {
		t.Fatal("Load(1) after LoadAndDelete: ok = true")
	}
}

func TestMapCompareAndSwapDelete(t *testing.T) {
	var m Map[string, int]
	m.Store("a", 1)
	if m.CompareAndSwap("a", 2, 3) {
		t.Fatal("CompareAndSwap(a, 2, 3) swapped with value 1")
	}
	if !m.CompareAndSwap("a", 1, 3) {
		t.Fatal("CompareAndSwap(a, 1, 3) did not swap")
	}
	if m.CompareAndDelete("a", 1) {
		t.Fatal("CompareAndDelete(a, 1) deleted value 3")
	}
	if !m.CompareAndDelete("a", 3) {
		t.Fatal("CompareAndDelete(a, 3) did not delete")
	}
	m.Store("b", 1)
	m.Delete("b")
	m.Store("c", 1)
	m.Clear()
	if _, ok := m.Load("c"); ok {
		t.Fatal("Load after Clear: ok = true")
	}
}

// Nil stored in a map with an interface value type must not panic.
func TestMapNilInterface(t *testing.T) {
	var m Map[string, error]
	m.Store("nil", nil)

	if v, ok := m.Load("nil"); v != nil || !ok {
		t.Fatalf("Load(nil) = %v, %v; want <nil>, true", v, ok)
	}
	if v, loaded := m.LoadOrStore("nil", errors.New("x")); v != nil || !loaded {
		t.Fatalf("LoadOrStore(nil) = %v, %v; want <nil>, true", v, loaded)
	}
	n := 0
	m.Range(func(k string, v error) bool {
		n++
		if v != nil {
			t.Errorf("Range: %s = %v, want <nil>", k, v)
		}
		return true
	})
	if n != 1 {
		t.Fatalf("Range visited %d entries, want 1", n)
	}
	for v := range m.Values() {
		if v != nil {
			t.Errorf("Values yielded %v, want <nil>", v)
		}
	}
	if prev, loaded := m.Swap("nil", nil); prev != nil || !loaded {
		t.Fatalf("Swap(nil) = %v, %v; want <nil>, true", prev, loaded)
	}
	if v, loaded := m.LoadAndDelete("nil"); v != nil || !loaded {
		t.Fatalf("LoadAndDelete(nil) = %v, %v; want <nil>, true", v, loaded)
	}
}

func TestMapRangeValues(t *testing.T) {
	var m Map[int, int]
	for i := range 5 {
		m.Store(i, i*i)
	}
	var keys []int
	m.Range(func(k, v int) bool {
		if v != k*k {
			t.Errorf("Range: %d = %d, want %d", k, v, k*k)
		}
		keys = append(keys, k)
		return true
	})
	slices.Sort(keys)
	if !slices.Equal(keys, []int{0, 1, 2, 3, 4}) {
		t.Fatalf("Range keys = %v", keys)
	}
	vals := slices.Sorted(m.Values())
	if !slices.Equal(vals, []int{0, 1, 4, 9, 16}) {
		t.Fatalf("Values = %v", vals)
	}
	n := 0
	m.Range(func(k, v int) bool { n++; return false })
	if n != 1 {
		t.Fatalf("Range after false visited %d entries, want 1", n)
	}
}

func TestSliceDo(t *testing.T) {
	var s Slice[int]
	done := make(chan struct{})
	for i := range 10 {
		go func() {
			s.Do(func(v []int) []int { return append(v, i) })
			done <- struct{}{}
		}()
	}
	for range 10 {
		<-done
	}
	s.Do(func(v []int) []int {
		if len(v) != 10 {
			t.Errorf("len = %d, want 10", len(v))
		}
		return v
	})
}

func TestWaitGroupGo(t *testing.T) {
	var n atomic.Int32
	done := make(chan struct{})
	WaitGroupGo(func() {
		if got := n.Load(); got != 3 {
			t.Errorf("waitFn ran with %d functions done, want 3", got)
		}
		close(done)
	}, func() { n.Add(1) }, func() { n.Add(1) }, func() { n.Add(1) })
	<-done

	called := false
	WaitGroupGo(func() { called = true })
	if !called {
		t.Fatal("WaitGroupGo with no functions did not call waitFn")
	}
}

func TestCancellableWaitGroup(t *testing.T) {
	var g CancellableWaitGroup
	g.Prime(context.Background())

	var iterations atomic.Int32
	for range 4 {
		g.Go(func(ctx context.Context) bool {
			iterations.Add(1)
			time.Sleep(time.Millisecond)
			return true // run until canceled
		})
	}
	g.GoWithTimeout(time.Hour, func(ctx context.Context) bool {
		time.Sleep(time.Millisecond)
		return true
	})
	for iterations.Load() < 4 {
		time.Sleep(time.Millisecond)
	}

	finished := make(chan struct{})
	go func() {
		g.CancelWait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(10 * time.Second):
		t.Fatal("CancelWait did not return")
	}
	if g.Ctx().Err() == nil {
		t.Fatal("context not canceled after CancelWait")
	}
	// Calling it again is harmless.
	g.CancelWait()
}
