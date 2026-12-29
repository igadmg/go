// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// Inheritance across packages (D35, doc/11.inheritance.md §4): a base
// entity of another package and the components embedded in imported
// components are read from the export data of their packages
// (gone.Imports). The base package does not know its subclasses in
// dependent packages, so a subclass reaches it only through exported
// names: its fields and <Base>StorageI. An ecs.Ref of the base resolves the
// storage from the Id through the registry.

import (
	"strconv"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// importedTypes describes types of other packages; it resolves an imported
// entity once per package compile.
type importedTypes struct {
	imports gone.Imports
	sink    gone.Sink
	comps   *components // the components of the package, which embed these
	metas   map[string]*entityMeta
}

func newImportedTypes(imports gone.Imports, sink gone.Sink) *importedTypes {
	return &importedTypes{
		imports: imports,
		sink:    sink,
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

// structOf returns the imported struct type key ("path.Name").
func (t *importedTypes) structOf(key string) (*gone.ImportedStruct, bool) {
	path, name, ok := splitKey(key)
	if !ok || t.imports == nil {
		return nil, false
	}
	return t.imports.Struct(path, name)
}

// hasMethod reports whether the imported struct type key declares the
// method.
func (t *importedTypes) hasMethod(key, method string) bool {
	st, ok := t.structOf(key)
	return ok && st.HasMethod(method)
}

// isEntityStruct reports a struct that GONE lowered from an entity: it
// embeds ecs.MetaTag with the archetype tag.
func isEntityStruct(st *gone.ImportedStruct) bool {
	for _, f := range st.Fields {
		if f.Embedded && f.TypePath == runtimePath && f.TypeName == "MetaTag" {
			return gone.ParseECSTag(f.Tag).Kind() == "archetype"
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
	st, ok := t.structOf(key)
	if !ok || !isEntityStruct(st) {
		return nil
	}
	path, name, _ := splitKey(key)
	full := st.PkgName + "." + name // for errors
	em := &entityMeta{name: name, pkgPath: path, imported: true, at: pos}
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
		case !f.Exported:
			t.sink.Errorf(pos, "ecs: base entity %s has unexported field %s; a base entity of another package must export its fields (D35)", full, f.Name)
			continue
		case !f.Pointer && f.TypeName != "":
			t.sink.Errorf(pos, "ecs: base entity %s has the computed field %s; an entity of another package cannot inherit it (D131)", full, f.Name)
			continue
		case !f.Pointer || f.TypeName == "":
			t.sink.Errorf(pos, "ecs: base entity %s field %s: unsupported type (use *Struct or *pkg.Struct)", full, f.Name)
			continue
		}
		own.fields = append(own.fields, entityField{
			name:  f.Name,
			expr:  f.TypePkgName + "." + f.TypeName,
			key:   f.TypePath + "." + f.TypeName,
			pkg:   f.TypePath,
			flags: parseFieldFlags(strconv.Quote(f.Tag)),
			noAs:  accessorsOff(strconv.Quote(f.Tag)),
		})
	}
	flattenEntity(em, own, own.ext, t.comps, t.sink)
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
