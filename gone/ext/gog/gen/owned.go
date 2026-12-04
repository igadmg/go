// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/types"
	"strings"
)

// Owned entity references, as in gogen-gog.
//
// A component field that refers to an entity (ecs.Ref[X] or the typed XRef,
// alone or in a slice) owns that entity unless its ecs tag says
// `reference`. The component's Defer releases what it owns and its Prepare
// prepares it. An owned single ref with gog:"new" is also created by the
// component: ConstructOwned(world) allocates the entity in the world of the
// entity that holds the component, and Init initializes it with the values
// of the tag (X.GogInit).
//
// Every concrete entity gets the two methods this needs, so a component can
// own an entity of another package:
//
//	func (X) GogAllocate(world ecs.WorldT) X   // Make in world's X storage
//	func (e X) GogInit(params...)              // Construct + Init

// ownedRef is a component field that owns entities.
type ownedRef struct {
	field   *field
	entity  *types.Named // X
	generic bool         // ecs.Ref[X]; otherwise the typed XRef
	slice   bool         // []ecs.Ref[X] or []XRef
	spec    newSpec      // gog:"new" creates it (single refs only)
	ecsPkg  *types.Package
}

// ownedRefOf reports whether f owns entities.
func ownedRefOf(f *field) (ownedRef, bool) {
	if isReferenceTag(f.tag) {
		return ownedRef{}, false
	}
	t := types.Unalias(f.typ)
	slice := false
	if sl, ok := t.(*types.Slice); ok {
		t, slice = types.Unalias(sl.Elem()), true
	}
	x, generic, ecsPkg, ok := refEntity(t)
	if !ok {
		return ownedRef{}, false
	}
	o := ownedRef{field: f, entity: x, generic: generic, slice: slice, ecsPkg: ecsPkg}
	if !slice {
		spec, err := newSpecOf(f.tag)
		if err == nil {
			o.spec = spec
		}
	}
	return o, true
}

// isReferenceTag reports `reference` in the ecs tag: the ref does not own
// its entity.
func isReferenceTag(tag string) bool {
	v, ok := lookupStructTag(tag, "ecs")
	if !ok {
		return false
	}
	for _, w := range strings.FieldsFunc(v, func(r rune) bool {
		return r == ',' || r == ':' || r == '{' || r == '}' || r == ' ' || r == '\t' || r == '\n'
	}) {
		if w == "reference" {
			return true
		}
	}
	return false
}

// refEntity returns the entity a ref type refers to: ecs.Ref[X], or a typed
// XRef (a struct with an ecs.Id field Id whose Get returns (X, bool)).
func refEntity(t types.Type) (x *types.Named, generic bool, ecsPkg *types.Package, ok bool) {
	named, isNamed := types.Unalias(t).(*types.Named)
	if !isNamed {
		return nil, false, nil, false
	}
	obj := named.Origin().Obj()
	if obj.Pkg() != nil && obj.Pkg().Path() == "ecs" && obj.Name() == "Ref" && named.TypeArgs().Len() == 1 {
		x, ok := types.Unalias(named.TypeArgs().At(0)).(*types.Named)
		return x, true, obj.Pkg(), ok
	}
	if !isRef(named) {
		return nil, false, nil, false
	}
	st := named.Underlying().(*types.Struct)
	for i := 0; i < st.NumFields(); i++ {
		if f := st.Field(i); f.Name() == "Id" {
			if id, ok := f.Type().(*types.Named); ok {
				ecsPkg = id.Obj().Pkg()
			}
		}
	}
	// The store is *XStorage or, for an entity with derived entities, the
	// XStorageI interface; Get() (X, bool) is common to both.
	get := methodOf(named, "Get")
	if get == nil {
		return nil, false, nil, false
	}
	sig := get.Type().(*types.Signature)
	if sig.Params().Len() != 0 || sig.Results().Len() != 2 {
		return nil, false, nil, false
	}
	x, _ = types.Unalias(sig.Results().At(0).Type()).(*types.Named)
	if x == nil || !isEntityType(x) {
		return nil, false, nil, false
	}
	return x, false, ecsPkg, ecsPkg != nil
}

// needsConstructOwned reports whether a component creates owned entities,
// itself or through a nested component. It reads only the struct, so it
// works for an imported component too.
func needsConstructOwned(c *types.Named, seen map[*types.Named]bool) bool {
	if seen[c] {
		return false
	}
	seen[c] = true
	st, ok := c.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for _, f := range componentFields(st) {
		if o, ok := ownedRefOf(f); ok && o.spec.present {
			return true
		}
		if n := component(f.typ); n != nil && needsConstructOwned(n, seen) {
			return true
		}
	}
	return false
}

