// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"go/types"

	"gone.ext/internal/codegen"
)

// Persistent and transient parts, as in gogen-gog.
//
// A member of an entity or a component (a field, an embedded base entity) is
// transient when its ecs tag says `transient` or its type is transient: a
// struct whose own ecs.MetaTag says `transient`; an owned ref to a transient
// entity is transient too. A transient member is not stored: ecs.Ref.Store
// releases it (DisposeTransient): an owned entity is released, a component is
// disposed of and then cleared whole, a plain field cleared. Restore builds it
// again (ConstructTransient, then InitTransient). Everything else is
// persistent.
//
// A transient type is never stored itself, so its members are not split: the
// container that holds it builds and releases it whole.
//
// The transient passes take an ecs.ReentrySet. A component runs each pass
// once per set (keyed by its address), so a component reached twice in one
// pass is handled once.

// memberMode says where the parts of a member go in its container.
type memberMode int

const (
	modeSplit memberMode = iota // persistent member: its persistent parts with the container's, transient with transient
	modeFullT                   // transient member: all of it in the container's transient parts
	modeFullP                   // member of a transient container: all of it in the container's (unsplit) methods
)

// memberModeOf returns the mode of field f in a container.
func memberModeOf(containerTransient bool, f *field) memberMode {
	if containerTransient {
		return modeFullP
	}
	if fieldTransient(f) {
		return modeFullT
	}
	return modeSplit
}

// isTransientType reports a struct marked transient on its own ecs.MetaTag.
// The mark is not inherited: an entity derived from a transient base is not
// transient unless it says so.
func isTransientType(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return false
	}
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Embedded() {
			continue
		}
		if n, ok := types.Unalias(f.Type()).(*types.Named); ok && n.Obj().Name() == "MetaTag" && codegen.EcsTagHas(st.Tag(i), "transient") {
			return true
		}
	}
	return false
}

// fieldTransient reports a transient member: by its tag, its component type,
// the transient base entity it was inherited from, or the transient entity
// it owns. A transient entity is not stored: its owner's Store releases it
// and Restore makes and initializes it again, as for a ref tagged transient.
func fieldTransient(f *field) bool {
	if f.viaTransient || codegen.EcsTagHas(f.tag, "transient") {
		return true
	}
	if o, ok := ownedRefOf(f); ok && isTransientType(o.entity) {
		return true
	}
	c := memberComponent(f)
	return c != nil && isTransientType(c)
}

// compParts is what a component's lifecycle methods are, as its container
// sees them: planned for a local component, declared (export data) for an
// imported one.
type compParts struct {
	initPCall   string  // InitPersistent(rs, params), a user Init(params), or ""
	initParams  []param // the parameters after rs
	hasInitT    bool
	initTParams []param // InitTransient(rs, params)

	consP bool // ConstructPersistent(rs, world)
	consT bool // ConstructTransient(rs, world)

	hasDispose   bool   // Dispose: everything
	disposePCall string // what the persistent part of a container calls: Dispose, DisposePersistent or ""
	disposeTCall string // DisposeTransient or ""

	hasPrepare bool
	err        error
}

// partsOf returns the parts of component c.
func partsOf(c *types.Named, infos map[*types.Named]*componentInfo) compParts {
	if ci := infos[c]; ci != nil {
		planComponent(ci, infos)
		return ci.parts
	}
	return importedParts(c)
}

func importedParts(c *types.Named) compParts {
	var cp compParts
	if fn := methodOf(c, "InitPersistent"); fn != nil {
		if ps := signatureParams(fn); len(ps) > 0 {
			cp.initPCall, cp.initParams = "InitPersistent", ps[1:]
		}
	} else if fn := methodOf(c, "Init"); fn != nil {
		cp.initPCall, cp.initParams = "Init", signatureParams(fn)
	}
	if fn := methodOf(c, "InitTransient"); fn != nil {
		if ps := signatureParams(fn); len(ps) > 0 {
			cp.hasInitT, cp.initTParams = true, ps[1:]
		}
	}
	cp.consP = methodOf(c, "ConstructPersistent") != nil
	cp.consT = methodOf(c, "ConstructTransient") != nil
	hasD := noArgMethod(c, "Dispose")
	hasDP := noArgMethod(c, "DisposePersistent")
	hasDT := noArgMethod(c, "DisposeTransient")
	cp.hasDispose = hasD
	switch {
	case hasDT:
		cp.disposeTCall = "DisposeTransient"
		if hasDP {
			cp.disposePCall = "DisposePersistent"
		}
	case hasD:
		cp.disposePCall = "Dispose"
	}
	cp.hasPrepare = declaresPrepare(c)
	return cp
}

