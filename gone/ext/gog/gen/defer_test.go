// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"strings"
	"testing"
)

// An entity's persistent release steps go to DeferPersistent, and Defer
// calls both parts, as in gogen-gog.
func TestEntityDeferPersistent(t *testing.T) {
	src := `package p
import "ecs"
type C struct{}
func (c *C) Defer() {}
` + ecsEntity("E", "\tC *C")
	out := generate(t, src)
	wantAll(t, out,
		"func (e E) DeferPersistent() {\n\tif e.C != nil {\n\t\te.C.Defer()\n\t}\n}",
		"func (e E) Defer() {\n\te.DeferPersistent()\n}",
	)
}

// A hand-written DeferPersistent replaces the generated one and is called
// from Defer.
func TestEntityUserDeferPersistent(t *testing.T) {
	src := `package p
import "ecs"
type C struct{}
func (c *C) Defer() {}
` + ecsEntity("E", "\tC *C") + `
func (E) DeferPersistent() {}
`
	out := generate(t, src)
	if strings.Contains(out, "func (e E) DeferPersistent()") {
		t.Fatalf("DeferPersistent generated despite the user's method:\n%s", out)
	}
	wantAll(t, out, "func (e E) Defer() {\n\te.DeferPersistent()\n}")
}

// A base with DeferPersistent but no Defer owns its persistent part: the
// subclass calls the base's method from its own DeferPersistent.
func TestBaseDeferPersistent(t *testing.T) {
	src := `package p
import "ecs"
` + ecsEntity("Base", "") + `
func (Base) DeferPersistent() {}
` + ecsEntity("Sub", "\tBase")
	out := generate(t, src)
	wantAll(t, out,
		"func (e Sub) DeferPersistent() {\n\te.Base.DeferPersistent()\n}",
		"func (e Sub) Defer() {\n\te.DeferPersistent()\n}",
	)
}

// A base that declares Defer owns both parts; the subclass must not call the
// base's DeferPersistent again.
func TestBaseDeferOwnsPersistent(t *testing.T) {
	src := `package p
import "ecs"
` + ecsEntity("Base", "") + `
func (Base) Defer()          {}
func (Base) DeferPersistent() {}
` + ecsEntity("Sub", "\tBase")
	out := generate(t, src)
	if strings.Contains(out, "e.Base.DeferPersistent()") {
		t.Fatalf("the subclass calls the base's persistent part twice:\n%s", out)
	}
	wantAll(t, out, "func (e Sub) Defer() {\n\te.Base.Defer()\n}")
}
