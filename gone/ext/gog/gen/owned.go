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

// Owned entity references, as in gogen-gog.
//
// A component field that refers to an entity (ecs.Ref[X], alone or in a
// slice) owns that entity unless its ecs tag says
// `reference`. The component's Dispose releases what it owns and its Prepare
// prepares it. An owned single ref with gog:"new" is also created by the
// component: ConstructPersistent(rs, world) allocates and constructs the
// entity in the world of the entity that holds the component (gogen-gog's
// X{}.Construct()), and InitPersistent initializes it with the values of the
// tag: x.Init(ecs.ReentrySet{}, values...).
//
// Every concrete entity gets the method this needs, so a component can own
// an entity of another package:
//
//	func (X) GogAllocate(world ecs.WorldT) X   // Make in world's X storage, then Construct

// ownedRef is a component field that owns entities.
type ownedRef struct {
	field  *field
	entity *types.Named // X
	slice  bool         // []ecs.Ref[X]
	spec   newSpec      // gog:"new" creates it (single refs only)
	ecsPkg *types.Package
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
	x, ecsPkg, ok := refEntity(t)
	if !ok {
		return ownedRef{}, false
	}
	o := ownedRef{field: f, entity: x, slice: slice, ecsPkg: ecsPkg}
	if !slice {
		spec, err := newSpecOf(f.tag, f.pos)
		if err == nil {
			o.spec = spec
		}
	}
	return o, true
}

// isReferenceTag reports `reference` in the ecs tag: the ref does not own
// its entity.
func isReferenceTag(tag string) bool { return codegen.EcsTagHas(tag, "reference") }

// refEntity returns the entity X of ecs.Ref[X].
func refEntity(t types.Type) (x *types.Named, ecsPkg *types.Package, ok bool) {
	named, isNamed := types.Unalias(t).(*types.Named)
	if !isNamed {
		return nil, nil, false
	}
	obj := named.Origin().Obj()
	if obj.Pkg() == nil || obj.Pkg().Path() != "ecs" || obj.Name() != "Ref" || named.TypeArgs().Len() != 1 {
		return nil, nil, false
	}
	x, ok = types.Unalias(named.TypeArgs().At(0)).(*types.Named)
	return x, obj.Pkg(), ok
}

// entityInit reports whether X has Init(rs, params) and returns params: from
// the method when it is visible (a user method, or the export data of a
// generated package), else from the plan gog makes for X.
func entityInit(pkg *types.Package, x *types.Named, components map[*types.Named]*componentInfo) (bool, []param, error) {
	if fn := ownMethod(x, "Init"); fn != nil {
		ps := signatureParams(fn)
		if len(ps) == 0 || !isReentrySet(ps[0].typ) {
			return false, nil, fmt.Errorf("%s.Init is not Init(rs ecs.ReentrySet, ...)", x.Obj().Name())
		}
		return true, ps[1:], nil
	}
	if _, ok := x.Underlying().(*types.Struct); !ok {
		return false, nil, fmt.Errorf("%s is not an entity", x.Obj().Name())
	}
	if x.Obj().Pkg() != pkg {
		return false, nil, nil // generated there: no Init, nothing to initialize
	}
	calls, params, err := entityPlan(pkg, x, components, map[*types.Named]bool{})
	if err != nil {
		return false, nil, err
	}
	has := entityInitHooks(x)
	for _, cl := range calls {
		if !cl.cons {
			has = true
		}
	}
	return has, params, nil
}

// isReentrySet reports ecs.ReentrySet.
func isReentrySet(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	return ok && named.Obj().Name() == "ReentrySet" && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "ecs"
}