// declaresPrepare reports that c has a Prepare() for its container to call:
// its own, or one generated around its hooks. A user's Prepare with
// parameters takes the name and is called by hand or by a prepare override.
func declaresPrepare(c *types.Named) bool {
	if fn := ownMethod(c, "Prepare"); fn != nil {
		return len(signatureParams(fn)) == 0
	}
	return ownMethod(c, "GeneratedPrepare") != nil || ownMethod(c, "BeforePrepare") != nil || ownMethod(c, "AfterPrepare") != nil
}

// noArgMethod reports a method of t (or *t) without parameters.
func noArgMethod(t types.Type, name string) bool {
	fn := methodOf(t, name)
	if fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Params().Len() == 0
}

// setAlloc allocates the nested component c before the first call of each
// pass: a nested component is not allocated by the ECS storage.
func setAlloc(calls []call, c *types.Named) {
	seen := map[bool]bool{}
	for i := range calls {
		if !seen[calls[i].transient] {
			seen[calls[i].transient] = true
			calls[i].alloc = c
		}
	}
}

// memberConsCalls returns the construction steps of member f: the owned
// entity it creates (refs: components only), or the ConstructPersistent and
// ConstructTransient of a component.
func memberConsCalls(f *field, mode memberMode, infos map[*types.Named]*componentInfo, world string, refs, allocNested bool) []call {
	if o, ok := ownedRefOf(f); ok {
		if !refs {
			return nil
		}
		var out []call
		if !o.slice && o.spec.present {
			out = append(out, call{kind: callAllocOwned, field: f.name, owned: o, expr: world, transient: mode == modeFullT, cons: true})
		}
		if mode == modeSplit {
			// A persistent owned entity sleeps with its owner (D89): the
			// owner's Restore wakes it, its transient part built again. A
			// new one is not stored, so Restore leaves it alone.
			out = append(out, call{kind: callWakeOwned, field: f.name, owned: o, transient: true, cons: true})
		}
		return out
	}
	c := memberComponent(f)
	if c == nil {
		return nil
	}
	cp := partsOf(c, infos)
	var out []call
	if cp.consP {
		out = append(out, call{kind: callMethod, field: f.name, method: "ConstructPersistent",
			args: []arg{{rs: true}, {expr: world}}, transient: mode == modeFullT, cons: true})
	}
	if cp.consT {
		out = append(out, call{kind: callMethod, field: f.name, method: "ConstructTransient",
			args: []arg{{rs: true}, {expr: world}}, transient: mode != modeFullP, cons: true})
	}
	if allocNested {
		setAlloc(out, c)
	}
	return out
}

// memberDisposeCalls returns the release steps of member f: the entities it
// owns (refs: components only), or the Dispose methods of a component.
func memberDisposeCalls(f *field, mode memberMode, infos map[*types.Named]*componentInfo, refs bool) []call {
	if o, ok := ownedRefOf(f); ok {
		if !refs {
			return nil
		}
		out := []call{{kind: callReleaseOwned, field: f.name, owned: o, transient: mode == modeFullT}}
		if mode == modeSplit {
			// The owner's Store puts the persistent owned entity to sleep
			// too (D89): a screen pushed down the stack must not keep the
			// draw calls of its views. ecs.Ref.Dispose releases a sleeping
			// entity's persistent part.
			out = append(out, call{kind: callSleepOwned, field: f.name, owned: o, transient: true})
		}
		return out
	}
	c := memberComponent(f)
	if c == nil {
		// A plain transient field of a component is cleared with the
		// transient part (Store); InitTransient sets it again.
		if refs && mode == modeFullT && clearable(f) {
			return []call{{kind: callZero, field: f.name, zeroOf: f.typ, transient: mode == modeFullT}}
		}
		return nil
	}
	cp := partsOf(c, infos)
	_, isPtr := types.Unalias(f.typ).(*types.Pointer)
	mk := func(method string, transient bool) call {
		return call{kind: callMethod, field: f.name, method: method, nilCheck: isPtr, transient: transient}
	}
	var out []call
	if mode == modeSplit {
		if cp.disposePCall != "" {
			out = append(out, mk(cp.disposePCall, false))
		}
		if cp.disposeTCall != "" {
			out = append(out, mk(cp.disposeTCall, true))
		}
		return out
	}
	if cp.hasDispose {
		out = append(out, mk("Dispose", mode == modeFullT))
	}
	if mode == modeFullT {
		// A transient component is cleared whole after its Dispose, its
		// embedded components (imported ones too) included; InitTransient
		// initializes it again.
		out = append(out, call{kind: callZero, field: f.name, zeroOf: c, nilCheck: isPtr, transient: true})
	}
	return out
}

