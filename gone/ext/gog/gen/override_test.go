// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"strings"
	"testing"
)

// overrideBase is a base entity whose Prepare and Defer are declared, as an
// imported base's generated ones are: a subclass calls them.
const overrideBase = `
type T struct{ N int }
func (t *T) Prepare() {}
func (t *T) Defer()   {}
`

func overrideSrc(view, extra string) string {
	return `package p
import "ecs"
` + overrideBase + extra + ecsEntity("Base", "\tView *T `ecs:\"virtual\"`") + `
func (Base) Prepare() {}
func (Base) Defer()   {}
` + ecsEntity("Sub", "\tBase\n\tView "+view+" `ecs:\"virtual\"`")
}

// The base's passes run the T part of the override; the subclass runs the
// rest only, down a chain of base components (C embeds M embeds T), with M's
// owned ref reached by its path.
func TestOverrideRunsOwnPart(t *testing.T) {
	src := overrideSrc("*C", `
type M struct {
	T
	Mark ecs.Ref[Leaf]
}
type C struct {
	M
	X int
}
`+ecsEntity("Leaf", ""))
	out := generate(t, src)
	wantAll(t, out,
		"func (e Sub) GeneratedPrepare() {\n\te.Base.Prepare()\n\tif e.View != nil {\n\t\tif x, ok := e.View.M.Mark.Load(); ok {",
		"func (e Sub) DeferPersistent() {\n\tif e.View != nil {\n\t\te.View.M.Mark = e.View.M.Mark.Defer()\n\t}\n}",
		// M's owned Mark sleeps first (D89), then its persistent part goes.
		"func (e Sub) Defer() {\n\te.Base.Defer()\n\tif e.View != nil {\n\t\te.View.M.Mark.Store()\n\t}\n\te.DeferPersistent()\n}",
	)
	for _, m := range []string{"GeneratedPrepare", "Defer"} {
		body := declOf(out, "func (e Sub) "+m+"()")
		if strings.Contains(body, "e.View.Prepare()") || strings.Contains(body, "e.View.Defer()") {
			t.Errorf("Sub.%s runs the whole override, base part included:\n%s", m, body)
		}
	}
}

// declOf returns the declaration in out that starts with sig.
func declOf(out, sig string) string {
	i := strings.Index(out, sig)
	if i < 0 {
		return ""
	}
	j := strings.Index(out[i:], "\n}\n")
	if j < 0 {
		return out[i:]
	}
	return out[i : i+j+3]
}

// An override with the base's own component type is the base's to run.
func TestOverrideSameType(t *testing.T) {
	out := generate(t, overrideSrc("*T", ""))
	wantAll(t, out,
		"func (e Sub) GeneratedPrepare() {\n\te.Base.Prepare()\n}",
		"func (e Sub) Defer() {\n\te.Base.Defer()\n}",
	)
}

// A hand-written pass of the override cannot be run in part: an error, not
// the base part run twice.
func TestOverrideUserPassIsError(t *testing.T) {
	src := overrideSrc("*C", `
type C struct {
	T
	X int
}
func (c *C) Defer() {}
`)
	err := generateErr(t, src)
	if err == nil || !strings.Contains(err.Error(), "C.Defer is written by hand") {
		t.Fatalf("err = %v, want the override's hand-written Defer reported", err)
	}
}

// A base that declares Defer and DeferTransient: the subclass's Defer calls
// the base's Defer, which runs the base's transient part; it must not run it
// again through DeferTransient.
func TestBaseDeferTransientOnce(t *testing.T) {
	src := `package p
import "ecs"
type Tr struct{ N int }
func (t *Tr) Defer() {}
` + ecsEntity("Base", "\tN int") + `
func (Base) Defer()          {}
func (Base) DeferTransient() {}
` + ecsEntity("Sub", "\tBase\n\tTr *Tr `ecs:\"transient\"`")
	out := generate(t, src)
	wantAll(t, out,
		"func (e Sub) DeferTransient() {\n\te.Base.DeferTransient()\n\tif e.Tr != nil {\n\t\te.Tr.Defer()\n\t\t*e.Tr = Tr{}\n\t}\n}",
		"func (e Sub) Defer() {\n\te.Base.Defer()\n\tif e.Tr != nil {\n\t\te.Tr.Defer()\n\t\t*e.Tr = Tr{}\n\t}\n}",
	)
}
