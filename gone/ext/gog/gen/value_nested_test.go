// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"strings"
	"testing"
)

// A field of a component may be a value struct: it is a nested component and
// its Prepare is chained from the generated one. The pointer rule is only for
// the fields of an entity.
func TestValueNestedComponentPrepare(t *testing.T) {
	src := `package p
` + marker + `
type Content struct{ Name string }
func (c Content) Prepare() {}

type View struct {
	Content Content ` + "`gog:\"new\"`" + `
}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	View *View ` + "`gog:\"new\"`" + `
}
type EStorage struct{}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e *View) GeneratedPrepare() {\n\te.Content.Prepare()\n}",
		"func (e *View) InitPersistent(rs ecs.ReentrySet, content Content) {",
		"e.Content = content",
		"func (e E) GeneratedPrepare() {\n\tif e.View != nil {\n\t\te.View.Prepare()\n\t}\n}",
	)
}

// A value struct field of an entity is data, not a component: the invariant
// for entity fields stays pointer-only.
func TestEntityValueFieldIsNotPrepared(t *testing.T) {
	src := `package p
` + marker + `
type Data struct{ N int }
func (d Data) Prepare() {}

type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	Data Data
}
type EStorage struct{}
`
	out := generate(t, src)
	if strings.Contains(out, "Data.Prepare") {
		t.Fatalf("value field of an entity was prepared:\n%s", out)
	}
}

// A value that the component only refers to (ecs:"reference") is a plain
// field, as a ref and a pointer are: no pass goes through it, and gog:"new"
// takes it whole (D126). The blank field has no name to call.
func TestReferenceValueField(t *testing.T) {
	src := `package p
import "ecs"
type Handle struct{ N int }
func (h Handle) Init()    {}
func (h Handle) Prepare() {}
func (h Handle) Dispose()   {}

type View struct {
	Own    Handle
	Shared Handle ` + "`ecs:\"reference\" gog:\"new\"`" + `
	_      Handle
	_      Handle ` + "`ecs:\"transient\"`" + `
}
` + ecsEntity("Unit", "\tView *View `gog:\"new\"`") + `
type Layout struct {
	Target ecs.Ref[Unit] ` + "`ecs:\"reference\"`" + `
	Owned  ecs.Ref[Unit]
}
type Panel struct{ Layout Layout }
` + ecsEntity("Side", "\tPanel *Panel")
	out := generate(t, src)
	wantAll(t, out,
		"func (e *View) GeneratedPrepare() {\n\te.Own.Prepare()\n}",
		"func (e *View) Dispose() {\n\te.Own.Dispose()\n}",
		"e.Shared = shared",
		"e.Owned = e.Owned.Dispose()",
	)
	for _, no := range []string{"e.Shared.", "e._", "e.Target"} {
		if strings.Contains(out, no) {
			t.Errorf("%q in\n%s", no, out)
		}
	}
}