// splitParams sorts the exposed parameters of calls into those a persistent
// step uses and those a transient step uses. A parameter can be in both.
func splitParams(calls []call, exposed []param) (pp, tp []param) {
	inP, inT := map[string]bool{}, map[string]bool{}
	for _, c := range calls {
		for _, a := range c.args {
			if a.param == "" {
				continue
			}
			if c.transient {
				inT[a.param] = true
			} else {
				inP[a.param] = true
			}
		}
	}
	for _, e := range exposed {
		if inP[e.name] {
			pp = append(pp, e)
		}
		if inT[e.name] {
			tp = append(tp, e)
		}
	}
	return pp, tp
}

// ecsQual returns the qualifier of package ecs in p's file.
func ecsQual(p *printer) string {
	if pkg := findEcs(p.Pkg()); pkg != nil {
		return p.Qualify(pkg)
	}
	return "ecs"
}

func findEcs(pkg *types.Package) *types.Package {
	seen := map[*types.Package]bool{}
	queue := []*types.Package{pkg}
	for len(queue) > 0 {
		q := queue[0]
		queue = queue[1:]
		if q == nil || seen[q] {
			continue
		}
		seen[q] = true
		if q.Path() == "ecs" {
			return q
		}
		queue = append(queue, q.Imports()...)
	}
	return nil
}

// memberComponent returns the component type of member f. On an entity field
// a component is a pointer to a struct; on a field of a component the struct
// itself is a nested component too (an embedded struct is a base component,
// as in gogen-gog). A nested component's parts are chained into its holder's:
// InitPersistent and InitTransient expose its parameters, ConstructPersistent,
// ConstructTransient, Prepare and the Dispose methods call its own. Entity bases
// (embedded entities) are not base components. A field of a component tagged
// ecs:"reference", a pointer or a value, is not a member: nothing cascades
// through it (R101, D126).
func memberComponent(f *field) *types.Named {
	if f.reference {
		return nil
	}
	return nestedComponent(f)
}

// nestedComponent is memberComponent whether or not f owns the component.
func nestedComponent(f *field) *types.Named {
	if f.name == "_" {
		return nil // nothing can name it
	}
	if c := component(f.typ); c != nil {
		return c
	}
	// The pointer rule is about entity fields: a value struct field of an
	// entity is computed when the entity is read (isComputed). A field of a component owns its struct, so
	// a value field is a nested component there just like a pointer one.
	if !f.embedded && (f.owner == nil || isEntityType(f.owner)) {
		return nil
	}
	named, ok := types.Unalias(f.typ).(*types.Named)
	if !ok || isRef(named) || isEntityType(named) {
		return nil
	}
	if _, ok := named.Underlying().(*types.Struct); !ok {
		return nil
	}
	return named
}

// isComputed reports a field of an entity that its storage computes: a
// component declared by value (D131).
func isComputed(f *field) bool {
	if f.owner == nil || !isEntityType(f.owner) || f.embedded || f.name == "_" {
		return false
	}
	named, ok := types.Unalias(f.typ).(*types.Named)
	if !ok || isRef(named) {
		return false
	}
	_, ok = named.Underlying().(*types.Struct)
	return ok
}

// clearable reports a plain field that a transient release clears: not the
// ecs.MetaTag marker or the blank field.
func clearable(f *field) bool {
	if f.name == "_" || f.name == "" {
		return false
	}
	if n, ok := types.Unalias(f.typ).(*types.Named); ok && n.Obj().Name() == "MetaTag" {
		return false
	}
	return true
}
