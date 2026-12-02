// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"reflect"
	"strconv"
	"strings"

	"cmd/compile/internal/syntax"
)

// RuntimePath is the import path of the ECS runtime referenced by lowered
// declarations. The runtime now lives in GOROOT as the standard-library-style
// package ecs (see src/ecs), so no module dependency is needed.
const RuntimePath = "ecs"

// runtimePkgName is the package name of RuntimePath.
const runtimePkgName = "ecs"

// lower performs syntax-only lowering of GONE declarations.
//
// It rewrites `type X entity { ... }` (and query/world) into the plain
// struct shape that the existing ECS tooling understands:
//
//	type X struct {
//	    ecs.MetaTag `ecs:"archetype"`
//	    ecs.Archetype
//	    ...
//	}
//
// The runtime import is added to the file (or an existing alias is reused),
// and TypeDecl.Gone is cleared: from this point on the compiler and the
// backend see ordinary Go. The declaration kind stays in Spec.Kind.
//
// No type information is used, so lowering runs before types2. If the runtime
// import cannot be established, the declaration is left untouched and a
// diagnostic is reported; the following type check will point at the source.
func (p *Plan) lower(sink Sink) {
	hierarchy := EntityHierarchy(p.Specs)
	var types map[string]*syntax.TypeDecl // for bits field types, built once
	for _, spec := range p.Specs {
		if spec == nil {
			continue
		}
		if spec.File == nil || spec.Struct == nil {
			goneErrorf(sink, spec.Pos(), "GONE %s %q: expected a struct body", spec.Kind, spec.Name())
			continue
		}

		if spec.Kind == syntax.GoneBits {
			if types == nil {
				types = packageTypes(p.Files)
			}
			lowerBits(spec, types, sink)
			continue
		}

		if spec.Kind == syntax.GoneWorld {
			// Every listed entity becomes an exported field named after the
			// entity, so w.Mover.Make() and w.Mover.Enum() work. The generator
			// emits the MoverStorage type.
			checkWorldBody(spec, sink)
			spec.Decl.Type = lowerWorld(spec)
			spec.Decl.Gone = syntax.GoneNone
			continue
		}

		alias, ok := ensureRuntimeImport(spec.File, spec.Pos(), sink)
		if !ok {
			continue
		}

		info := hierarchy[spec]
		// A subclass gets its Id from the embedded base (D35).
		derived := info != nil && (info.Base != nil || info.ImportedBase)
		addRuntimeMarkers(spec.Struct, spec.Kind, alias, spec.Pos(), derived)
		if spec.Kind == syntax.GoneEntity {
			addEntityStore(spec, info.HasStorageInterface())
		}

		// Keep the kind in Spec; the compiler must see plain Go.
		spec.Decl.Gone = syntax.GoneNone
	}
}

// entityStoreField is the unexported back-pointer an entity needs so that
// e.Ref() can return a self-contained typed reference.
const entityStoreField = "_store"

// addEntityStore adds the back-pointer: *<Entity>Storage, or the
// <Entity>StorageI interface for a base or abstract entity (D35), whose
// value may come from the storage of a subclass.
func addEntityStore(spec *Spec, iface bool) {
	var typ syntax.Expr = syntax.NewPointerType(spec.Pos(), syntax.NewName(spec.Pos(), StorageTypeName(spec.Name())))
	if iface {
		typ = syntax.NewName(spec.Pos(), StorageInterfaceName(spec.Name()))
	}
	field := syntax.NewField(spec.Pos(), syntax.NewName(spec.Pos(), entityStoreField), typ)
	spec.Struct.FieldList = append(spec.Struct.FieldList, field)
	spec.Struct.TagList = append(spec.Struct.TagList, nil)
}

// StorageTypeName returns the generated storage type for an entity. A world
// field with the entity name has this type, so w.Mover.Make() is valid.
func StorageTypeName(entity string) string {
	return entity + "Storage"
}

