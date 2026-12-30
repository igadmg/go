// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"strings"
	"testing"
)

func TestTransientScalar(t *testing.T) {
	src := `package p
import "ecs"
type DrawFn func()
type View struct {
	Bound int    ` + "`gog:\"new\"`" + `
	Draw  DrawFn ` + "`ecs:\"transient\" gog:\"new\"`" + `
}
` + ecsEntity("Unit", "\tView *View `gog:\"new: 'bound, @.Render'\"`") + `
func (Unit) Render() {}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e *View) InitPersistent(rs ecs.ReentrySet, bound int) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\te.Bound = bound\n}",
		"func (e *View) InitTransient(rs ecs.ReentrySet, draw DrawFn) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\te.Draw = draw\n}",
		"func (e Unit) InitPersistent(rs ecs.ReentrySet, bound int) {\n\te.View.InitPersistent(rs, bound)\n}",
		"func (e Unit) Init(rs ecs.ReentrySet, bound int) {\n\te.InitPersistent(ecs.ReentrySet{}, bound)\n\te.InitTransient(rs)\n}",
		"func (e Unit) InitTransient(rs ecs.ReentrySet) {\n\te.View.InitTransient(rs, e.Render)\n}",
		"func NewUnit(s *UnitStorage, bound int) Unit",
		// Store clears the transient field; Restore's InitTransient sets it
		// again.
		"func (e *View) DisposeTransient() {\n\te.Draw = nil\n}",
		"func (e Unit) DisposeTransient() {\n\tif e.View != nil {\n\t\te.View.DisposeTransient()\n\t}\n}",
	)
	if strings.Contains(out, "ConstructTransient") {
		t.Errorf("a scalar has nothing to construct:\n%s", out)
	}
}

func TestTransientNeedsExpression(t *testing.T) {
	src := `package p
import "ecs"
type View struct {
	Draw func() ` + "`ecs:\"transient\" gog:\"new\"`" + `
}
` + ecsEntity("Unit", "\tView *View `gog:\"new\"`")
	wantError(t, src, "Unit.View: gog new: draw is a parameter, but the member is transient")

	// The user's pass binds it, or a subclass of an abstract entity.
	generate(t, src+"func (Unit) InitTransient(rs ecs.ReentrySet) {}\n")
	generate(t, strings.Replace(src, "UnitStorage", "Other", -1))
}

func TestTransientOwnedRef(t *testing.T) {
	src := `package p
import "ecs"
type Pos struct{ X int }
func (c *Pos) Init(x int) { c.X = x }
` + ecsEntity("Draw", "\tPos *Pos `gog:\"new\"`") + `
type Sprite struct {
	Call ecs.Ref[Draw] ` + "`ecs:\"transient\" gog:\"new: '#1'\"`" + `
	Keep ecs.Ref[Draw] ` + "`gog:\"new\"`" + `
}
` + ecsEntity("Unit", "\tSprite *Sprite `gog:\"new\"`")
	out := generate(t, src)
	wantAll(t, out,
		// Each part is created in its own pass,
		"func (e *Sprite) ConstructPersistent(rs ecs.ReentrySet, world ecs.WorldT) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\tif e.Keep.Id.IsNull() {",
		"func (e *Sprite) ConstructTransient(rs ecs.ReentrySet, world ecs.WorldT) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\tif e.Call.Id.IsNull() {\n\t\te.Call = ecs.MakeRef[Draw]((Draw{}).GogAllocate(world).Id)\n\t}\n\te.Keep.Restore()\n}",
		// the persistent Keep sleeps with its owner (D89),
		"func (e *Sprite) DisposeTransient() {\n\te.Call = e.Call.Dispose()\n\te.Keep.Store()\n}",
		// initialized in its own pass, each owned entity with a set of its own,
		"func (e *Sprite) InitPersistent(rs ecs.ReentrySet, keep_x int) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\tif _x, _ok := e.Keep.Load(); _ok {\n\t\t_x.Init(ecs.ReentrySet{}, keep_x)\n\t}\n}",
		"func (e *Sprite) InitTransient(rs ecs.ReentrySet) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\tif _x, _ok := e.Call.Load(); _ok {\n\t\t_x.Init(ecs.ReentrySet{}, 1)\n\t}\n}",
		// and released in its own part; Dispose releases both.
		"func (e *Sprite) DisposePersistent() {\n\te.Keep = e.Keep.Dispose()\n",
		"func (e *Sprite) DisposeTransient() {\n\te.Call = e.Call.Dispose()\n",
		"func (e *Sprite) Dispose() {\n\te.DisposeTransient()\n\te.DisposePersistent()\n}",
		// The entity: Construct runs both construction passes, Init both
		// initialization passes, each persistent pass with a set of its own.
		"func (e Unit) ConstructPersistent(rs ecs.ReentrySet) {\n\te.Sprite.ConstructPersistent(rs, e.Id.GetWorld())\n}",
		"func (e Unit) Construct() Unit {\n\te.ConstructPersistent(ecs.ReentrySet{})\n\te.ConstructTransient(ecs.ReentrySet{})\n\treturn e\n}",
		"func (e Unit) Init(rs ecs.ReentrySet, keep_x int) {\n\te.InitPersistent(ecs.ReentrySet{}, keep_x)\n\te.InitTransient(rs)\n}",
		"func NewUnit(s *UnitStorage, keep_x int) Unit {\n\te := s.Make()\n\te = e.Construct()\n\te.Init(ecs.ReentrySet{}, keep_x)\n\treturn e\n}",
		"func (e Unit) ConstructTransient(rs ecs.ReentrySet) {\n\te.Sprite.ConstructTransient(rs, e.Id.GetWorld())\n}",
		"func (e Unit) InitTransient(rs ecs.ReentrySet) {\n\te.Sprite.InitTransient(rs)\n}",
		"func (e Unit) DisposeTransient() {\n\tif e.Sprite != nil {\n\t\te.Sprite.DisposeTransient()\n\t}\n}",
		"func (e Unit) DisposePersistent() {\n\tif e.Sprite != nil {\n\t\te.Sprite.DisposePersistent()\n\t}\n}",
		"func (e Unit) OnDispose() {\n\te.DisposeTransient()\n\te.DisposePersistent()\n}",
	)
}

func TestTransientMembers(t *testing.T) {
	src := `package p
import "ecs"
type Layer struct{ n int }
func (l *Layer) Dispose() {}
type Panel struct {
	ecs.MetaTag ` + "`ecs:\"component, transient\"`" + `
	N int ` + "`gog:\"new\"`" + `
}
` + ecsEntity("Unit", "\tLayer *Layer `ecs:\"transient\"`\n\tPanel *Panel `gog:\"new: '#7'\"`")
	out := generate(t, src)
	wantAll(t, out,
		// A transient component type is built and released whole.
		"func (e *Panel) InitPersistent(rs ecs.ReentrySet, n int) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\te.N = n\n}",
		"func (e Unit) InitTransient(rs ecs.ReentrySet) {\n\te.Panel.InitPersistent(rs, 7)\n}",
		"func (e Unit) Init(rs ecs.ReentrySet) {\n\te.InitTransient(rs)\n}",
		// A transient field is released by DisposeTransient, and a transient
		// component cleared whole: InitTransient sets it again.
		"func (e Unit) DisposeTransient() {\n\tif e.Layer != nil {\n\t\te.Layer.Dispose()\n\t\t*e.Layer = Layer{}\n\t}\n\tif e.Panel != nil {\n\t\t*e.Panel = Panel{}\n\t}\n}",
		"func (e Unit) OnDispose() {\n\te.DisposeTransient()\n}",
	)
}

func TestTransientBase(t *testing.T) {
	src := `package p
import "ecs"
type DrawFn func()
type DrawC struct {
	Call DrawFn ` + "`gog:\"new\"`" + `
}
func (c *DrawC) Dispose() {}
type Base struct {
	ecs.MetaTag ` + "`ecs:\"archetype, transient\"`" + `
	ecs.Archetype
	Draw *DrawC ` + "`gog:\"new: drawCall\"`" + `
}
var _BaseType = ecs.TypeId{}
type BaseStorage struct{}
func (s *BaseStorage) Make(size ...int) Base { return Base{} }
type Sprite struct {
	Base ` + "`gog:\"new: '@.Render'\"`" + `
}
var _SpriteType = ecs.TypeId{}
type SpriteStorage struct{}
func (s *SpriteStorage) Make(size ...int) Sprite { return Sprite{} }
func (Sprite) Render() {}
`
	out := generate(t, src)
	wantAll(t, out,
		// The transient base itself is not split.
		"func (e Base) InitPersistent(rs ecs.ReentrySet, drawCall DrawFn) {\n\te.Draw.InitPersistent(rs, drawCall)\n}",
		"func (e Base) DisposePersistent() {\n\tif e.Draw != nil {\n\t\te.Draw.Dispose()\n\t}\n}",
		"func (e Base) OnDispose() {\n\te.DisposePersistent()\n}",
		// The derived entity builds and releases it in its transient part.
		"func (e Sprite) InitTransient(rs ecs.ReentrySet) {\n\te.Draw.InitPersistent(rs, e.Render)\n}",
		"func (e Sprite) Init(rs ecs.ReentrySet) {\n\te.InitTransient(rs)\n}",
		"func (e Sprite) DisposeTransient() {\n\tif e.Draw != nil {\n\t\te.Draw.Dispose()\n\t\t*e.Draw = DrawC{}\n\t}\n}",
		"func (e Sprite) OnDispose() {\n\te.DisposeTransient()\n}",
	)
	if strings.Contains(out, "func (e Base) DisposeTransient") {
		t.Errorf("a transient entity has no transient part of its own:\n%s", out)
	}
}

func TestTransientParamNotReserved(t *testing.T) {
	if got := safeParamName("rs", 0); got != "rs_" {
		t.Fatalf("safeParamName(rs) = %q", got)
	}
}

// A transient base whose OnDispose is declared (as an imported base's is) is
// released whole by Store: its OnDispose is the subclass's DisposeTransient.
func TestTransientBaseDeclaredDispose(t *testing.T) {
	src := `package p
import "ecs"
` + ecsEntity("Draw", "\tecs.MetaTag `ecs:\"transient\"`") + `
func (Draw) OnDispose() {}
` + ecsEntity("Bunny", "\tDraw\n\tN int")
	// ecsEntity gives Draw a second MetaTag line; keep the transient one.
	src = strings.Replace(src, "\tecs.MetaTag `ecs:\"archetype\"`\n\tecs.Archetype\n\tecs.MetaTag `ecs:\"transient\"`", "\tecs.MetaTag `ecs:\"archetype, transient\"`\n\tecs.Archetype", 1)
	out := generate(t, src)
	wantAll(t, out,
		"func (e Bunny) DisposeTransient() {\n\te.Draw.OnDispose()\n}",
		"func (e Bunny) OnDispose() {\n\te.DisposeTransient()\n}",
	)
}

// The components of a transient base released whole are cleared too, as a
// transient component is (D89): a view asleep with its screen kept the draw
// function of its gfx.BoundDrawCallEntity base and was drawn on.
func TestTransientBaseClearsComponents(t *testing.T) {
	src := `package p
import "ecs"
type Call struct{ Fn func() }
` + ecsEntity("Draw", "\tecs.MetaTag `ecs:\"transient\"`\n\tCall *Call") + `
func (Draw) OnDispose() {}
` + ecsEntity("Bunny", "\tDraw\n\tN int")
	src = strings.Replace(src, "\tecs.MetaTag `ecs:\"archetype\"`\n\tecs.Archetype\n\tecs.MetaTag `ecs:\"transient\"`", "\tecs.MetaTag `ecs:\"archetype, transient\"`\n\tecs.Archetype", 1)
	out := generate(t, src)
	wantAll(t, out,
		"func (e Bunny) DisposeTransient() {\n\te.Draw.OnDispose()\n\tif e.Draw.Call != nil {\n\t\t*e.Draw.Call = Call{}\n\t}\n}",
	)
}

// An owned ref to a transient entity is a transient member without the tag:
// the entity is not stored, its owner's Store releases it and Restore makes
// and initializes it again.
func TestOwnedTransientEntity(t *testing.T) {
	draw := strings.Replace(ecsEntity("Draw", "\tN *N `gog:\"new\"`"), "ecs:\"archetype\"", "ecs:\"archetype, transient\"", 1)
	src := `package p
import "ecs"
type N struct{ X int }
func (c *N) Init(x int) { c.X = x }
` + draw + `
type View struct {
	Back ecs.Ref[Draw] ` + "`gog:\"new: '#1'\"`" + `
}
` + ecsEntity("Unit", "\tView *View `gog:\"new\"`")
	out := generate(t, src)
	wantAll(t, out,
		"func (e *View) ConstructTransient(rs ecs.ReentrySet, world ecs.WorldT) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\tif e.Back.Id.IsNull() {",
		"func (e *View) InitTransient(rs ecs.ReentrySet) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\tif _x, _ok := e.Back.Load(); _ok {\n\t\t_x.Init(ecs.ReentrySet{}, 1)\n\t}\n}",
		"func (e *View) DisposeTransient() {\n\te.Back = e.Back.Dispose()\n}",
		"func (e Unit) DisposeTransient() {\n\tif e.View != nil {\n\t\te.View.DisposeTransient()\n\t}\n}",
	)
	if strings.Contains(out, "func (e *View) ConstructPersistent") {
		t.Errorf("the transient entity is made with the persistent part:\n%s", out)
	}
}

// The generated InitTransient of an abstract base in another package leaves
// out a member whose value is a parameter: a subclass binds it, or the
// member would stay zero without a word.
func TestTransientOfImportedAbstractBase(t *testing.T) {
	abstract := func(field string) string {
		src := strings.Replace(ecsEntity("Base", "\t"+field+" *View `gog:\"new\"`\n\tMark *Mark `gog:\"new: '#7'\"`\n\tModel *Model `ecs:\"abstract\"`"), "BaseStorage", "other", -1)
		return `package base
import "ecs"
type View struct{ Draw func() ` + "`ecs:\"transient\" gog:\"new\"`" + ` }
func (v *View) InitTransient(_gone_gog_rs ecs.ReentrySet, _gone_gog_draw func()) {}
type Mark struct{ K int ` + "`ecs:\"transient\" gog:\"new\"`" + ` }
func (m *Mark) InitTransient(_gone_gog_rs ecs.ReentrySet, _gone_gog_k int) {}
type Model struct{}
` + src
	}
	const generated = `
func (e Base) InitTransient(_gone_gog_rs ecs.ReentrySet) { e.Mark.InitTransient(_gone_gog_rs, 7) }
func (e Base) Init(_gone_gog_rs ecs.ReentrySet, _gone_gog_draw func()) { e.InitTransient(_gone_gog_rs) }
`
	const persistent = "func (e Base) InitPersistent(_gone_gog_rs ecs.ReentrySet, _gone_gog_draw func()) {}\n"
	sub := func(tag string) string {
		return "package p\nimport (\"base\"; \"ecs\")\n" + ecsEntity("Sub", "\tbase.Base"+tag+"\n\tModel *base.Model") + "func (Sub) Render() {}\n"
	}
	const bound = " `gog:\"new: '@.Render'\"`"
	const missing = "Sub.Base (Base.View): gog new: draw is a parameter, but the member is transient"

	for _, tt := range []struct{ name, base string }{
		{"InitTransient", generated},
		{"InitPersistent too", generated + persistent},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runGogOver(t, abstract("View")+tt.base, sub(bound))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"e.Base.InitTransient(rs)\n\te.View.InitTransient(rs, e.Render)\n", "func NewSub(s *SubStorage) Sub"} {
				if !strings.Contains(out, want) {
					t.Errorf("no %q in\n%s", want, out)
				}
			}
			_, err = runGogOver(t, abstract("View")+tt.base, sub(""))
			if err == nil || !strings.Contains(err.Error(), missing) {
				t.Errorf("error %v\nwant %q", err, missing)
			} else if !strings.Contains(err.Error(), "p: p.go:") {
				t.Errorf("error %q is not at the field of p", err)
			}
			// The subclass's own pass binds it.
			out, err = runGogOver(t, abstract("View")+tt.base, sub("")+"func (Sub) InitTransient(rs ecs.ReentrySet) {}\n")
			if err != nil {
				t.Error(err)
			} else if strings.Contains(out, "View.InitTransient") {
				t.Errorf("the member is initialized beside the user's pass:\n%s", out)
			}
		})
	}

	// A pass the user wrote in base handles the member.
	out, err := runGogOver(t, abstract("View")+"func (e Base) InitTransient(rs ecs.ReentrySet) {}\n", sub(""))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "View.InitTransient") {
		t.Errorf("the member is initialized again:\n%s", out)
	}
	_, err = runGogOver(t, abstract("view")+generated, sub(bound))
	if want := "only package base can initialize it"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error %v\nwant %q", err, want)
	}
}
