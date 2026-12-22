// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"slices"
	"strings"

	"cmd/compile/internal/syntax"
)

// EntityInfo is the place of one entity in the inheritance graph of its
// package (D35, doc/11.inheritance.md).
type EntityInfo struct {
	// Base is the local entity embedded in this one, nil for a root. An
	// entity with an invalid base (imported, two bases, a cycle) has none;
	// the ECS generator reports those.
	Base *Spec
	// Subclasses are the local entities whose Base is this one.
	Subclasses []*Spec
	// Abstract reports an entity with an abstract field that no level of
	// the chain overrides. It cannot be created: it has no storage.
	Abstract bool
	// ImportedBase reports an embedded entity of another package: an
	// embedded qualified type other than a runtime marker. Lowering needs
	// it before types are known; the ECS generator checks it is an entity.
	ImportedBase bool
}

// HasStorageInterface reports whether the entity is reached through the
// generated <Entity>StorageI interface instead of *<Entity>Storage: an
// abstract entity has no storage, and a base entity's values and refs may
// belong to the storage of a subclass.
func (i *EntityInfo) HasStorageInterface() bool {
	return i != nil && (i.Abstract || len(i.Subclasses) > 0)
}

// StorageInterfaceName returns the generated storage interface of a base or
// abstract entity.
func StorageInterfaceName(entity string) string {
	return entity + "StorageI"
}

// EntityHierarchy computes the inheritance graph of the entities in specs.
// It works on syntax only and before or after lowering alike: a base is an
// embedded field whose type is the bare name of another entity of the
// package.
func EntityHierarchy(specs []*Spec) map[*Spec]*EntityInfo {
	byName := map[string]*Spec{}
	for _, s := range specs {
		if s != nil && s.Kind == syntax.GoneEntity && s.Struct != nil {
			byName[s.Name()] = s
		}
	}
	infos := make(map[*Spec]*EntityInfo, len(byName))
	for _, s := range byName {
		infos[s] = &EntityInfo{}
	}
	for _, s := range byName {
		var bases []*Spec
		for _, f := range s.Struct.FieldList {
			if f == nil || f.Name != nil {
				continue
			}
			if n, ok := f.Type.(*syntax.Name); ok && byName[n.Value] != nil {
				bases = append(bases, byName[n.Value])
			}
			if sel, ok := f.Type.(*syntax.SelectorExpr); ok && sel.Sel != nil && RuntimeMarker(s.File, sel) == "" {
				infos[s].ImportedBase = true
			}
		}
		if len(bases) == 1 {
			infos[s].Base = bases[0]
		}
	}
	// Drop bases that form a cycle.
	for s, info := range infos {
		seen := map[*Spec]bool{s: true}
		for b := info.Base; b != nil; b = infos[b].Base {
			if seen[b] {
				info.Base = nil
				break
			}
			seen[b] = true
		}
	}
	for s, info := range infos {
		if info.Base != nil {
			infos[info.Base].Subclasses = append(infos[info.Base].Subclasses, s)
		}
	}
	for s, info := range infos {
		info.Abstract = len(abstractFields(s, infos)) > 0
		slices.SortFunc(info.Subclasses, func(a, b *Spec) int { return strings.Compare(a.Name(), b.Name()) })
	}
	return infos
}

// abstractFields returns the names of the abstract fields of s that no
// level of its chain overrides.
func abstractFields(s *Spec, infos map[*Spec]*EntityInfo) map[string]bool {
	names := map[string]bool{}
	if b := infos[s].Base; b != nil {
		for n := range abstractFields(b, infos) {
			names[n] = true
		}
	}
	for i, f := range s.Struct.FieldList {
		if f == nil || f.Name == nil {
			continue
		}
		delete(names, f.Name.Value)
		if i < len(s.Struct.TagList) && HasECSFlag(s.Struct.TagList[i], "abstract") {
			names[f.Name.Value] = true
		}
	}
	return names
}

// RuntimeMarker returns which runtime marker the type t, embedded in a
// declaration of file, is: "MetaTag", "Archetype" or "Query", or "" for any
// other type, such as one of that name in another package (R100).
func RuntimeMarker(file *syntax.File, t syntax.Expr) string {
	switch t := syntax.Unparen(t).(type) {
	case *syntax.Name:
		// Package ecs itself, or a file that imports it as ".".
		if !IsRuntimeMarkerName(t.Value) || file == nil {
			return ""
		}
		dot := FileImport{Path: RuntimePath, Name: "."}
		if file.PkgName != nil && file.PkgName.Value == runtimePkgName || slices.ContainsFunc(ImportsOf(file), func(i FileImport) bool { i.Decl = nil; return i == dot }) {
			return t.Value
		}
	case *syntax.SelectorExpr:
		if pkg, ok := t.X.(*syntax.Name); ok && t.Sel != nil && IsRuntimeMarkerName(t.Sel.Value) {
			if path, ok := ImportsOf(file).PathOf(pkg.Value); ok && path == RuntimePath {
				return t.Sel.Value
			}
		}
	}
	return ""
}

// IsRuntimeMarkerName reports the embedded runtime markers that lowering
// adds (or a migrating package wrote itself): ecs.MetaTag, ecs.Archetype,
// ecs.Query.
func IsRuntimeMarkerName(name string) bool {
	return name == "MetaTag" || name == "Archetype" || name == "Query"
}

// HasECSFlag reports whether a field tag has flag in its ecs:"..." list.
func HasECSFlag(tag *syntax.BasicLit, flag string) bool {
	return ParseECSTagLit(tag).Has(flag)
}
