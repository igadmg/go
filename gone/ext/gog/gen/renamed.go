// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"go/token"
	"go/types"
	"strings"

	"gone.ext/internal/codegen"
)

// checkRenamedMethods reports a method under the name it had before D139, and a
// component with OnDispose, the hook of entities: gog would not call it, without
// a word, and what it releases would stay. The
// compiler has this check for the entities of a package and their components;
// here are the components of packages without entities, and what comes from
// packages that are not GONE.
func checkRenamedMethods(entities []*entity, components map[*types.Named]*componentInfo) error {
	check := func(t *types.Named, pos token.Pos) error {
		for _, old := range []string{"Defer", "DeferTransient", "DeferPersistent", "BeforeDefer", "AfterDefer"} {
			if !noArgMethod(t, old) {
				continue
			}
			if !pos.IsValid() {
				pos = methodOf(t, old).Pos()
			}
			return codegen.Errorf(pos, "method %s of %s is called %s now, and nothing calls %s: rename it (D139)", old, t.Obj().Name(), strings.Replace(old, "Defer", "Dispose", 1), old)
		}
		if noArgMethod(t, "OnDispose") {
			if !pos.IsValid() {
				pos = methodOf(t, "OnDispose").Pos()
			}
			return codegen.Errorf(pos, "OnDispose is a hook of entities, and nothing calls that of the component %s: name it Dispose (D152)", t.Obj().Name())
		}
		return nil
	}
	members := func(fields []*field) error {
		for _, f := range fields {
			if c := memberComponent(f); c != nil && components[c] == nil {
				if err := check(c, f.pos); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, ci := range sortedComponents(components) {
		if err := check(ci.typ, token.NoPos); err != nil {
			return err
		}
		if err := members(ci.fields); err != nil {
			return err
		}
	}
	for _, e := range entities {
		if err := members(e.fields); err != nil {
			return err
		}
	}
	return nil
}
