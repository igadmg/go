// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// ClearSaveRefs for refs that do not belong to the save (D55).
//
// A component that is not stored (no entity field with ecs:"save") may hold
// refs to saved entities. After Load those refs still name ids of the
// previous session; the game clears them before rebinding temporary state.
// The generator emits ClearSaveRefs on such a component, delegates from the
// entities that hold it, and puts the same method on their storages.
//
// The component clears its refs through its EcsRemapIds, with a function
// that returns InvalidId: every ref that EcsRemapIds reaches is cleared,
// in slices, arrays, maps, named and generic types too, and a map entry whose
// key is a ref is dropped (D64); behind a pointer it is not (D76).
//
// A component saved by any entity keeps its refs: Load replaced them with
// the saved values. A user-declared ClearSaveRefs wins. A component of
// another package is cleared if its package gave it the method.

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"cmd/compile/internal/gone"
)

const clearMethod = "ClearSaveRefs"

// generateClearSaveRefs emits the methods. holdsRefs reports a local
// component with EcsRemapIds.
func (p *pkgState) generateClearSaveRefs(holdsRefs func(name string) bool) []gone.Output {
	user, entities, ext := p.user, p.entities, p.ext

	// A component is stored if any entity field with it carries save.
	saved := make(map[string]bool)
	components := make(map[string]bool)
	for _, em := range entities {
		for _, f := range em.fields {
			if f.save {
				saved[f.key] = true
			}
			if !imported(f.key) {
				components[f.key] = true
			}
		}
	}
	for _, qm := range p.queries {
		for _, f := range qm.fields {
			if !imported(f.key) {
				components[f.key] = true
			}
		}
	}
	// A struct embedded by value in a component is a component too: its
	// refs are cleared through the embedding component.
	direct := maps.Clone(components)
	var markEmbedded func(key string)
	markEmbedded = func(key string) {
		for _, e := range p.comps.embedded(key) {
			if !imported(e.key) && !components[e.key] {
				components[e.key] = true
				markEmbedded(e.key)
			}
		}
	}
	for key := range direct {
		markEmbedded(key)
	}
	// A struct only embedded, never a component field itself, is saved
	// when a saved component embeds it: a ClearSaveRefs of its own would
	// be promoted into that component and clear the refs Load restored
	// (R35).
	var markSaved func(key string)
	markSaved = func(key string) {
		for _, e := range p.comps.embedded(key) {
			if direct[e.key] || saved[e.key] {
				continue
			}
			saved[e.key] = true
			markSaved(e.key)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(saved)) {
		markSaved(key)
	}

	// A component clears its refs when it is not saved and holds refs (it
	// has EcsRemapIds), or when the user declared ClearSaveRefs.
	clears := func(key string) bool {
		if user[key+".ClearSaveRefs"] {
			return true
		}
		if imported(key) {
			return !saved[key] && ext.hasMethod(key, clearMethod)
		}
		return components[key] && !saved[key] && holdsRefs(key)
	}

	// Component methods.
	var out fileSources
	keys := slices.Sorted(maps.Keys(components))
	for _, key := range keys {
		if !clears(key) || user[key+".ClearSaveRefs"] {
			continue
		}
		file := p.comps.file[key]
		alias, err := ensureImport(file, runtimePath, runtimeName)
		if err != nil {
			p.sink.Errorf(file.Pos(), "ecs: generated ClearSaveRefs: %v", err)
			continue
		}
		out.add(file, fmt.Sprintf("\nfunc (e *%s) ClearSaveRefs() {\n\te.%s(func(%s.Id) %s.Id { return %s.InvalidId })\n}\n", key, remapMethod, alias, alias, alias))
	}

	// A saved component that embeds, at any depth by value, a struct with
	// ClearSaveRefs (a component field elsewhere that is not saved, or a
	// user's method) would get that method promoted: it gets an empty one
	// of its own, since Load restored its refs (R35).
	var promotes func(key string, seen map[string]bool) bool
	promotes = func(key string, seen map[string]bool) bool {
		for _, e := range p.comps.embedded(key) {
			if seen[e.key] {
				continue
			}
			seen[e.key] = true
			// One of another package has the method whoever saves it here.
			if clears(e.key) || imported(e.key) && ext.hasMethod(e.key, clearMethod) || promotes(e.key, seen) {
				return true
			}
		}
		return false
	}
	for _, key := range keys {
		if !saved[key] || user[key+".ClearSaveRefs"] || !promotes(key, map[string]bool{key: true}) {
			continue
		}
		out.add(p.comps.file[key], fmt.Sprintf("\n// ClearSaveRefs does nothing: %s is saved, Load restored its refs.\nfunc (e *%s) ClearSaveRefs() {}\n", key, key))
	}

	// Entity and storage methods.
	bodies := make(map[*entityMeta]string)
	for _, em := range entities {
		var body strings.Builder
		for _, f := range em.fields {
			if !clears(f.key) || f.fill != nil {
				continue
			}
			acc := "e" + f.decls[0].prefix + "." + f.name
			fmt.Fprintf(&body, "\tif %s != nil {\n\t\t%s.ClearSaveRefs()\n\t}\n", acc, acc)
		}
		bodies[em] = body.String()
	}
	// inherits reports that em, which has nothing to clear, would get from
	// its base a generated method that clears the refs of a component em
	// saves (R74). A method the user declared on the base is inherited.
	inherits := func(em *entityMeta) bool {
		for _, a := range em.chain {
			if !a.meta.imported {
				if user[a.meta.name+"."+clearMethod] {
					return false
				}
				if bodies[a.meta] != "" && !a.meta.abstract {
					return true
				}
				continue
			}
			if !ext.hasMethod(a.meta.pkgPath+"."+a.meta.name, clearMethod) {
				continue
			}
			return slices.ContainsFunc(a.meta.fields, func(f entityField) bool { return ext.hasMethod(f.key, clearMethod) })
		}
		return false
	}
	for _, em := range entities {
		if em.spec == nil || em.spec.File == nil || em.abstract {
			continue
		}
		body, own := bodies[em], user[em.name+"."+clearMethod]
		if !own && body != "" {
			out.add(em.spec.File, fmt.Sprintf("\nfunc (e %s) ClearSaveRefs() {\n%s}\n", em.name, body))
		} else if !own && inherits(em) {
			out.add(em.spec.File, fmt.Sprintf("\n// ClearSaveRefs does nothing: Load restored the refs of %s.\nfunc (e %s) ClearSaveRefs() {}\n", em.name, em.name))
		}
		storage := gone.StorageTypeName(em.name)
		if (own || body != "") && !user[storage+"."+clearMethod] {
			out.add(em.spec.File, fmt.Sprintf("\nfunc (s *%s) ClearSaveRefs() {\n\tfor e := range s.Enum() {\n\t\te.ClearSaveRefs()\n\t}\n}\n", storage))
		}
	}

	return out.outputs("ClearSaveRefs", p.sink)
}
