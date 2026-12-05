// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"iter"
	"reflect"
	"sync"
)

// Global query registry.
//
// A generated query iterator belongs to the package that owns the matching
// storages, while the query type may be declared in a package that imports it
// (gfx.DrawQuery sees draw calls of dbg and of games, and gfx cannot import
// them). The storage owner therefore registers its iterator for the imported
// query type here, and the package that declared the query runs every
// registered iterator.
//
// The registry is keyed by the query Go type and keeps the iterators in
// registration order. It knows nothing about what a query means.

// querySource is one registered iterator, widened to any so that iterators of
// different query types can share the registry.
type querySource func(yield func(any) bool)

var (
	queryRegistryMu     sync.RWMutex
	queryRegistryByType = map[reflect.Type][]querySource{}
)

// RegisterQuery adds the iterator of one package for the query type Q and
// reports whether it was added. Every package that owns storages matching Q
// registers its own iterator; the iteration order is the registration order.
//
// A query the compiler generated for a package or a declared world needs no
// registration: it is a plain function of the storages it was generated for.
// The registry exists for the cross-package case, where the query owner cannot
// enumerate the storage.
func RegisterQuery[Q any](seq func(yield func(Q) bool)) bool {
	if seq == nil {
		return false
	}

	t := reflect.TypeFor[Q]()
	src := querySource(func(yield func(any) bool) {
		for q := range seq {
			if !yield(q) {
				return
			}
		}
	})

	queryRegistryMu.Lock()
	queryRegistryByType[t] = append(queryRegistryByType[t], src)
	queryRegistryMu.Unlock()

	return true
}

// QuerySeq returns every registered iterator of Q in registration order. It is
// empty when nobody registered Q: the caller decides whether that is an error.
func QuerySeq[Q any]() iter.Seq[Q] {
	return func(yield func(Q) bool) {
		queryRegistryMu.RLock()
		srcs := append([]querySource(nil), queryRegistryByType[reflect.TypeFor[Q]()]...)
		queryRegistryMu.RUnlock()

		for _, src := range srcs {
			for value := range src {
				q, ok := value.(Q)
				if !ok {
					continue
				}
				if !yield(q) {
					return
				}
			}
		}
	}
}

// QueryHandled reports whether any package registered an iterator for Q. A
// program can use it to fail loudly on a query nobody serves instead of
// silently yielding nothing.
func QueryHandled[Q any]() bool {
	queryRegistryMu.RLock()
	defer queryRegistryMu.RUnlock()

	return len(queryRegistryByType[reflect.TypeFor[Q]()]) != 0
}

// QuerySources is the number of registered iterators of Q, for diagnostics.
func QuerySources[Q any]() int {
	queryRegistryMu.RLock()
	defer queryRegistryMu.RUnlock()

	return len(queryRegistryByType[reflect.TypeFor[Q]()])
}

// ResetQueryRegistry drops every registration. Registrations normally happen
// once, at program start; tests use it to isolate cases.
func ResetQueryRegistry() {
	queryRegistryMu.Lock()
	queryRegistryByType = map[reflect.Type][]querySource{}
	queryRegistryMu.Unlock()
}
