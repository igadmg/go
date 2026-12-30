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
//	OnDispose()                // the components' Dispose, Before/AfterDispose; ref.Dispose calls it
//
// The transient passes are what ecs.Ref.Store/Restore call (transient.go):
// DisposeTransient(), ConstructTransient(rs), InitTransient(rs).
//
// A method the user declared wins: gog does not generate it.
package gen

import (
	"fmt"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strings"

	"gone.ext/internal/codegen"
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
	type work struct {
		pkg      *sdk.Package
		entities []*entity
		tp       *toolsPackage
	}
	works := make([]work, 0, len(ctx.Packages))
	explicit := map[string]*inputSpec{}
	sources := newInputSources(ctx)
	for _, pkg := range ctx.Packages {
		if pkg.Types == nil {
			return nil, fmt.Errorf("%s: no type information", pkg.PkgPath)
		}
		if err := checkWorlds(pkg.Types); err != nil {
			return nil, codegen.PackageError(pkg.PkgPath, pkg.Fset, err)
		}
		// A package without entities may still have components that entities
		// of other packages use (ui.LayoutComponent); generatePackage returns
		// nothing when there is nothing to generate.
		entities := collectEntities(pkg.Types)
		tp := &toolsPackage{
			Name:      pkg.Name,
			Types:     pkg.Types,
			TypesInfo: pkg.TypesInfo,
			Syntax:    pkg.Syntax,
		}
		inputs, err := collectInputs(tp, entities)
		if err != nil {
			return nil, codegen.PackageError(pkg.PkgPath, pkg.Fset, err)
		}
		for e, spec := range inputs {
			explicit[inputTypeKey(e.typ)] = spec
		}
		sources.add(pkg.PkgPath, pkg.Syntax)
		works = append(works, work{pkg: pkg, entities: entities, tp: tp})
	}

	memo := map[string]*inputSpec{}
	for _, w := range works {
		w.tp.fullInputs = map[*entity]*inputSpec{}
		for _, e := range w.entities {
			spec, err := resolveInputSpec(sources, e.typ, explicit, memo, map[string]bool{})
			if err != nil {
				return nil, codegen.PackageError(w.pkg.PkgPath, w.pkg.Fset, err)
			}
			if spec != nil {
				w.tp.fullInputs[e] = spec
			}
		}
	}

	var files []sdk.File
	for _, w := range works {
		src, err := generatePackage(w.tp, w.entities)
		if err != nil {
			return nil, codegen.PackageError(w.pkg.PkgPath, w.pkg.Fset, err)
		}
		if src == "" {
			continue
		}
		files = append(files, sdk.File{
			Package: w.pkg.PkgPath,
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
	fields    []*field
}

// typeVar returns the variable with the lowered type id of e, which GONE
// declares in the package of the entity, or "" without one.
func (e *entity) typeVar() string {
	name := "_" + e.name + "Type"
	if _, ok := e.pkg.Scope().Lookup(name).(*types.Var); !ok {
		return ""
	}
	return name
}

// field is one flattened field of an entity: the most derived declaration
// wins over a base entity's field with the same name.
type field struct {
	name  string
	typ   types.Type
	tag   string
	pos   token.Pos    // of the declaration: its file gives the names in tag
	owner *types.Named // entity that declared the field

	// viaTransient: inherited from a transient base entity, so transient in
	// this entity (transient.go).
	viaTransient bool

	// embedded: an embedded field of a component; a struct there is a
	// base component (memberComponent).
	embedded bool

	// reference: a field of a component that does not own what it holds
	// (ecs:"reference"): a plain field for every pass.
	reference bool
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
		if !ok || !codegen.IsEntity(st) {
			continue
		}
		e := &entity{pkg: pkg, name: name, typ: named}
		e.storage = codegen.StorageType(named)
		e.fields, e.base, e.baseField = flattenFields(named, st)
		out = append(out, e)
	}
	return out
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
		if f.name == "MetaTag" || f.name == "Archetype" || f.name == "" {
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
				if bst, ok := b.Underlying().(*types.Struct); ok && codegen.IsEntity(bst) {
					if base == nil {
						base = b
						baseField = f.Name()
					}
					baseFields, _, _ := flattenFields(b, bst)
					baseT := codegen.EcsTagHas(st.Tag(i), "transient") || isTransientType(b)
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
		add(&field{name: f.Name(), typ: f.Type(), tag: st.Tag(i), pos: f.Pos(), owner: named})
	}
	return out, base, baseField
}

// isAbstractField reports a field tagged ecs:"abstract": the entity has no
// column for it and a subclass must override it (11.inheritance.md). The
// entity's passes leave it to the override; an override replaces the field,
// and its tag, in the subclass (flattenFields).
func isAbstractField(f *field) bool { return codegen.EcsTagHas(f.tag, "abstract") }

// hasAbstractField reports an entity with an abstract field, own or inherited.
func hasAbstractField(named *types.Named) bool {
	fields, _, _ := flattenFields(named, named.Underlying().(*types.Struct))
	return slices.ContainsFunc(fields, isAbstractField)
}

// isRef reports a struct with an ecs.Id field named Id (ecs.Ref[T],
// ecs.Archetype): it holds an id, it is not a component.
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
	return ownMethod(named, name) != nil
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

// methodOf returns the method, own or promoted, with the given name on t or
// *t.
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
