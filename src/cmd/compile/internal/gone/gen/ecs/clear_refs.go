// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// ClearSaveRefs for refs that do not belong to the save (D38/D39).
//
// A component that is not stored (no entity field with ecs:"save") may hold
// refs to saved entities. After Load those refs still name ids of the
// previous session; the game clears them before rebinding temporary state.
// The generator emits ClearSaveRefs on such a component, delegates from the
// entities that hold it, and puts the same method on their storages.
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
	byName map[string]*entityMeta,
	ext *importedTypes,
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

	memo := make(map[string]bool)
	visiting := make(map[string]bool)
	var clears func(key string) bool
	clears = func(key string) bool {
		if v, ok := memo[key]; ok {
			return v
		}
		if visiting[key] {
			return false
		}
		if user[key+".ClearSaveRefs"] {
			memo[key] = true
			return true
		}
		if saved[key] {
			memo[key] = false
			return false
		}
		if !components[key] {
			memo[key] = false
			return false
		}
		td := structDecl[key]
		if td == nil {
			memo[key] = false
			return false
		}
		st, ok := td.Type.(*syntax.StructType)
		if !ok {
			memo[key] = false
			return false
		}
		visiting[key] = true
		defer delete(visiting, key)
		for _, f := range st.FieldList {
			if f == nil {
				continue
			}
			if f.Name == nil {
				name, ok := embeddedName(f.Type)
				if ok && structDecl[name] != nil && clears(name) {
					memo[key] = true
					return true
				}
				continue
			}
			if refField(f.Type, structFile[key], byName, ext) {
				memo[key] = true
				return true
			}
		}
		memo[key] = false
		return false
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
		if !clears(key) || user[key+".ClearSaveRefs"] || saved[key] {
			continue
		}
		td := structDecl[key]
		if td == nil {
			continue
		}
		st, ok := td.Type.(*syntax.StructType)
		if !ok {
			continue
		}
		var body strings.Builder
		clearRefsBody(&body, st, structFile[key], structDecl, structFile, byName, ext, "e", "", clears, sink)
		if body.Len() == 0 {
			continue
		}
		add(structFile[key], fmt.Sprintf("\nfunc (e *%s) ClearSaveRefs() {\n%s}\n", key, body.String()))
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

// refField reports a field whose type is ecs.Ref[T], []ecs.Ref[T], a typed
// ref, or a slice of one.
func refField(t syntax.Expr, file *syntax.File, byName map[string]*entityMeta, ext *importedTypes) bool {
	af := asField{expr: t, file: file, typ: syntax.String(t)}
	classifyAsField(&af, byName, ext)
	if af.ref || af.tref {
		return true
	}
	if st, ok := t.(*syntax.SliceType); ok {
		af = asField{expr: st.Elem, file: file, typ: syntax.String(st.Elem)}
		classifyAsField(&af, byName, ext)
		return af.ref || af.tref
	}
	return false
}

// clearRefsBody appends the statements that clear f's refs. base is the
// selector from the receiver to the current struct (e.g. ".Base").
func clearRefsBody(
	b *strings.Builder,
	st *syntax.StructType,
	file *syntax.File,
	structDecl map[string]*syntax.TypeDecl,
	structFile map[string]*syntax.File,
	byName map[string]*entityMeta,
	ext *importedTypes,
	recv, base string,
	clears func(string) bool,
	sink gone.Sink,
) {
	for _, f := range st.FieldList {
		if f == nil {
			continue
		}
		path := recv + base
		if f.Name == nil {
			name, ptr := "", false
			if n, ok := embeddedName(f.Type); ok {
				name = n
			} else if op, ok := f.Type.(*syntax.Operation); ok && op.Op == syntax.Mul && op.Y == nil {
				name, ptr = embeddedName(op.X)
			}
			if name == "" || structDecl[name] == nil || !clears(name) {
				continue
			}
			acc := path + "." + name
			if ptr {
				fmt.Fprintf(b, "\tif %s != nil {\n\t\t%s.ClearSaveRefs()\n\t}\n", acc, acc)
			} else {
				fmt.Fprintf(b, "\t%s.ClearSaveRefs()\n", acc)
			}
			continue
		}
		typ := f.Type
		slice, isSlice := typ.(*syntax.SliceType)
		elem := typ
		if isSlice {
			elem = slice.Elem
			if !refField(elem, file, byName, ext) {
				continue
			}
			fmt.Fprintf(b, "\t%s.%s = nil\n", path, f.Name.Value)
			continue
		}
		if !refField(elem, file, byName, ext) {
			continue
		}
		fmt.Fprintf(b, "\t%s.%s = %s{}\n", path, f.Name.Value, syntax.String(typ))
	}
}

// sortStrings keeps generated declarations deterministic.
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
