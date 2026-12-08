// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// Every field that holds a ref is rewritten in place, unexported and
// transient ones too; a storage rewrites the columns that hold refs. A raw
// ecs.Id is not rewritten: it is an error (D64, D66).
func TestRemapIds(t *testing.T) {
	out, errs, warns := generateSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }

type Inner struct{ to ecs.Ref[Data] }

type Twin Inner

type Refs []ecs.Ref[Data]

type Ids []ecs.Id

type Link struct {
	Inner
	Owner  ecs.Ref[Data] `+"`ecs:\"transient\"`"+`
	all    []ecs.Ref[Data]
	next   *Inner
	byRef  map[ecs.Ref[Data]]int
	named  map[string][]ecs.Ref[Data]
	grid   [4]ecs.Ref[Data]
	list   Refs
	twin   Twin
	anon   struct{ r ecs.Ref[Data] }
	plain  int
	fn     func() ecs.Ref[Data]
	raw    ecs.Id
	rawMap map[ecs.Id]int
	rawArr [4]ecs.Id
	rawIds Ids
}

type Pos struct{ X, Y int }

type Node entity {
	Link *Link
	Pos  *Pos
}
`)
	if len(warns) != 0 {
		t.Errorf("warnings: %q", warns)
	}
	if len(errs) != 4 {
		t.Errorf("errors = %q, want 4: raw, rawMap, rawArr, Ids", errs)
	}
	for _, e := range errs {
		if !strings.Contains(e, "raw ecs.Id in world data is not supported") {
			t.Errorf("error %q", e)
		}
	}
	for _, want := range []string{
		"func (c *Inner) EcsRemapIds(fn func(ecs.Id) ecs.Id) { c.to.Id = fn(c.to.Id) }",
		"c.Inner.EcsRemapIds(fn)",
		"c.Owner.Id = fn(c.Owner.Id)",
		"for i0 := range c.all { c.all[i0].Id = fn(c.all[i0].Id) }",
		"if len(c.byRef) > 0 { m0 := make(map[ecs.Ref[Data]]int, len(c.byRef)); for k0, v0 := range c.byRef { var ok bool; if k0.Id, ok = ecs.RemapKey(k0.Id, fn); !ok { continue }; m0[k0] = v0 }; c.byRef = m0 }",
		"for k0, v0 := range c.named { for i1 := range v0 { v0[i1].Id = fn(v0[i1].Id) }; c.named[k0] = v0 }",
		"for i0 := range c.grid { c.grid[i0].Id = fn(c.grid[i0].Id) }",
		"func (c *Refs) EcsRemapIds(fn func(ecs.Id) ecs.Id) { for i0 := range (*c) { (*c)[i0].Id = fn((*c)[i0].Id) } }",
		"func (c *Refs) EcsCloneIds() { (*c) = ecs.CloneSlice((*c)) }",
		"c.list.EcsRemapIds(fn)",
		"func (c *Twin) EcsRemapIds(fn func(ecs.Id) ecs.Id) { (*(*Inner)(c)).EcsRemapIds(fn) }",
		"c.twin.EcsRemapIds(fn)",
		"c.anon.r.Id = fn(c.anon.r.Id)",
		"func (s *NodeStorage) EcsRemapIds(fn func(ecs.Id) ecs.Id) { for c := range s.compLink.All() { c.EcsRemapIds(fn) } }",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"c.plain", "c.fn", "c.raw", "c.next", "(c *Ids)", "(c *Pos) EcsRemapIds", "(c *Data) EcsRemapIds"} {
		if strings.Contains(out, bad) {
			t.Errorf("output contains %q:\n%s", bad, out)
		}
	}
}

// D76: a pointer is not followed. A list node keeps the ref it holds by
// value; a type that reaches refs only through a pointer holds none, so a
// shared or cyclic pointee is never rewritten twice or forever (R21).
func TestRemapIdsPointersNotFollowed(t *testing.T) {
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
	if want := "func (c *Node) EcsRemapIds(fn func(ecs.Id) ecs.Id) { c.r.Id = fn(c.r.Id) }"; !strings.Contains(out, want) {
		t.Errorf("output does not contain %q:\n%s", want, out)
	}
	for _, bad := range []string{"c.next", "c.head", "(c *Holder) EcsRemapIds", "EStorage) EcsRemapIds"} {
		if strings.Contains(out, bad) {
			t.Errorf("output contains %q:\n%s", bad, out)
		}
	}
}

