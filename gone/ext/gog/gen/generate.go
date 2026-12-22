// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/scanner"
	"go/token"
	"go/types"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type printer struct {
	pkg     *types.Package
	imports map[string]string // import path -> alias
	aliases map[string]bool   // used aliases
	// exprImports are what gog tag expressions copied into the output
	// qualify: alias -> import path (importExprQualifiers).
	exprImports map[string]string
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
	type spec struct{ alias, path string }
	var specs []spec
	for path, alias := range p.imports {
		specs = append(specs, spec{alias, path})
	}
	for alias, path := range p.exprImports {
		specs = append(specs, spec{alias, path})
	}
	if len(specs) == 0 {
		return
	}
	sort.Slice(specs, func(i, j int) bool {
		if specs[i].path != specs[j].path {
			return specs[i].path < specs[j].path
		}
		return specs[i].alias < specs[j].alias
	})
	b.WriteString("import (\n")
	for _, s := range specs {
		fmt.Fprintf(b, "\t%s %q\n", s.alias, s.path)
	}
	b.WriteString(")\n\n")
}

// importExprQualifiers imports the packages that gog tag expressions copied
// into src qualify ('#gfx.LayerAuto' is gfx.LayerAuto): a qualifier that is
// an import name in the package's own files gets that import under the same
// name, unless the printer already uses the name for it. It runs once the
// body is complete, so the printer's own aliases are all known.
func (p *printer) importExprQualifiers(src string, files []*ast.File) error {
	names := map[string]string{} // import name in the source -> path; "" when ambiguous
	for _, f := range files {
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			name := p.importedName(path)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			if name == "" || name == "_" || name == "." {
				continue
			}
			if prev, ok := names[name]; ok && prev != path {
				names[name] = ""
				continue
			}
			names[name] = path
		}
	}
	own := map[string]string{} // the printer's aliases: alias -> path
	for path, alias := range p.imports {
		own[alias] = path
	}

	fset := token.NewFileSet()
	var sc scanner.Scanner
	sc.Init(fset.AddFile("", -1, len(src)), []byte(src), nil, 0)
	prev := ""               // an identifier that may qualify the next selector
	lastTok := token.ILLEGAL // x.gfx.Y: gfx after a period is a field, not a package
	for {
		_, tok, lit := sc.Scan()
		if tok == token.EOF {
			return nil
		}
		afterPeriod := lastTok == token.PERIOD
		lastTok = tok
		if tok == token.PERIOD && prev != "" {
			if path, ok := names[prev]; ok {
				if path == "" {
					return fmt.Errorf("gog expression qualifier %s names different imports in the package's files", prev)
				}
				switch ownPath, ok := own[prev]; {
				case ok && ownPath != path:
					return fmt.Errorf("gog expression qualifier %s is %q in the source, but the generated file uses %s for %q", prev, path, prev, ownPath)
				case !ok:
					if p.exprImports == nil {
						p.exprImports = map[string]string{}
					}
					p.exprImports[prev] = path
				}
			}
		}
		prev = ""
		if tok == token.IDENT && !afterPeriod {
			prev = lit
		}
	}
}

