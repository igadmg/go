// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"
)

// Every field that holds an id is rewritten in place, unexported and
// transient ones too; a storage rewrites the columns that hold ids.
func TestRemapIds(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }

type Inner struct{ to ecs.Ref[Data] }

type Ids []ecs.Id

type Link struct {
	Inner
	Owner  ecs.Id `+"`ecs:\"transient\"`"+`
	all    []ecs.Ref[Data]
	next   *Inner
	byId   map[ecs.Id]int
	named  map[string][]ecs.Ref[Data]
	grid   [4]ecs.Id
	list   Ids
	anon   struct{ r ecs.Ref[Data] }
	plain  int
	fn     func() ecs.Id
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
		"func (c *Inner) EcsRemapIds(fn func(ecs.Id) ecs.Id) { c.to.Id = fn(c.to.Id) }",
		"c.Inner.EcsRemapIds(fn)",
		"c.Owner = fn(c.Owner)",
		"for i0 := range c.all { c.all[i0].Id = fn(c.all[i0].Id) }",
		"if c.next != nil { c.next.EcsRemapIds(fn) }",
		"if len(c.byId) > 0 { m0 := make(map[ecs.Id]int, len(c.byId)); for k0, v0 := range c.byId { var ok bool; if k0, ok = ecs.RemapKey(k0, fn); !ok { continue }; m0[k0] = v0 }; c.byId = m0 }",
		"for k0, v0 := range c.named { for i1 := range v0 { v0[i1].Id = fn(v0[i1].Id) }; c.named[k0] = v0 }",
		"for i0 := range c.grid { c.grid[i0] = fn(c.grid[i0]) }",
		"for i0 := range c.list { c.list[i0] = fn(c.list[i0]) }",
		"c.anon.r.Id = fn(c.anon.r.Id)",
		"func (s *NodeStorage) EcsRemapIds(fn func(ecs.Id) ecs.Id) { for i := range s.compLink.Len() { s.compLink.Item(i).EcsRemapIds(fn) } }",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"c.plain", "c.fn", "(c *Pos) EcsRemapIds", "(c *Data) EcsRemapIds"} {
		if strings.Contains(out, bad) {
			t.Errorf("output contains %q:\n%s", bad, out)
		}
	}
}

// Recursive types settle: a list node that holds an id through itself.
func TestRemapIdsRecursive(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }

type Node struct {
	next *Node
	r    ecs.Ref[Data]
}

type Holder struct{ head *Node }

type E entity { H *Holder }
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	for _, want := range []string{
		"func (c *Node) EcsRemapIds(fn func(ecs.Id) ecs.Id) { if c.next != nil { c.next.EcsRemapIds(fn) }; c.r.Id = fn(c.r.Id) }",
		"func (c *Holder) EcsRemapIds(fn func(ecs.Id) ecs.Id) { if c.head != nil { c.head.EcsRemapIds(fn) } }",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

// A user-declared EcsRemapIds wins and is still called.
func TestRemapIdsUserWins(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }
type Link struct{ to ecs.Ref[Data] }
func (c *Link) EcsRemapIds(fn func(ecs.Id) ecs.Id) { c.to.Id = fn(c.to.Id) }

type E entity { L *Link }
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	if strings.Count(out, "func (c *Link) EcsRemapIds") != 0 {
		t.Errorf("user EcsRemapIds was regenerated:\n%s", out)
	}
	if !strings.Contains(out, "s.compLink.Item(i).EcsRemapIds(fn)") {
		t.Errorf("storage does not call the user method:\n%s", out)
	}
}
