// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// Interface returns the entity named by id as T.
//
// It is for a query row that contains an Id and some component, while the
// caller needs an interface implemented by the entity itself: the component
// does not know its owner. For example, InputSchemeSelector is generated on
// the entity and SelectInputScheme must reach it before its first scheme
// exists.
//
// The generated storage keeps the concrete entity value; EcsItems hands it
// out without the caller naming its generated type. A null, remote, stale or
// freed id, or an entity that is not a T, returns the zero T and false.
func Interface[T any](id Id) (T, bool) {
	var zero T
	if id.IsNull() || id.IsRemote() || !id.IsAllocated() {
		return zero, false
	}

	s, ok := StorageFor(id.GetWorld(), id.GetType()).(interface {
		EcsItems() func(yield func(Id, any) bool)
	})
	if !ok {
		return zero, false
	}

	want := id.Restore()
	for eid, item := range s.EcsItems() {
		if eid != want {
			continue
		}
		t, ok := item.(T)
		if !ok {
			return zero, false
		}
		return t, true
	}
	return zero, false
}