// ownedInitCall plans the initialization of an owned entity created by
// gog:"new": its Init parameters, bound by the tag. Parameters keep the
// gogen-gog names: field_param unless the tag renames them. It reports false
// when the entity has no Init.
func ownedInitCall(pkg *types.Package, where string, o ownedRef, components map[*types.Named]*componentInfo) (call, []param, bool, error) {
	if blockSizes(codegen.StorageType(o.entity)) != nil {
		return call{}, nil, false, codegen.Errorf(o.field.pos, "%s: gog new: %s has computed fields and is made only as a block, with New%sBlock (D131)", where, o.entity.Obj().Name(), o.entity.Obj().Name())
	}
	has, target, err := entityInit(pkg, o.entity, components)
	if err != nil {
		return call{}, nil, false, codegen.Errorf(o.field.pos, "%s: %v", where, err)
	}
	if !has {
		if len(o.spec.positional) > 0 || len(o.spec.keys) > 0 {
			return call{}, nil, false, codegen.Errorf(o.field.pos, "%s: gog new values need %s.Init", where, o.entity.Obj().Name())
		}
		return call{}, nil, false, nil
	}
	prefixed := make([]param, len(target))
	for i, tp := range target {
		tp.name = lowerFirst(o.field.name) + "_" + tp.name
		prefixed[i] = tp
	}
	args, exposed, left := bindNew(o.spec, prefixed, o.field.name)
	if left != nil {
		return call{}, nil, false, leftoverError(o.field.pos, where, left, prefixed)
	}
	return call{kind: callOwnedInit, field: o.field.name, args: args, expr: "Load", owned: o}, exposed, true, nil
}

// ecsName qualifies a name of package ecs.
func (o ownedRef) ecsName(p *printer, name string) string {
	return p.Name(o.ecsPkg, name)
}

// allocExpr creates the owned entity in world.
func (o ownedRef) allocExpr(p *printer, world string) string {
	x := p.TypeString(o.entity)
	alloc := fmt.Sprintf("(%s{}).GogAllocate(%s)", x, world)
	return fmt.Sprintf("%s[%s](%s.Id)", o.ecsName(p, "MakeRef"), x, alloc)
}

// disposeStmt releases the entity r refers to, calling its Dispose first.
func (o ownedRef) disposeStmt(r string) string {
	return r + ".Dispose()"
}

// prepareStmt calls Prepare of the entity r refers to, if it has one. The
// method is that of the entity itself, also if r is a ref to a base of it, as
// in Dispose (D144). ecs.Interface does not know the type of r: a ref that holds
// the id of an entity of another type is invalid, and nothing is prepared.
func (o ownedRef) prepareStmt(p *printer, r string) string {
	return fmt.Sprintf("if p, ok := %s[interface{ Prepare() }](%s.Id); ok && %s.IsValid() {\n\t\tp.Prepare()\n\t}\n", o.ecsName(p, "Interface"), r, r)
}

// generateEntityOwnership emits GogAllocate for a concrete entity: gogen-gog's
// X{}.Construct() in a given world. It needs the lowered type id (_XType) of
// this package.
func generateEntityOwnership(p *printer, b *strings.Builder, e *entity, hasConstruct bool) {
	// Only an entity of package ecs can be referred to, hence owned.
	ecsPkg := storageEcsPkg(e)
	if ecsPkg == nil || e.storage == nil || blockSizes(e.storage) != nil {
		return // or only a whole block can be made (D131)
	}
	typeVar := e.typeVar()
	if typeVar == "" || !p.newMethod(e.typ, "GogAllocate") {
		return
	}
	q := p.Qualify(ecsPkg)
	fmt.Fprintf(b, "\n// GogAllocate makes and constructs an uninitialized %s in the %s storage of world.\n", e.name, e.name)
	fmt.Fprintf(b, "func (%s) GogAllocate(world %s.WorldT) %s {\n", e.name, q, e.name)
	fmt.Fprintf(b, "\ts, ok := %s.StorageFor(world, %s.Id).(*%s)\n", q, p.Name(nil, typeVar), p.TypeString(e.storage))
	// A world has the storages it declares (D65); gog checks that a world
	// declares every entity its entities create (checkWorlds). No storage:
	// the world is not alive, or does not declare the entity.
	fmt.Fprintf(b, "\tif !ok {\n\t\tpanic(\"gog: no %s storage in the world: it is not alive or does not declare %s\")\n\t}\n", e.name, e.name)
	if hasConstruct {
		b.WriteString("\treturn s.Make().Construct()\n}\n")
	} else {
		b.WriteString("\treturn s.Make()\n}\n")
	}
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
			if bst, ok := named.Underlying().(*types.Struct); ok && codegen.IsEntity(bst) {
				if pkg := find(bst); pkg != nil {
					return pkg
				}
			}
		}
		return nil
	}
	return find(st)
}
