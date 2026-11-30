// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// Inheritance across packages (D35, doc/11.inheritance.md §4): a base
// entity of another package and the components embedded in imported
// components are read from the export data of their packages
// (gone.Imports). The base package does not know its subclasses in
// dependent packages, so a subclass reaches it only through exported
// names: its fields, <Base>StorageI and <Base>Ref. The unexported _store of
// the embedded base stays nil; the base ref then resolves the storage from
// the Id through the registry.

import (
	"reflect"
	"strconv"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// importedTypes resolves imported entities and component supers once per
// package compile.
type importedTypes struct {
	imports gone.Imports
	sink    gone.Sink
	supers  map[string][]superRef // shared with the local supers
	memo    map[string][]superRef
	metas   map[string]*entityMeta
}

func newImportedTypes(imports gone.Imports, sink gone.Sink) *importedTypes {
	return &importedTypes{
		imports: imports,
		sink:    sink,
		memo:    make(map[string][]superRef),
		metas:   make(map[string]*entityMeta),
	}
}

// splitKey splits an imported component or entity key "path.Name".
func splitKey(key string) (path, name string, ok bool) {
	i := strings.LastIndexByte(key, '.')
	if i <= 0 {
		return "", "", false
	}
	return key[:i], key[i+1:], true
}

// supersOf returns the components embedded by value, transitively, in the
// imported component key. An embedding through an unexported type name is
// not reachable from this package and is left out.
func (t *importedTypes) supersOf(key string) []superRef {
	return t.supersVisit(key, map[string]bool{})
}

func (t *importedTypes) supersVisit(key string, visiting map[string]bool) []superRef {
	if refs, ok := t.memo[key]; ok {
		return refs
	}
	if t.imports == nil || visiting[key] {
		return nil
	}
	path, name, ok := splitKey(key)
	if !ok {
		return nil
	}
	st, ok := t.imports.Struct(path, name)
	if !ok {
		t.memo[key] = nil
		return nil
	}
	visiting[key] = true
	defer delete(visiting, key)
	var refs []superRef
	for _, f := range st.Fields {
		if !f.Embedded || f.Pointer || f.TypeName == "" || !f.Exported {
			continue
		}
		sub := f.TypePath + "." + f.TypeName
		refs = append(refs, superRef{key: sub, path: "." + f.TypeName})
		for _, r := range t.supersVisit(sub, visiting) {
			refs = append(refs, superRef{key: r.key, path: "." + f.TypeName + r.path})
		}
	}
	t.memo[key] = refs
	return refs
}

// fill makes supers[key] known for an imported component key, so that
// superPath works for columns of imported components.
func (t *importedTypes) fill(key string) {
	if !strings.Contains(key, ".") {
		return
	}
	if _, ok := t.supers[key]; ok {
		return
	}
	t.supers[key] = t.supersOf(key)
}

// isEntityStruct reports a struct that GONE lowered from an entity: it
// embeds ecs.MetaTag with the archetype tag.
func isEntityStruct(st *gone.ImportedStruct) bool {
	for _, f := range st.Fields {
		if f.Embedded && f.TypePath == runtimePath && f.TypeName == "MetaTag" {
			kind, _, _ := strings.Cut(reflect.StructTag(f.Tag).Get("ecs"), ",")
			return strings.TrimSpace(kind) == "archetype"
		}
	}
	return false
}

// entity resolves the imported entity key for a subclass declared in file.
// It returns nil if key is not an entity; errors in what the subclass
// cannot reach (unexported fields, types of packages that file does not
// import) are reported at pos.
func (t *importedTypes) entity(key string, file *syntax.File, pos syntax.Pos) *entityMeta {
	if em, ok := t.metas[key]; ok {
		return em
	}
	t.metas[key] = nil // a cycle resolves to no base
	path, name, ok := splitKey(key)
	if !ok || t.imports == nil {
		return nil
	}
	st, ok := t.imports.Struct(path, name)
	if !ok || !isEntityStruct(st) {
		return nil
	}
	alias, ok := gone.ImportAlias(file, path, st.PkgName)
	if !ok {
		t.sink.Errorf(pos, "ecs: base entity %s: add import %q", key, path)
		return nil
	}
	em := &entityMeta{name: name, qual: alias + ".", pkgPath: path, imported: true, at: pos}
	var own ownEntity
	for _, f := range st.Fields {
		switch {
		case f.Embedded && f.TypePath == runtimePath && gone.IsRuntimeMarkerName(f.TypeName):
			continue
		case f.Embedded:
			if f.Pointer || f.TypeName == "" {
				continue
			}
			own.ext = t.entity(f.TypePath+"."+f.TypeName, file, pos)
			continue
		case f.Name == "_store":
			continue
		case !f.Exported:
			t.sink.Errorf(pos, "ecs: base entity %s has unexported field %s; a base entity of another package must export its fields (D35)", alias+"."+name, f.Name)
			continue
		case !f.Pointer || f.TypeName == "":
			t.sink.Errorf(pos, "ecs: base entity %s field %s: unsupported type (use *Struct or *pkg.Struct)", alias+"."+name, f.Name)
			continue
		}
		typeAlias, ok := gone.ImportAlias(file, f.TypePath, f.TypePkgName)
		if !ok {
			t.sink.Errorf(pos, "ecs: base entity %s field %s: add import %q", alias+"."+name, f.Name, f.TypePath)
			continue
		}
		fkey := f.TypePath + "." + f.TypeName
		t.fill(fkey)
		own.fields = append(own.fields, entityField{
			name:      f.Name,
			expr:      typeAlias + "." + f.TypeName,
			key:       fkey,
			pointer:   true,
			component: true,
			flags:     parseFieldFlags(strconv.Quote(f.Tag)),
		})
	}
	flattenEntity(em, own, own.ext, t.supers, t.sink)
	em.abstract = hasAbstractField(em)
	t.metas[key] = em
	return em
}

// hasAbstractField reports an abstract field that no level of em's chain
// overrides.
func hasAbstractField(em *entityMeta) bool {
	for _, f := range em.fields {
		if f.abstract {
			return true
		}
	}
	return false
}
