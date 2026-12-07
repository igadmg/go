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
// the saved values. A user-declared ClearSaveRefs wins.

import (
	"fmt"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

func (*Generator) generateClearSaveRefs(
	ctx *gone.Context,
	entities []*entityMeta,
	queries []*queryMeta,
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
			if !f.component || strings.Contains(f.key, ".") {
				continue
			}
			components[f.key] = true
			if f.save {
				saved[f.key] = true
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
	// refs are cleared through the embedding component.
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
			if !ok || structDecl[name] == nil || components[name] {
				continue
			}
			components[name] = true
			markEmbedded(name)
		}
	}
	var componentKeys []string
	for key := range components {
		componentKeys = append(componentKeys, key)
	}
	for _, key := range componentKeys {
		markEmbedded(key)
	}

	// A component clears its refs when it is not saved and holds refs (it
	// has EcsRemapIds), or when the user declared ClearSaveRefs.
	clears := func(key string) bool {
		if user[key+".ClearSaveRefs"] {
			return true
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
	sortStrings(keys)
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

	// Entity and storage methods.
	for _, em := range entities {
		if em.spec == nil || em.spec.File == nil || em.abstract {
			continue
		}
		var body strings.Builder
		for _, f := range em.fields {
			if !f.component || strings.Contains(f.key, ".") || !clears(f.key) {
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
		if body.Len() == 0 || user[em.name+".ClearSaveRefs"] {
			continue
		}
		src := fmt.Sprintf("\nfunc (e %s) ClearSaveRefs() {\n%s}\n", em.name, body.String())
		src += fmt.Sprintf("\nfunc (s *%s) ClearSaveRefs() {\n\tfor e := range s.Enum() {\n\t\te.ClearSaveRefs()\n\t}\n}\n", gone.StorageTypeName(em.name))
		add(em.spec.File, src)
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

// sortStrings keeps generated declarations deterministic.
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
