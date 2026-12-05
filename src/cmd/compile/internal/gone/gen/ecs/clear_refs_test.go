// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"
)

// A component that is not saved clears its refs, delegates to an embedded
// component, and the entity/storage delegate in turn.
func TestClearSaveRefs(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }

type Base struct{ B ecs.Ref[Data] }

type Link struct {
	Base
	To  ecs.Ref[Data]
	All []ecs.Ref[Data]
}

type Node entity {
	Link *Link
}
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	for _, want := range []string{
		"func (e *Base) ClearSaveRefs() { e.B = ecs.Ref[Data]{} }",
		"func (e *Link) ClearSaveRefs() { e.Base.ClearSaveRefs(); e.To = ecs.Ref[Data]{}; e.All = nil }",
		"func (e Node) ClearSaveRefs() { if e.Link != nil { e.Link.ClearSaveRefs() } }",
		"func (s *NodeStorage) ClearSaveRefs() { for e := range s.Enum() { e.ClearSaveRefs() } }",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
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
