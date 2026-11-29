// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"slices"
	"sync"
)

type void = struct{}

var none = void{}

// reserve grows x to length size, zeroing new elements, and returns it.
func reserve[S ~[]E, E any](x S, size int) S {
	if len(x) < size {
		if size > cap(x) {
			x = slices.Grow(x, size-len(x))
		}
		x = x[:size]
	}
	return x
}

// maskRight returns a mask with the low width bits set.
func maskRight(width uint) uint {
	return 1<<width - 1
}

// appendMultiMap appends value to m[key].
func appendMultiMap[K comparable, V any](m map[K][]V, key K, value V) map[K][]V {
	m[key] = append(m[key], value)
	return m
}

// intersects reports whether m1 and m2 share a key.
func intersects[K comparable, V any](m1, m2 map[K]V) bool {
	if len(m2) > len(m1) {
		m1, m2 = m2, m1
	}
	for k := range m2 {
		if _, ok := m1[k]; ok {
			return true
		}
	}
	return false
}

// blockShift returns the total length of all blocks before the last one.
func blockShift(blocks []block) int {
	shift := 0
	for _, b := range blocks {
		shift += b.length
	}
	return shift
}

// syncSlice is a mutex-protected slice used by the world for pending task
// scheduling and unscheduling.
type syncSlice[T any] struct {
	s  []T
	mu sync.Mutex
}

// do locks the slice, passes its current contents to fn, and stores the slice
// returned by fn.
func (s *syncSlice[T]) do(fn func(v []T) []T) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.s = fn(s.s)
}
