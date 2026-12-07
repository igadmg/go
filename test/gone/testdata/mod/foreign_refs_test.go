// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package demo

import (
	"testing"

	"ecs"

	"gone.test/demo/other"
)

// A component reaches the refs of a named non-struct type of another
// package through that type's own EcsRemapIds (R12); a struct whose ref is
// only behind a function needs no methods.
func TestForeignNonStructRefs(t *testing.T) {
	id := func(n int) ecs.Id { return ecs.MakeIdGen(n, 1, 1, 0) }
	w := Watched{Things: other.Things{ecs.MakeRef[other.Thing](id(11)), ecs.MakeRef[other.Thing](id(12))}}
	w.EcsRemapIds(func(x ecs.Id) ecs.Id { return x.SetId(x.GetId() + 100) })
	for i, r := range w.Things {
		if want := id(111 + i); r.Id != want {
			t.Errorf("Things[%d] = %v, want %v: the refs of other.Things were not rewritten", i, r.Id, want)
		}
	}
}
