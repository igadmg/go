// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package demo

import (
	"testing"

	"ecs"
)

// R21: two components share a slice of refs, and a pack moves the entities
// down. Each ref is rewritten once: before D76 the second visit took the
// new id for an old one and moved the ref to another entity.
func TestPackSharedSlice(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	d.DemoEntity.SetFreeDelay(0)
	hole := d.DemoEntity.Make()
	a := d.DemoEntity.Make()
	b := d.DemoEntity.Make()
	a.Data.Gold = 1
	b.Data.Gold = 2
	d.DemoEntity.Free(hole) // a and b move down by one

	w := NewLinkWorld()
	shared := []ecs.Ref[DemoEntity]{a.Ref(), b.Ref()}
	for range 2 {
		s := w.Squaddie.Make()
		s.S.Members = shared
	}

	for round := range 3 { // generations alternate between packs
		ecs.PackWorlds()
		for s := range w.Squaddie.Enum() {
			for i, want := range []int{1, 2} {
				e, ok := s.S.Members[i].Load()
				if !ok || e.Data.Gold != want {
					t.Fatalf("pack %d: member %d = %v (ok %v), want the entity with Gold %d", round, i, s.S.Members[i].Id, ok, want)
				}
			}
		}
	}
}

// D76: the generated code does not follow a pointer; a component's
// EcsRepackIds is called on every pack and rewrites what lies behind it.
func TestRepackIds(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	d.DemoEntity.SetFreeDelay(0)
	hole := d.DemoEntity.Make()
	a := d.DemoEntity.Make()
	a.Data.Gold = 5
	d.DemoEntity.Free(hole)

	w := NewLinkWorld()
	s := w.Squaddie.Make()
	s.T.To = a.Ref()
	s.T.Next = &Trail{To: a.Ref()}

	ecs.PackWorlds()

	for s := range w.Squaddie.Enum() {
		if s.T.Repacked != 1 {
			t.Errorf("EcsRepackIds called %d times, want 1", s.T.Repacked)
		}
		for name, r := range map[string]ecs.Ref[DemoEntity]{"To": s.T.To, "Next.To": s.T.Next.To} {
			if e, ok := r.Load(); !ok || e.Data.Gold != 5 {
				t.Errorf("%s = %v after pack (ok %v), want the entity with Gold 5", name, r.Id, ok)
			}
		}
	}
}
