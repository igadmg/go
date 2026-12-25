// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"gone.ext/internal/codegen"
)

// A world declares every entity that lives in it (D65). An owned ref with
// gog:"new" creates its entity in the world of the entity that holds the
// component, so a world that declares the holder must declare the created
// entity too. checkWorlds reports every world of the package that does not.
//
// A world is a struct with the generated EcsWorldId method; its entities are
// the X of its XStorage fields (event queues are not storages and are left
// out). The entities an entity creates are the gog:"new" refs of its
// components, nested and embedded components included, as ConstructPersistent
// and ConstructTransient create them. A created entity is checked as a
// declared entity in turn, so what it creates must be declared as well.

// checkWorlds returns an error that lists every entity a world of pkg creates
// without declaring it, or nil.
func checkWorlds(pkg *types.Package) error {
	scope := pkg.Scope()
	names := scope.Names()
	sort.Strings(names)
	var errs []string
	var pos token.Pos // of the first world with an error
	for _, name := range names {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || tn.IsAlias() {
			continue
		}
		world, ok := tn.Type().(*types.Named)
		if !ok || !hasMethod(world, "EcsWorldId") {
			continue
		}
		st, ok := world.Underlying().(*types.Struct)
		if !ok {
			continue
		}
		var declared []*types.Named
		has := map[string]bool{}
		for i := 0; i < st.NumFields(); i++ {
			if x := storageEntity(st.Field(i).Type()); x != nil {
				declared = append(declared, x)
				has[typeKey(x)] = true
			}
		}
		for _, x := range declared {
			for _, c := range createdEntities(x) {
				if !has[typeKey(c.entity)] {
					if len(errs) == 0 {
						pos = tn.Pos()
					}
					errs = append(errs, fmt.Sprintf("world %s: %s creates %s (%s gog:\"new\"); declare %s in %s (D65)",
						name, shortName(pkg, x), shortName(pkg, c.entity), c.via, shortName(pkg, c.entity), name))
				}
			}
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return codegen.Errorf(pos, "%s", strings.Join(errs, "\n"))
}

// storageEntity returns the entity X of an XStorage type, or nil.
func storageEntity(t types.Type) *types.Named {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return nil
	}
	name, ok := strings.CutSuffix(named.Obj().Name(), "Storage")
	if !ok || name == "" {
		return nil
	}
	tn, ok := named.Obj().Pkg().Scope().Lookup(name).(*types.TypeName)
	if !ok {
		return nil
	}
	x, ok := tn.Type().(*types.Named)
	if !ok || !isEntityType(x) {
		return nil
	}
	return x
}

// created is an entity that an entity's component creates, and the field
// that creates it (Component.Field).
type created struct {
	entity *types.Named
	via    string
}

// createdEntities returns the entities that constructing x creates in its
// world, in field order, each once.
func createdEntities(x *types.Named) []created {
	st, ok := x.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	var out []created
	seen := map[string]bool{}
	visited := map[*types.Named]bool{}
	var walk func(c *types.Named)
	walk = func(c *types.Named) {
		if visited[c] {
			return
		}
		visited[c] = true
		cst, ok := c.Underlying().(*types.Struct)
		if !ok {
			return
		}
		for _, f := range componentFields(cst, c) {
			if o, ok := ownedRefOf(f); ok {
				if !o.slice && o.spec.present && !seen[typeKey(o.entity)] {
					seen[typeKey(o.entity)] = true
					out = append(out, created{entity: o.entity, via: c.Obj().Name() + "." + f.name})
				}
				continue
			}
			if n := memberComponent(f); n != nil {
				walk(n)
			}
		}
	}
	fields, _, _ := flattenFields(x, st)
	for _, f := range fields {
		if isAbstractField(f) {
			continue
		}
		// The entity's own refs are not created: only its components create
		// entities (memberConsCalls).
		if c := memberComponent(f); c != nil {
			walk(c)
		}
	}
	return out
}

// typeKey names a named type by its package path.
func typeKey(n *types.Named) string {
	if n.Obj().Pkg() == nil {
		return n.Obj().Name()
	}
	return n.Obj().Pkg().Path() + "." + n.Obj().Name()
}

// shortName qualifies n by its package name unless it is in pkg.
func shortName(pkg *types.Package, n *types.Named) string {
	if p := n.Obj().Pkg(); p != nil && p != pkg && p.Path() != pkg.Path() {
		return p.Name() + "." + n.Obj().Name()
	}
	return n.Obj().Name()
}