// importedName returns the package name of an import path of the package.
func (p *printer) importedName(path string) string {
	for _, imp := range p.pkg.Imports() {
		if imp.Path() == path {
			return imp.Name()
		}
	}
	return ""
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
	inputTypes := map[*types.Named]bool{}
	for e := range inputs {
		inputTypes[e.typ] = true
	}
	for _, e := range entities {
		if err := generateEntity(p, &body, e, components); err != nil {
			return "", err
		}
		if spec := inputs[e]; spec != nil {
			if err := generateInput(p, &body, e, spec, inputTypes); err != nil {
				return "", err
			}
		}
	}
	if body.Len() == 0 {
		return "", nil
	}
	if err := p.importExprQualifiers(body.String(), pkg.Syntax); err != nil {
		return "", err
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
	if err := generateLifecycle(p, b, e, components); err != nil {
		return err
	}
	// An abstract entity (no storage) gets its passes, Construct and Init,
	// so that a derived entity, in another package too, can call them; it
	// gets no constructors.
	return generateConstructor(p, b, e, components)
}

// generateLifecycle emits Prepare and the Defer methods. Construction and
// initialization are generateConstructor's.
func generateLifecycle(p *printer, b *strings.Builder, e *entity, components map[*types.Named]*componentInfo) error {
	if err := generateEntityPrepare(p, b, e, components); err != nil {
		return err
	}
	if err := generateEntityDefer(p, b, e, components); err != nil {
		return err
	}
	// gogen entities satisfied ecs.IsFreeable/IsStorable. GONE storage lives in
	// a world, so Free resolves it through the world and the type of the
	// entity's id: a handle of a base (abstract too) may hold a derived
	// entity, which lives in the derived storage (R20). EcsRelease, which the
	// GONE generator declares on every entity, does exactly that.
	// Store/Restore are the screen-state hooks and are no-ops here.
	if !hasOwnMethod(e.typ, "Free") && hasOwnMethod(e.typ, "EcsRelease") {
		fmt.Fprintf(b, "\nfunc (e %s) Free() {\n\te.EcsRelease(e.Id)\n}\n", e.name)
	}
	if e.storage != nil {
		q := ecsQual(p)
		if !hasOwnMethod(e.typ, "IsValid") {
			fmt.Fprintf(b, "\nfunc (e %s) IsValid() bool { return e.Id != %s.InvalidId }\n", e.name, q)
		}
		if !hasOwnMethod(e.typ, "Store") {
			fmt.Fprintf(b, "\nfunc (e %s) Store() {}\n", e.name)
		}
		if !hasOwnMethod(e.typ, "Restore") {
			fmt.Fprintf(b, "\nfunc (e %s) Restore() {}\n", e.name)
		}
	}
	return nil
}

// generateEntityPrepare emits GeneratedPrepare, which prepares the members,
// and Prepare = BeforePrepare + GeneratedPrepare + AfterPrepare, as in
// gogen-gog. A user Prepare can call GeneratedPrepare instead of preparing
// the members itself; a user GeneratedPrepare replaces the generated one.
func generateEntityPrepare(p *printer, b *strings.Builder, e *entity, components map[*types.Named]*componentInfo) error {
	// prepare overrides from the embedded base tag and from this entity's
	// own field tags; a field override replaces Prepare().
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
	var gen strings.Builder
	baseHandled := false
	if e.base != nil {
		if fn := ownMethod(e.base, "Prepare"); fn != nil {
			if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() != 0 {
				return fmt.Errorf("%s: base %s.Prepare has parameters; call it explicitly", e.name, e.base.Obj().Name())
			}
			fmt.Fprintf(&gen, "\te.%s.Prepare()\n", e.baseField)
			baseHandled = true
		}
	}
	for _, f := range e.fields {
		if baseHandled && f.owner != e.typ {
			// The declared base method owns its fields.
			continue
		}
		if isAbstractField(f) {
			continue
		}
		if base := overriddenBase(e, f); baseHandled && base != nil && prepares[f.name] == "" {
			// The base's Prepare ran the base part of the override.
			s, err := overrideCall(p, components, e, f, base, "Prepare")
			if err != nil {
				return err
			}
			gen.WriteString(s)
			continue
		}
		if prepares[f.name] != "" {
			if call, ok := componentPrepareCall(prepares[f.name], f, components); ok {
				gen.WriteString(call)
				continue
			}
		}
		if call, ok := componentCall(p, e, f, "Prepare", "", components); ok {
			gen.WriteString(call)
		}
	}

	userGen := hasOwnMethod(e.typ, "GeneratedPrepare")
	if !userGen && gen.Len() != 0 {
		fmt.Fprintf(b, "\nfunc (e %s) GeneratedPrepare() {\n%s}\n", e.name, gen.String())
	}
	if hasOwnMethod(e.typ, "Prepare") {
		return nil
	}
	var body strings.Builder
	// Hooks on this entity only: a base method, if declared, runs its own
	// hooks; promoted hooks would run twice.
	if hasOwnMethod(e.typ, "BeforePrepare") {
		body.WriteString("\te.BeforePrepare()\n")
	}
	if userGen || gen.Len() != 0 {
		body.WriteString("\te.GeneratedPrepare()\n")
	}
	if hasOwnMethod(e.typ, "AfterPrepare") {
		body.WriteString("\te.AfterPrepare()\n")
	}
	if body.Len() != 0 {
		fmt.Fprintf(b, "\nfunc (e %s) Prepare() {\n%s}\n", e.name, body.String())
	}
	return nil
}

// generateEntityDefer emits Defer and, when the entity has a transient or
// persistent part, DeferTransient/DeferPersistent: Store releases the
// transient part, Defer calls DeferTransient then DeferPersistent, as in
// gogen-gog.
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
	// A base with a split DeferPersistent but no Defer (a hand-written split
	// pass, or an imported base) owns its persistent part: the subclass calls
	// it instead of running the base's fields itself. Own method only: a
	// promoted one belongs to the base's own base, not to the base's fields.
	baseDP := false
	if !baseHandled && e.base != nil {
		if fn := ownMethod(e.base, "DeferPersistent"); fn != nil {
			if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() == 0 {
				baseDP = true
			}
		}
	}
	basePHandled := baseHandled || baseDP
	transient := isTransientType(e.typ)
	// A transient base (gfx.DrawCallEntity) is released whole by Store: its
	// declared Defer is the transient part of this entity.
	baseWholeT := baseHandled && !transient && baseIsTransient(e)
	if baseWholeT {
		baseT = false
	}
	var deferP, deferT []call
	for _, f := range e.fields {
		if isAbstractField(f) {
			continue
		}
		inherited := f.owner != e.typ
		base := overriddenBase(e, f)
		for _, cl := range memberDeferCalls(f, memberModeOf(transient, f), components, false) {
			if basePHandled && base != nil && cl.kind == callMethod {
				// The base's persistent pass ran the base part of the override.
				s, err := overrideCall(p, components, e, f, base, cl.method)
				if err != nil {
					return err
				}
				if s == "" {
					continue
				}
				cl = call{kind: callRaw, expr: s, transient: cl.transient}
			}
			switch {
			case !cl.transient:
				if !(basePHandled && inherited) {
					deferP = append(deferP, cl)
				}
			case !(inherited && (baseT || baseHandled)):
				deferT = append(deferT, cl)
			}
		}
	}

	userDT := hasOwnMethod(e.typ, "DeferTransient")
	hasDT := userDT
	if !hasDT && (len(deferT) != 0 || baseT || baseWholeT) {
		hasDT = true
		fmt.Fprintf(b, "\nfunc (e %s) DeferTransient() {\n", e.name)
		switch {
		case baseWholeT:
			fmt.Fprintf(b, "\te.%s.Defer()\n", e.baseField)
			// Released whole, as a transient component is: its components
			// are cleared too, InitTransient initializes them again. A
			// sleeping view must not keep its draw call (D89).
			zeroComponents(p, b, "e."+e.baseField, e.base)
		case baseT:
			fmt.Fprintf(b, "\te.%s.DeferTransient()\n", e.baseField)
		}
		renderCalls(p, b, deferT)
		b.WriteString("}\n")
	}
	if hasOwnMethod(e.typ, "Defer") {
		return nil
	}

	userDP := hasOwnMethod(e.typ, "DeferPersistent")
	var dpBody strings.Builder
	if !userDP {
		if baseDP {
			fmt.Fprintf(&dpBody, "\te.%s.DeferPersistent()\n", e.baseField)
		}
		renderCalls(p, &dpBody, deferP)
	}
	hasDP := userDP || dpBody.Len() != 0
	if !userDP && dpBody.Len() != 0 {
		fmt.Fprintf(b, "\nfunc (e %s) DeferPersistent() {\n%s}\n", e.name, dpBody.String())
	}

	var body strings.Builder
	if hasOwnMethod(e.typ, "BeforeDefer") {
		body.WriteString("\te.BeforeDefer()\n")
	}
	switch {
	case baseHandled && !baseWholeT:
		// The base's Defer runs the base's transient part too; the
		// generated DeferTransient would run it again (e.Base.DeferTransient),
		// so only this entity's own transient steps follow.
		fmt.Fprintf(&body, "\te.%s.Defer()\n", e.baseField)
		if userDT {
			body.WriteString("\te.DeferTransient()\n")
		} else {
			renderCalls(p, &body, deferT)
		}
	case hasDT:
		body.WriteString("\te.DeferTransient()\n")
	}
	if hasDP {
		body.WriteString("\te.DeferPersistent()\n")
	}
	if hasOwnMethod(e.typ, "AfterDefer") {
		body.WriteString("\te.AfterDefer()\n")
	}
	if body.Len() != 0 {
		fmt.Fprintf(b, "\nfunc (e %s) Defer() {\n%s}\n", e.name, body.String())
	}
	return nil
}