// entityCtorParams returns the parameters of X.GogInit: from the method when
// it is visible (the export data of a generated package), else from the
// plan gog makes for X.
func entityCtorParams(p *printer, x *types.Named, components map[*types.Named]*componentInfo) ([]param, error) {
	if fn := ownMethod(x, "GogInit"); fn != nil {
		return signatureParams(fn), nil
	}
	if fn := ownMethod(x, "Construct"); fn != nil {
		return signatureParams(fn), nil
	}
	if _, ok := x.Underlying().(*types.Struct); !ok {
		return nil, fmt.Errorf("%s is not an entity", x.Obj().Name())
	}
	comps := components
	if x.Obj().Pkg() != p.pkg {
		comps = map[*types.Named]*componentInfo{}
	}
	_, params, err := entityPlan(p, x, comps, map[*types.Named]bool{})
	return params, err
}

// ownedInitCall plans the initialization of an owned entity created by
// gog:"new": its GogInit parameters, bound by the tag. Parameters keep the
// gogen-gog names: field_param unless the tag renames them.
func ownedInitCall(p *printer, where string, o ownedRef, components map[*types.Named]*componentInfo) (call, []param, error) {
	target, err := entityCtorParams(p, o.entity, components)
	if err != nil {
		return call{}, nil, fmt.Errorf("%s: %v", where, err)
	}
	prefixed := make([]param, len(target))
	for i, tp := range target {
		tp.name = safeParamName(lowerFirst(o.field.name)+"_"+tp.name, i)
		prefixed[i] = tp
	}
	args, exposed, err := bindNew(where, o.spec, prefixed, o.field.name)
	if err != nil {
		return call{}, nil, err
	}
	get := "Get"
	if o.generic {
		get = "Load"
	}
	return call{kind: callOwnedInit, field: o.field.name, args: args, expr: get}, exposed, nil
}

// ecsName qualifies a name of package ecs.
func (o ownedRef) ecsName(p *printer, name string) string {
	if q := p.qualify(o.ecsPkg); q != "" {
		return q + "." + name
	}
	return name
}

// allocExpr creates the owned entity in world.
func (o ownedRef) allocExpr(p *printer, world string) string {
	x := p.typeString(o.entity)
	alloc := fmt.Sprintf("(%s{}).GogAllocate(%s)", x, world)
	if o.generic {
		return fmt.Sprintf("%s[%s](%s.Id)", o.ecsName(p, "MakeRef"), x, alloc)
	}
	return alloc + ".Ref()"
}

// deferStmt releases the entity r refers to, calling its Defer first.
func (o ownedRef) deferStmt(p *printer, r string) string {
	if o.generic {
		return fmt.Sprintf("%s.Defer()", r)
	}
	return fmt.Sprintf("%s[%s]{Id: %s.Id}.Defer()", o.ecsName(p, "Ref"), p.typeString(o.entity), r)
}

// prepareStmt calls Prepare of the entity r refers to, if it has one.
func (o ownedRef) prepareStmt(r string) string {
	get := "Get"
	if o.generic {
		get = "Load"
	}
	return fmt.Sprintf("if x, ok := %s.%s(); ok {\n\t\tif p, ok := any(x).(interface{ Prepare() }); ok {\n\t\t\tp.Prepare()\n\t\t}\n\t}\n", r, get)
}

// generateConstructOwned emits ConstructOwned for a component that creates
// owned entities.
func generateConstructOwned(p *printer, b *strings.Builder, ci *componentInfo) {
	if !ci.constructOwned || ownMethod(ci.typ, "ConstructOwned") != nil {
		return
	}
	var ecsPkg *types.Package
	var body strings.Builder
	for _, f := range ci.fields {
		if o, ok := ownedRefOf(f); ok {
			if !o.spec.present {
				continue
			}
			ecsPkg = o.ecsPkg
			fmt.Fprintf(&body, "\tif e.%s.Id.IsNull() {\n\t\te.%s = %s\n\t}\n", f.name, f.name, o.allocExpr(p, "world"))
			continue
		}
		c := component(f.typ)
		if c == nil || !needsConstructOwned(c, map[*types.Named]bool{}) {
			continue
		}
		fmt.Fprintf(&body, "\tif e.%s == nil {\n\t\te.%s = new(%s)\n\t}\n\te.%s.ConstructOwned(world)\n", f.name, f.name, p.typeString(c), f.name)
	}
	if body.Len() == 0 {
		return
	}
	world := "ecs.WorldT"
	if ecsPkg != nil {
		world = p.qualify(ecsPkg) + ".WorldT"
	} else if pkg := worldPkg(ci); pkg != nil {
		world = p.qualify(pkg) + ".WorldT"
	}
	fmt.Fprintf(b, "\nfunc (e *%s) ConstructOwned(world %s) {\n%s}\n", ci.name, world, body.String())
}

