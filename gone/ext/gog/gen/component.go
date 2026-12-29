// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/types"
	"sort"
	"strings"

	"gone.ext/internal/codegen"
)

// componentInfo is the lifecycle plan for a local component type.
//
// Each pass has a persistent and a transient list (transient.go), as in
// gogen-gog; every pass but Dispose runs once per reentry set:
//
//	InitPersistent(rs, params)     initCalls    gog:"new" members, base components
//	InitTransient(rs, params)      initTCalls
//	ConstructPersistent(rs, world) consP        owned entities, nested components
//	ConstructTransient(rs, world)  consT
//	DisposePersistent()              disposeP       Dispose when nothing is transient
//	DisposeTransient()               disposeT
//
// A method the user declared wins and is not generated. A user Init(params)
// (without a reentry set) initializes the whole component.
type componentInfo struct {
	name   string
	typ    *types.Named
	fields []*field

	initUser     *types.Func // the user's Init initializes the whole component
	initPUser    bool        // the user's InitPersistent initializes the persistent part
	initCalls    []call
	initTCalls   []call
	consP        []call
	consT        []call
	disposeP     []call
	disposeT     []call
	splitDispose bool // Dispose is DisposeTransient + DisposePersistent

	parts compParts
	state int // 0 not planned, 1 planning, 2 planned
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
		for _, f := range componentFields(st, named) {
			c := nestedComponent(f) // one not owned is generated all the same
			if c != nil && c.TypeArgs().Len() == 0 {
				add(c)
			}
		}
	}
	isEntity := map[*types.Named]bool{}
	for _, e := range entities {
		isEntity[e.typ] = true
		for _, f := range e.fields {
			if c := component(f.typ); c != nil {
				add(c)
			}
		}
	}
	// A component used only by entities of other packages (ui.LayoutComponent)
	// is still generated here, where its fields are: one that says it is a
	// component (ecs:"component" on its MetaTag) or has gog-tagged fields.
	for _, name := range pkg.Scope().Names() {
		tn, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || tn.IsAlias() {
			continue
		}
		named, ok := tn.Type().(*types.Named)
		if !ok || isEntity[named] || named.TypeParams().Len() != 0 {
			continue
		}
		if st, ok := named.Underlying().(*types.Struct); ok && declaredComponent(st) {
			add(named)
		}
	}

	infos := make(map[*types.Named]*componentInfo, len(set))
	for named := range set {
		infos[named] = &componentInfo{
			name:   named.Obj().Name(),
			typ:    named,
			fields: componentFields(named.Underlying().(*types.Struct), named),
		}
	}
	// In a fixed order: components that own each other are planned from the
	// one that comes first.
	for _, ci := range sortedComponents(infos) {
		planComponent(ci, infos)
	}
	return infos
}

// declaredComponent reports a struct that is a component by its own
// declaration: its ecs.MetaTag says component, or, with no MetaTag naming
// another kind (archetype, query, world...), a field has a gog tag.
func declaredComponent(st *types.Struct) bool {
	gogField := false
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Embedded() && f.Name() == "MetaTag" {
			if _, ok, _ := codegen.LookupTag(st.Tag(i), "ecs"); !ok {
				continue
			}
			return codegen.EcsTagHas(st.Tag(i), "component")
		}
		if f.Embedded() && (f.Name() == "Archetype" || f.Name() == "Query") {
			return false
		}
		if _, ok, err := codegen.LookupTag(st.Tag(i), "gog"); ok || err != nil {
			gogField = true
		}
	}
	return gogField
}

func componentFields(st *types.Struct, owner *types.Named) []*field {
	var out []*field
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		switch f.Name() {
		case "MetaTag", "Archetype":
			continue
		}
		out = append(out, &field{name: f.Name(), typ: f.Type(), tag: st.Tag(i), pos: f.Pos(), owner: owner, embedded: f.Embedded(),
			reference: !f.Embedded() && isReferenceTag(st.Tag(i))})
	}
	return out
}