// baseIsTransient reports a transient base entity: tagged so where it is
// embedded, or transient by its own type.
func baseIsTransient(e *entity) bool {
	if e.base == nil {
		return false
	}
	if isTransientType(e.base) {
		return true
	}
	st := e.typ.Underlying().(*types.Struct)
	for i := 0; i < st.NumFields(); i++ {
		if f := st.Field(i); f.Embedded() && f.Name() == e.baseField {
			return ecsTagHas(st.Tag(i), "transient")
		}
	}
	return false
}

// componentCall renders a call to a component method. It returns false when
// the field is not a component or has no such method.
func componentCall(_ *printer, e *entity, f *field, method, override string, components map[*types.Named]*componentInfo) (string, bool) {
	c := component(f.typ)
	if c == nil {
		return "", false
	}
	name := method
	if override != "" {
		name = override
	}
	if ci := components[c]; ci != nil {
		if method == "Prepare" && !ci.parts.hasPrepare {
			return "", false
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

// param is one parameter of a generated pass, Init or NewX.
type param struct {
	name     string
	typ      types.Type
	field    string // the field the parameter sets: a `new` map key binds it
	variadic bool   // the last parameter of a variadic Init
}

// generateConstructor renders the construction and initialization of a
// concrete entity, in gogen-gog's protocol:
//
//	NewX(s, params)               e := s.Make(); e = e.Construct(); e.Init(ecs.ReentrySet{}, params)
//	Construct() X                 ConstructPersistent(ecs.ReentrySet{}); ConstructTransient(ecs.ReentrySet{})
//	Init(rs, params)              BeforeInit; InitPersistent(ecs.ReentrySet{}, params); InitTransient(rs); AfterInit
//	ConstructPersistent(rs)       owned entities, components; AfterConstructPersistent
//	ConstructTransient(rs)        the transient ones; AfterConstructTransient
//	InitPersistent(rs, params)    gog:"new" members; AfterInitPersistent
//	InitTransient(rs)             the transient ones; AfterInitTransient
//
// Construction and initialization are apart, so an entity can be made
// dormant without being released: ecs.Ref.Store releases the transient part
// (DeferTransient), Restore builds it again (ConstructTransient, then
// InitTransient). A method the user declared is not generated.
func generateConstructor(p *printer, b *strings.Builder, e *entity, components map[*types.Named]*componentInfo) error {
	calls, params, err := entityPlan(p, e.typ, components, map[*types.Named]bool{})
	if err != nil {
		return err
	}
	passes := map[string][]call{}
	for _, cl := range calls {
		if cl.transient {
			// Old gogen allowed a transient member to carry a `new` parameter:
			// the parameter is not available on Restore, so the transient pass
			// simply skips that member instead of failing the entity.
			skip := false
			for _, a := range cl.args {
				if a.param != "" {
					skip = true
					break
				}
			}
			if skip {
				continue
			}
		}
		passes[passOf(cl)] = append(passes[passOf(cl)], cl)
	}
	q := ecsQual(p)
	hook := func(body *strings.Builder, name string) {
		if hasOwnMethod(e.typ, name) {
			fmt.Fprintf(body, "\te.%s()\n", name)
		}
	}

	has := map[string]bool{}
	for _, pass := range entityPasses {
		after := "After" + pass
		if fn := ownMethod(e.typ, pass); fn != nil {
			has[pass] = true
			if pass == "InitPersistent" {
				if ps := signatureParams(fn); len(ps) > 0 {
					params = ps[1:]
				}
			}
			continue
		}
		if len(passes[pass]) == 0 && !hasOwnMethod(e.typ, after) {
			continue
		}
		has[pass] = true
		sig := "rs " + q + ".ReentrySet"
		if pass == "InitPersistent" && len(params) != 0 {
			sig += ", " + paramList(p, params)
		}
		fmt.Fprintf(b, "\nfunc (e %s) %s(%s) {\n", e.name, pass, sig)
		renderCalls(p, b, passes[pass])
		hook(b, after)
		b.WriteString("}\n")
	}

	// Construct: both construction passes, each with a set of its own.
	constructExists := hasOwnMethod(e.typ, "Construct")
	if !constructExists && (has["ConstructPersistent"] || has["ConstructTransient"]) {
		constructExists = true
		fmt.Fprintf(b, "\nfunc (e %s) Construct() %s {\n", e.name, e.name)
		for _, pass := range []string{"ConstructPersistent", "ConstructTransient"} {
			if has[pass] {
				fmt.Fprintf(b, "\te.%s(%s.ReentrySet{})\n", pass, q)
			}
		}
		b.WriteString("\treturn e\n}\n")
	}

	// Init: the persistent pass with a set of its own, the transient one
	// with the caller's.
	args := make([]string, len(params))
	for i, prm := range params {
		args[i] = prm.name
		if prm.variadic {
			args[i] += "..."
		}
	}
	initExists := false
	if fn := ownMethod(e.typ, "Init"); fn != nil {
		ps := signatureParams(fn)
		if len(ps) == 0 || !isReentrySet(ps[0].typ) {
			// Not the gog contract: NewX cannot call it.
			generateEntityOwnership(p, b, e, constructExists)
			return nil
		}
		initExists = true
		params = ps[1:]
		args = args[:0]
		for _, prm := range params {
			a := prm.name
			if prm.variadic {
				a += "..."
			}
			args = append(args, a)
		}
	} else if has["InitPersistent"] || has["InitTransient"] || hasOwnMethod(e.typ, "BeforeInit") || hasOwnMethod(e.typ, "AfterInit") {
		initExists = true
		sig := "rs " + q + ".ReentrySet"
		if len(params) != 0 {
			sig += ", " + paramList(p, params)
		}
		fmt.Fprintf(b, "\nfunc (e %s) Init(%s) {\n", e.name, sig)
		hook(b, "BeforeInit")
		if has["InitPersistent"] {
			pargs := q + ".ReentrySet{}"
			if len(args) != 0 {
				pargs += ", " + strings.Join(args, ", ")
			}
			fmt.Fprintf(b, "\te.InitPersistent(%s)\n", pargs)
		}
		if has["InitTransient"] {
			b.WriteString("\te.InitTransient(rs)\n")
		}
		hook(b, "AfterInit")
		b.WriteString("}\n")
	}

	if e.storage == nil {
		return nil // abstract: nothing to make it in
	}

	// GogAllocate lets a component own an X (owned.go).
	generateEntityOwnership(p, b, e, constructExists)

	initCall := ""
	if initExists {
		iargs := q + ".ReentrySet{}"
		if len(args) != 0 {
			iargs += ", " + strings.Join(args, ", ")
		}
		initCall = "e.Init(" + iargs + ")\n"
	}
	sig := "s *" + p.typeString(e.storage)
	if len(params) > 0 {
		sig += ", " + paramList(p, params)
	}
	// create makes, constructs and initializes a new X in s.
	create := func(indent string) string {
		var c strings.Builder
		c.WriteString(indent + "e := s.Make()\n")
		if constructExists {
			c.WriteString(indent + "e = e.Construct()\n")
		}
		if initCall != "" {
			c.WriteString(indent + initCall)
		}
		return c.String()
	}

	if newName := "New" + e.name; p.pkg.Scope().Lookup(newName) == nil {
		fmt.Fprintf(b, "\nfunc %s(%s) %s {\n%s\treturn e\n}\n", newName, sig, e.name, create("\t"))
	}

	// The pool and block constructors of gogen-gog need the ECS runtime.
	if storageEcsPkg(e) == nil {
		return nil
	}
	typeVar := "_" + e.name + "Type" // the lowered type id: the pool key
	if _, ok := p.pkg.Scope().Lookup(typeVar).(*types.Var); !ok {
		typeVar = ""
	}
	if poolName := "NewFromPool" + e.name; typeVar != "" && p.pkg.Scope().Lookup(poolName) == nil {
		// A pooled entity is alive and constructed: it is only initialized
		// again. A stale id or an empty pool makes a new one in s. _r and _ok
		// do not hide parameters named r and ok (R50).
		fmt.Fprintf(b, "\n// %s initializes a pooled %s again, or makes a new one in s.\n", poolName, e.name)
		poolSig := "s *" + p.typeString(e.storage) + ", pool *" + q + ".RefPool"
		if len(params) > 0 {
			poolSig += ", " + paramList(p, params)
		}
		fmt.Fprintf(b, "func %s(%s) %s {\n", poolName, poolSig, e.name)
		fmt.Fprintf(b, "\tif _r, _ok := %s.GetFromPoolOf[%s](pool, %s.Id); _ok {\n", q, e.name, typeVar)
		b.WriteString("\t\tif e, _ok := _r.Load(); _ok {\n")
		if initCall != "" {
			b.WriteString("\t\t\t" + initCall)
		}
		b.WriteString("\t\t\treturn e\n\t\t}\n\t}\n")
		fmt.Fprintf(b, "%s\treturn e\n}\n", create("\t"))
	}
	if blockName := "New" + e.name + "Block"; p.pkg.Scope().Lookup(blockName) == nil {
		// As in gogen-gog, the entities of a block are allocated, not
		// constructed or initialized.
		fmt.Fprintf(b, "\n// %s allocates length contiguous %s entities in s and returns the first.\n", blockName, e.name)
		fmt.Fprintf(b, "func %s(s *%s, length int) %s.Ref[%s] {\n", blockName, p.typeString(e.storage), q, e.name)
		fmt.Fprintf(b, "\treturn %s.MakeRef[%s](s.Make(length).Id)\n}\n", q, e.name)
	}
	return nil
}

// entityInitHooks reports initialization hooks declared on an entity.
func entityInitHooks(named *types.Named) bool {
	for _, h := range []string{"BeforeInit", "AfterInit", "AfterInitPersistent", "AfterInitTransient"} {
		if hasOwnMethod(named, h) {
			return true
		}
	}
	return false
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

// zeroComponents clears the components of entity type t held at path, those
// of its embedded base entities included: the components a transient base
// keeps after its Defer.
func zeroComponents(p *printer, b *strings.Builder, path string, t *types.Named) {
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		ft := types.Unalias(f.Type())
		if f.Embedded() {
			if n, ok := ft.(*types.Named); ok && n.Obj().Name() != "MetaTag" {
				if _, ok := n.Underlying().(*types.Struct); ok {
					zeroComponents(p, b, path+"."+n.Obj().Name(), n)
				}
			}
			continue
		}
		ptr, ok := ft.(*types.Pointer)
		if !ok {
			continue
		}
		c, ok := types.Unalias(ptr.Elem()).(*types.Named)
		if !ok {
			continue
		}
		if _, ok := c.Underlying().(*types.Struct); !ok {
			continue
		}
		fp := path + "." + f.Name()
		fmt.Fprintf(b, "\tif %s != nil {\n\t\t*%s = %s\n\t}\n", fp, fp, zeroValue(p, c))
	}
}
