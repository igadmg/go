// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/types"
	"strings"

	"gone.ext/internal/codegen"
)

// An override of a virtual field of a base entity whose passes the subclass
// calls (a base of another package, or a user-written pass): lowering points
// the base's field into the base part of the override's component
// (e.ScreenEntity.View = &e.View.ScreenView), so the base's Prepare and
// Dispose already run that part. The subclass runs the rest of the override
// only: its own members, and the chain into base components other than the
// one the base's field has. Running the whole override would run the base
// part twice: Prepare and Dispose have no ReentrySet.

// overriddenBase returns the component the base's passes handle for field f
// of e: f overrides a field of e's base. It returns nil when f overrides
// nothing, or an abstract field, which the base's passes skip.
func overriddenBase(e *entity, f *field) *types.Named {
	if e.base == nil || f.owner != e.typ {
		return nil
	}
	bst, ok := e.base.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	fields, _, _ := flattenFields(e.base, bst)
	for _, bf := range fields {
		if bf.name == f.name {
			if isAbstractField(bf) {
				return nil
			}
			return memberComponent(bf)
		}
	}
	return nil
}

// passMethods are the user methods that make pass method impossible to run
// in part: a user-written pass or hook.
func passMethods(method string) []string {
	if method == "Prepare" {
		return []string{"Prepare", "GeneratedPrepare", "BeforePrepare", "AfterPrepare"}
	}
	return []string{"Dispose", "DisposePersistent", "DisposeTransient", "BeforeDispose", "AfterDispose"}
}

// embedsComponent reports that x embeds base by value, at any depth.
func embedsComponent(x, base *types.Named) bool {
	st, ok := x.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Embedded() {
			continue
		}
		n, ok := types.Unalias(f.Type()).(*types.Named)
		if !ok {
			continue
		}
		if types.Identical(n, base) || embedsComponent(n, base) {
			return true
		}
	}
	return false
}

// ownPart renders pass method (Prepare, Dispose, DisposePersistent or
// DisposeTransient) of the component at access, of type c, without its part
// of type base. A part that gog cannot run alone (an imported component, a
// user-written pass or hook) is an error: running it whole would run the
// base part twice.
func ownPart(p *printer, infos map[*types.Named]*componentInfo, where, access string, c, base *types.Named, method string) (string, error) {
	if types.Identical(c, base) {
		return "", nil
	}
	ci := infos[c]
	if ci == nil {
		return "", fmt.Errorf("%s: the base's %s already runs the %s part of %s, and gog cannot run the rest of %s alone (it is not generated here): write %s on the entity",
			where, method, base.Obj().Name(), c.Obj().Name(), c.Obj().Name(), method)
	}
	for _, m := range passMethods(method) {
		if ownMethod(c, m) != nil {
			return "", fmt.Errorf("%s: the base's %s already runs the %s part of %s, and %s.%s is written by hand, so gog cannot run the rest alone: write %s on the entity",
				where, method, base.Obj().Name(), c.Obj().Name(), c.Obj().Name(), m, method)
		}
	}
	byName := map[string]*field{}
	for _, f := range ci.fields {
		byName[f.name] = f
	}
	path := strings.TrimPrefix(access, "e.")

	var b strings.Builder
	// member reports whether f is the base part, or holds it; then it
	// renders the rest of f and returns true.
	member := func(f *field) (bool, error) {
		if f == nil || !f.embedded {
			return false, nil
		}
		x := memberComponent(f)
		if x == nil || !(types.Identical(x, base) || embedsComponent(x, base)) {
			return false, nil
		}
		s, err := ownPart(p, infos, where, access+"."+f.name, x, base, method)
		b.WriteString(s)
		return true, err
	}

	if method == "Prepare" {
		for _, f := range ci.fields {
			if done, err := member(f); done || err != nil {
				if err != nil {
					return "", err
				}
				continue
			}
			g := *f
			g.name = path + "." + f.name
			if s, ok := ownedRefPrepare(p, &g); ok {
				b.WriteString(s)
				continue
			}
			if s, ok := prepareCall(infos, &g); ok {
				b.WriteString(s)
			}
		}
		return b.String(), nil
	}

	var calls []call
	switch method {
	case "DisposePersistent":
		calls = ci.disposeP
	case "DisposeTransient":
		calls = ci.disposeT
	default: // Dispose: DisposeTransient, then DisposePersistent
		if ci.splitDispose {
			calls = append(calls, ci.disposeT...)
		}
		calls = append(calls, ci.disposeP...)
	}
	for _, cl := range calls {
		if done, err := member(byName[cl.field]); done || err != nil {
			if err != nil {
				return "", err
			}
			continue
		}
		cl.field = path + "." + cl.field
		cl.render(p, &b)
	}
	return b.String(), nil
}

// overrideCall renders the subclass's step of pass method on override f,
// whose base part the base's pass already ran.
func overrideCall(p *printer, infos map[*types.Named]*componentInfo, e *entity, f *field, base *types.Named, method string) (string, error) {
	c := memberComponent(f)
	if c == nil {
		return "", nil
	}
	s, err := ownPart(p, infos, e.name+"."+f.name, "e."+f.name, c, base, method)
	if err != nil {
		return "", codegen.Errorf(f.pos, "%v", err)
	}
	if s == "" {
		return "", nil
	}
	if _, ok := types.Unalias(f.typ).(*types.Pointer); ok {
		return fmt.Sprintf("\tif e.%s != nil {\n%s\t}\n", f.name, s), nil
	}
	return s, nil
}
