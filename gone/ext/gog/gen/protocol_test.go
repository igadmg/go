// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"strings"
	"testing"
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