// planComponent plans every pass of a component. Nested components are
// planned first; a cycle sees the component it is in as having no parts.
func planComponent(ci *componentInfo, infos map[*types.Named]*componentInfo) {
	if ci.state != 0 {
		return
	}
	ci.state = 1
	defer func() { ci.state = 2 }()

	transient := isTransientType(ci.typ)
	cp := &ci.parts
	fail := func(err error) {
		if cp.err == nil {
			cp.err = err
		}
	}

	// InitPersistent and InitTransient: one step per gog:"new" member and
	// base component, with the parameters bound by its tag.
	if fn := ownMethod(ci.typ, "Init"); fn != nil {
		ci.initUser = fn
		cp.initPCall, cp.initParams = "Init", signatureParams(fn)
	} else if fn := ownMethod(ci.typ, "InitPersistent"); fn != nil {
		ci.initPUser = true
		cp.initPCall = "InitPersistent"
		if ps := signatureParams(fn); len(ps) > 0 {
			cp.initParams = ps[1:]
		}
	}
	userInitT := ownMethod(ci.typ, "InitTransient")
	if userInitT != nil {
		if ps := signatureParams(userInitT); len(ps) > 0 {
			cp.hasInitT, cp.initTParams = true, ps[1:]
		}
	}
	if ci.initUser == nil {
		for _, f := range ci.fields {
			where := ci.name + "." + f.name
			spec, err := newSpecOf(f.tag, f.pos)
			if err != nil {
				fail(codegen.Errorf(f.pos, "%s: %v", where, err))
				return
			}
			// A base component is always initialized; its tag only binds
			// the values.
			if !spec.present && !(f.embedded && memberComponent(f) != nil) {
				continue
			}
			// Nested components are not allocated by the ECS storage (only
			// entity-level component slots are); Init allocates them.
			_, isPtr := f.typ.(*types.Pointer)
			calls, exposed, err := memberInitCalls(ci.typ.Obj().Pkg(), where, f, spec, infos, memberModeOf(transient, f), isPtr && component(f.typ) != nil)
			if err != nil {
				fail(err)
				return
			}
			pp, tp := splitParams(calls, exposed)
			for _, cl := range calls {
				switch {
				case !cl.transient:
					if !ci.initPUser {
						ci.initCalls = append(ci.initCalls, cl)
					}
				case userInitT == nil:
					ci.initTCalls = append(ci.initTCalls, cl)
				}
			}
			if !ci.initPUser {
				if err := mergeParams(f.pos, ci.name, &cp.initParams, pp); err != nil {
					fail(err)
					return
				}
			}
			if userInitT == nil {
				if err := mergeParams(f.pos, ci.name, &cp.initTParams, tp); err != nil {
					fail(err)
					return
				}
			}
		}
		if !ci.initPUser && (len(ci.initCalls) > 0 || hasOwnMethod(ci.typ, "BeforeInit") || hasOwnMethod(ci.typ, "AfterInit")) {
			cp.initPCall = "InitPersistent"
		}
		if userInitT == nil {
			cp.hasInitT = len(ci.initTCalls) > 0
		}
	}

	// ConstructPersistent/ConstructTransient, Dispose and Prepare.
	cp.hasPrepare = declaresPrepare(ci.typ)
	for _, f := range ci.fields {
		mode := memberModeOf(transient, f)
		_, isPtr := f.typ.(*types.Pointer)
		for _, cl := range memberConsCalls(f, mode, infos, "world", true, isPtr) {
			if cl.transient {
				ci.consT = append(ci.consT, cl)
			} else {
				ci.consP = append(ci.consP, cl)
			}
		}
		for _, cl := range memberDisposeCalls(f, mode, infos, true) {
			if cl.transient {
				ci.disposeT = append(ci.disposeT, cl)
			} else {
				ci.disposeP = append(ci.disposeP, cl)
			}
		}
		if _, ok := ownedRefOf(f); ok {
			// Owned entities are prepared by the component; whether the
			// entity has Prepare is checked when it runs.
			cp.hasPrepare = true
		} else if c := memberComponent(f); c != nil && partsOf(c, infos).hasPrepare {
			cp.hasPrepare = true
		}
	}
	if fn := ownMethod(ci.typ, "Prepare"); fn != nil {
		cp.hasPrepare = len(signatureParams(fn)) == 0
	}
	cp.consP = ownMethod(ci.typ, "ConstructPersistent") != nil || len(ci.consP) > 0
	cp.consT = ownMethod(ci.typ, "ConstructTransient") != nil || len(ci.consT) > 0

	userD := ownMethod(ci.typ, "Dispose") != nil
	userDP := ownMethod(ci.typ, "DisposePersistent") != nil
	userDT := ownMethod(ci.typ, "DisposeTransient") != nil
	hooks := hasOwnMethod(ci.typ, "BeforeDispose") || hasOwnMethod(ci.typ, "AfterDispose")
	switch {
	case userD:
		// The user's Dispose releases the whole component.
		cp.hasDispose = true
		cp.disposePCall = "Dispose"
		if userDP {
			cp.disposePCall = "DisposePersistent"
		}
		if userDT {
			cp.disposeTCall = "DisposeTransient"
		}
	case !userDP && !userDT && len(ci.disposeT) == 0:
		// Nothing transient: one Dispose.
		cp.hasDispose = hooks || len(ci.disposeP) > 0
		if cp.hasDispose {
			cp.disposePCall = "Dispose"
		}
	default:
		ci.splitDispose = true
		hasDP := userDP || len(ci.disposeP) > 0
		hasDT := userDT || len(ci.disposeT) > 0
		cp.hasDispose = hooks || hasDP || hasDT
		switch {
		case hasDT:
			cp.disposeTCall = "DisposeTransient"
			if hasDP {
				cp.disposePCall = "DisposePersistent"
			}
		case cp.hasDispose:
			cp.disposePCall = "Dispose"
		}
	}
}