// lowerWorld turns the entity list of a world body into storage fields:
//
//	type MainWorld struct {
//	    Mover MoverStorage
//	}
//
// Spec.WorldEntities keeps the original list for validation.
func lowerWorld(spec *Spec) *syntax.StructType {
	st := syntax.NewStructType(spec.Pos())
	seen := make(map[string]bool)
	for _, we := range spec.WorldEntities {
		field := we.Field
		if field == "" {
			field = we.Name
		}
		if seen[field] {
			continue
		}
		seen[field] = true

		var fieldType syntax.Expr
		if we.Pkg != "" {
			fieldType = syntax.NewSelectorExpr(spec.Pos(),
				syntax.NewName(spec.Pos(), we.Pkg),
				syntax.NewName(spec.Pos(), StorageTypeName(we.Name)))
		} else {
			fieldType = syntax.NewName(spec.Pos(), StorageTypeName(we.Name))
		}
		st.FieldList = append(st.FieldList,
			syntax.NewField(spec.Pos(), syntax.NewName(spec.Pos(), field), fieldType))
		st.TagList = append(st.TagList, nil)
	}
	return st
}

// checkWorldBody reports world entries that lowerWorld cannot turn into
// storage fields: anything but `E`, `pkg.E` or `Name E` / `Name pkg.E`, struct
// tags, and repeated field names. Such entries are not part of
// Spec.WorldEntities (or are dropped by lowerWorld), so without a diagnostic
// they would silently disappear from the world.
func checkWorldBody(spec *Spec, sink Sink) {
	st := spec.Struct
	seen := make(map[string]syntax.Pos)
	for i, f := range st.FieldList {
		if f == nil {
			continue
		}
		we, ok := makeWorldEntity(f)
		if !ok {
			what := "<missing type>"
			if f.Type != nil {
				what = syntax.String(f.Type)
			}
			goneErrorf(sink, f.Pos(), "GONE world %s: invalid entry %s: want an entity type name (E or pkg.E), optionally preceded by a field name", spec.Name(), what)
			continue
		}
		if i < len(st.TagList) && st.TagList[i] != nil {
			goneErrorf(sink, f.Pos(), "GONE world %s: entry %s: struct tags are not allowed in a world", spec.Name(), we.Field)
		}
		if prev, dup := seen[we.Field]; dup {
			goneErrorf(sink, f.Pos(), "GONE world %s: duplicate entry %s (previous entry at line %d)", spec.Name(), we.Field, prev.Line())
			continue
		}
		seen[we.Field] = f.Pos()
	}
}

// ensureRuntimeImport returns the alias generated declarations should use for
// the runtime package.
//
// M1 requires GONE files to import the runtime explicitly:
//
//	import "ecs"
//
// The go command builds the import graph from source imports, before the
// compiler runs lowering. An import added only by the compiler would therefore
// miss its export data and fail to build. Explicit imports keep the toolchain
// contract simple; automatic injection is a later go-command feature.
func ensureRuntimeImport(file *syntax.File, pos syntax.Pos, sink Sink) (string, bool) {
	for _, d := range file.DeclList {
		decl, ok := d.(*syntax.ImportDecl)
		if !ok || decl.Path == nil {
			continue
		}
		p, err := strconv.Unquote(decl.Path.Value)
		if err != nil || p != RuntimePath {
			continue
		}
		if decl.LocalPkgName == nil {
			return runtimePkgName, true
		}
		switch decl.LocalPkgName.Value {
		case ".", "_":
			goneErrorf(sink, pos, "GONE: %s is imported as %q; use a named import so generated code can refer to it", RuntimePath, decl.LocalPkgName.Value)
			return "", false
		default:
			return decl.LocalPkgName.Value, true
		}
	}

	goneErrorf(sink, pos, "GONE: this file must import the ECS runtime explicitly, for example: import ecs %q", RuntimePath)
	return "", false
}

