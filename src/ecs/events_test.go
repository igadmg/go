// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"slices"
	"sync"
	"testing"
)

func TestEventsDoTakesAndClears(t *testing.T) {
	var q Events[int]
	q.Schedule(1)
	q.Schedule(2)
	var got []int
	for e := range q.Do() {
		got = append(got, e)
		if e == 1 {
			q.Schedule(3) // during Do: waits for the next one
		}
	}
	if !slices.Equal(got, []int{1, 2}) {
		t.Fatalf("Do = %v, want [1 2]", got)
	}
	if got := slices.Collect(q.Do()); !slices.Equal(got, []int{3}) {
		t.Fatalf("next Do = %v, want the event scheduled during the first", got)
	}
	if q.Len() != 0 || len(slices.Collect(q.Do())) != 0 {
		t.Fatal("Do did not clear the queue")
	}
}

func TestEventsDoStoppedKeepsTheRest(t *testing.T) {
	var q Events[int]
	q.Schedule(1)
	q.Schedule(2)
	q.Schedule(3)
	for e := range q.Do() {
		q.Schedule(4)
		if e == 1 {
			break
		}
	}
	if got := slices.Collect(q.Do()); !slices.Equal(got, []int{2, 3, 4}) {
		t.Fatalf("after a stopped Do = %v, want the rest ahead of the new event", got)
	}
}

func TestEventsReset(t *testing.T) {
	var q Events[string]
	q.Schedule("a")
	q.Reset()
	if q.Len() != 0 || len(slices.Collect(q.Do())) != 0 {
		t.Fatal("Reset left events queued")
	}
}

func TestEventsScheduleConcurrent(t *testing.T) {
	var q Events[int]
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 100 {
				q.Schedule(g*100 + i)
			}
		}()
	}
	n := 0
	for n < 800 {
		for range q.Do() {
			n++
		}
	}
	wg.Wait()
	if n != 800 || q.Len() != 0 {
		t.Fatalf("handled %d events, %d left; want 800 and none", n, q.Len())
	}
}

// A handler that panics loses its own event, not those after it (R85).
func TestEventsDoPanicKeepsTheRest(t *testing.T) {
	var q Events[int]
	for i := range 4 {
		q.Schedule(i + 1)
	}
	func() {
		defer func() { recover() }()
		for e := range q.Do() {
			if e == 2 {
				q.Schedule(5)
				panic("handler")
			}
		}
	}()
	if got := slices.Collect(q.Do()); !slices.Equal(got, []int{3, 4, 5}) {
		t.Fatalf("after a panic Do = %v, want [3 4 5]", got)
	}
}