func generateComponent(p *printer, b *strings.Builder, ci *componentInfo, infos map[*types.Named]*componentInfo) error {
	if ci.parts.err != nil {
		return ci.parts.err
	}
	generateComponentInit(p, b, ci)
	generateComponentConstruct(p, b, ci)
	generateComponentPrepare(p, b, ci, infos)
	generateComponentDispose(p, b, ci)
	return nil
}

// ownedRefPrepare prepares the entities f owns.
func ownedRefPrepare(p *printer, f *field) (string, bool) {
	o, ok := ownedRefOf(f)
	if !ok {
		return "", false
	}
	if o.slice {
		return fmt.Sprintf("\tfor _, r := range e.%s {\n\t%s\t}\n", f.name, o.prepareStmt(p, "r")), true
	}
	return "\t" + o.prepareStmt(p, "e."+f.name), true
}

// ownedRefDispose releases the entities f owns and clears the field.
func ownedRefDispose(p *printer, f *field) (string, bool) {
	o, ok := ownedRefOf(f)
	if !ok {
		return "", false
	}
	if o.slice {
		return fmt.Sprintf("\tfor _, r := range e.%s {\n\t\t%s\n\t}\n\te.%s = nil\n", f.name, o.disposeStmt("r"), f.name), true
	}
	return fmt.Sprintf("\te.%s = %s\n", f.name, o.disposeStmt("e."+f.name)), true
}

// onceGuard makes a pass of a component run once per reentry set.
const onceGuard = "\tif !rs.Once(e) {\n\t\treturn\n\t}\n"

func generateComponentInit(p *printer, b *strings.Builder, ci *componentInfo) {
	if ci.initUser != nil {
		return
	}
	if ci.parts.initPCall == "InitPersistent" && p.newMethod(ci.typ, "InitPersistent") {
		params := "rs " + ecsQual(p) + ".ReentrySet"
		if len(ci.parts.initParams) != 0 {
			params += ", " + paramList(p, ci.parts.initParams)
		}
		fmt.Fprintf(b, "\nfunc (e *%s) InitPersistent(%s) {\n%s", ci.name, params, onceGuard)
		if hasOwnMethod(ci.typ, "BeforeInit") {
			b.WriteString("\te.BeforeInit()\n")
		}
		renderCalls(p, b, ci.initCalls)
		if hasOwnMethod(ci.typ, "AfterInit") {
			b.WriteString("\te.AfterInit()\n")
		}
		b.WriteString("}\n")
	}
	if len(ci.initTCalls) != 0 && p.newMethod(ci.typ, "InitTransient") {
		params := "rs " + ecsQual(p) + ".ReentrySet"
		if len(ci.parts.initTParams) != 0 {
			params += ", " + paramList(p, ci.parts.initTParams)
		}
		fmt.Fprintf(b, "\nfunc (e *%s) InitTransient(%s) {\n%s", ci.name, params, onceGuard)
		renderCalls(p, b, ci.initTCalls)
		b.WriteString("}\n")
	}
}

// generateComponentConstruct emits ConstructPersistent and ConstructTransient
// of a component that creates owned entities, itself or in nested components.
// The world is the one of the entity that holds the component.
func generateComponentConstruct(p *printer, b *strings.Builder, ci *componentInfo) {
	if len(ci.consP) != 0 && p.newMethod(ci.typ, "ConstructPersistent") {
		q := ecsQual(p)
		fmt.Fprintf(b, "\nfunc (e *%s) ConstructPersistent(rs %s.ReentrySet, world %s.WorldT) {\n%s", ci.name, q, q, onceGuard)
		renderCalls(p, b, ci.consP)
		b.WriteString("}\n")
	}
	if len(ci.consT) != 0 && p.newMethod(ci.typ, "ConstructTransient") {
		q := ecsQual(p)
		fmt.Fprintf(b, "\nfunc (e *%s) ConstructTransient(rs %s.ReentrySet, world %s.WorldT) {\n%s", ci.name, q, q, onceGuard)
		renderCalls(p, b, ci.consT)
		b.WriteString("}\n")
	}
}

