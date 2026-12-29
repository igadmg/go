// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gone.ext/internal/codegen"
)

// generatePackage renders the gog file for one package.
func generatePackage(pkg *toolsPackage, entities []*entity) (string, error) {
	p := newPrinter(pkg.Types)
	p.files = pkg.Syntax
	p.declareConstructors(entities)
	components := collectComponents(pkg.Types, entities)
	if err := checkGogTags(entities, components); err != nil {
		return "", err
	}
	if err := checkRenamedMethods(entities, components); err != nil {
		return "", err
	}
	var body strings.Builder
	for _, ci := range sortedComponents(components) {
		if err := generateComponent(p, &body, ci, components); err != nil {
			return "", err
		}
	}
	inputs := pkg.fullInputs
	if inputs == nil {
		var err error
		inputs, err = collectInputs(pkg, entities)
		if err != nil {
			return "", err
		}
	}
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
	if p.err != nil {
		return "", p.err
	}
	if body.Len() == 0 {
		return "", nil
	}
	text, err := p.resolveMarks(body.String())
	if err != nil {
		return "", err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", pkg.Name)
	p.WriteImports(&b)
	b.WriteString(strings.TrimPrefix(text, "\n"))
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("formatting generated code: %v\n%s", err, b.String())
	}
	return string(src), nil
}

// checkGogTags checks the gog tags of the package's entities and components.
func checkGogTags(entities []*entity, components map[*types.Named]*componentInfo) error {
	for _, e := range entities {
		if err := checkGogTag(e.typ, true); err != nil {
			return err
		}
	}
	for _, ci := range sortedComponents(components) {
		if err := checkGogTag(ci.typ, false); err != nil {
			return err
		}
	}
	return nil
}