// D76: a component that declares EcsRepackIds gets it called by its
// storage's EcsRemapIds, after the generated rewrite, also when the
// generated code finds no ref in it.
func TestRepackIds(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }

type Node struct {
	next *Node
	r    ecs.Ref[Data]
}

type Path struct {
	to   ecs.Ref[Data]
	head *Node
}

func (c *Path) EcsRepackIds(fn func(ecs.Id) ecs.Id) {}

type Raw struct{ head *Node }

func (c *Raw) EcsRepackIds(fn func(ecs.Id) ecs.Id) {}

type Plain struct{ head *Node }

type E entity {
	P *Path
	R *Raw
	N *Plain
}
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	want := "func (s *EStorage) EcsRemapIds(fn func(ecs.Id) ecs.Id) { for c := range s.compPath.All() { c.EcsRemapIds(fn); c.EcsRepackIds(fn) }; for c := range s.compRaw.All() { c.EcsRepackIds(fn) } }"
	if !strings.Contains(out, want) {
		t.Errorf("output does not contain %q:\n%s", want, out)
	}
	for _, bad := range []string{"compPlain.All()", "(c *Raw) EcsRemapIds", "c.head"} {
		if strings.Contains(out, bad) {
			t.Errorf("output contains %q:\n%s", bad, out)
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
func (c *Link) EcsCloneIds() {}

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
		"x/plain.Holder": {PkgName: "plain", Fields: []gone.ImportedField{{Name: "To", Exported: true, Type: "ecs.Ref[x/plain.T]"}}},
		"x/raw.Holder":   {PkgName: "raw", Fields: []gone.ImportedField{{Name: "To", Exported: true, Type: "ecs.Id"}}},
		"x/gonep.Holder": {PkgName: "gonep", Fields: []gone.ImportedField{{Name: "To", Exported: true, Type: "ecs.Id"}}, Methods: []string{"EcsCloneIds", "EcsRemapIds"}},
	}
	out, errs := eventSource(t, imps, `package demo

import (
	"ecs"
	"x/gonep"
	"x/plain"
	"x/raw"
)

type Data struct{ X int }

type Pair[K comparable, V any] struct {
	keys []K
	val  V
	n    int
}

type Key struct{ A, B ecs.Ref[Data] }

type Link struct {
	Gens  []ecs.Ref[Data]
	P     *ecs.Ref[Data]
	pairs Pair[ecs.Ref[Data], int]
	ints  Pair[int, int]
	byKey map[Key][]ecs.Ref[Data]
	g     gonep.Holder
	p     plain.Holder
	r     raw.Holder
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
		"func (c *Link) EcsCloneIds() { c.Gens = ecs.CloneSlice(c.Gens); c.pairs.EcsCloneIds(); if c.byKey != nil { m0 := make(map[Key][]ecs.Ref[Data], len(c.byKey)); for k0, v0 := range c.byKey { v0 = ecs.CloneSlice(v0); m0[k0] = v0 }; c.byKey = m0 }; c.g.EcsCloneIds(); c.p.EcsCloneIds(); c.More = ecs.CloneSlice(c.More) }",
		"func (c *LinkDto) EcsRemapIds(fn func(ecs.Id) ecs.Id) { c.To.Id = fn(c.To.Id); for i0 := range c.More { c.More[i0].Id = fn(c.More[i0].Id) } }",
		"func (c *LinkDto) EcsCloneIds() { c.More = ecs.CloneSlice(c.More) }",
		"ecs.FilterSaved(vals0, filter)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"RemapValue", "c.ints", "c.n", "c.r.", "(c *Data) EcsRemapIds"} {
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

type Data struct{ X int }

type Cache[T any] struct{ d deque.Of[T] }

type Link struct {
	ids  Cache[ecs.Ref[Data]]
	raw  deque.Of[ecs.Ref[Data]]
	ints deque.Of[int]
}

type Node entity { Link *Link }
`)
	if len(errs) != 1 || !strings.Contains(errs[0], "goex/deque.Of holds ecs ids") {
		t.Errorf("errors = %v, want one for the concrete deque.Of[ecs.Ref[Data]]", errs)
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

// A type argument that holds refs only in a container is out of reach of
// ecs.RemapAny: an error, not refs left stale. A named type for it has the
// methods. A generic type that is not a struct gets them too (D64).
func TestRemapIdsTypeArguments(t *testing.T) {
	out, errs := eventSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }

type Box[T any] struct{ v T }

type List[T any] []T

type Refs []ecs.Ref[Data]

type Link struct {
	bad  Box[[]ecs.Ref[Data]]
	good Box[Refs]
	ref  Box[ecs.Ref[Data]]
	list List[ecs.Ref[Data]]
}

type Node entity { Link *Link }
`)
	if len(errs) != 1 || !strings.Contains(errs[0], "type argument []ecs.Ref[Data] holds refs that ecs.RemapAny cannot reach") {
		t.Errorf("errors = %q, want one for Box[[]ecs.Ref[Data]]", errs)
	}
	for _, want := range []string{
		"func (c *Box[T]) EcsRemapIds(fn func(ecs.Id) ecs.Id) { ecs.RemapAny(&c.v, fn) }",
		"func (c *List[T]) EcsRemapIds(fn func(ecs.Id) ecs.Id) { for i0 := range (*c) { ecs.RemapAny(&(*c)[i0], fn) } }",
		"func (c *List[T]) EcsCloneIds() { (*c) = ecs.CloneSlice((*c)); for i0 := range (*c) { ecs.CloneAny(&(*c)[i0]) } }",
		"c.good.EcsRemapIds(fn)",
		"c.ref.EcsRemapIds(fn)",
		"c.list.EcsRemapIds(fn)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

// A local alias as a type argument reaches what it names: an alias of
// ecs.Ref is reached by ecs.RemapAny, an alias of a slice of refs is not
// (R34).
func TestRemapIdsAliasTypeArgument(t *testing.T) {
	_, errs := eventSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }

type Box[T any] struct{ v T }

type R = ecs.Ref[Data]

type RR = R

type RS = []ecs.Ref[Data]

type Link struct {
	ref  Box[R]
	ref2 Box[RR]
	bad  Box[RS]
}

type Node entity { Link *Link }
`)
	if len(errs) != 1 || !strings.Contains(errs[0], "type argument RS holds refs that ecs.RemapAny cannot reach") {
		t.Errorf("errors = %q, want one for Box[RS]", errs)
	}
}

