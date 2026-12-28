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
// The generated storage makes the entity value of an id; EcsItem hands it out
// without the caller naming its type (D127). A null, remote, stale or freed
// id, or an entity that is not a T, returns the zero T and false.
func Interface[T any](id Id) (T, bool) {
	var zero T
	if id.IsNull() || id.IsRemote() || !id.IsAllocated() {
		return zero, false
	}
	s, ok := StorageFor(id.GetWorld(), id.GetType()).(interface {
		EcsItem(id Id) (any, bool)
	})
	if !ok {
		return zero, false
	}
	item, ok := s.EcsItem(id.Restore())
	if !ok {
		return zero, false
	}
	t, ok := item.(T)
	return t, ok
}