// worldPkg finds package ecs through a nested component's ConstructOwned or
// an owned ref anywhere below ci.
func worldPkg(ci *componentInfo) *types.Package {
	var find func(c *types.Named, seen map[*types.Named]bool) *types.Package
	find = func(c *types.Named, seen map[*types.Named]bool) *types.Package {
		if seen[c] {
			return nil
		}
		seen[c] = true
		st, ok := c.Underlying().(*types.Struct)
		if !ok {
			return nil
		}
		for _, f := range componentFields(st) {
			if o, ok := ownedRefOf(f); ok {
				return o.ecsPkg
			}
			if n := component(f.typ); n != nil {
				if pkg := find(n, seen); pkg != nil {
					return pkg
				}
			}
		}
		return nil
	}
	return find(ci.typ, map[*types.Named]bool{})
}

// generateEntityOwnership emits GogAllocate and GogInit for a concrete
// entity. GogAllocate needs the lowered type id (_XType) of this package.
func generateEntityOwnership(p *printer, b *strings.Builder, e *entity, ctorParams []param, hasConstruct, callInit bool) {
	// Only an entity of package ecs can be referred to, hence owned.
	ecsPkg := storageEcsPkg(e)
	if ecsPkg == nil {
		return
	}
	typeVar := "_" + e.name + "Type"
	if _, ok := p.pkg.Scope().Lookup(typeVar).(*types.Var); ok && !hasOwnMethod(e.typ, "GogAllocate") {
		q := p.qualify(ecsPkg)
		fmt.Fprintf(b, "\n// GogAllocate makes an uninitialized %s in the %s storage of world.\n", e.name, e.name)
		fmt.Fprintf(b, "func (%s) GogAllocate(world %s.WorldT) %s {\n", e.name, q, e.name)
		fmt.Fprintf(b, "\ts, ok := %s.StorageFor(world, %s.Id).(*%s)\n", q, typeVar, p.typeString(e.storage))
		fmt.Fprintf(b, "\tif !ok {\n\t\tpanic(\"gog: no %s storage in the world\")\n\t}\n", e.name)
		b.WriteString("\treturn s.Make()\n}\n")
	}
	if hasOwnMethod(e.typ, "GogInit") {
		return
	}
	var body strings.Builder
	args := make([]string, len(ctorParams))
	for i, prm := range ctorParams {
		args[i] = prm.name
		if prm.variadic {
			args[i] += "..."
		}
	}
	if hasConstruct {
		fmt.Fprintf(&body, "\te.Construct(%s)\n", strings.Join(args, ", "))
	}
	if callInit {
		body.WriteString("\te.Init()\n")
	}
	fmt.Fprintf(b, "\n// GogInit constructs and initializes an allocated %s.\n", e.name)
	fmt.Fprintf(b, "func (e %s) GogInit(%s) {\n%s}\n", e.name, paramList(p, ctorParams), body.String())
}

// storageEcsPkg returns package ecs as the entity's Archetype marker sees it.
func storageEcsPkg(e *entity) *types.Package {
	st, ok := e.typ.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	var find func(st *types.Struct) *types.Package
	find = func(st *types.Struct) *types.Package {
		for i := 0; i < st.NumFields(); i++ {
			f := st.Field(i)
			if !f.Embedded() {
				continue
			}
			named, ok := f.Type().(*types.Named)
			if !ok {
				continue
			}
			if named.Obj().Name() == "Archetype" && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "ecs" {
				return named.Obj().Pkg()
			}
			if bst, ok := named.Underlying().(*types.Struct); ok && isEntityStruct(bst) {
				if pkg := find(bst); pkg != nil {
					return pkg
				}
			}
		}
		return nil
	}
	return find(st)
}
