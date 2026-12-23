// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"strings"
	"testing"
)

// The cases below are the shapes of `new` tags used by mengine's game code
// (src/projects/colonization, src/core/dbg, bunnymark) under gogen-gog.

func wantAll(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("output does not contain %q:\n%s", w, out)
		}
	}
}

func generateErr(t *testing.T, src string) error {
	t.Helper()
	pkg := check(t, src)
	_, err := generatePackage(&toolsPackage{Name: pkg.Name(), Types: pkg}, collectEntities(pkg))
	return err
}

const drawSrc = `
type LayerId int
type DrawCallFn func()

const LayerGoods LayerId = 3

// DrawComponent: Init(layer, drawCall) from two scalar gog:"new" fields.
type DrawComponent struct {
	Layer    LayerId    ` + "`gog:\"new\"`" + `
	DrawCall DrawCallFn ` + "`gog:\"new\"`" + `
}
`

// A nested component with nothing to initialize is allocated as well: the
// ECS storage allocates only the components of the entity itself.
func TestNewNestedWithoutInit(t *testing.T) {
	src := `package p
` + marker + `
type Plain struct{ N int }

type Holder struct {
	MetaTag ` + "`ecs:\"component\"`" + `
	Nested *Plain ` + "`gog:\"new\"`" + `
	Later  *Plain
}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	H *Holder ` + "`gog:\"new\"`" + `
	P *Plain  ` + "`gog:\"new\"`" + `
}
type EStorage struct{}
`
	out := generate(t, src)
	wantAll(t, out,
		"\tif e.Nested == nil {\n\t\te.Nested = new(Plain)\n\t}\n",
		"func (e E) InitPersistent(rs ecs.ReentrySet) {\n\te.H.InitPersistent(rs)\n}",
	)
	if strings.Contains(out, "e.Later") || strings.Contains(out, "e.P ") {
		t.Errorf("a field without new, or of the entity, is allocated:\n%s", out)
	}
}

