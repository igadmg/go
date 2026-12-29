// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"strings"
	"testing"
)

// ecsEntity declares a lowered-like entity X of package ecs: the type id,
// the storage with Make, Ref and the Entity methods.
func ecsEntity(x, fields string) string {
	return `
type ` + x + ` struct {
	ecs.MetaTag ` + "`ecs:\"archetype\"`" + `
	ecs.Archetype
` + fields + `
}
var _` + x + `Type = ecs.TypeId{}
type ` + x + `Storage struct{}
func (s *` + x + `Storage) Make(size ...int) ` + x + ` { return ` + x + `{} }
func (e ` + x + `) Ref() ecs.Ref[` + x + `] { return ecs.MakeRef[` + x + `](e.Id) }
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
		// Draw has nothing to construct: GogAllocate only makes it.
		"\treturn s.Make()\n}",
		"func (e Draw) Init(rs ecs.ReentrySet, x int) {\n\te.InitPersistent(ecs.ReentrySet{}, x)\n}",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "GogInit") {
		t.Errorf("GogInit is gone: the owner calls Init:\n%s", out)
	}
}

func TestOwnedRef(t *testing.T) {
	src := `package p
import "ecs"
type Pos struct{ X int }
func (c *Pos) Init(x int) { c.X = x }
` + ecsEntity("Draw", "\tPos *Pos `gog:\"new\"`") + `
type Sprite struct {
	Call ecs.Ref[Draw] ` + "`gog:\"new\"`" + `
	Peer ecs.Ref[Draw] ` + "`ecs:\"reference\"`" + `
}
` + ecsEntity("Unit", "\tSprite *Sprite `gog:\"new\"`")
	out := generate(t, src)
	for _, want := range []string{
		// Sprite creates its Draw in the world of the unit.
		"func (e *Sprite) ConstructPersistent(rs ecs.ReentrySet, world ecs.WorldT) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\tif e.Call.Id.IsNull() {\n\t\te.Call = ecs.MakeRef[Draw]((Draw{}).GogAllocate(world).Id)\n\t}\n}",
		// and initializes it with the field-prefixed parameter.
		"func (e *Sprite) InitPersistent(rs ecs.ReentrySet, call_x int) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\tif _x, _ok := e.Call.Load(); _ok {\n\t\t_x.Init(ecs.ReentrySet{}, call_x)\n\t}\n}",
		// releases what it owns, not the reference.
		"\te.Call = e.Call.Dispose()\n",
		"if p, ok := ecs.Interface[interface{ Prepare() }](e.Call.Id); ok && e.Call.IsValid() {\n\t\tp.Prepare()\n\t}\n",
		// The unit allocates owned entities in Construct, initializes them in Init.
		"func (e Unit) ConstructPersistent(rs ecs.ReentrySet) {\n\te.Sprite.ConstructPersistent(rs, e.Id.GetWorld())\n}",
		"func (e Unit) InitPersistent(rs ecs.ReentrySet, call_x int) {\n\te.Sprite.InitPersistent(rs, call_x)\n}",
		"func (e Unit) Construct() Unit {\n\te.ConstructPersistent(ecs.ReentrySet{})\n\te.ConstructTransient(ecs.ReentrySet{})\n\treturn e\n}",
		// The owned Draw sleeps with the unit and wakes with it (D89).
		"func (e *Sprite) DisposeTransient() {\n\te.Call.Store()\n}",
		"func (e *Sprite) ConstructTransient(rs ecs.ReentrySet, world ecs.WorldT) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\te.Call.Restore()\n}",
		"func (Unit) GogAllocate(world ecs.WorldT) Unit {",
		"\treturn s.Make().Construct()\n}",
		"func NewUnit(s *UnitStorage, call_x int) Unit {\n\te := s.Make()\n\te = e.Construct()\n\te.Init(ecs.ReentrySet{}, call_x)\n\treturn e\n}",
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
	// No local entity has a Sprite, but it has gog fields: entities of other
	// packages use it (as ui.LayoutComponent), so it is generated here.
	out := generate(t, src)
	if !strings.Contains(out, "func (e *Sprite) InitPersistent(rs ecs.ReentrySet, px int) {") {
		t.Fatalf("a component with gog fields used by no local entity is not generated:\n%s", out)
	}

	src += ecsEntity("Unit", "\tSprite *Sprite `gog:\"new\"`")
	out = generate(t, src)
	for _, want := range []string{
		"e.Call = ecs.MakeRef[Draw]((Draw{}).GogAllocate(world).Id)",
		"func (e *Sprite) InitPersistent(rs ecs.ReentrySet, px int) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\tif _x, _ok := e.Call.Load(); _ok {\n\t\t_x.Init(ecs.ReentrySet{}, px)\n\t}\n}",
		"\te.Call = e.Call.Dispose()\n",
		"\tfor _, r := range e.All {\n\t\tr.Dispose()\n\t}\n\te.All = nil\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
}

func TestOwnedNestedConstruct(t *testing.T) {
	src := `package p
import "ecs"
` + ecsEntity("Draw", "") + `
type Inner struct {
	Call ecs.Ref[Draw] ` + "`gog:\"new\"`" + `
}
type Outer struct {
	In *Inner
}
` + ecsEntity("Unit", "\tOuter *Outer")
	out := generate(t, src)
	for _, want := range []string{
		"func (e *Outer) ConstructPersistent(rs ecs.ReentrySet, world ecs.WorldT) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\tif e.In == nil {\n\t\te.In = new(Inner)\n\t}\n\te.In.ConstructPersistent(rs, world)\n}",
		"\te.Outer.ConstructPersistent(rs, e.Id.GetWorld())\n",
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
	Call ecs.Ref[Draw] ` + "`gog:\"new: a\"`" + `
}
` + ecsEntity("Unit", "\tSprite *Sprite `gog:\"new\"`")
	pkg := check(t, src)
	if _, err := generatePackage(&toolsPackage{Name: pkg.Name(), Types: pkg}, collectEntities(pkg)); err == nil {
		t.Fatal("a value for an entity without parameters is accepted")
	}
}
