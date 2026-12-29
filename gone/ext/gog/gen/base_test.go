// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"strings"
	"testing"
)

func TestBaseComponent(t *testing.T) {
	src := `package p
import "ecs"
type Layer struct{ n int }
func (l *Layer) Prepare() {}
func (l *Layer) Dispose()   {}
type ScreenView struct {
	Bound int    ` + "`gog:\"new\"`" + `
	Layer *Layer ` + "`gog:\"new\"`" + `
}
type SubScreenView struct {
	ScreenView
	Extra int ` + "`gog:\"new\"`" + `
}
` + ecsEntity("Unit", "\tView *SubScreenView `gog:\"new\"`")
	out := generate(t, src)
	wantAll(t, out,
		// The base is always initialized and its parameters are exposed.
		"func (e *SubScreenView) InitPersistent(rs ecs.ReentrySet, bound int, extra int) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\te.ScreenView.InitPersistent(rs, bound)\n\te.Extra = extra\n}",
		"func (e *SubScreenView) GeneratedPrepare() {\n\te.ScreenView.Prepare()\n}",
		"func (e *SubScreenView) Prepare() {\n\te.GeneratedPrepare()\n}",
		"func (e *SubScreenView) Dispose() {\n\te.ScreenView.Dispose()\n}",
		"func (e Unit) InitPersistent(rs ecs.ReentrySet, bound int, extra int) {\n\te.View.InitPersistent(rs, bound, extra)\n}",
		"e.View.Prepare()",
		"e.View.Dispose()",
	)
}

func TestBaseComponentTagged(t *testing.T) {
	src := `package p
import "ecs"
type DrawFn func()
type Draw struct {
	Call DrawFn ` + "`gog:\"new\"`" + `
	Z    int    ` + "`gog:\"new\"`" + `
}
type Sprite struct {
	Draw ` + "`gog:\"new: 'call, #3'\"`" + `
}
` + ecsEntity("Unit", "\tSprite *Sprite `gog:\"new: '@.Render'\"`") + `
func (Unit) Render() {}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e *Sprite) InitPersistent(rs ecs.ReentrySet, call DrawFn) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\te.Draw.InitPersistent(rs, call, 3)\n}",
		"func (e Unit) InitPersistent(rs ecs.ReentrySet) {\n\te.Sprite.InitPersistent(rs, e.Render)\n}",
	)
}

func TestBaseComponentTransient(t *testing.T) {
	src := `package p
import "ecs"
type DrawFn func()
type Draw struct {
	Call DrawFn ` + "`gog:\"new\"`" + `
}
func (d *Draw) Dispose() {}
type Sprite struct {
	Draw ` + "`ecs:\"transient\"`" + `
	N int ` + "`gog:\"new\"`" + `
}
` + ecsEntity("Unit", "\tSprite *Sprite `gog:\"new: '1, @.Render'\"`") + `
func (Unit) Render() {}
`
	out := generate(t, src)
	wantAll(t, out,
		// A transient base goes wholly into the transient part.
		"func (e *Sprite) InitPersistent(rs ecs.ReentrySet, n int) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\te.N = n\n}",
		"func (e *Sprite) InitTransient(rs ecs.ReentrySet, call DrawFn) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\te.Draw.InitPersistent(rs, call)\n}",
		"func (e *Sprite) DisposeTransient() {\n\te.Draw.Dispose()\n\te.Draw = Draw{}\n}",
		"func (e *Sprite) Dispose() {\n\te.DisposeTransient()\n}",
		"func (e Unit) InitTransient(rs ecs.ReentrySet) {\n\te.Sprite.InitTransient(rs, e.Render)\n}",
	)
}

func TestBaseComponentNoLifecycle(t *testing.T) {
	src := `package p
import "ecs"
type Plain struct{ X int }
type Holder struct {
	Plain
	ecs.TypeId
}
` + ecsEntity("Unit", "\tH *Holder `gog:\"new\"`")
	out := generate(t, src)
	if strings.Contains(out, "func (e *Holder)") || strings.Contains(out, "func (e *Plain)") {
		t.Errorf("a base without lifecycle generates methods:\n%s", out)
	}
}
