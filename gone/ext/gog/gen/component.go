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
	hasInit    bool
	hasPrepare bool
	hasDefer   bool
}

// collectComponents finds local component types reachable from entity fields.
// Imported components are not generated here: their methods are already in the
// export data. The map key is the named type, which is how field types are
// compared.
func collectComponents(pkg *types.Package, entities []*entity) map[*types.Named]*componentInfo {
	infos := map[*types.Named]*componentInfo{}
	var add func(named *types.Named)
	add = func(named *types.Named) {
		if named == nil {
			return
		}
		if _, ok := infos[named]; ok {
			return
		}
		if named.Obj().Pkg() != pkg {
			return
		}
		st, ok := named.Underlying().(*types.Struct)
		if !ok {
			return
		}
		infos[named] = nil // cycle guard
		fields := componentFields(st)
		for _, f := range fields {
			if c := component(f.typ); c != nil && c.Obj().Pkg() == pkg {
				add(c)
			}
		}
	}

	for _, e := range entities {
		for _, f := range e.fields {
			if c := component(f.typ); c != nil && c.Obj().Pkg() == pkg {
				add(c)
			}
		}
	}

	for named := range infos {
		infos[named] = makeComponentInfo(named)
	}
	return infos
}

// componentFields returns the fields of a component, without the legacy ECS
// markers. Components are ordinary structs in GONE, so embedded fields are
// kept as fields.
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

func makeComponentInfo(named *types.Named) *componentInfo {
	st := named.Underlying().(*types.Struct)
	ci := &componentInfo{
		name:   named.Obj().Name(),
		typ:    named,
		fields: componentFields(st),
	}
	if fn := ownMethod(named, "Init"); fn != nil {
		ci.initUser = fn
		ci.hasInit = true
		ci.initParams = signatureParams(fn)
	} else {
		seen := map[string]bool{}
		for _, f := range ci.fields {
			value, isNew := gogTag(f.tag)
			if !isNew {
				continue
			}
			expr, paramName := newSpec(value)
			if expr != "" {
				ci.hasInit = true
				continue
			}
			name := lowerFirst(f.name)
			if paramName != "" && isSimpleParamName(paramName) {
				name = paramName
			}
			name = safeParamName(name, len(ci.initParams))
			if seen[name] {
				continue
			}
			seen[name] = true
			ci.initParams = append(ci.initParams, param{name: name, typ: f.typ})
			ci.hasInit = true
		}
		if hasOwnMethod(named, "BeforeInit") || hasOwnMethod(named, "AfterInit") {
			ci.hasInit = true
		}
	}

	ci.hasPrepare = ownMethod(named, "Prepare") != nil ||
		ownMethod(named, "BeforePrepare") != nil ||
		ownMethod(named, "AfterPrepare") != nil ||
		componentChildren(ci).hasPrepare
	ci.hasDefer = ownMethod(named, "Defer") != nil ||
		ownMethod(named, "DeferPersistent") != nil ||
		ownMethod(named, "DeferTransient") != nil ||
		ownMethod(named, "BeforeDefer") != nil ||
		ownMethod(named, "AfterDefer") != nil ||
		componentChildren(ci).hasDefer
	return ci
}

type childrenPlan struct {
	hasPrepare bool
	hasDefer   bool
}

// componentChildren reports child components with lifecycle methods. The
// information is only used to decide whether a method must be generated; the
// calls themselves are rendered later.
func componentChildren(ci *componentInfo) childrenPlan {
	var plan childrenPlan
	for _, f := range ci.fields {
		c := component(f.typ)
		if c == nil || c.Obj().Pkg() != ci.typ.Obj().Pkg() {
			continue
		}
		if ownMethod(c, "Prepare") != nil || ownMethod(c, "BeforePrepare") != nil || ownMethod(c, "AfterPrepare") != nil {
			plan.hasPrepare = true
		}
		if ownMethod(c, "Defer") != nil || ownMethod(c, "DeferPersistent") != nil || ownMethod(c, "DeferTransient") != nil ||
			ownMethod(c, "BeforeDefer") != nil || ownMethod(c, "AfterDefer") != nil {
			plan.hasDefer = true
		}
	}
	return plan
}

func signatureParams(fn *types.Func) []param {
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return nil
	}
	var out []param
	for i := 0; i < sig.Params().Len(); i++ {
		v := sig.Params().At(i)
		name := safeParamName(v.Name(), i)
		out = append(out, param{name: name, typ: v.Type()})
	}
	return out
}

// generateComponent renders the lifecycle methods of one component.
func generateComponent(p *printer, b *strings.Builder, ci *componentInfo) error {
	if err := generateComponentInit(p, b, ci); err != nil {
		return err
	}
	generateComponentPrepare(b, ci)
	generateComponentDefer(b, ci)
	return nil
}

func generateComponentInit(p *printer, b *strings.Builder, ci *componentInfo) error {
	if ci.initUser != nil {
		return nil
	}
	var body strings.Builder
	if hasOwnMethod(ci.typ, "BeforeInit") {
		body.WriteString("\te.BeforeInit()\n")
	}
	for _, f := range ci.fields {
		value, isNew := gogTag(f.tag)
		if !isNew {
			continue
		}
		expr, paramName := newSpec(value)
		if expr != "" {
			fmt.Fprintf(&body, "\te.%s = %s\n", f.name, resolveExpr(expr))
			continue
		}
		name := lowerFirst(f.name)
		if paramName != "" && isSimpleParamName(paramName) {
			name = paramName
		}
		name = safeParamName(name, 0)
		if c := component(f.typ); c != nil {
			// Nested components are constructed by the parent only when the
			// child has a generated/user Init. Keep this simple: one argument
			// forwarded by name.
			if ownMethod(c, "Init") != nil {
				fmt.Fprintf(&body, "\te.%s.Init(%s)\n", f.name, name)
			}
			continue
		}
		fmt.Fprintf(&body, "\te.%s = %s\n", f.name, name)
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

func generateComponentPrepare(b *strings.Builder, ci *componentInfo) {
	if ownMethod(ci.typ, "Prepare") != nil {
		return
	}
	var body strings.Builder
	if hasOwnMethod(ci.typ, "BeforePrepare") {
		body.WriteString("\te.BeforePrepare()\n")
	}
	for _, f := range ci.fields {
		call, ok := componentLifecycleCall(ci.typ, f, "Prepare")
		if ok {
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

func generateComponentDefer(b *strings.Builder, ci *componentInfo) {
	if ownMethod(ci.typ, "Defer") != nil {
		return
	}
	// gogen-gog keeps DeferPersistent/DeferTransient as the user-facing
	// methods and generates Defer as their wrapper.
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
			call, ok := componentLifecycleCall(ci.typ, f, "Defer")
			if ok {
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

// componentLifecycleCall renders a call from one component to a child
// component. It only calls methods that exist in the child's source; a child
// generated method is not visible here, so component-to-component lifecycle is
// intentionally shallow in v1.
func componentLifecycleCall(parent *types.Named, f *field, method string) (string, bool) {
	c := component(f.typ)
	if c == nil {
		return "", false
	}
	fn := ownMethod(c, method)
	if fn == nil {
		return "", false
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() != 0 {
		return "", false
	}
	access := "e." + f.name
	if _, ok := f.typ.Underlying().(*types.Pointer); ok {
		return fmt.Sprintf("\tif %s != nil {\n\t\t%s.%s()\n\t}\n", access, access, method), true
	}
	return fmt.Sprintf("\t%s.%s()\n", access, method), true
}

// sortedComponents returns components in a stable order.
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
