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
