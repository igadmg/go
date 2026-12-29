// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"iter"
	"maps"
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

// querySource is one registered iterator. seq is a
// func(w WorldT, yield func(Q) bool) for the query type Q it is registered
// under. It is kept as it is, and not widened to yield any: that allocated
// every row. It walks the storages of the world its consumer passes: the
// registry keeps no main world of its own.
type querySource struct {
	seq any

	// Of a source that walks a storage of one entity type, and can walk a
	// part of it (RegisterQueryPart): a func(WorldT, Part, func(Q) bool).
	part   any
	entity TypeT
}

var (
	queryRegistryMu sync.RWMutex
	// The slices only grow, so a consumer walks the one it found unlocked.
	queryRegistryByType = map[reflect.Type][]querySource{}
	// queryRows holds, by the query type and the type of the entity, the
	// func(WorldT, Id) (Q, bool) that RegisterQueryRow got. An inner map is
	// replaced and never changed: a reader keeps the one it got.
	queryRows = map[reflect.Type]map[TypeT]any{}
	// queryEntities are the entities that the query phase has seen.
	queryEntities = map[TypeT]bool{}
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
	registerQuerySource[Q](querySource{seq: seq})
	return true
}

// RegisterQueryPart is RegisterQuery for an iterator of the storage of one
// entity type, which can walk a part of it: Each walks several parts at the
// same time. The generated code calls it.
func RegisterQueryPart[Q any](entity TypeT, seq func(w WorldT, part Part, yield func(Q) bool)) bool {
	registerQuerySource[Q](querySource{
		seq:    func(w WorldT, yield func(Q) bool) { seq(w, Part{}, yield) },
		part:   seq,
		entity: entity,
	})
	return true
}

func registerQuerySource[Q any](src querySource) {
	t := reflect.TypeFor[Q]()

	queryRegistryMu.Lock()
	queryRegistryByType[t] = append(queryRegistryByType[t], src)
	queryRegistryMu.Unlock()
}

// querySourcesOf returns the iterators of Q in registration order.
func querySourcesOf[Q any]() []querySource {
	queryRegistryMu.RLock()
	defer queryRegistryMu.RUnlock()
	return queryRegistryByType[reflect.TypeFor[Q]()]
}

// RegisterQueryRow adds the function that makes the row of Q of one entity of
// the type entity, for Rows.At. The generated code calls it next to
// RegisterQuery. The id that at gets is of that type and may be stale.
func RegisterQueryRow[Q any](entity TypeT, at func(w WorldT, id Id) (Q, bool)) {
	t := reflect.TypeFor[Q]()

	queryRegistryMu.Lock()
	defer queryRegistryMu.Unlock()
	rows := maps.Clone(queryRows[t])
	if rows == nil {
		rows = map[TypeT]any{}
	}
	rows[entity] = at
	queryRows[t] = rows
}

// RegisterQueryEntity says that the global query phase has looked for the queries
// of the entity type entity. The generated code calls it for every entity: the
// rows of one that nobody named are missing, not absent.
func RegisterQueryEntity(entity TypeT) {
	queryRegistryMu.Lock()
	queryEntities[entity] = true
	queryRegistryMu.Unlock()
}

// queryRowsOf returns the functions of RegisterQueryRow for Q.
func queryRowsOf[Q any]() map[TypeT]any {
	queryRegistryMu.RLock()
	defer queryRegistryMu.RUnlock()
	return queryRows[reflect.TypeFor[Q]()]
}

// QuerySeq returns every registered iterator of Q in registration order, each
// walking the storages of w. It is empty when nobody registered Q: the caller
// decides whether that is an error.
func QuerySeq[Q any](w WorldT) iter.Seq[Q] {
	return func(yield func(Q) bool) {
		srcs := querySourcesOf[Q]()

		// A source does not say whether it was stopped: remember it, not to
		// go on with the next one.
		stopped := false
		for i, src := range srcs {
			seq := src.seq.(func(WorldT, func(Q) bool))
			if i == len(srcs)-1 {
				seq(w, yield) // nothing to go on with, and a call less per row
				return
			}
			seq(w, func(q Q) bool {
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
	queryRows = map[reflect.Type]map[TypeT]any{}
	queryEntities = map[TypeT]bool{}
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
