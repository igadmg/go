// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/types"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type printer struct {
	pkg     *types.Package
	imports map[string]string // import path -> alias
	aliases map[string]bool   // used aliases
}

func newPrinter(pkg *types.Package) *printer {
	return &printer{pkg: pkg, imports: map[string]string{}, aliases: map[string]bool{}}
}

func (p *printer) qualify(q *types.Package) string {
	if q == nil || q == p.pkg {
		return ""
	}
	if alias, ok := p.imports[q.Path()]; ok {
		return alias
	}
	alias := q.Name()
	for p.aliases[alias] {
		alias += "x"
	}
	p.aliases[alias] = true
	p.imports[q.Path()] = alias
	return alias
}

func (p *printer) typeString(t types.Type) string {
	return types.TypeString(t, p.qualify)
}

func (p *printer) writeImports(b *strings.Builder) {
	if len(p.imports) == 0 {
		return
	}
	var paths []string
	for path := range p.imports {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	b.WriteString("import (\n")
	for _, path := range paths {
		fmt.Fprintf(b, "\t%s %q\n", p.imports[path], path)
	}
	b.WriteString(")\n\n")
}

// generatePackage renders the gog file for one package.
func generatePackage(pkg *toolsPackage, entities []*entity) (string, error) {
	p := newPrinter(pkg.Types)
	components := collectComponents(pkg.Types, entities)
	var body strings.Builder
	for _, ci := range sortedComponents(components) {
		if err := generateComponent(p, &body, ci, components); err != nil {
			return "", err
		}
	}
	inputs := collectInputs(pkg, entities)
	for _, e := range entities {
		if err := generateEntity(p, &body, e, components); err != nil {
			return "", err
		}
		if spec := inputs[e]; spec != nil {
			if err := generateInput(p, &body, e, spec); err != nil {
				return "", err
			}
		}
	}
	if body.Len() == 0 {
		return "", nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", pkg.Name)
	p.writeImports(&b)
	b.WriteString(strings.TrimPrefix(body.String(), "\n"))
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("formatting generated code: %v\n%s", err, b.String())
	}
	return string(src), nil
}

// toolsPackage is a tiny alias so the generator does not leak the SDK's
// package type into its model.
type toolsPackage struct {
	Name      string
	Types     *types.Package
	TypesInfo *types.Info
	Syntax    []*ast.File
}

func generateEntity(p *printer, b *strings.Builder, e *entity, components map[*types.Named]*componentInfo) error {
	// User methods win. The materialized view does not contain our previous
	// output, so a method here is the user's.
	hasInit, err := generateLifecycle(p, b, e, components)
	if err != nil {
		return err
	}
	if e.storage != nil {
		if err := generateConstructor(p, b, e, hasInit, components); err != nil {
			return err
		}
	}
	return nil
}

func generateLifecycle(p *printer, b *strings.Builder, e *entity, components map[*types.Named]*componentInfo) (hasInit bool, err error) {
	methods := []struct {
		name, before, after string
	}{
		{"Init", "BeforeInit", "AfterInit"},
		{"Prepare", "BeforePrepare", "AfterPrepare"},
	}
	for _, m := range methods {
		if hasOwnMethod(e.typ, m.name) {
			if m.name == "Init" {
				hasInit = true
			}
			continue
		}
		var body strings.Builder
		has := false
		// Hooks on this entity only: a base method, if declared, runs its own
		// hooks; promoted hooks would run twice.
		if hasOwnMethod(e.typ, m.before) {
			fmt.Fprintf(&body, "\te.%s()\n", m.before)
			has = true
		}
		// prepare overrides from the embedded base tag and from this
		// entity's own field tags; a field override replaces Prepare().
		prepares := map[string]string{}
		for k, v := range e.prepare {
			prepares[k] = v
		}
		for _, f := range e.fields {
			if m := prepareOverrides(f.tag); m != nil {
				for k, v := range m {
					prepares[k] = v
				}
			}
		}
		baseHandled := false
		if e.base != nil {
			if fn := ownMethod(e.base, m.name); fn != nil {
				if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() != 0 {
					return false, fmt.Errorf("%s: base %s.%s has parameters; call it explicitly", e.name, e.base.Obj().Name(), m.name)
				}
				fmt.Fprintf(&body, "\te.%s.%s()\n", e.baseField, m.name)
				baseHandled = true
				has = true
			}
		}
		for _, f := range e.fields {
			if baseHandled && f.owner != e.typ {
				// The declared base method owns its fields.
				continue
			}
			if m.name == "Prepare" && prepares[f.name] != "" {
				if call, ok := componentPrepareCall(prepares[f.name], f, components); ok {
					body.WriteString(call)
					has = true
					continue
				}
			}
			call, ok := componentCall(p, e, f, m.name, "", components)
			if !ok {
				continue
			}
			body.WriteString(call)
			has = true
		}
		if hasOwnMethod(e.typ, m.after) {
			fmt.Fprintf(&body, "\te.%s()\n", m.after)
			has = true
		}
		if !has {
			continue
		}
		fmt.Fprintf(b, "\nfunc (e %s) %s() {\n%s}\n", e.name, m.name, body.String())
		if m.name == "Init" {
			hasInit = true
		}
	}
	return hasInit, generateEntityDefer(p, b, e, components)
}

// generateEntityDefer emits Defer and, when the entity has a transient part,
// DeferTransient: Store releases the transient part, Defer everything.
func generateEntityDefer(p *printer, b *strings.Builder, e *entity, components map[*types.Named]*componentInfo) error {
	baseHandled, baseT := false, false
	if e.base != nil {
		if fn := ownMethod(e.base, "Defer"); fn != nil {
			if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() != 0 {
				return fmt.Errorf("%s: base %s.Defer has parameters; call it explicitly", e.name, e.base.Obj().Name())
			}
			baseHandled = true
		}
		baseT = ownMethod(e.base, "DeferTransient") != nil
	}
	transient := isTransientType(e.typ)
	var deferP, deferT []call
	for _, f := range e.fields {
		inherited := f.owner != e.typ
		for _, cl := range memberDeferCalls(f, memberModeOf(transient, f), components, false) {
			switch {
			case !cl.transient:
				if !(baseHandled && inherited) { // the declared base method owns its fields
					deferP = append(deferP, cl)
				}
			case !(inherited && (baseT || baseHandled)):
				deferT = append(deferT, cl)
			}
		}
	}

	hasDT := hasOwnMethod(e.typ, "DeferTransient")
	if !hasDT && (len(deferT) != 0 || baseT) {
		hasDT = true
		fmt.Fprintf(b, "\nfunc (e %s) DeferTransient() {\n", e.name)
		if baseT {
			fmt.Fprintf(b, "\te.%s.DeferTransient()\n", e.baseField)
		}
		renderCalls(p, b, deferT)
		b.WriteString("}\n")
	}
	if hasOwnMethod(e.typ, "Defer") {
		return nil
	}
	var body strings.Builder
	if hasOwnMethod(e.typ, "BeforeDefer") {
		body.WriteString("\te.BeforeDefer()\n")
	}
	if baseHandled {
		fmt.Fprintf(&body, "\te.%s.Defer()\n", e.baseField)
	}
	if hasDT {
		body.WriteString("\te.DeferTransient()\n")
	}
	renderCalls(p, &body, deferP)
	if hasOwnMethod(e.typ, "AfterDefer") {
		body.WriteString("\te.AfterDefer()\n")
	}
	if body.Len() != 0 {
		fmt.Fprintf(b, "\nfunc (e %s) Defer() {\n%s}\n", e.name, body.String())
	}
	return nil
}

// componentCall renders a call to a component method. It returns false when
// the field is not a component or has no such method.
func componentCall(_ *printer, e *entity, f *field, method, override string, components map[*types.Named]*componentInfo) (string, bool) {
	c := component(f.typ)
	if c == nil {
		return "", false
	}
	if method == "Init" {
		if spec, _ := newSpecOf(f.tag); spec.present {
			// Construct owns a gog:"new" component; calling Init here too
			// would initialize it twice.
			return "", false
		}
	}
	name := method
	if override != "" {
		name = override
	}
	if ci := components[c]; ci != nil {
		switch method {
		case "Init":
			if !ci.parts.hasInit || len(ci.parts.initParams) != 0 {
				return "", false
			}
		case "Prepare":
			if !ci.parts.hasPrepare {
				return "", false
			}
		}
	} else {
		if !hasMethod(c, name) {
			return "", false
		}
		fn := methodOf(c, name)
		if fn == nil {
			return "", false
		}
		if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() != 0 {
			// Init(args) belongs to Construct, not to the no-argument pass.
			return "", false
		}
	}
	access := "e." + f.name
	if _, ok := f.typ.Underlying().(*types.Pointer); ok {
		return fmt.Sprintf("\tif %s != nil {\n\t\t%s.%s()\n\t}\n", access, access, name), true
	}
	return fmt.Sprintf("\t%s.%s()\n", access, name), true
}

// componentPrepareCall renders a prepare override such as
// `prepare: { Layer: 'Named(LayerUI)' }` -> e.Layer.PrepareNamed(LayerUI).
func componentPrepareCall(expr string, f *field, components map[*types.Named]*componentInfo) (string, bool) {
	c := component(f.typ)
	if c == nil {
		return "", false
	}
	method := "Prepare" + strings.ReplaceAll(expr, "@", "e")
	name := method
	if i := strings.IndexByte(name, '('); i >= 0 {
		name = name[:i]
	}
	if ownMethod(c, name) == nil && components[c] == nil {
		return "", false
	}
	if components[c] != nil && ownMethod(c, name) == nil {
		return "", false
	}
	call := "e." + f.name + "." + method
	if _, ok := f.typ.Underlying().(*types.Pointer); ok {
		return fmt.Sprintf("\tif e.%s != nil {\n\t\t%s\n\t}\n", f.name, call), true
	}
	return "\t" + call + "\n", true
}

// ownMethod returns a method declared on named itself, not promoted.
func ownMethod(named *types.Named, name string) *types.Func {
	for i := 0; i < named.NumMethods(); i++ {
		if fn := named.Method(i); fn.Name() == name {
			return fn
		}
	}
	return nil
}

// methodOf returns the method or promoted method with name.
func methodOf(t types.Type, name string) *types.Func {
	if sel := types.NewMethodSet(t).Lookup(nil, name); sel != nil {
		return sel.Obj().(*types.Func)
	}
	if _, ok := t.(*types.Pointer); !ok {
		if sel := types.NewMethodSet(types.NewPointer(t)).Lookup(nil, name); sel != nil {
			return sel.Obj().(*types.Func)
		}
	}
	return nil
}

// param is one parameter of a generated Construct/New/Init.
type param struct {
	name     string
	typ      types.Type
	field    string // the field the parameter sets: a `new` map key binds it
	variadic bool   // the last parameter of a variadic Init
}

// generateConstructor renders Construct and NewX for a concrete entity.
func generateConstructor(p *printer, b *strings.Builder, e *entity, hasInit bool, components map[*types.Named]*componentInfo) error {
	calls, params, err := entityPlan(p, e.typ, components, map[*types.Named]bool{})
	if err != nil {
		return err
	}
	// The passes: construction then initialization, each persistent then
	// transient. Restore runs the transient ones alone, without parameters.
	var consP, consT, initP, initT []call
	for _, cl := range calls {
		if cl.transient {
			for _, a := range cl.args {
				if a.param != "" {
					return fmt.Errorf("%s.%s: transient value %s needs a gog new expression ('@...' or '#...'): InitTransient runs on Restore, without parameters", e.name, cl.field, a.param)
				}
			}
		}
		switch {
		case cl.cons && cl.transient:
			consT = append(consT, cl)
		case cl.cons:
			consP = append(consP, cl)
		case cl.transient:
			initT = append(initT, cl)
		default:
			initP = append(initP, cl)
		}
	}
	creation := func(calls []call) []call {
		var out []call
		for _, cl := range calls {
			if !cl.restoreOnly {
				out = append(out, cl)
			}
		}
		return out
	}
	hook := func(body *strings.Builder, name string) {
		if hasOwnMethod(e.typ, name) {
			fmt.Fprintf(body, "\te.%s()\n", name)
		}
	}

	var construct strings.Builder
	rs := &rsPasses{ecs: ecsQual(p)}
	cons := append(append([]call(nil), consP...), creation(consT)...)
	rs.start(&construct, cons)
	renderCalls(p, &construct, consP)
	hook(&construct, "AfterConstructPersistent")
	renderCalls(p, &construct, creation(consT))
	hook(&construct, "AfterConstructTransient")
	inits := append(append([]call(nil), initP...), creation(initT)...)
	rs.start(&construct, inits)
	renderCalls(p, &construct, initP)
	hook(&construct, "AfterInitPersistent")
	renderCalls(p, &construct, creation(initT))
	hook(&construct, "AfterInitTransient")

	// Construct is only meaningful when there is work to do.
	constructExists := hasOwnMethod(e.typ, "Construct") || construct.Len() > 0
	if construct.Len() > 0 && !hasOwnMethod(e.typ, "Construct") {
		fmt.Fprintf(b, "\nfunc (e %s) Construct(%s) %s {\n%s\treturn e\n}\n",
			e.name, paramList(p, params), e.name, construct.String())
	}

	// The transient passes ecs.Ref.Restore calls.
	for _, pass := range []struct {
		name, hook string
		calls      []call
	}{
		{"ConstructTransient", "AfterConstructTransient", consT},
		{"InitTransient", "AfterInitTransient", initT},
	} {
		if hasOwnMethod(e.typ, pass.name) || (len(pass.calls) == 0 && !hasOwnMethod(e.typ, pass.hook)) {
			continue
		}
		fmt.Fprintf(b, "\nfunc (e %s) %s(rs %s.ReentrySet) {\n", e.name, pass.name, ecsQual(p))
		renderCalls(p, b, pass.calls)
		hook(b, pass.hook)
		b.WriteString("}\n")
	}

	// A user Init with parameters is a different lifecycle contract: neither
	// NewX nor GogInit calls it.
	userInitArgs := false
	if fn := ownMethod(e.typ, "Init"); fn != nil {
		if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() != 0 {
			userInitArgs = true
		}
	}

	// GogAllocate/GogInit let a component own an X (owned.go).
	ctorParams := params
	if fn := ownMethod(e.typ, "Construct"); fn != nil {
		ctorParams = signatureParams(fn)
	}
	generateEntityOwnership(p, b, e, ctorParams, constructExists, hasInit && !userInitArgs)

	// NewX(storage, params...) mirrors mengine's gog: Make, Construct, Init.
	if userInitArgs {
		return nil
	}
	newName := "New" + e.name
	if p.pkg.Scope().Lookup(newName) != nil {
		return nil
	}
	args := make([]string, len(params))
	for i, prm := range params {
		args[i] = prm.name
		if prm.variadic {
			args[i] += "..."
		}
	}
	if len(params) > 0 {
		fmt.Fprintf(b, "\nfunc %s(s *%s, %s) %s {\n\te := s.Make()\n",
			newName, p.typeString(e.storage), paramList(p, params), e.name)
	} else {
		fmt.Fprintf(b, "\nfunc %s(s *%s) %s {\n\te := s.Make()\n",
			newName, p.typeString(e.storage), e.name)
	}
	if constructExists {
		fmt.Fprintf(b, "\te = e.Construct(%s)\n", strings.Join(args, ", "))
	}
	if hasInit {
		b.WriteString("\te.Init()\n")
	}
	b.WriteString("\treturn e\n}\n")
	return nil
}

func paramList(p *printer, params []param) string {
	if len(params) == 0 {
		return ""
	}
	parts := make([]string, len(params))
	for i, prm := range params {
		typ := p.typeString(prm.typ)
		if prm.variadic {
			if sl, ok := prm.typ.(*types.Slice); ok {
				typ = "..." + p.typeString(sl.Elem())
			}
		}
		parts[i] = prm.name + " " + typ
	}
	return strings.Join(parts, ", ")
}

// resolveExpr turns a gog tag expression into Go, as gogen-gog does: the #
// marker is dropped and @ is the receiver, so '@' is e, '@.Draw' is e.Draw
// and '#LayerGoods' is LayerGoods.
func resolveExpr(expr string) string {
	expr = strings.TrimSpace(expr)
	expr = strings.TrimSpace(strings.TrimPrefix(expr, "#"))
	return strings.ReplaceAll(expr, "@", "e")
}

// safeParamName avoids shadowing the receivers of the generated methods:
// Construct has receiver e, NewX has parameter s. A component Init may name
// its parameter either, which would make the body refer to the parameter
// instead of the entity or the storage.
func safeParamName(name string, i int) string {
	if name == "" || name == "_" {
		return fmt.Sprintf("arg%d", i)
	}
	switch name {
	case "e", "s", "rs":
		return name + "_"
	}
	return name
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(r)) + s[size:]
}
