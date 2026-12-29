// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "sync/atomic"

// makeTrace is the function of SetMakeTrace, or nil.
var makeTrace atomic.Pointer[func(first Id, n int)]

// SetMakeTrace sets the function to call for every entity that is made, in any
// world, or removes it if fn is nil. It is for debugging: there is one for the
// program, and a program that sets none pays for one check per Make (D145).
//
// A block is one call: first is the id of its first entity and n its length. For
// a single entity n is 1. RegisteredTypeName(first.GetType()) names the type.
//
// fn is called on the goroutine that makes the entity, before its components are
// there: it has only the id, and must not use the storages. Commands of
// different tasks make entities at the same time, so calls may overlap.
//
// The entities that Load reads are not made, and neither is one taken out of a
// RefPool.
func SetMakeTrace(fn func(first Id, n int)) {
	if fn == nil {
		makeTrace.Store(nil)
		return
	}
	makeTrace.Store(&fn)
}

// traceMake reports n entities from first on.
func traceMake(first Id, n int) {
	if fn := makeTrace.Load(); fn != nil {
		(*fn)(first, n)
	}
}
