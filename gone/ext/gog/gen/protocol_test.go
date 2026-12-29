// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"go/types"
	"strings"
	"testing"

	"gone.ext/sdk"
)

// gogen-gog's protocol: NewX = Make, Construct(), Init(rs, params). Each
// pass runs its hook, and a pass with only a hook is still generated.
func TestProtocolHooks(t *testing.T) {
	src := `package p
import "ecs"
` + ecsEntity("Unit", "") + `
func (Unit) AfterConstructPersistent() {}
func (Unit) AfterInitPersistent()      {}
func (Unit) AfterInitTransient()       {}
func (Unit) BeforeInit()               {}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e Unit) ConstructPersistent(rs ecs.ReentrySet) {\n\te.AfterConstructPersistent()\n}",
		"func (e Unit) InitPersistent(rs ecs.ReentrySet) {\n\te.AfterInitPersistent()\n}",
		"func (e Unit) InitTransient(rs ecs.ReentrySet) {\n\te.AfterInitTransient()\n}",
		"func (e Unit) Construct() Unit {\n\te.ConstructPersistent(ecs.ReentrySet{})\n\treturn e\n}",
		"func (e Unit) Init(rs ecs.ReentrySet) {\n\te.BeforeInit()\n\te.InitPersistent(ecs.ReentrySet{})\n\te.InitTransient(rs)\n}",
		"func NewUnit(s *UnitStorage) Unit {\n\te := s.Make()\n\te = e.Construct()\n\te.Init(ecs.ReentrySet{})\n\treturn e\n}",
		"\treturn s.Make().Construct()\n}",
	)
	if strings.Contains(out, "func (e Unit) ConstructTransient") {
		t.Errorf("a pass without steps or hook was generated:\n%s", out)
	}
}

// A user pass replaces the generated one; Init and NewX call it with its own
// parameters.
func TestProtocolUserPass(t *testing.T) {
	src := `package p
import "ecs"
type C struct{ N int ` + "`gog:\"new\"`" + ` }
` + ecsEntity("Unit", "\tC *C `gog:\"new\"`") + `
func (e Unit) InitPersistent(rs ecs.ReentrySet, label string) {}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e Unit) Init(rs ecs.ReentrySet, label string) {\n\te.InitPersistent(ecs.ReentrySet{}, label)\n}",
		"func NewUnit(s *UnitStorage, label string) Unit",
	)
	if strings.Contains(out, "func (e Unit) InitPersistent") {
		t.Errorf("the user's InitPersistent was replaced:\n%s", out)
	}
}

// NewFromPoolX initializes a pooled X again, else makes one as NewX does;
// NewXBlock allocates without initializing, as in gogen-gog.
func TestPoolAndBlock(t *testing.T) {
	src := `package p
import "ecs"
type C struct{ N int ` + "`gog:\"new\"`" + ` }
` + ecsEntity("Unit", "\tC *C `gog:\"new\"`")
	out := generate(t, src)
	wantAll(t, out,
		"func NewFromPoolUnit(s *UnitStorage, pool *ecs.RefPool, n int) Unit {\n"+
			"\tif _r, _ok := ecs.GetFromPoolOf[Unit](pool, _UnitType.Id); _ok {\n"+
			"\t\tif e, _ok := _r.Load(); _ok {\n"+
			"\t\t\te.Init(ecs.ReentrySet{}, n)\n"+
			"\t\t\treturn e\n\t\t}\n\t}\n"+
			"\te := s.Make()\n\te.Init(ecs.ReentrySet{}, n)\n\treturn e\n}",
		"func NewUnitBlock(s *UnitStorage, length int) ecs.Ref[Unit] {\n\treturn ecs.MakeRef[Unit](s.Make(length).Id)\n}",
	)

	// A declared constructor wins.
	out = generate(t, src+"func NewFromPoolUnit() {}\nfunc NewUnitBlock() {}\n")
	if strings.Contains(out, "func NewFromPoolUnit") || strings.Contains(out, "func NewUnitBlock") {
		t.Errorf("a declared constructor was generated again:\n%s", out)
	}
}

// Parameters named like the locals of the generated code are not hidden by
// them (R50): an owned entity was initialized with itself and with the ok of
// its own Load, a pooled one with the ok of the pool.
func TestLocalsDoNotHideParameters(t *testing.T) {
	out := generate(t, `package p
import "ecs"
type C struct{}
func (c *C) InitPersistent(rs ecs.ReentrySet, ok bool, r, x int) {}
`+ecsEntity("Unit", "\tC *C `gog:\"new\"`"))
	wantAll(t, out,
		"func NewFromPoolUnit(s *UnitStorage, pool *ecs.RefPool, ok bool, r int, x int) Unit {\n"+
			"\tif _r, _ok := ecs.GetFromPoolOf[Unit](pool, _UnitType.Id); _ok {\n"+
			"\t\tif e, _ok := _r.Load(); _ok {\n"+
			"\t\t\te.Init(ecs.ReentrySet{}, ok, r, x)\n",
	)

	c := call{kind: callOwnedInit, field: "F", expr: "Load", args: []arg{{param: "x"}, {param: "ok"}}}
	c.owned.ecsPkg = types.NewPackage("ecs", "ecs")
	var b strings.Builder
	c.render(newPrinter(types.NewPackage("example.com/p", "p")), &b)
	if want := "\tif _x, _ok := e.F.Load(); _ok {\n\t\t_x.Init(ecs.ReentrySet{}, x, ok)\n\t}\n"; strings.ReplaceAll(b.String(), sdk.OuterPrefix, "") != want {
		t.Errorf("owned Init = %q, want %q", b.String(), want)
	}
}

// Prepare is BeforePrepare + GeneratedPrepare + AfterPrepare; GeneratedPrepare
// prepares the members and is generated even when the user writes Prepare,
// so that Prepare can call it. A user GeneratedPrepare replaces it.
func TestGeneratedPrepare(t *testing.T) {
	src := `package p
import "ecs"
type Layer struct{}
func (l *Layer) Prepare() {}
type View struct{ Layer *Layer }
` + ecsEntity("Unit", "\tView *View `gog:\"new\"`") + `
func (Unit) BeforePrepare() {}
func (Unit) AfterPrepare()  {}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e *View) GeneratedPrepare() {\n\tif e.Layer != nil {\n\t\te.Layer.Prepare()\n\t}\n}",
		"func (e *View) Prepare() {\n\te.GeneratedPrepare()\n}",
		"func (e Unit) GeneratedPrepare() {\n\tif e.View != nil {\n\t\te.View.Prepare()\n\t}\n}",
		"func (e Unit) Prepare() {\n\te.BeforePrepare()\n\te.GeneratedPrepare()\n\te.AfterPrepare()\n}",
	)

	out = generate(t, src+"func (e Unit) Prepare() {}\n")
	if !strings.Contains(out, "func (e Unit) GeneratedPrepare()") || strings.Contains(out, "func (e Unit) Prepare()") {
		t.Errorf("a user Prepare: want GeneratedPrepare only:\n%s", out)
	}

	out = generate(t, src+"func (e *View) GeneratedPrepare() {}\n")
	if strings.Contains(out, "func (e *View) GeneratedPrepare()") || !strings.Contains(out, "func (e *View) Prepare() {\n\te.GeneratedPrepare()\n}") {
		t.Errorf("a user GeneratedPrepare: want it called, not generated:\n%s", out)
	}
}

// D131: an entity with computed fields is made only as a block of the sizes
// that its Make takes: there is no constructor of one entity.
func TestBlockEntity(t *testing.T) {
	src := func(params string) string {
		return `package p
import "ecs"
type C struct{ N int ` + "`gog:\"new\"`" + ` }
type Pos struct{ X int }
` + strings.Replace(ecsEntity("Tile", "\txy Pos\n\tC *C `gog:\"new\"`"), "Make(size ...int)", "Make("+params+")", 1)
	}
	out := generate(t, src("w, h int"))
	wantAll(t, out,
		"func NewTileBlock(s *TileStorage, w, h int) ecs.Ref[Tile] {\n\treturn ecs.MakeRef[Tile](s.Make(w, h).Id)\n}",
		"func (e Tile) Init(rs ecs.ReentrySet, n int) {",
	)
	for _, no := range []string{"func NewTile(", "func NewFromPoolTile(", "GogAllocate", "e.xy"} {
		if strings.Contains(out, no) {
			t.Errorf("%q in\n%s", no, out)
		}
	}
	wantAll(t, generate(t, src("n int")), "func NewTileBlock(s *TileStorage, n int) ecs.Ref[Tile] {")

	// Nothing to initialize, and nobody can own one tile.
	wantError(t, strings.Replace(src("w, h int"), "xy Pos", "xy Pos `gog:\"new: xy\"`", 1),
		"Tile.xy: gog new: the field is computed, there is nothing to initialize (D131)")
	wantError(t, src("w, h int")+"type Owner struct{ Tile ecs.Ref[Tile] `gog:\"new\"` }\n"+ecsEntity("Unit", "\tOwner *Owner `gog:\"new\"`"),
		"Tile has computed fields and is made only as a block, with NewTileBlock (D131)")
}
