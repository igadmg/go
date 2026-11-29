// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"strconv"

	"cmd/compile/internal/syntax"
)

// RuntimePath is the import path of the ECS runtime referenced by lowered
// declarations.
//
// M1 deliberately hardcodes it. Moving the base types into GOROOT (src/gone)
// or making the path configurable is decision D7 in gone/doc/04.decisions.md.
const RuntimePath = "github.com/Mishka-Squat/goecs"

// runtimePkgName is the package name of RuntimePath.
const runtimePkgName = "ecs"

// lower performs syntax-only lowering of GONE declarations.
//
// It rewrites `type X entity { ... }` (and component/query) into the plain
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
	for _, spec := range p.Specs {
		if spec == nil {
			continue
		}
		if spec.File == nil || spec.Struct == nil {
			goneErrorf(sink, spec.Pos(), "GONE %s %q: expected a struct body", spec.Kind, spec.Name())
			continue
		}

		alias, ok := ensureRuntimeImport(spec.File, spec.Pos(), sink)
		if !ok {
			continue
		}

		addRuntimeMarkers(spec.Struct, spec.Kind, alias, spec.Pos())

		// Keep the kind in Spec; the compiler must see plain Go.
		spec.Decl.Gone = syntax.GoneNone
	}
}

// ensureRuntimeImport returns the alias generated declarations should use for
// the runtime package.
//
// M1 requires GONE files to import the runtime explicitly:
//
//	import ecs "github.com/Mishka-Squat/goecs"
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
func addRuntimeMarkers(st *syntax.StructType, kind syntax.GoneKind, alias string, pos syntax.Pos) {
	var fields []*syntax.Field
	var tags []*syntax.BasicLit

	if !hasEmbedded(st, "MetaTag") {
		fields = append(fields, syntax.NewField(pos, nil, qualified(alias, "MetaTag", pos)))
		tags = append(tags, syntax.NewBasicLit(pos, syntax.StringLit, "`ecs:\""+runtimeTag(kind)+"\"`"))
	}

	switch kind {
	case syntax.GoneEntity:
		if !hasEmbedded(st, "Archetype") {
			fields = append(fields, syntax.NewField(pos, nil, qualified(alias, "Archetype", pos)))
			tags = append(tags, nil)
		}
	case syntax.GoneQuery:
		if !hasEmbedded(st, "Query") {
			fields = append(fields, syntax.NewField(pos, nil, qualified(alias, "Query", pos)))
			tags = append(tags, nil)
		}
	case syntax.GoneSystem:
		if !hasEmbedded(st, "System") {
			fields = append(fields, syntax.NewField(pos, nil, qualified(alias, "System", pos)))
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
	for _, f := range st.FieldList {
		if f == nil || f.Name != nil {
			continue
		}
		switch t := f.Type.(type) {
		case *syntax.Name:
			if t.Value == name {
				return true
			}
		case *syntax.SelectorExpr:
			if t.Sel != nil && t.Sel.Value == name {
				return true
			}
		}
	}
	return false
}

// goneErrorf reports a diagnostic if a sink is available. Lowering is also
// used from tests, where diagnostics are often not interesting.
func goneErrorf(sink Sink, pos syntax.Pos, format string, args ...any) {
	if sink != nil {
		sink.Errorf(pos, format, args...)
	}
}
