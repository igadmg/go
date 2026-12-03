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

// fillComponentInit computes Init parameters. Components can contain other
// components with gog:"new"; their params are merged into the parent Init.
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

	seen := map[string]types.Type{}
	for _, f := range ci.fields {
		value, isNew := gogTag(f.tag)
		if !isNew {
			continue
		}
		if c := component(f.typ); c != nil {
			child := infos[c]
			if child == nil {
				continue
			}
			fillComponentInit(child, infos)
			if !child.hasInit {
				continue
			}
			params, _ := childInitParams(f, child)
			addParams(&ci.initParams, seen, params)
			ci.hasInit = true
			continue
		}
		if expr, _ := newSpec(value); expr != "" {
			ci.hasInit = true
			continue
		}
		params, _ := childInitParams(f, &componentInfo{initParams: []param{{name: lowerFirst(f.name), typ: f.typ}}})
		addParams(&ci.initParams, seen, params)
		ci.hasInit = true
	}
	if hasOwnMethod(ci.typ, "BeforeInit") || hasOwnMethod(ci.typ, "AfterInit") {
		ci.hasInit = true
	}
}

// childInitParams returns the parameters a caller must provide and the
// arguments it passes to the child Init.
func childInitParams(f *field, child *componentInfo) ([]param, []string) {
	value, _ := gogTag(f.tag)
	expr, paramName := newSpec(value)
	if expr != "" {
		if len(child.initParams) != 1 {
			return nil, nil
		}
		return nil, []string{resolveExpr(expr)}
	}
	if paramName != "" && isSimpleParamName(paramName) && len(child.initParams) == 1 {
		p := param{name: safeParamName(paramName, 0), typ: child.initParams[0].typ}
		return []param{p}, []string{p.name}
	}
	params := make([]param, len(child.initParams))
	args := make([]string, len(child.initParams))
	for i, p := range child.initParams {
		params[i] = p
		args[i] = p.name
	}
	return params, args
}

func addParams(dst *[]param, seen map[string]types.Type, params []param) {
	for _, p := range params {
		if old, ok := seen[p.name]; ok {
			if types.Identical(old, p.typ) {
				continue
			}
			continue
		}
		seen[p.name] = p.typ
		*dst = append(*dst, p)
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

	for _, f := range ci.fields {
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

func generateComponent(p *printer, b *strings.Builder, ci *componentInfo, infos map[*types.Named]*componentInfo) error {
	if err := generateComponentInit(p, b, ci, infos); err != nil {
		return err
	}
	generateComponentPrepare(b, ci, infos)
	generateComponentDefer(b, ci, infos)
	return nil
}

func generateComponentInit(p *printer, b *strings.Builder, ci *componentInfo, infos map[*types.Named]*componentInfo) error {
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
		if c := component(f.typ); c != nil {
			child := infos[c]
			if child == nil || !child.hasInit {
				continue
			}
			if _, ok := f.typ.(*types.Pointer); ok {
				// Nested components are not allocated by the ECS storage
				// (only entity-level component slots are); construct them here.
				fmt.Fprintf(&body, "\tif e.%s == nil {\n\t\te.%s = new(%s)\n\t}\n", f.name, f.name, p.typeString(c))
			}
			_, args := childInitParams(f, child)
			fmt.Fprintf(&body, "\te.%s.Init(%s)\n", f.name, strings.Join(args, ", "))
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

func generateComponentPrepare(b *strings.Builder, ci *componentInfo, infos map[*types.Named]*componentInfo) {
	if ownMethod(ci.typ, "Prepare") != nil {
		return
	}
	var body strings.Builder
	if hasOwnMethod(ci.typ, "BeforePrepare") {
		body.WriteString("\te.BeforePrepare()\n")
	}
	for _, f := range ci.fields {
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

func generateComponentDefer(b *strings.Builder, ci *componentInfo, infos map[*types.Named]*componentInfo) {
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
