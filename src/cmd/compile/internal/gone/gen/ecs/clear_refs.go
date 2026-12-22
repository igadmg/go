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
// in arrays, maps, pointers, named and generic types too, and a map entry
// whose key is a ref is dropped (D64).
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
	"cmd/compile/internal/syntax"
)

const clearMethod = "ClearSaveRefs"

func (*Generator) generateClearSaveRefs(
	ctx *gone.Context,
	entities []*entityMeta,
	queries []*queryMeta,
	ext *importedTypes,
	structDecl map[string]*syntax.TypeDecl,
	structFile map[string]*syntax.File,
	holdsRefs func(name string) bool,
	sink gone.Sink,
) []gone.Output {
	user := userMethods(ctx.Files)

	// A component is stored if any entity field with it carries save.
	saved := make(map[string]bool)
	components := make(map[string]bool)
	for _, em := range entities {
		for _, f := range em.fields {
			if !f.component {
				continue
			}
			if f.save {
				saved[f.key] = true
			}
			if !strings.Contains(f.key, ".") {
				components[f.key] = true
			}
		}
	}
	for _, qm := range queries {
		for _, f := range qm.fields {
			if !strings.Contains(f.key, ".") {
				components[f.key] = true
			}
		}
	}
	// A struct embedded by value in a component is a component too: its
	// refs are cleared through the embedding component. embeds records
	// which structs a component embeds by value.
	direct := make(map[string]bool, len(components))
	for key := range components {
		direct[key] = true
	}
	embeds := make(map[string][]string)
	var markEmbedded func(key string)
	markEmbedded = func(key string) {
		td := structDecl[key]
		if td == nil {
			return
		}
		st, ok := td.Type.(*syntax.StructType)
		if !ok {
			return
		}
		for _, f := range st.FieldList {
			if f == nil || f.Name != nil {
				continue
			}
			name, ok := embeddedName(f.Type)
			if !ok || structDecl[name] == nil {
				continue
			}
			embeds[key] = append(embeds[key], name)
			if components[name] {
				continue
			}
			components[name] = true
			markEmbedded(name)
		}
	}
	componentKeys := slices.Sorted(maps.Keys(components))
	for _, key := range componentKeys {
		markEmbedded(key)
	}
	// A struct only embedded, never a component field itself, is saved
	// when a saved component embeds it: a ClearSaveRefs of its own would
	// be promoted into that component and clear the refs Load restored
	// (R35).
	var markSaved func(key string)
	markSaved = func(key string) {
		for _, name := range embeds[key] {
			if direct[name] || saved[name] {
				continue
			}
			saved[name] = true
			markSaved(name)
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
		if strings.Contains(key, ".") {
			return !saved[key] && ext.hasMethod(key, clearMethod)
		}
		return components[key] && !saved[key] && holdsRefs(key)
	}

	// Component methods.
	outByFile := make(map[*syntax.File]*strings.Builder)
	var files []*syntax.File
	add := func(file *syntax.File, src string) {
		if file == nil || src == "" {
			return
		}
		b := outByFile[file]
		if b == nil {
			b = new(strings.Builder)
			fmt.Fprintf(b, "package %s\n\n", file.PkgName.Value)
			outByFile[file] = b
			files = append(files, file)
		}
		b.WriteString(src)
	}

	var keys []string
	for key := range components {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		if !clears(key) || user[key+".ClearSaveRefs"] {
			continue
		}
		file := structFile[key]
		if file == nil {
			continue
		}
		alias, err := ensureImport(file, runtimePath, runtimeName)
		if err != nil {
			sink.Errorf(file.Pos(), "ecs: generated ClearSaveRefs: %v", err)
			continue
		}
		add(file, fmt.Sprintf("\nfunc (e *%s) ClearSaveRefs() {\n\te.%s(func(%s.Id) %s.Id { return %s.InvalidId })\n}\n", key, remapMethod, alias, alias, alias))
	}

	// A saved component that embeds, at any depth by value, a struct with
	// ClearSaveRefs (a component field elsewhere that is not saved, or a
	// user's method) would get that method promoted: it gets an empty one
	// of its own, since Load restored its refs (R35).
	var promotes func(key string, seen map[string]bool) bool
	promotes = func(key string, seen map[string]bool) bool {
		for _, name := range embeds[key] {
			if seen[name] {
				continue
			}
			seen[name] = true
			if clears(name) || promotes(name, seen) {
				return true
			}
		}
		return false
	}
	for _, key := range keys {
		if !saved[key] || user[key+".ClearSaveRefs"] || !promotes(key, map[string]bool{key: true}) {
			continue
		}
		add(structFile[key], fmt.Sprintf("\n// ClearSaveRefs does nothing: %s is saved, Load restored its refs.\nfunc (e *%s) ClearSaveRefs() {}\n", key, key))
	}

	// Entity and storage methods.
	bodies := make(map[*entityMeta]string)
	for _, em := range entities {
		var body strings.Builder
		for _, f := range em.fields {
			if !f.component || !clears(f.key) {
				continue
			}
			prefix := ""
			if len(f.decls) > 0 {
				prefix = f.decls[0].prefix
			}
			acc := "e" + prefix + "." + f.name
			if f.pointer {
				fmt.Fprintf(&body, "\tif %s != nil {\n\t\t%s.ClearSaveRefs()\n\t}\n", acc, acc)
			} else {
				fmt.Fprintf(&body, "\t%s.ClearSaveRefs()\n", acc)
			}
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
			add(em.spec.File, fmt.Sprintf("\nfunc (e %s) ClearSaveRefs() {\n%s}\n", em.name, body))
		} else if !own && inherits(em) {
			add(em.spec.File, fmt.Sprintf("\n// ClearSaveRefs does nothing: Load restored the refs of %s.\nfunc (e %s) ClearSaveRefs() {}\n", em.name, em.name))
		}
		storage := gone.StorageTypeName(em.name)
		if (own || body != "") && !user[storage+"."+clearMethod] {
			add(em.spec.File, fmt.Sprintf("\nfunc (s *%s) ClearSaveRefs() {\n\tfor e := range s.Enum() {\n\t\te.ClearSaveRefs()\n\t}\n}\n", storage))
		}
	}

	var outputs []gone.Output
	for _, f := range files {
		decls, err := gone.ParseGenerated(outByFile[f].String())
		if err != nil {
			sink.Errorf(f.Pos(), "ecs: generated ClearSaveRefs: %v", err)
			continue
		}
		outputs = append(outputs, gone.Output{File: f, Decls: decls})
	}
	return outputs
}