// toolsPackage is a tiny alias so the generator does not leak the SDK's
// package type into its model.
type toolsPackage struct {
	Name      string
	Types     *types.Package
	TypesInfo *types.Info
	Syntax    []*ast.File
	// fullInputs is what Generator.Generate built for this package: every
	// entity's own input methods plus those inherited from its base.
	fullInputs map[*entity]*inputSpec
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

// generateLifecycle emits Prepare and the Dispose methods. Construction and
// initialization are generateConstructor's.
func generateLifecycle(p *printer, b *strings.Builder, e *entity, components map[*types.Named]*componentInfo) error {
	if err := generateEntityPrepare(p, b, e, components); err != nil {
		return err
	}
	if err := generateEntityDispose(p, b, e, components); err != nil {
		return err
	}
	// gogen entities satisfied ecs.IsFreeable/IsStorable. GONE storage lives in
	// a world, so Free resolves it through the world and the type of the
	// entity's id: a handle of a base (abstract too) may hold a derived
	// entity, which lives in the derived storage (R20). EcsRelease, which the
	// GONE generator declares on every entity, does exactly that.
	// Store/Restore are the screen-state hooks and are no-ops here.
	if hasOwnMethod(e.typ, "EcsRelease") && p.newMethod(e.typ, "Free") {
		fmt.Fprintf(b, "\nfunc (e %s) Free() {\n\te.EcsRelease(e.Id)\n}\n", e.name)
	}
	if e.storage != nil {
		q := ecsQual(p)
		if p.newMethod(e.typ, "IsValid") {
			fmt.Fprintf(b, "\nfunc (e %s) IsValid() bool { return e.Id != %s.InvalidId }\n", e.name, q)
		}
		if p.newMethod(e.typ, "Store") {
			fmt.Fprintf(b, "\nfunc (e %s) Store() {}\n", e.name)
		}
		if p.newMethod(e.typ, "Restore") {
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
	// A prepare override of a tag replaces the Prepare of a field.
	prepares, err := entityPrepares(e.typ)
	if err != nil {
		return err
	}
	var gen strings.Builder
	baseHandled := false
	if e.base != nil {
		if fn := ownMethod(e.base, "Prepare"); fn != nil {
			if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() != 0 {
				return codegen.Errorf(e.typ.Obj().Pos(), "%s: base %s.Prepare has parameters; call it explicitly", e.name, e.base.Obj().Name())
			}
			fmt.Fprintf(&gen, "\te.%s.Prepare()\n", e.baseField)
			baseHandled = true
		}
	}
	for _, f := range e.fields {
		pr, override := prepares[f.name]
		delete(prepares, f.name)
		if baseHandled && pr.owner != e.typ {
			override = false // the base's Prepare applied it
		}
		if baseHandled && f.owner != e.typ {
			// The declared base method owns its fields.
			if override {
				return codegen.Errorf(pr.pos, "%s: gog prepare: %s: %s.Prepare already prepares it: write %s.Prepare",
					e.name, f.name, e.base.Obj().Name(), e.name)
			}
			continue
		}
		if isAbstractField(f) {
			continue
		}
		if base := overriddenBase(e, f); baseHandled && base != nil && !override {
			// The base's Prepare ran the base part of the override.
			s, err := overrideCall(p, components, e, f, base, "Prepare")
			if err != nil {
				return err
			}
			gen.WriteString(s)
			continue
		}
		if override {
			c := memberComponent(f)
			method, _, _ := strings.Cut("Prepare"+pr.expr, "(")
			if c == nil || !hasMethod(c, method) {
				return codegen.Errorf(pr.pos, "%s: gog prepare: %s has no method %s", e.name, f.name, method)
			}
			gen.WriteString(callOn(f, "Prepare"+resolveExpr(pr.expr)))
			continue
		}
		if call, ok := prepareCall(components, f); ok {
			gen.WriteString(call)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(prepares)) {
		return codegen.Errorf(prepares[name].pos, "%s: gog prepare: the entity has no field %s", e.name, name)
	}

	userGen := hasOwnMethod(e.typ, "GeneratedPrepare")
	if gen.Len() != 0 && p.newMethod(e.typ, "GeneratedPrepare") {
		fmt.Fprintf(b, "\nfunc (e %s) GeneratedPrepare() {\n%s}\n", e.name, gen.String())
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
	if body.Len() != 0 && p.newMethod(e.typ, "Prepare") {
		fmt.Fprintf(b, "\nfunc (e %s) Prepare() {\n%s}\n", e.name, body.String())
	}
	return nil
}

// generateEntityDispose emits Dispose and, when the entity has a transient or
// persistent part, DisposeTransient/DisposePersistent: Store releases the
// transient part, Dispose calls DisposeTransient then DisposePersistent, as in
// gogen-gog.
func generateEntityDispose(p *printer, b *strings.Builder, e *entity, components map[*types.Named]*componentInfo) error {
	baseHandled, baseT := false, false
	if e.base != nil {
		if fn := ownMethod(e.base, "Dispose"); fn != nil {
			if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() != 0 {
				return codegen.Errorf(e.typ.Obj().Pos(), "%s: base %s.Dispose has parameters; call it explicitly", e.name, e.base.Obj().Name())
			}
			baseHandled = true
		}
		baseT = ownMethod(e.base, "DisposeTransient") != nil
	}
	// A base with a split DisposePersistent but no Dispose (a hand-written split
	// pass, or an imported base) owns its persistent part: the subclass calls
	// it instead of running the base's fields itself. Own method only: a
	// promoted one belongs to the base's own base, not to the base's fields.
	baseDP := false
	if !baseHandled && e.base != nil {
		if fn := ownMethod(e.base, "DisposePersistent"); fn != nil {
			if sig, ok := fn.Type().(*types.Signature); ok && sig.Params().Len() == 0 {
				baseDP = true
			}
		}
	}
	basePHandled := baseHandled || baseDP
	transient := isTransientType(e.typ)
	// A transient base (gfx.DrawCallEntity) is released whole by Store: its
	// declared Dispose is the transient part of this entity.
	baseWholeT := baseHandled && !transient && baseIsTransient(e)
	if baseWholeT {
		baseT = false
	}
	var disposeP, disposeT []call
	for _, f := range e.fields {
		if isAbstractField(f) {
			continue
		}
		inherited := f.owner != e.typ
		base := overriddenBase(e, f)
		for _, cl := range memberDisposeCalls(f, memberModeOf(transient, f), components, false) {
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
					disposeP = append(disposeP, cl)
				}
			case !(inherited && (baseT || baseHandled)):
				disposeT = append(disposeT, cl)
			}
		}
	}

	userDT := hasOwnMethod(e.typ, "DisposeTransient")
	hasDT := userDT
	if !hasDT && (len(disposeT) != 0 || baseT || baseWholeT) && p.newMethod(e.typ, "DisposeTransient") {
		hasDT = true
		fmt.Fprintf(b, "\nfunc (e %s) DisposeTransient() {\n", e.name)
		switch {
		case baseWholeT:
			fmt.Fprintf(b, "\te.%s.Dispose()\n", e.baseField)
			// Released whole, as a transient component is: its components
			// are cleared too, InitTransient initializes them again. A
			// sleeping view must not keep its draw call (D89).
			zeroComponents(p, b, "e."+e.baseField, e.base)
		case baseT:
			fmt.Fprintf(b, "\te.%s.DisposeTransient()\n", e.baseField)
		}
		renderCalls(p, b, disposeT)
		b.WriteString("}\n")
	}
	if hasOwnMethod(e.typ, "Dispose") {
		return nil
	}

	userDP := hasOwnMethod(e.typ, "DisposePersistent")
	var dpBody strings.Builder
	if !userDP {
		if baseDP {
			fmt.Fprintf(&dpBody, "\te.%s.DisposePersistent()\n", e.baseField)
		}
		renderCalls(p, &dpBody, disposeP)
	}
	hasDP := userDP || dpBody.Len() != 0
	if dpBody.Len() != 0 && p.newMethod(e.typ, "DisposePersistent") {
		fmt.Fprintf(b, "\nfunc (e %s) DisposePersistent() {\n%s}\n", e.name, dpBody.String())
	}

	var body strings.Builder
	if hasOwnMethod(e.typ, "BeforeDispose") {
		body.WriteString("\te.BeforeDispose()\n")
	}
	switch {
	case baseHandled && !baseWholeT:
		// The base's Dispose runs the base's transient part too; the
		// generated DisposeTransient would run it again (e.Base.DisposeTransient),
		// so only this entity's own transient steps follow.
		fmt.Fprintf(&body, "\te.%s.Dispose()\n", e.baseField)
		if userDT {
			body.WriteString("\te.DisposeTransient()\n")
		} else {
			renderCalls(p, &body, disposeT)
		}
	case hasDT:
		body.WriteString("\te.DisposeTransient()\n")
	}
	if hasDP {
		body.WriteString("\te.DisposePersistent()\n")
	}
	if hasOwnMethod(e.typ, "AfterDispose") {
		body.WriteString("\te.AfterDispose()\n")
	}
	if body.Len() != 0 && p.newMethod(e.typ, "Dispose") {
		fmt.Fprintf(b, "\nfunc (e %s) Dispose() {\n%s}\n", e.name, body.String())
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
			return codegen.EcsTagHas(st.Tag(i), "transient")
		}
	}
	return false
}

// entityPrepare is a prepare override that applies to an entity.
type entityPrepare struct {
	prepareOverride
	owner *types.Named // the entity with the tag
	pos   token.Pos
}

// entityPrepares returns the prepare overrides of the entity's tags and of
// those of its bases, by field. The one of the most derived entity wins.
func entityPrepares(named *types.Named) (map[string]entityPrepare, error) {
	out := map[string]entityPrepare{}
	st := named.Underlying().(*types.Struct)
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Embedded() && isEntityType(f.Type()) {
			base, err := entityPrepares(f.Type().(*types.Named))
			if err != nil {
				return nil, err
			}
			maps.Copy(out, base)
		}
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		overrides, err := prepareOverrides(st.Tag(i), f.Pos())
		if err != nil {
			return nil, codegen.Errorf(f.Pos(), "%s.%s: %v", named.Obj().Name(), f.Name(), err)
		}
		for _, o := range overrides {
			out[o.field] = entityPrepare{o, named, f.Pos()}
		}
	}
	return out, nil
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
//	                              (not for an entity made only as a block, D131)
//	Construct() X                 ConstructPersistent(ecs.ReentrySet{}); ConstructTransient(ecs.ReentrySet{})
//	Init(rs, params)              BeforeInit; InitPersistent(ecs.ReentrySet{}, params); InitTransient(rs); AfterInit
//	ConstructPersistent(rs)       owned entities, components; AfterConstructPersistent
//	ConstructTransient(rs)        the transient ones; AfterConstructTransient
//	InitPersistent(rs, params)    gog:"new" members; AfterInitPersistent
//	InitTransient(rs)             the transient ones; AfterInitTransient
//
// Construction and initialization are apart, so an entity can be made
// dormant without being released: ecs.Ref.Store releases the transient part
// (DisposeTransient), Restore builds it again (ConstructTransient, then
// InitTransient). A method the user declared is not generated.
func generateConstructor(p *printer, b *strings.Builder, e *entity, components map[*types.Named]*componentInfo) error {
	calls, params, err := entityPlan(p.Pkg(), e.typ, components, map[*types.Named]bool{})
	if err != nil {
		return err
	}
	passes := map[string][]call{}
	for _, cl := range calls {
		if a := cl.paramArg(); cl.transient && a != nil {
			// InitTransient has no parameters: Restore calls it too.
			if e.storage != nil && !hasOwnMethod(e.typ, "InitTransient") {
				return codegen.Errorf(cl.pos, "%s: gog new: %s is a parameter, but the member is transient: Restore initializes it again and has no parameters. Use an expression (@.Method, #Name), or write %s.InitTransient",
					cl.where, a.localName(), e.name)
			}
			continue // an abstract entity: its subclasses bind the parameter (entityPlan)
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
		if !p.newMethod(e.typ, pass) {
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
	if (has["ConstructPersistent"] || has["ConstructTransient"]) && p.newMethod(e.typ, "Construct") {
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
		initExists = p.newMethod(e.typ, "Init")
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
	sig := "s *" + p.TypeString(e.storage)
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

	if newName := "New" + e.name; p.news[newName] == e {
		fmt.Fprintf(b, "\nfunc %s(%s) %s {\n%s\treturn e\n}\n", newName, sig, e.name, create("\t"))
	}

	if poolName := "NewFromPool" + e.name; p.news[poolName] == e {
		// A pooled entity is alive and constructed: it is only initialized
		// again. A stale id or an empty pool makes a new one in s.
		names := codegen.LocalNames("e", "s")
		for _, prm := range params {
			names.Take(prm.name, "a parameter")
		}
		pool, r, ok := names.Fresh("_", "pool", ""), names.Fresh("_", "_r", ""), names.Fresh("_", "_ok", "")
		poolSig := "s *" + p.TypeString(e.storage) + ", " + pool + " *" + q + ".RefPool"
		if len(params) > 0 {
			poolSig += ", " + paramList(p, params)
		}
		fmt.Fprintf(b, "\n// %s initializes a pooled %s again, or makes a new one in s.\n", poolName, e.name)
		fmt.Fprintf(b, "func %s(%s) %s {\n", poolName, poolSig, e.name)
		fmt.Fprintf(b, "\tif %s, %s := %s.GetFromPoolOf[%s](%s, %s.Id); %s {\n", r, ok, q, p.TypeString(e.typ), pool, p.Name(nil, e.typeVar()), ok)
		fmt.Fprintf(b, "\t\tif e, %s := %s.Load(); %s {\n", ok, r, ok)
		if initCall != "" {
			b.WriteString("\t\t\t" + initCall)
		}
		b.WriteString("\t\t\treturn e\n\t\t}\n\t}\n")
		fmt.Fprintf(b, "%s\treturn e\n}\n", create("\t"))
	}
	if blockName := "New" + e.name + "Block"; p.news[blockName] == e {
		// As in gogen-gog, the entities of a block are allocated, not
		// constructed or initialized.
		x := p.TypeString(e.typ)
		if sizes := blockSizes(e.storage); sizes != nil {
			names := make([]string, len(sizes))
			for i, prm := range sizes {
				names[i] = prm.name
			}
			list := strings.Join(names, ", ")
			fmt.Fprintf(b, "\n// %s allocates a block of %s %s entities in s and returns the first.\n", blockName, strings.Join(names, "*"), e.name)
			fmt.Fprintf(b, "func %s(s *%s, %s int) %s.Ref[%s] {\n", blockName, p.TypeString(e.storage), list, q, x)
			fmt.Fprintf(b, "\treturn %s.MakeRef[%s](s.Make(%s).Id)\n}\n", q, x, list)
			return nil
		}
		fmt.Fprintf(b, "\n// %s allocates length contiguous %s entities in s and returns the first.\n", blockName, e.name)
		fmt.Fprintf(b, "func %s(s *%s, length int) %s.Ref[%s] {\n", blockName, p.TypeString(e.storage), q, x)
		fmt.Fprintf(b, "\treturn %s.MakeRef[%s](s.Make(length).Id)\n}\n", q, x)
	}
	return nil
}

// blockSizes returns the parameters of Make of the storage of an entity with
// computed fields, which is made only as a block of these sizes (D131), or nil
// if Make takes any number of them.
func blockSizes(storage *types.Named) []param {
	for i := 0; storage != nil && i < storage.NumMethods(); i++ {
		fn := storage.Method(i)
		if fn.Name() != "Make" || fn.Type().(*types.Signature).Variadic() {
			continue
		}
		return signatureParams(fn)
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
		typ := p.TypeString(prm.typ)
		if prm.variadic {
			if sl, ok := prm.typ.(*types.Slice); ok {
				typ = "..." + p.TypeString(sl.Elem())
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

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(r)) + s[size:]
}

// zeroComponents clears the components of entity type t held at path, those
// of its embedded base entities included: the components a transient base
// keeps after its Dispose.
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