// generateComponentPrepare emits GeneratedPrepare and Prepare, as for an
// entity (generateEntityPrepare).
func generateComponentPrepare(p *printer, b *strings.Builder, ci *componentInfo, infos map[*types.Named]*componentInfo) {
	var gen strings.Builder
	for _, f := range ci.fields {
		if s, ok := ownedRefPrepare(p, f); ok {
			gen.WriteString(s)
			continue
		}
		if call, ok := prepareCall(infos, f); ok {
			gen.WriteString(call)
		}
	}
	userGen := hasOwnMethod(ci.typ, "GeneratedPrepare")
	if gen.Len() != 0 && p.newMethod(ci.typ, "GeneratedPrepare") {
		fmt.Fprintf(b, "\nfunc (e *%s) GeneratedPrepare() {\n%s}\n", ci.name, gen.String())
	}
	var body strings.Builder
	if hasOwnMethod(ci.typ, "BeforePrepare") {
		body.WriteString("\te.BeforePrepare()\n")
	}
	if userGen || gen.Len() != 0 {
		body.WriteString("\te.GeneratedPrepare()\n")
	}
	if hasOwnMethod(ci.typ, "AfterPrepare") {
		body.WriteString("\te.AfterPrepare()\n")
	}
	if body.Len() != 0 && p.newMethod(ci.typ, "Prepare") {
		fmt.Fprintf(b, "\nfunc (e *%s) Prepare() {\n%s}\n", ci.name, body.String())
	}
}

// generateComponentDispose emits Dispose and, when the component has a transient
// part, DisposePersistent and DisposeTransient; Dispose is then a wrapper over
// them, as in gogen-gog.
func generateComponentDispose(p *printer, b *strings.Builder, ci *componentInfo) {
	if ownMethod(ci.typ, "Dispose") != nil {
		return
	}
	var body strings.Builder
	if hasOwnMethod(ci.typ, "BeforeDispose") {
		body.WriteString("\te.BeforeDispose()\n")
	}
	if !ci.splitDispose {
		renderCalls(p, &body, ci.disposeP)
	} else {
		if len(ci.disposeP) != 0 && p.newMethod(ci.typ, "DisposePersistent") {
			fmt.Fprintf(b, "\nfunc (e *%s) DisposePersistent() {\n", ci.name)
			renderCalls(p, b, ci.disposeP)
			b.WriteString("}\n")
		}
		if len(ci.disposeT) != 0 && p.newMethod(ci.typ, "DisposeTransient") {
			fmt.Fprintf(b, "\nfunc (e *%s) DisposeTransient() {\n", ci.name)
			renderCalls(p, b, ci.disposeT)
			b.WriteString("}\n")
		}
		if ci.parts.disposeTCall != "" {
			body.WriteString("\te.DisposeTransient()\n")
		}
		if ownMethod(ci.typ, "DisposePersistent") != nil || len(ci.disposeP) != 0 {
			body.WriteString("\te.DisposePersistent()\n")
		}
	}
	if hasOwnMethod(ci.typ, "AfterDispose") {
		body.WriteString("\te.AfterDispose()\n")
	}
	if body.Len() == 0 || !p.newMethod(ci.typ, "Dispose") {
		return
	}
	fmt.Fprintf(b, "\nfunc (e *%s) Dispose() {\n%s}\n", ci.name, body.String())
}

// prepareCall renders the Prepare call of an entity or a component to its
// component f. A generated Prepare is known from the component's plan; an
// imported component is checked through its method set.
func prepareCall(infos map[*types.Named]*componentInfo, f *field) (string, bool) {
	c := memberComponent(f)
	if c == nil {
		return "", false
	}
	if ci := infos[c]; ci != nil {
		if !ci.parts.hasPrepare {
			return "", false
		}
	} else if !noArgMethod(c, "Prepare") {
		return "", false
	}
	return callOn(f, "Prepare()"), true
}

// callOn renders a call of a method of component f, if f is not nil.
func callOn(f *field, call string) string {
	call = "e." + f.name + "." + call
	if _, ok := f.typ.Underlying().(*types.Pointer); ok {
		return fmt.Sprintf("\tif e.%s != nil {\n\t\t%s\n\t}\n", f.name, call)
	}
	return "\t" + call + "\n"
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
