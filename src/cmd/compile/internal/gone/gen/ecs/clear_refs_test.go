// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"
)

// A component that is not saved clears its refs through EcsRemapIds, so
// every ref it reaches is cleared (arrays, maps, pointers, named types);
// the entity and the storage delegate in turn.
func TestClearSaveRefs(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }

type Base struct{ B ecs.Ref[Data] }

type Refs []ecs.Ref[Data]

type Link struct {
	Base
	To    ecs.Ref[Data]
	All   []ecs.Ref[Data]
	Next  *Base
	Grid  [4]ecs.Ref[Data]
	ByRef map[ecs.Ref[Data]]int
	List  Refs
	Plain int
}

type Pos struct{ X, Y int }

type Node entity {
	Link *Link
	Pos  *Pos
}
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	for _, want := range []string{
		"func (e *Base) ClearSaveRefs() { e.EcsRemapIds(func(ecs.Id) ecs.Id { return ecs.InvalidId }) }",
		"func (e *Link) ClearSaveRefs() { e.EcsRemapIds(func(ecs.Id) ecs.Id { return ecs.InvalidId }) }",
		"func (c *Link) EcsRemapIds(fn func(ecs.Id) ecs.Id) { c.Base.EcsRemapIds(fn); c.To.Id = fn(c.To.Id); for i0 := range c.All { c.All[i0].Id = fn(c.All[i0].Id) }; for i0 := range c.Grid { c.Grid[i0].Id = fn(c.Grid[i0].Id) }; if len(c.ByRef) > 0 {",
		"c.List.EcsRemapIds(fn) }",
		"func (e Node) ClearSaveRefs() { if e.Link != nil { e.Link.ClearSaveRefs() } }",
		"func (s *NodeStorage) ClearSaveRefs() { for e := range s.Enum() { e.ClearSaveRefs() } }",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "(e *Pos) ClearSaveRefs") || strings.Contains(out, "e.Pos.ClearSaveRefs") {
		t.Errorf("a component without refs got ClearSaveRefs:\n%s", out)
	}
}

// A saved component keeps its refs: Load restores them.
func TestClearSaveRefsSkipsSaved(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }
type Link struct{ To ecs.Ref[Data] `+"`ecs:\"dto\"`"+` }
type Node entity {
	Link *Link `+"`ecs:\"save\"`"+`
}
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	if strings.Contains(out, "ClearSaveRefs") {
		t.Fatalf("a saved component got ClearSaveRefs:\n%s", out)
	}
}

// A user-declared ClearSaveRefs wins; the entity still calls it.
func TestClearSaveRefsUserWins(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }
type Link struct{ To ecs.Ref[Data] `+"`ecs:\"dto\"`"+` }
func (e *Link) ClearSaveRefs() { e.To = ecs.Ref[Data]{} }

type Node entity {
	Link *Link
}
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	if strings.Contains(out, "func (e *Link) ClearSaveRefs()") {
		t.Errorf("the user's ClearSaveRefs was overwritten:\n%s", out)
	}
	if !strings.Contains(out, "func (e Node) ClearSaveRefs() {") {
		t.Errorf("the entity does not call the user's ClearSaveRefs:\n%s", out)
	}
}

// A struct only embedded in a saved component is saved with it and gets no
// ClearSaveRefs; a struct that is also an unsaved component elsewhere keeps
// its own, and the saved component that embeds it gets an empty one, so
// the promoted method never clears the refs Load restored (R35).
func TestClearSaveRefsEmbeddedInSaved(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }

type Inner struct{ To ecs.Ref[Data] `+"`ecs:\"dto\"`"+` }

type Shared struct{ Up ecs.Ref[Data] `+"`ecs:\"dto\"`"+` }

type Saved struct {
	Inner
	Shared
}

type Node entity {
	S *Saved `+"`ecs:\"save\"`"+`
	T *Shared
}
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	for _, want := range []string{
		"func (e *Shared) ClearSaveRefs() { e.EcsRemapIds(",
		"func (e *Saved) ClearSaveRefs() {}",
		"func (e Node) ClearSaveRefs() { if e.T != nil { e.T.ClearSaveRefs() } }",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "(e *Inner) ClearSaveRefs") {
		t.Errorf("a struct embedded only in a saved component got ClearSaveRefs:\n%s", out)
	}
}
