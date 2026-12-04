// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/types"
	"sort"
	"strings"
)

// componentInfo is the lifecycle plan for a local component type.
type componentInfo struct {
	name   string
	typ    *types.Named
	fields []*field

	initUser   *types.Func
	initParams []param
	initCalls  []call // generated Init: one step per gog:"new" field
	hasInit    bool
	err        error // a bad gog tag, reported when the package is generated

	hasPrepare bool
	hasDefer   bool

	// constructOwned: the component creates owned entities (gog:"new" on an
	// entity ref, itself or in a nested component) in ConstructOwned.
	constructOwned bool

	filled    bool
	lifecycle bool
}

// collectComponents finds local component types reachable from entity fields.
// Imported components are not generated here: their methods are already in the
// export data.
func collectComponents(pkg *types.Package, entities []*entity) map[*types.Named]*componentInfo {
	set := map[*types.Named]bool{}
	var add func(named *types.Named)
	add = func(named *types.Named) {
		if named == nil || set[named] || named.Obj().Pkg() != pkg {
			return
		}
		st, ok := named.Underlying().(*types.Struct)
		if !ok {
			return
		}
		set[named] = true
		for _, f := range componentFields(st) {
			if c := component(f.typ); c != nil {
				add(c)
			}
		}
	}
	for _, e := range entities {
		for _, f := range e.fields {
			if c := component(f.typ); c != nil {
				add(c)
			}
		}
	}

	infos := make(map[*types.Named]*componentInfo, len(set))
	for named := range set {
		infos[named] = &componentInfo{
			name:   named.Obj().Name(),
			typ:    named,
			fields: componentFields(named.Underlying().(*types.Struct)),
		}
	}
	for _, ci := range infos {
		fillComponentInit(ci, infos)
	}
	for _, ci := range infos {
		computeComponentLifecycle(ci, infos, map[*types.Named]bool{})
	}
	return infos
}

func componentFields(st *types.Struct) []*field {
	var out []*field
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		switch f.Name() {
		case "MetaTag", "Archetype":
			continue
		}
		out = append(out, &field{name: f.Name(), typ: f.Type(), tag: st.Tag(i)})
	}
	return out
}

// fillComponentInit plans the generated Init of a component: one step per
// gog:"new" field, with the parameters bound by its tag. Nested components
// are planned first; their parameters become this component's parameters.
func fillComponentInit(ci *componentInfo, infos map[*types.Named]*componentInfo) {
	if ci.filled {
		return
	}
	ci.filled = true

	if fn := ownMethod(ci.typ, "Init"); fn != nil {
		ci.initUser = fn
		ci.hasInit = true
		ci.initParams = signatureParams(fn)
		return
	}

	p := newPrinter(ci.typ.Obj().Pkg())
	for _, f := range ci.fields {
		where := ci.name + "." + f.name
		spec, err := newSpecOf(f.tag)
		if err != nil {
			ci.err = fmt.Errorf("%s: %v", where, err)
			return
		}
		if !spec.present {
			continue
		}
		if c := component(f.typ); c != nil {
			if child := infos[c]; child != nil {
				fillComponentInit(child, infos)
			}
		}
		// Nested components are not allocated by the ECS storage (only
		// entity-level component slots are); Init allocates them.
		_, isPtr := f.typ.(*types.Pointer)
		cl, exposed, ok, err := fieldCall(p, where, f, spec, infos, isPtr && component(f.typ) != nil)
		if err != nil {
			ci.err = err
			return
		}
		if !ok {
			continue
		}
		if err := mergeParams(ci.name, &ci.initParams, exposed); err != nil {
			ci.err = err
			return
		}
		ci.initCalls = append(ci.initCalls, cl)
		ci.hasInit = true
	}
	if hasOwnMethod(ci.typ, "BeforeInit") || hasOwnMethod(ci.typ, "AfterInit") {
		ci.hasInit = true
	}
}

