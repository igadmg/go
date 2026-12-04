// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gen implements the gog generator.
//
// It runs on the materialized view of a .gone package: plain Go with the
// compiler's entity storage, refs and accessors already generated. Entities
// are recognized by the ecs.MetaTag archetype marker that GONE lowering adds;
// components are ordinary structs referenced by entity fields.
//
// The generated lifecycle is gogen-gog's (generateConstructor):
//
//	NewX(storage, params...)   // storage.Make + Construct() + Init(ecs.ReentrySet{}, params...)
//	NewFromPoolX(storage, pool, params...) // Init again a pooled X, else NewX
//	NewXBlock(storage, length) // length contiguous X, not initialized
//	Construct()                // ConstructPersistent + ConstructTransient
//	Init(rs, params...)        // InitPersistent + InitTransient, BeforeInit/AfterInit
//	Prepare()                  // BeforePrepare + GeneratedPrepare + AfterPrepare
//	GeneratedPrepare()         // the members' Prepare (owned ref slices too)
//	Defer()                    // component Defer methods, Before/AfterDefer
//
// The transient passes are what ecs.Ref.Store/Restore call (transient.go):
// DeferTransient(), ConstructTransient(rs), InitTransient(rs).
//
// A method the user declared wins: gog does not generate it.
package gen

import (
	"fmt"
	"go/types"
	"sort"
	"strings"

	"gone.ext/sdk"
)

// Name is the generator name used by gone.ext.
const Name = "gog"

// Generator implements sdk.Generator.
type Generator struct{}

func New() *Generator { return &Generator{} }

func (*Generator) Name() string { return Name }

// Generate produces one 0.gen_gog.go per package with entities or components.
func (g *Generator) Generate(ctx *sdk.Context) ([]sdk.File, error) {
	var files []sdk.File
	for _, pkg := range ctx.Packages {
		if pkg.Types == nil {
			return nil, fmt.Errorf("%s: no type information", pkg.PkgPath)
		}
		// A package without entities may still have components that entities
		// of other packages use (ui.LayoutComponent); generatePackage returns
		// nothing when there is nothing to generate.
		entities := collectEntities(pkg.Types)
		src, err := generatePackage(&toolsPackage{
			Name:      pkg.Name,
			Types:     pkg.Types,
			TypesInfo: pkg.TypesInfo,
			Syntax:    pkg.Syntax,
		}, entities)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", pkg.PkgPath, err)
		}
		if src == "" {
			continue
		}
		files = append(files, sdk.File{
			Package: pkg.PkgPath,
			Name:    "0.gen_gog.go",
			Content: src,
		})
	}
	return files, nil
}

// entity is one entity type of a package.
type entity struct {
	pkg       *types.Package
	name      string
	typ       *types.Named
	storage   *types.Named // nil for an abstract entity
	base      *types.Named // embedded base entity, if any
	baseField string
	prepare   map[string]string // prepare overrides from the embedded base tag
	fields    []*field
}

// field is one flattened field of an entity: the most derived declaration
// wins over a base entity's field with the same name.
type field struct {
	name  string
	typ   types.Type
	tag   string
	owner *types.Named // entity that declared the field

	// viaTransient: inherited from a transient base entity, so transient in
	// this entity (transient.go).
	viaTransient bool

	// embedded: an embedded field of a component; a struct there is a
	// base component (memberComponent).
	embedded bool
}

func collectEntities(pkg *types.Package) []*entity {
	scope := pkg.Scope()
	names := scope.Names()
	sort.Strings(names)

	var out []*entity
	for _, name := range names {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || tn.IsAlias() {
			continue
		}
		named, ok := tn.Type().(*types.Named)
		if !ok {
			continue
		}
		st, ok := named.Underlying().(*types.Struct)
		if !ok || !isEntityStruct(st) {
			continue
		}
		e := &entity{pkg: pkg, name: name, typ: named}
		e.storage = storageType(pkg, named)
		e.fields, e.base, e.baseField = flattenFields(named, st)
		for i := 0; i < st.NumFields(); i++ {
			f := st.Field(i)
			if !f.Embedded() {
				continue
			}
			if b, ok := f.Type().(*types.Named); ok {
				if bst, ok := b.Underlying().(*types.Struct); ok && isEntityStruct(bst) {
					e.prepare = prepareOverrides(st.Tag(i))
					break
				}
			}
		}
		out = append(out, e)
	}
	return out
}

// isEntityStruct reports an entity, including a concrete subclass that only
// embeds its base: GONE lowering does not repeat the MetaTag marker in the
// subclass.
func isEntityStruct(st *types.Struct) bool {
	if hasMetaTag(st, "archetype") {
		return true
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Embedded() {
			continue
		}
		if named, ok := f.Type().(*types.Named); ok {
			if bst, ok := named.Underlying().(*types.Struct); ok && isEntityStruct(bst) {
				return true
			}
		}
	}
	return false
}