// A type that declares one of the two methods must declare both: the other
// one, generated from its fields, would not match it.
func TestRemapIdsOneUserMethod(t *testing.T) {
	_, errs := eventSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }
type Link struct{ to ecs.Ref[Data] }
func (c *Link) EcsRemapIds(fn func(ecs.Id) ecs.Id) { c.to.Id = fn(c.to.Id) }

type E entity { L *Link }
`)
	if len(errs) != 1 || !strings.Contains(errs[0], "Link declares only one of EcsRemapIds and EcsCloneIds") {
		t.Errorf("errors = %q, want one for Link", errs)
	}
}

// World data keeps no handle: a value of an entity or query type points into
// storage pages that pack moves (D66). A type with its own methods may keep
// a raw id, not a handle.
func TestWorldDataHandles(t *testing.T) {
	_, errs, warns := generateSource(t, baseImports, `package demo

import (
	"ecs"
	"x/base"
)

type Pos struct{ X int }

type Unit entity {
	Pos *Pos
}

type UnitQuery query {
	Pos *Pos
}

type Own struct {
	id   ecs.Id
	unit Unit
}

func (c *Own) EcsRemapIds(fn func(ecs.Id) ecs.Id) { c.id = fn(c.id) }
func (c *Own) EcsCloneIds()                       {}

type Holder struct {
	unit   Unit
	ptr    *Unit
	list   []Unit
	byName map[string]UnitQuery
	q      UnitQuery
	ext    base.Widget
	own    Own
	ok     ecs.Ref[Unit]
}

type Ping struct {
	ecs.MetaTag `+"`ecs:\"event\"`"+`
	Who Unit
}

type Box entity {
	H *Holder
}

type W world {
	Unit
	Box
	Ping
}
`)
	if len(warns) != 0 {
		t.Errorf("warnings: %q", warns)
	}
	want := []string{
		"Unit is an entity handle",    // Holder.unit; Holder.ptr is behind a pointer (D76)
		"Unit is an entity handle",    // Holder.list
		"UnitQuery is a query handle", // Holder.byName
		"UnitQuery is a query handle", // Holder.q
		"base.Widget is an entity handle",
		"Unit is an entity handle", // Own.unit
		"Unit is an entity handle", // Ping.Who
	}
	if len(errs) != len(want) {
		t.Fatalf("errors = %q, want %d", errs, len(want))
	}
	for _, w := range want {
		found := false
		for _, e := range errs {
			if strings.Contains(e, "ecs: "+w) && strings.Contains(e, "(D66)") {
				found = true
			}
		}
		if !found {
			t.Errorf("no error %q in %q", w, errs)
		}
	}
	for _, e := range errs {
		if strings.Contains(e, "raw ecs.Id") {
			t.Errorf("raw id in a type with its own methods reported: %q", e)
		}
	}
}

