// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package demo

import (
	"testing"

	"ecs"
)

// Generated code compiles and works with ecs imported as c and a type
// named loc (D70): its locals carry the _gone_ecs_ prefix.
func TestShadowedNames(t *testing.T) {
	id := func(n int) ecs.Id { return ecs.MakeIdGen(n, 1, 1, 0) }
	s := Shadowed{
		At:    loc{X: 1},
		ByRef: map[ecs.Ref[DemoEntity]]int{ecs.MakeRef[DemoEntity](id(3)): 7},
		To:    ecs.MakeRef[DemoEntity](id(4)),
	}
	s.EcsRemapIds(func(x ecs.Id) ecs.Id { return x.SetId(x.GetId() + 10) })
	if s.To.Id != id(14) || s.ByRef[ecs.MakeRef[DemoEntity](id(13))] != 7 || s.At.X != 1 {
		t.Errorf("EcsRemapIds: %+v", s)
	}
}