// addRuntimeMarkers prepends the embedded fields the ECS tooling expects.
//
// Existing embedded marker fields are left alone, so a package can migrate
// from the annotated form to GONE syntax incrementally.
//
// A derived entity gets no Archetype: its Id is promoted from the base.
func addRuntimeMarkers(st *syntax.StructType, kind syntax.GoneKind, alias string, pos syntax.Pos, derived bool) {
	var fields []*syntax.Field
	var tags []*syntax.BasicLit

	if i := embeddedIndex(st, "MetaTag"); i < 0 {
		fields = append(fields, syntax.NewField(pos, nil, qualified(alias, "MetaTag", pos)))
		tags = append(tags, syntax.NewBasicLit(pos, syntax.StringLit, "`ecs:\""+runtimeTag(kind)+"\"`"))
	} else {
		mergeMetaTag(st, i, runtimeTag(kind), pos)
	}

	switch kind {
	case syntax.GoneEntity:
		if !derived && !hasEmbedded(st, "Archetype") {
			fields = append(fields, syntax.NewField(pos, nil, qualified(alias, "Archetype", pos)))
			tags = append(tags, nil)
		}
	case syntax.GoneQuery:
		if !hasEmbedded(st, "Query") {
			fields = append(fields, syntax.NewField(pos, nil, qualified(alias, "Query", pos)))
			tags = append(tags, nil)
		}
	}

	if len(fields) == 0 {
		return
	}

	// TagList is positionally aligned with FieldList; appending preserves the
	// relative alignment of the user's own tags.
	st.FieldList = append(fields, st.FieldList...)
	st.TagList = append(tags, st.TagList...)
}

// runtimeTag returns the value of the ecs tag that the annotation tooling
// uses for a given GONE kind. Entities are called "archetype" in the ECS.
func runtimeTag(kind syntax.GoneKind) string {
	if kind == syntax.GoneEntity {
		return "archetype"
	}
	return kind.Keyword()
}

func qualified(alias, name string, pos syntax.Pos) syntax.Expr {
	return syntax.NewSelectorExpr(pos, syntax.NewName(pos, alias), syntax.NewName(pos, name))
}

// hasEmbedded reports whether st already embeds a field whose type name is
// name, for example `ecs.MetaTag` or `MetaTag`.
func hasEmbedded(st *syntax.StructType, name string) bool {
	return embeddedIndex(st, name) >= 0
}

// embeddedIndex returns the index in st.FieldList of the embedded field
// whose type name is name, or -1.
func embeddedIndex(st *syntax.StructType, name string) int {
	for i, f := range st.FieldList {
		if f == nil || f.Name != nil {
			continue
		}
		switch t := f.Type.(type) {
		case *syntax.Name:
			if t.Value == name {
				return i
			}
		case *syntax.SelectorExpr:
			if t.Sel != nil && t.Sel.Value == name {
				return i
			}
		}
	}
	return -1
}

// mergeMetaTag makes the ecs tag of the user's own embedded MetaTag (field
// i of st) start with kind. A GONE declaration may write the MetaTag to
// pass options of the whole type, such as ecs:"rare" on an entity (D41);
// the tag then becomes ecs:"archetype, rare", so tools that read the kind
// from the first item (isEntityStruct) still see it. A tag that already
// starts with kind is left alone.
func mergeMetaTag(st *syntax.StructType, i int, kind string, pos syntax.Pos) {
	var lit *syntax.BasicLit
	if i < len(st.TagList) {
		lit = st.TagList[i]
	}
	var opts string
	if lit != nil {
		if raw, err := strconv.Unquote(lit.Value); err == nil {
			opts = reflect.StructTag(raw).Get("ecs")
		}
	}
	first, _, _ := strings.Cut(opts, ",")
	if strings.TrimSpace(first) == kind {
		return
	}
	value := kind
	if strings.TrimSpace(opts) != "" {
		value += ", " + strings.TrimSpace(opts)
	}
	for len(st.TagList) < len(st.FieldList) {
		st.TagList = append(st.TagList, nil)
	}
	st.TagList[i] = syntax.NewBasicLit(pos, syntax.StringLit, "`ecs:\""+value+"\"`")
}

// goneErrorf reports a diagnostic if a sink is available. Lowering is also
// used from tests, where diagnostics are often not interesting.
func goneErrorf(sink Sink, pos syntax.Pos, format string, args ...any) {
	if sink != nil {
		sink.Errorf(pos, format, args...)
	}
}
