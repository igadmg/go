// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"strings"
	"testing"
)

// ecsEntity declares a lowered-like entity X of package ecs: the type id,
// the storage with Make, the typed XRef and the Entity methods.
func ecsEntity(x, fields string) string {
	return `
type ` + x + ` struct {
	ecs.MetaTag ` + "`ecs:\"archetype\"`" + `
	ecs.Archetype
` + fields + `
	_store *` + x + `Storage
}
var _` + x + `Type = ecs.TypeId{}
type ` + x + `Storage struct{}
func (s *` + x + `Storage) Make(size ...int) ` + x + ` { return ` + x + `{} }
type ` + x + `Ref struct {
	Id    ecs.Id
	store *` + x + `Storage
}
func (r ` + x + `Ref) Get() (` + x + `, bool) { return ` + x + `{}, false }
func (e ` + x + `) Ref() ` + x + `Ref { return ` + x + `Ref{} }
func (` + x + `) EcsLoad(id ecs.Id) (` + x + `, bool) { return ` + x + `{}, false }
func (` + x + `) EcsRelease(id ecs.Id) bool { return false }
func (` + x + `) EcsHeldBy(s any) bool { return false }
`
}

func TestOwnedEntityMethods(t *testing.T) {
	src := `package p
import "ecs"
type Pos struct{ X int }
func (c *Pos) Init(x int) { c.X = x }
` + ecsEntity("Draw", "\tPos *Pos `gog:\"new\"`")
	out := generate(t, src)
	for _, want := range []string{
		"func (Draw) GogAllocate(world ecs.WorldT) Draw {",
		"ecs.StorageFor(world, _DrawType.Id).(*DrawStorage)",
		"func (e Draw) GogInit(x int) {\n\te.Construct(x)\n}",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
}

func TestOwnedTypedRef(t *testing.T) {
	src := `package p
import "ecs"
type Pos struct{ X int }
func (c *Pos) Init(x int) { c.X = x }
` + ecsEntity("Draw", "\tPos *Pos `gog:\"new\"`") + `
type Sprite struct {
	Call DrawRef ` + "`gog:\"new\"`" + `
	Peer DrawRef ` + "`ecs:\"reference\"`" + `
}
` + ecsEntity("Unit", "\tSprite *Sprite `gog:\"new\"`")
	out := generate(t, src)
	for _, want := range []string{
		// Sprite creates its Draw in the world of the unit.
		"func (e *Sprite) ConstructOwned(world ecs.WorldT) {\n\tif e.Call.Id.IsNull() {\n\t\te.Call = (Draw{}).GogAllocate(world).Ref()\n\t}\n}",
		// and initializes it with the field-prefixed parameter.
		"func (e *Sprite) Init(call_x int) {\n\tif x, ok := e.Call.Get(); ok {\n\t\tx.GogInit(call_x)\n\t}\n}",
		// releases what it owns, not the reference.
		"\tecs.Ref[Draw]{Id: e.Call.Id}.Defer()\n\te.Call = DrawRef{}\n",
		"if x, ok := e.Call.Get(); ok {\n\t\tif p, ok := any(x).(interface{ Prepare() }); ok {",
		// The unit allocates owned entities before Init.
		"\te.Sprite.ConstructOwned(e.Id.GetWorld())\n\te.Sprite.Init(call_x)\n",
		"func NewUnit(s *UnitStorage, call_x int) Unit",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "e.Peer") {
		t.Errorf("a reference is not owned:\n%s", out)
	}
}

func TestOwnedGenericRefRename(t *testing.T) {
	src := `package p
import "ecs"
type Pos struct{ X int }
func (c *Pos) Init(x int) { c.X = x }
` + ecsEntity("Draw", "\tPos *Pos `gog:\"new\"`") + `
type Sprite struct {
	Call ecs.Ref[Draw] ` + "`gog:\"new: px\"`" + `
	All  []ecs.Ref[Draw]
}
`
	out := generate(t, src) // Sprite is not reachable from an entity
	if strings.Contains(out, "Sprite") {
		t.Fatalf("unreachable component generated:\n%s", out)
	}

	src += ecsEntity("Unit", "\tSprite *Sprite `gog:\"new\"`")
	out = generate(t, src)
	for _, want := range []string{
		"e.Call = ecs.MakeRef[Draw]((Draw{}).GogAllocate(world).Id)",
		"func (e *Sprite) Init(px int) {\n\tif x, ok := e.Call.Load(); ok {\n\t\tx.GogInit(px)\n\t}\n}",
		"\te.Call = e.Call.Defer()\n",
		"\tfor _, r := range e.All {\n\t\tr.Defer()\n\t}\n\te.All = nil\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
}

func TestOwnedNestedConstructOwned(t *testing.T) {
	src := `package p
import "ecs"
` + ecsEntity("Draw", "") + `
type Inner struct {
	Call DrawRef ` + "`gog:\"new\"`" + `
}
type Outer struct {
	In *Inner
}
` + ecsEntity("Unit", "\tOuter *Outer")
	out := generate(t, src)
	for _, want := range []string{
		"func (e *Outer) ConstructOwned(world ecs.WorldT) {\n\tif e.In == nil {\n\t\te.In = new(Inner)\n\t}\n\te.In.ConstructOwned(world)\n}",
		"\te.Outer.ConstructOwned(e.Id.GetWorld())\n",
		"func (e Draw) GogInit() {\n}",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
}

func TestOwnedRefTooManyValues(t *testing.T) {
	src := `package p
import "ecs"
` + ecsEntity("Draw", "") + `
type Sprite struct {
	Call DrawRef ` + "`gog:\"new: a\"`" + `
}
` + ecsEntity("Unit", "\tSprite *Sprite `gog:\"new\"`")
	pkg := check(t, src)
	if _, err := generatePackage(&toolsPackage{Name: pkg.Name(), Types: pkg}, collectEntities(pkg)); err == nil {
		t.Fatal("a value for an entity without parameters is accepted")
	}
}