// hasMetaTag reports whether st has an embedded ecs.MetaTag whose tag
// contains word. GONE lowering keeps the marker in the materialized package,
// so this works without parsing .gone sources.
func hasMetaTag(st *types.Struct, word string) bool {
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Embedded() {
			continue
		}
		typ := f.Type().String()
		if typ != "MetaTag" && !strings.HasSuffix(typ, ".MetaTag") {
			continue
		}
		tag := st.Tag(i)
		if strings.Contains(tag, `ecs:"`) && strings.Contains(tag, word) {
			return true
		}
	}
	return false
}

// storageType returns XStorage for a concrete entity. A base entity with
// subclasses has an interface _store (XStorageI) but still gets a concrete
// XStorage type and Make; look it up by name. A truly abstract entity has no
// XStorage and returns nil.
func storageType(pkg *types.Package, named *types.Named) *types.Named {
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Name() != "_store" {
			continue
		}
		if ptr, ok := f.Type().(*types.Pointer); ok {
			storage, _ := ptr.Elem().(*types.Named)
			return storage
		}
		// XStorageI: the storage type is <Name>Storage.
		tn, ok := pkg.Scope().Lookup(named.Obj().Name() + "Storage").(*types.TypeName)
		if !ok {
			return nil
		}
		storage, _ := tn.Type().(*types.Named)
		return storage
	}
	return nil
}

// flattenFields walks embedded entities and returns the effective field list
// plus the immediate base entity. An embedded field that is itself an entity
// is a base; its fields are inherited. Everything else (including an embedded
// component) is a field. The field's owner is kept so lifecycle generation can
// skip base fields when the base declares its own lifecycle method.
func flattenFields(named *types.Named, st *types.Struct) ([]*field, *types.Named, string) {
	var out []*field
	var base *types.Named
	baseField := ""
	index := map[string]int{}

	add := func(f *field) {
		if f.name == "MetaTag" || f.name == "Archetype" || f.name == "_store" || f.name == "" {
			return
		}
		if i, ok := index[f.name]; ok {
			out[i] = f
			return
		}
		index[f.name] = len(out)
		out = append(out, f)
	}

	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Embedded() {
			if b, ok := f.Type().(*types.Named); ok {
				if bst, ok := b.Underlying().(*types.Struct); ok && isEntityStruct(bst) {
					if base == nil {
						base = b
						baseField = f.Name()
					}
					baseFields, _, _ := flattenFields(b, bst)
					baseT := ecsTagHas(st.Tag(i), "transient") || isTransientType(b)
					for _, bf := range baseFields {
						if baseT {
							bf.viaTransient = true
						}
						add(bf)
					}
					continue
				}
			}
		}
		add(&field{name: f.Name(), typ: f.Type(), tag: st.Tag(i), owner: named})
	}
	return out, base, baseField
}

// isAbstractField reports a field tagged ecs:"abstract": the entity has no
// column for it and a subclass must override it (11.inheritance.md). The
// entity's passes leave it to the override; an override replaces the field,
// and its tag, in the subclass (flattenFields).
func isAbstractField(f *field) bool { return ecsTagHas(f.tag, "abstract") }

// isRef reports whether t is a generated entity ref: a struct with an ecs.Id
// field named Id. It intentionally does not depend on the type name.
func isRef(t types.Type) bool {
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Name() == "Id" && strings.HasSuffix(f.Type().String(), "ecs.Id") {
			return true
		}
	}
	return false
}

// component returns the named struct type of a component field. GONE entity
// components are pointers (*T); a value field of a named struct type (for
// example rect2.Float32) is a scalar, not a component.
func component(t types.Type) *types.Named {
	p, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return nil
	}
	named, ok := types.Unalias(p.Elem()).(*types.Named)
	if !ok {
		return nil
	}
	if _, ok := named.Underlying().(*types.Struct); !ok {
		return nil
	}
	if isRef(named) {
		return nil
	}
	return named
}

// hasMethod reports whether t (or *t) has the method.
func hasMethod(t types.Type, name string) bool {
	return methodOf(t, name) != nil
}

// hasOwnMethod reports a method declared on named itself, not promoted from
// an embedded base. Generated lifecycle methods must not be suppressed by a
// promoted base method: the subclass still has its own fields to handle.
func hasOwnMethod(named *types.Named, name string) bool {
	for i := 0; i < named.NumMethods(); i++ {
		if named.Method(i).Name() == name {
			return true
		}
	}
	return false
}

// method returns the method with the given name on t or *t.
func method(t types.Type, name string) *types.Func {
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