// gog:"new: '#LayerGoods, @.Draw'": both values are expressions, bound in
// order; the entity exposes no parameter for them.
func TestNewPositionalExpressions(t *testing.T) {
	src := `package p
` + marker + drawSrc + `
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	D *DrawComponent ` + "`gog:\"new: '#LayerGoods, @.Draw'\"`" + `
}
type EStorage struct{}
func (e E) Draw() {}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e *DrawComponent) InitPersistent(rs ecs.ReentrySet, layer LayerId, drawCall DrawCallFn)",
		"func (e E) InitPersistent(rs ecs.ReentrySet) {\n\te.D.InitPersistent(rs, LayerGoods, e.Draw)\n}",
		"func NewE(s *EStorage) E",
	)
}

// gog:"new: 'gfx.LayerAuto, background_drawCall'": an expression and a
// rename.
func TestNewExpressionAndRename(t *testing.T) {
	src := `package p
` + marker + drawSrc + `
type gfxT struct{ LayerAuto LayerId }
var gfx gfxT
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	D *DrawComponent ` + "`gog:\"new: 'gfx.LayerAuto, background_drawCall'\"`" + `
}
type EStorage struct{}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e E) InitPersistent(rs ecs.ReentrySet, background_drawCall DrawCallFn) {\n\te.D.InitPersistent(rs, gfx.LayerAuto, background_drawCall)\n}",
		"func NewE(s *EStorage, background_drawCall DrawCallFn) E",
	)
}

const modelSrc = `
// Refs in the game; plain values here (a pointer to a struct would be a
// nested component).
type World int
type Player int
type Colony int

type ScreenModel struct {
	World  World  ` + "`gog:\"new\"`" + `
	Player Player ` + "`gog:\"new\"`" + `
}

type ColonyModel struct {
	World  World  ` + "`gog:\"new\"`" + `
	Colony Colony ` + "`gog:\"new\"`" + `
}
`

// gog:"new: 'world, player'" renames; a quoted plain identifier is a name,
// not an expression. Two fields with the same parameter name share it.
func TestNewRenamesAndSharedParams(t *testing.T) {
	src := `package p
` + marker + modelSrc + `
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	Model  *ScreenModel ` + "`gog:\"new: 'w, p'\"`" + `
	Colony *ColonyModel ` + "`gog:\"new: 'w'\"`" + `
}
type EStorage struct{}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e *ScreenModel) InitPersistent(rs ecs.ReentrySet, world World, player Player)",
		"func (e E) InitPersistent(rs ecs.ReentrySet, w World, p Player, colony Colony) {\n\te.Model.InitPersistent(rs, w, p)\n\te.Colony.InitPersistent(rs, w, colony)\n}",
	)
}

// gog:"new: { panel: '@.Draw' }": the map form binds the parameter that sets
// the target's field of that name; the others keep their names.
func TestNewMapForm(t *testing.T) {
	src := `package p
` + marker + `
type DrawCallFn func()
type ViewModel struct {
	title string     ` + "`gog:\"new\"`" + `
	panel DrawCallFn ` + "`gog:\"new: panel_drawCall\"`" + `
}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	VM *ViewModel ` + "`gog:\"new: {\n\t\tpanel: '@.Draw',\n\t}\"`" + `
}
type EStorage struct{}
func (e E) Draw() {}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e *ViewModel) InitPersistent(rs ecs.ReentrySet, title string, panel_drawCall DrawCallFn)",
		"func (e E) InitPersistent(rs ecs.ReentrySet, title string) {\n\te.VM.InitPersistent(rs, title, e.Draw)\n}",
	)
}

// The map form names a field promoted from an embedded base component as Go
// does: mengine's WorldMapView embeds MapView, and the entity binds the map
// layers of MapView by their own names. They were bound as "MapView" before,
// matched no key, and became parameters of the entity that callers left nil.
func TestNewMapFormEmbeddedComponent(t *testing.T) {
	src := `package p
` + marker + `
type DrawCallFn func()
type BaseView struct {
	panel DrawCallFn ` + "`gog:\"new: panel_drawCall\"`" + `
}
type ViewModel struct {
	BaseView ` + "`gog:\"new\"`" + `
	extra DrawCallFn ` + "`gog:\"new: extra_drawCall\"`" + `
}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	VM *ViewModel ` + "`gog:\"new: {\n\t\tpanel: '@.Draw',\n\t\textra: '@.Extra',\n\t}\"`" + `
}
type EStorage struct{}
func (e E) Draw() {}
func (e E) Extra() {}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e *ViewModel) InitPersistent(rs ecs.ReentrySet, panel_drawCall DrawCallFn, extra_drawCall DrawCallFn)",
		"func (e E) InitPersistent(rs ecs.ReentrySet) {\n\te.VM.InitPersistent(rs, e.Draw, e.Extra)\n}",
		"func NewE(s *EStorage) E",
	)
}

// An embedded base with gog:"new: '#0, @.Render'" binds the parameters the
// base exposes; the base's fields are constructed inline with those values.
func TestNewBaseBinding(t *testing.T) {
	src := `package p
` + marker + drawSrc + `
type Base struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	Draw *DrawComponent ` + "`gog:\"new\"`" + `
}
type BaseStorageI interface{ any }
type BaseStorage struct{}

type Derived struct {
	Base ` + "`gog:\"new: '#0, @.Render'\"`" + `
	Bound *Bound ` + "`gog:\"new\"`" + `
}
type DerivedStorage struct{}
func (e Derived) Render() {}

type Bound struct {
	Rect [4]float32 ` + "`gog:\"new\"`" + `
}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e Base) InitPersistent(rs ecs.ReentrySet, layer LayerId, drawCall DrawCallFn)",
		"func (e Derived) InitPersistent(rs ecs.ReentrySet, rect [4]float32) {\n\te.Draw.InitPersistent(rs, 0, e.Render)\n\te.Bound.InitPersistent(rs, rect)\n}",
		"func NewDerived(s *DerivedStorage, rect [4]float32) Derived",
	)
}

// A base rename flows into the derived signature.
func TestNewBaseRename(t *testing.T) {
	src := `package p
` + marker + drawSrc + `
type Base struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	Draw *DrawComponent ` + "`gog:\"new\"`" + `
}
type BaseStorage struct{}
type Derived struct {
	Base ` + "`gog:\"new: 'l, fn'\"`" + `
}
type DerivedStorage struct{}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e Derived) InitPersistent(rs ecs.ReentrySet, l LayerId, fn DrawCallFn) {\n\te.Draw.InitPersistent(rs, l, fn)\n}",
	)
}

// A base that declares InitPersistent (a user method, or a generated one
// from another package) is initialized through it.
func TestNewBaseInitMethod(t *testing.T) {
	src := `package p
import "ecs"
` + marker + `
type Base struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
}
type BaseStorage struct{}
func (e Base) InitPersistent(rs ecs.ReentrySet, layer int, name string) {}
type Derived struct {
	Base ` + "`gog:\"new: '#7'\"`" + `
}
type DerivedStorage struct{}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e Derived) InitPersistent(rs ecs.ReentrySet, name string) {\n\te.Base.InitPersistent(rs, 7, name)\n}",
		"func NewDerived(s *DerivedStorage, name string) Derived {\n\te := s.Make()\n\te.Init(ecs.ReentrySet{}, name)\n",
	)
}

// A component with a nested component: the tag of the nested field binds
// the child's parameters inside the parent's InitPersistent.
func TestNewNestedComponentBinding(t *testing.T) {
	src := `package p
` + marker + drawSrc + `
type View struct {
	Draw *DrawComponent ` + "`gog:\"new: '#LayerGoods, drawCall'\"`" + `
}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	View *View ` + "`gog:\"new: 'background_drawCall'\"`" + `
}
type EStorage struct{}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e *View) InitPersistent(rs ecs.ReentrySet, drawCall DrawCallFn)",
		"e.Draw = new(DrawComponent)",
		"e.Draw.InitPersistent(rs, LayerGoods, drawCall)",
		"func (e E) InitPersistent(rs ecs.ReentrySet, background_drawCall DrawCallFn) {\n\te.View.InitPersistent(rs, background_drawCall)\n}",
	)
}

func TestNewTagErrors(t *testing.T) {
	head := `package p
` + marker + modelSrc + `
type EStorage struct{}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
`
	for name, fields := range map[string]string{
		"conflict": "Model *ScreenModel `gog:\"new: 'x'\"`\n\tColony *ColonyModel `gog:\"new: '#0, x'\"`\n\tOther *ColonyModel `gog:\"new: 'x'\"`",
		"bad tag":  "Model *ScreenModel `gog:\"new: { a: 'x'\"`",
	} {
		err := generateErr(t, head+"\t"+fields+"\n}\n")
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
