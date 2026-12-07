// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"

	"cmd/compile/internal/gone"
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
		"func (s *NodeStorage) EcsRemapIds(fn func(ecs.Id) ecs.Id) { for c := range s.compLink.All() { c.EcsRemapIds(fn) } }",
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
	if !strings.Contains(out, "for c := range s.compLink.All() { c.EcsRemapIds(fn) }") {
		t.Errorf("storage does not call the user method:\n%s", out)
	}
}

// D62: no id is rewritten by reflection. Generics, composite map keys,
// types of other packages and DTOs go through generated methods; EcsCloneIds
// unshares what holds ids; a type of another package without the methods is
// an error.
func TestRemapIdsWithoutReflection(t *testing.T) {
	imps := fakeImports{
		"x/plain.Holder": {PkgName: "plain", Fields: []gone.ImportedField{{Name: "To", Exported: true, Type: "ecs.Id"}}},
		"x/gonep.Holder": {PkgName: "gonep", Fields: []gone.ImportedField{{Name: "To", Exported: true, Type: "ecs.Id"}}, Methods: []string{"EcsCloneIds", "EcsRemapIds"}},
	}
	out, errs := eventSource(t, imps, `package demo

import (
	"ecs"
	"x/gonep"
	"x/plain"
)

type Data struct{ X int }

type Pair[K comparable, V any] struct {
	keys []K
	val  V
	n    int
}

type Key struct{ A, B ecs.Id }

type Link struct {
	Gens  []ecs.Ref[Data]
	P     *ecs.Id
	pairs Pair[ecs.Id, int]
	ints  Pair[int, int]
	byKey map[Key][]ecs.Id
	g     gonep.Holder
	p     plain.Holder
	To    ecs.Ref[Data]   `+"`ecs:\"dto\"`"+`
	More  []ecs.Ref[Data] `+"`ecs:\"dto\"`"+`
}

type Node entity {
	Link *Link `+"`ecs:\"save\"`"+`
}
`)
	if len(errs) != 1 || !strings.Contains(errs[0], "x/plain.Holder holds ecs ids but has no EcsRemapIds and EcsCloneIds") {
		t.Errorf("errors = %v, want one for x/plain.Holder", errs)
	}
	for _, want := range []string{
		"func (c *Pair[K, V]) EcsRemapIds(fn func(ecs.Id) ecs.Id) { for i0 := range c.keys { ecs.RemapAny(&c.keys[i0], fn) }; ecs.RemapAny(&c.val, fn) }",
		"func (c *Pair[K, V]) EcsCloneIds() { c.keys = ecs.CloneSlice(c.keys); for i0 := range c.keys { ecs.CloneAny(&c.keys[i0]) }; ecs.CloneAny(&c.val) }",
		"c.pairs.EcsRemapIds(fn)",
		"if !ecs.RemapKeyFunc(fn, func(fn func(ecs.Id) ecs.Id) { k0.EcsRemapIds(fn) }) { continue }",
		"c.g.EcsRemapIds(fn)",
		"func (c *Link) EcsCloneIds() { c.Gens = ecs.CloneSlice(c.Gens); if c.P != nil { p0 := *c.P; c.P = &p0 }; c.pairs.EcsCloneIds(); if c.byKey != nil { m0 := make(map[Key][]ecs.Id, len(c.byKey)); for k0, v0 := range c.byKey { v0 = ecs.CloneSlice(v0); m0[k0] = v0 }; c.byKey = m0 }; c.g.EcsCloneIds(); c.p.EcsCloneIds(); c.More = ecs.CloneSlice(c.More) }",
		"func (c *LinkDto) EcsRemapIds(fn func(ecs.Id) ecs.Id) { c.To.Id = fn(c.To.Id); for i0 := range c.More { c.More[i0].Id = fn(c.More[i0].Id) } }",
		"func (c *LinkDto) EcsCloneIds() { c.More = ecs.CloneSlice(c.More) }",
		"ecs.FilterSaved(vals0, filter)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"RemapValue", "c.ints", "c.n", "(c *Data) EcsRemapIds"} {
		if strings.Contains(out, bad) {
			t.Errorf("output contains %q:\n%s", bad, out)
		}
	}
}

// A generic over a container of a plain Go package is no error: whether it
// holds ids is known only per instance, so the container is rewritten
// dynamically. A concrete instance that holds ids must have the methods.
func TestRemapIdsGenericOverPlainContainer(t *testing.T) {
	imps := fakeImports{
		"goex/deque.Of": {PkgName: "deque", Fields: []gone.ImportedField{{Name: "pages", Type: "[][]T"}}},
	}
	out, errs := eventSource(t, imps, `package demo

import (
	"ecs"
	"goex/deque"
)

type Cache[T any] struct{ d deque.Of[T] }

type Link struct {
	ids  Cache[ecs.Id]
	raw  deque.Of[ecs.Id]
	ints deque.Of[int]
}

type Node entity { Link *Link }
`)
	if len(errs) != 1 || !strings.Contains(errs[0], "goex/deque.Of holds ecs ids") {
		t.Errorf("errors = %v, want one for the concrete deque.Of[ecs.Id]", errs)
	}
	for _, want := range []string{
		"func (c *Cache[T]) EcsRemapIds(fn func(ecs.Id) ecs.Id) { ecs.RemapAny(&c.d, fn) }",
		"c.ids.EcsRemapIds(fn)",
		"c.raw.EcsRemapIds(fn)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "c.ints") {
		t.Errorf("deque.Of[int] is rewritten:\n%s", out)
	}
}
