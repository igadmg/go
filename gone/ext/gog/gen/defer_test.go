// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"strings"
	"testing"
)

// An entity's persistent release steps go to DisposePersistent, and OnDispose
// calls both parts, as in gogen-gog.
func TestEntityDisposePersistent(t *testing.T) {
	src := `package p
import "ecs"
type C struct{}
func (c *C) Dispose() {}
` + ecsEntity("E", "\tC *C")
	out := generate(t, src)
	wantAll(t, out,
		"func (e E) DisposePersistent() {\n\tif e.C != nil {\n\t\te.C.Dispose()\n\t}\n}",
		"func (e E) OnDispose() {\n\te.DisposePersistent()\n}",
	)
}

// A hand-written DisposePersistent replaces the generated one and is called
// from OnDispose.
func TestEntityUserDisposePersistent(t *testing.T) {
	src := `package p
import "ecs"
type C struct{}
func (c *C) Dispose() {}
` + ecsEntity("E", "\tC *C") + `
func (E) DisposePersistent() {}
`
	out := generate(t, src)
	if strings.Contains(out, "func (e E) DisposePersistent()") {
		t.Fatalf("DisposePersistent generated despite the user's method:\n%s", out)
	}
	wantAll(t, out, "func (e E) OnDispose() {\n\te.DisposePersistent()\n}")
}

// A base with DisposePersistent but no OnDispose owns its persistent part: the
// subclass calls the base's method from its own DisposePersistent.
func TestBaseDisposePersistent(t *testing.T) {
	src := `package p
import "ecs"
` + ecsEntity("Base", "") + `
func (Base) DisposePersistent() {}
` + ecsEntity("Sub", "\tBase")
	out := generate(t, src)
	wantAll(t, out,
		"func (e Sub) DisposePersistent() {\n\te.Base.DisposePersistent()\n}",
		"func (e Sub) OnDispose() {\n\te.DisposePersistent()\n}",
	)
}

// A base that declares OnDispose owns both parts; the subclass must not call the
// base's DisposePersistent again.
func TestBaseDisposeOwnsPersistent(t *testing.T) {
	src := `package p
import "ecs"
` + ecsEntity("Base", "") + `
func (Base) OnDispose()          {}
func (Base) DisposePersistent() {}
` + ecsEntity("Sub", "\tBase")
	out := generate(t, src)
	if strings.Contains(out, "e.Base.DisposePersistent()") {
		t.Fatalf("the subclass calls the base's persistent part twice:\n%s", out)
	}
	wantAll(t, out, "func (e Sub) OnDispose() {\n\te.Base.OnDispose()\n}")
}
