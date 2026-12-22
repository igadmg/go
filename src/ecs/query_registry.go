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
// different query types can share the registry. It walks the storages of the
// world its consumer passes: the registry keeps no main world of its own.
type querySource func(w WorldT, yield func(any) bool)

var (
	queryRegistryMu     sync.RWMutex
	queryRegistryByType = map[reflect.Type][]querySource{}
)

// RegisterQuery adds the iterator of one package for the query type Q and
// reports whether it was added. Every package that owns storages matching Q
// registers its own iterator; the iteration order is the registration order.
// The iterator takes the world whose storages it walks, so one registration
// serves every world.
//
// A query the compiler generated for a package or a declared world needs no
// registration: it is a plain function of the storages it was generated for.
// The registry exists for the cross-package case, where the query owner cannot
// enumerate the storage.
func RegisterQuery[Q any](seq func(w WorldT, yield func(Q) bool)) bool {
	if seq == nil {
		return false
	}

	t := reflect.TypeFor[Q]()
	src := querySource(func(w WorldT, yield func(any) bool) {
		seq(w, func(q Q) bool { return yield(q) })
	})

	queryRegistryMu.Lock()
	queryRegistryByType[t] = append(queryRegistryByType[t], src)
	queryRegistryMu.Unlock()

	return true
}

// QuerySeq returns every registered iterator of Q in registration order, each
// walking the storages of w. It is empty when nobody registered Q: the caller
// decides whether that is an error.
func QuerySeq[Q any](w WorldT) iter.Seq[Q] {
	return func(yield func(Q) bool) {
		queryRegistryMu.RLock()
		srcs := append([]querySource(nil), queryRegistryByType[reflect.TypeFor[Q]()]...)
		queryRegistryMu.RUnlock()

		// A source does not say whether it was stopped: remember it, not to
		// go on with the next one.
		stopped := false
		for _, src := range srcs {
			src(w, func(value any) bool {
				q, ok := value.(Q)
				if !ok {
					return true
				}

				stopped = !yield(q)
				return !stopped
			})
			if stopped {
				return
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

// ResetQueryRegistry drops every registration, including the package
// registration functions. Registrations normally happen once, at program
// start; tests use it to isolate cases.
func ResetQueryRegistry() {
	queryRegistryMu.Lock()
	queryRegistryByType = map[reflect.Type][]querySource{}
	queryRegistryMu.Unlock()

	queryPackagesMu.Lock()
	queryPackages = nil
	queryPackagesRun = false
	queryPackagesHandled = false
	queryPackagesMu.Unlock()
}

// Query package registrations.
//
// A package with .gone entities gets a generated RegisterQueries listing every
// query its entities satisfy (the global query phase, cmd/gone/internal/querygen).
// The generated file also calls RegisterQueryPackage from init, so a program
// runs all of them with one call instead of naming every package by hand.

var (
	queryPackagesMu      sync.Mutex
	queryPackages        []func() bool
	queryPackagesRun     bool
	queryPackagesHandled bool
)

// RegisterQueryPackage adds a package's registration function to the global
// query phase. Generated code calls it from init; a program calls
// RunQueryRegistrations once, after the world is created. The generated
// iterators take the world as an argument, so QuerySeq hands them the world
// of the caller.
func RegisterQueryPackage(register func() bool) {
	if register == nil {
		return
	}

	queryPackagesMu.Lock()
	queryPackages = append(queryPackages, register)
	queryPackagesMu.Unlock()
}

// RunQueryRegistrations runs every registered package function once and
// reports whether any package registered a source. Later calls repeat the
// first answer: registrations are a start-up step, not a per-frame one.
func RunQueryRegistrations() bool {
	queryPackagesMu.Lock()
	if queryPackagesRun {
		handled := queryPackagesHandled
		queryPackagesMu.Unlock()
		return handled
	}
	queryPackagesRun = true
	packages := append([]func() bool(nil), queryPackages...)
	queryPackagesMu.Unlock()

	handled := false
	for _, register := range packages {
		if register() {
			handled = true
		}
	}

	queryPackagesMu.Lock()
	queryPackagesHandled = handled
	queryPackagesMu.Unlock()

	return handled
}