// A type argument is not a value of world data: whether the instance keeps it
// is the generic declaration's business. Grid keeps its parameter only as an
// ecs.Ref, so Grid[Unit] is world data; a local generic that stores the
// parameter itself keeps a handle and is an error (D66).
func TestWorldDataGenericArguments(t *testing.T) {
	_, errs, _ := generateSource(t, nil, `package demo

import "ecs"

type Pos struct{ X int }

type Unit entity { Pos *Pos }

type Grid[T any] struct{ Start ecs.Ref[T] }

type Wrap[T any] struct{ n int }

type Box[T any] struct{ v T }

type Holder struct {
	grid Grid[Unit]
	wrap Wrap[Unit]
	box  Box[Unit]
}

type HolderEntity entity { H *Holder }
`)
	if len(errs) != 1 || !strings.Contains(errs[0], "Unit is an entity handle") || !strings.Contains(errs[0], "(D66)") {
		t.Fatalf("errors = %q, want one for Box[Unit]", errs)
	}
}

// A type parameter of a generic is not the package's type of the same
// name: Box[int] with a field of type T keeps no raw id of the package's T
// (R33).
func TestWorldDataTypeParamNamedLikePackageType(t *testing.T) {
	_, errs, _ := generateSource(t, nil, `package demo

import "ecs"

type T struct{ id ecs.Id }

type Box[T any] struct{ v T }

type Holder struct {
	box Box[int]
}

type HolderEntity entity { H *Holder }
`)
	if len(errs) != 0 {
		t.Fatalf("errors = %q, want none", errs)
	}
}

// A map key that reaches refs only through a pointer holds none (D76): it
// is neither an error nor rewritten, so Save never rewrites a live value
// through a copied key (R11). An ecs.Ref key, or a struct key that holds
// one by value, is rebuilt.
func TestMapKeyThroughPointer(t *testing.T) {
	out, errs, _ := generateSource(t, nil, `package demo

import "ecs"

type Data struct{ X int }
type Edge struct{ To ecs.Ref[Data] }
type Pair struct{ A, B ecs.Ref[Data] }
type Wrap struct{ e *Edge }
type Plain struct{ n *int }

type Graph struct {
	byPtr   map[*Edge]int
	byWrap  map[Wrap]int
	byArr   map[[2]*Edge]int
	byRef   map[ecs.Ref[Data]]int
	byPair  map[Pair]int
	byPlain map[*Plain]int
}

type G entity { G *Graph }
`)
	if len(errs) != 0 {
		t.Fatalf("errors = %q, want none", errs)
	}
	for _, want := range []string{"range c.byRef", "range c.byPair"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"c.byPtr", "c.byWrap", "c.byArr", "c.byPlain"} {
		if strings.Contains(out, bad) {
			t.Errorf("output contains %q:\n%s", bad, out)
		}
	}
}