func computeComponentLifecycle(ci *componentInfo, infos map[*types.Named]*componentInfo, visiting map[*types.Named]bool) {
	if ci.lifecycle {
		return
	}
	if visiting[ci.typ] {
		return
	}
	visiting[ci.typ] = true
	defer func() { ci.lifecycle = true }()

	ci.hasPrepare = ownMethod(ci.typ, "Prepare") != nil ||
		ownMethod(ci.typ, "BeforePrepare") != nil ||
		ownMethod(ci.typ, "AfterPrepare") != nil
	ci.hasDefer = ownMethod(ci.typ, "Defer") != nil ||
		ownMethod(ci.typ, "DeferPersistent") != nil ||
		ownMethod(ci.typ, "DeferTransient") != nil ||
		ownMethod(ci.typ, "BeforeDefer") != nil ||
		ownMethod(ci.typ, "AfterDefer") != nil

	ci.constructOwned = needsConstructOwned(ci.typ, map[*types.Named]bool{})
	for _, f := range ci.fields {
		if _, ok := ownedRefOf(f); ok {
			// Owned entities are prepared and released by the component;
			// whether the entity has Prepare is checked when it runs.
			ci.hasPrepare = true
			ci.hasDefer = true
			continue
		}
		c := component(f.typ)
		if c == nil {
			continue
		}
		child := infos[c]
		if child == nil {
			if ownMethod(c, "Prepare") != nil || ownMethod(c, "BeforePrepare") != nil || ownMethod(c, "AfterPrepare") != nil {
				ci.hasPrepare = true
			}
			if ownMethod(c, "Defer") != nil || ownMethod(c, "DeferPersistent") != nil || ownMethod(c, "DeferTransient") != nil {
				ci.hasDefer = true
			}
			continue
		}
		computeComponentLifecycle(child, infos, visiting)
		if child.hasPrepare {
			ci.hasPrepare = true
		}
		if child.hasDefer {
			ci.hasDefer = true
		}
	}
}

func generateComponent(p *printer, b *strings.Builder, ci *componentInfo, infos map[*types.Named]*componentInfo) error {
	if err := generateComponentInit(p, b, ci, infos); err != nil {
		return err
	}
	generateConstructOwned(p, b, ci)
	generateComponentPrepare(p, b, ci, infos)
	generateComponentDefer(p, b, ci, infos)
	return nil
}

// ownedRefPrepare prepares the entities f owns.
func ownedRefPrepare(f *field) (string, bool) {
	o, ok := ownedRefOf(f)
	if !ok {
		return "", false
	}
	if o.slice {
		return fmt.Sprintf("\tfor _, r := range e.%s {\n\t%s\t}\n", f.name, o.prepareStmt("r")), true
	}
	return "\t" + o.prepareStmt("e."+f.name), true
}

// ownedRefDefer releases the entities f owns and clears the field.
func ownedRefDefer(p *printer, f *field) (string, bool) {
	o, ok := ownedRefOf(f)
	if !ok {
		return "", false
	}
	if o.slice {
		return fmt.Sprintf("\tfor _, r := range e.%s {\n\t\t%s\n\t}\n\te.%s = nil\n", f.name, o.deferStmt(p, "r"), f.name), true
	}
	if o.generic {
		return fmt.Sprintf("\te.%s = %s\n", f.name, o.deferStmt(p, "e."+f.name)), true
	}
	return fmt.Sprintf("\t%s\n\te.%s = %s{}\n", o.deferStmt(p, "e."+f.name), f.name, p.typeString(f.typ)), true
}

func generateComponentInit(p *printer, b *strings.Builder, ci *componentInfo, infos map[*types.Named]*componentInfo) error {
	if ci.err != nil {
		return ci.err
	}
	if ci.initUser != nil {
		return nil
	}
	var body strings.Builder
	if hasOwnMethod(ci.typ, "BeforeInit") {
		body.WriteString("\te.BeforeInit()\n")
	}
	for _, cl := range ci.initCalls {
		if cl.alloc != "" {
			// The printer of the plan does not know this file's imports.
			cl.alloc = p.typeString(component(fieldType(ci, cl.field)))
		}
		cl.render(&body)
	}
	if hasOwnMethod(ci.typ, "AfterInit") {
		body.WriteString("\te.AfterInit()\n")
	}
	if body.Len() == 0 {
		return nil
	}
	fmt.Fprintf(b, "\nfunc (e *%s) Init(%s) {\n%s}\n", ci.name, paramList(p, ci.initParams), body.String())
	return nil
}

