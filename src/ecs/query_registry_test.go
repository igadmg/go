// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"testing"
)

type registryFirstQuery struct{ N int }
type registrySecondQuery struct{ N int }

func Test_QueryRegistryYieldsSourcesInRegistrationOrder(t *testing.T) {
	ResetQueryRegistry()
	t.Cleanup(ResetQueryRegistry)

	if !RegisterQuery(func(w WorldT, yield func(registryFirstQuery) bool) {
		yield(registryFirstQuery{N: 1})
		yield(registryFirstQuery{N: 2})
	}) {
		t.Fatal("RegisterQuery returned false")
	}
	if !RegisterQuery(func(w WorldT, yield func(registryFirstQuery) bool) {
		yield(registryFirstQuery{N: 3})
	}) {
		t.Fatal("RegisterQuery returned false")
	}

	var got []int
	for q := range QuerySeq[registryFirstQuery](0) {
		got = append(got, q.N)
	}

	want := []int{1, 2, 3}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	if QuerySources[registryFirstQuery]() != 2 {
		t.Fatalf("QuerySources = %d, want 2", QuerySources[registryFirstQuery]())
	}
	if !QueryHandled[registryFirstQuery]() {
		t.Fatal("QueryHandled = false for a registered query")
	}
	if QueryHandled[registrySecondQuery]() {
		t.Fatal("QueryHandled = true for an unregistered query")
	}
}

func Test_QueryRegistryStopsWithTheConsumer(t *testing.T) {
	ResetQueryRegistry()
	t.Cleanup(ResetQueryRegistry)

	RegisterQuery(func(w WorldT, yield func(registryFirstQuery) bool) {
		for i := range 10 {
			if !yield(registryFirstQuery{N: i}) {
				return
			}
		}
	})

	seen := 0
	for range QuerySeq[registryFirstQuery](0) {
		seen++
		if seen == 3 {
			break
		}
	}

	if seen != 3 {
		t.Fatalf("consumed %d, want 3", seen)
	}
}

// The iterator walks the storages of the world its consumer passes, not a
// process-global main world.
func Test_QueryRegistryPassesTheWorld(t *testing.T) {
	ResetQueryRegistry()
	t.Cleanup(ResetQueryRegistry)

	const world WorldT = 3
	got := WorldT(0)
	RegisterQuery(func(w WorldT, yield func(registryFirstQuery) bool) {
		got = w
		yield(registryFirstQuery{})
	})

	for range QuerySeq[registryFirstQuery](world) {
	}

	if got != world {
		t.Fatalf("iterator saw world %d, want %d", got, world)
	}
}

func Test_QueryRegistryIsEmptyForUnregisteredQuery(t *testing.T) {
	ResetQueryRegistry()
	t.Cleanup(ResetQueryRegistry)

	for range QuerySeq[registrySecondQuery](0) {
		t.Fatal("unregistered query produced an iterator")
	}

	if QuerySources[registrySecondQuery]() != 0 {
		t.Fatal("QuerySources != 0 for an unregistered query")
	}
}

// break in the first of several sources ends the loop; it went on with the
// next source and panicked (R83).
func Test_QueryRegistryStopsAcrossSources(t *testing.T) {
	ResetQueryRegistry()
	t.Cleanup(ResetQueryRegistry)

	for i := range 3 {
		RegisterQuery(func(w WorldT, yield func(registryFirstQuery) bool) {
			yield(registryFirstQuery{N: i})
		})
	}
	n := 0
	for range QuerySeq[registryFirstQuery](0) {
		n++
		if n == 2 {
			break
		}
	}
	if n != 2 {
		t.Fatalf("the loop ran %d times, want 2", n)
	}
}

// A row went through an interface and was allocated: 10 thousand allocations
// on 10 thousand entities.
func Test_QuerySeqDoesNotAllocateRows(t *testing.T) {
	ResetQueryRegistry()
	t.Cleanup(ResetQueryRegistry)

	rows := make([]registryFirstQuery, 1000)
	for range 2 {
		RegisterQuery(func(w WorldT, yield func(registryFirstQuery) bool) {
			for i := range rows {
				if !yield(registryFirstQuery{N: i + 1000}) {
					return
				}
			}
		})
	}
	sum := 0
	allocs := testing.AllocsPerRun(10, func() {
		for q := range QuerySeq[registryFirstQuery](0) {
			sum += q.N
		}
	})
	// The closures of the loop itself may be on the heap, the rows may not.
	if allocs > 10 {
		t.Errorf("%v allocations for %d rows", allocs, 2*len(rows))
	}
}