// make names the map type the way the file of the generated method can:
// a named map type by its name, another one with that file's imports (R9).
func TestRemapMapTypeInOtherFile(t *testing.T) {
	out, errs := generateFiles(t, nil, `package demo

import (
	e "ecs"
	g "math"
)

type Data struct{ X int }

type ByRef = map[e.Ref[Data]]int

type Inline = struct{ m map[e.Ref[Data]]g.Float64Bits }

var _ = g.Pi
`, `package demo

import "ecs"

type Holder struct {
	m  ByRef
	in Inline
	_r ecs.Ref[Data]
}

type Box entity { H *Holder }
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	for _, want := range []string{
		"m0 := make(ByRef, len(c.m))",
		"m0 := make(map[ecs.Ref[Data]]_gone__math.Float64Bits, len(c.in.m))", // an added import (O9)
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "e.Ref") {
		t.Errorf("output names the other file's import e:\n%s", out)
	}
}

// namedImports adds gone.NamedTypes to fakeImports, as the compiler's
// imports have it.
type namedImports struct {
	fakeImports
	named map[string]gone.ImportedNamed
}

func (n namedImports) Named(path, name string) (gone.ImportedNamed, bool) {
	v, ok := n.named[path+"."+name]
	return v, ok
}

// With the compiler's imports a type of another package is judged by its
// types (R12): a non-struct with the methods is rewritten, a struct whose
// refs are only behind a function is not, and needs no methods.
func TestForeignHasFromTypes(t *testing.T) {
	both := []string{"EcsCloneIds", "EcsRemapIds"}
	imps := namedImports{
		fakeImports: fakeImports{
			"x/o.Cb": {PkgName: "o", Fields: []gone.ImportedField{{Name: "F", Exported: true, Type: "func() ecs.Ref[x/o.T]"}}},
		},
		named: map[string]gone.ImportedNamed{
			"x/o.Refs": {Methods: both, HoldsRefs: true},
			"x/o.Cb":   {},
			"x/o.Bare": {HoldsRefs: true}, // refs, but no methods
		},
	}
	out, errs := eventSource(t, imps, `package demo

import (
	"ecs"
	"x/o"
)

type Data struct{ X int }
type H struct {
	refs o.Refs
	cb   o.Cb
	bare o.Bare
	_r   ecs.Ref[Data]
}
type E entity { H *H }
`)
	if len(errs) != 1 || !strings.Contains(errs[0], "x/o.Bare holds ecs ids but has no EcsRemapIds and EcsCloneIds") {
		t.Errorf("errors = %q, want one about x/o.Bare", errs)
	}
	if !strings.Contains(out, "c.refs.EcsRemapIds(fn)") {
		t.Errorf("o.Refs is not rewritten:\n%s", out)
	}
	if strings.Contains(out, "c.cb.") {
		t.Errorf("o.Cb is rewritten:\n%s", out)
	}
}

// An alias of another package declares no methods: the type it stands for
// is walked as a type of this package, its qualifiers becoming imports of
// the generated file (R24). An alias the imports do not expand still needs
// methods.
func TestForeignAliasExpanded(t *testing.T) {
	ecsQ := map[string]string{"p0": "ecs", "p1": "x/o"}
	imps := namedImports{
		fakeImports: fakeImports{},
		named: map[string]gone.ImportedNamed{
			"x/o.Refs":   {HoldsRefs: true, Alias: "[]p0.Ref[p1.T]", AliasImports: ecsQ},
			"x/o.ByRef":  {HoldsRefs: true, Alias: "map[p0.Ref[p1.T]]int", AliasImports: ecsQ},
			"x/o.Pair":   {HoldsRefs: true, Alias: "struct{A p0.Ref[p1.T]; N int}", AliasImports: ecsQ},
			"x/o.Opaque": {HoldsRefs: true}, // an alias not expanded
		},
	}
	out, errs := eventSource(t, imps, `package demo

import (
	"ecs"
	"x/o"
)

type Data struct{ X int }
type H struct {
	refs  o.Refs
	by    o.ByRef
	pair  o.Pair
	opq   o.Opaque
	_r    ecs.Ref[Data]
}
type E entity { H *H }
`)
	if len(errs) != 1 || !strings.Contains(errs[0], "x/o.Opaque holds ecs ids but has no EcsRemapIds") {
		t.Errorf("errors = %q, want one about x/o.Opaque", errs)
	}
	for _, want := range []string{
		"c.refs[i0].Id = fn(c.refs[i0].Id)",
		"c.pair.A.Id = fn(c.pair.A.Id)",
		"c.refs = ecs.CloneSlice(c.refs)",
		"m0 := make(map[ecs.Ref[o.T]]int, len(c.by))", // the existing import of x/o
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"c.refs.EcsRemapIds", "c.by.EcsRemapIds", "c.pair.EcsRemapIds", "p0.", "p1."} {
		if strings.Contains(out, bad) {
			t.Errorf("output contains %q:\n%s", bad, out)
		}
	}
}

// generateFiles is eventSource for a package of several files.
func generateFiles(t *testing.T, imports gone.Imports, srcs ...string) (string, []string) {
	t.Helper()
	var files []*syntax.File
	for _, src := range srcs {
		files = append(files, parse(t, src))
	}
	plan := gone.NewPlan(files)
	plan.Lower(new(allSink))
	sink := new(allSink)
	outs, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, Imports: imports, DumpOnly: true}, sink)
	gone.ResolveOutputs(outs)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var b strings.Builder
	for _, out := range outs {
		if err := gone.DumpGenerated(&b, out.Decls); err != nil {
			t.Fatalf("DumpGenerated: %v", err)
		}
	}
	return b.String(), sink.errs
}