// fieldType returns the type of a component field by name.
func fieldType(ci *componentInfo, name string) types.Type {
	for _, f := range ci.fields {
		if f.name == name {
			return f.typ
		}
	}
	return nil
}

func generateComponentPrepare(p *printer, b *strings.Builder, ci *componentInfo, infos map[*types.Named]*componentInfo) {
	if ownMethod(ci.typ, "Prepare") != nil {
		return
	}
	var body strings.Builder
	if hasOwnMethod(ci.typ, "BeforePrepare") {
		body.WriteString("\te.BeforePrepare()\n")
	}
	for _, f := range ci.fields {
		if s, ok := ownedRefPrepare(f); ok {
			body.WriteString(s)
			continue
		}
		if call, ok := componentLifecycleCall(infos, f, "Prepare"); ok {
			body.WriteString(call)
		}
	}
	if hasOwnMethod(ci.typ, "AfterPrepare") {
		body.WriteString("\te.AfterPrepare()\n")
	}
	if body.Len() == 0 {
		return
	}
	fmt.Fprintf(b, "\nfunc (e *%s) Prepare() {\n%s}\n", ci.name, body.String())
}

func generateComponentDefer(p *printer, b *strings.Builder, ci *componentInfo, infos map[*types.Named]*componentInfo) {
	if ownMethod(ci.typ, "Defer") != nil {
		return
	}
	var body strings.Builder
	if ownMethod(ci.typ, "DeferTransient") != nil {
		body.WriteString("\te.DeferTransient()\n")
	}
	if ownMethod(ci.typ, "DeferPersistent") != nil {
		body.WriteString("\te.DeferPersistent()\n")
	}
	if body.Len() == 0 {
		if hasOwnMethod(ci.typ, "BeforeDefer") {
			body.WriteString("\te.BeforeDefer()\n")
		}
		for _, f := range ci.fields {
			if s, ok := ownedRefDefer(p, f); ok {
				body.WriteString(s)
				continue
			}
			if call, ok := componentLifecycleCall(infos, f, "Defer"); ok {
				body.WriteString(call)
			}
		}
		if hasOwnMethod(ci.typ, "AfterDefer") {
			body.WriteString("\te.AfterDefer()\n")
		}
	}
	if body.Len() == 0 {
		return
	}
	fmt.Fprintf(b, "\nfunc (e *%s) Defer() {\n%s}\n", ci.name, body.String())
}

// componentLifecycleCall renders a call from one component to a child. A
// generated child method is known from infos; an imported child is checked
// through its method set.
func componentLifecycleCall(infos map[*types.Named]*componentInfo, f *field, method string) (string, bool) {
	c := component(f.typ)
	if c == nil {
		return "", false
	}
	if child := infos[c]; child != nil {
		switch method {
		case "Prepare":
			if !child.hasPrepare {
				return "", false
			}
		case "Defer":
			if !child.hasDefer {
				return "", false
			}
		}
	} else {
		fn := ownMethod(c, method)
		if fn == nil {
			return "", false
		}
		if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() != 0 {
			return "", false
		}
	}
	access := "e." + f.name
	if _, ok := f.typ.Underlying().(*types.Pointer); ok {
		return fmt.Sprintf("\tif %s != nil {\n\t\t%s.%s()\n\t}\n", access, access, method), true
	}
	return fmt.Sprintf("\t%s.%s()\n", access, method), true
}

func sortedComponents(infos map[*types.Named]*componentInfo) []*componentInfo {
	out := make([]*componentInfo, 0, len(infos))
	for _, ci := range infos {
		if ci != nil {
			out = append(out, ci)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}
