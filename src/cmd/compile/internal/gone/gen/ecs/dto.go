// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// What a save writes (D39), as in gogen-ecs:
//
//   - a component field of an entity tagged ecs:"save" makes the component
//     saved; the other components of the entity are not written and are
//     zero after a load;
//   - a saved component is written as its DTO: the fields tagged ecs:"dto",
//     in a generated <Component>Dto struct.
//
//	type Position struct {
//		X, Y  int     `ecs:"dto"`
//		Cache []int   // not saved
//	}
//	type Mover entity { Pos *Position `ecs:"save"` }
//
//	type PositionDto struct {
//		X int
//		Y int
//	}
//	func (c *Position) Dto() PositionDto      { return PositionDto{X: c.X, Y: c.Y} }
//	func (c *Position) FromDto(d PositionDto) { c.X = d.X; c.Y = d.Y }
//
// A component that embeds a component with a DTO by value (D35), under its
// name or through an alias, carries it as a nested field named after the
// embedded type. The field of an unexported type is exported (base is Base
// in the DTO): the save codec leaves unexported fields out (R43). An
// embedded type tagged ecs:"dto" that has no DTO is a field like any other
// (R44). ecs.Id values inside a DTO (ecs.Ref[T]) are packed and re-mapped
// like any saved id.

import (
	"fmt"
	"go/token"
	"slices"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// dtoField is one field of a generated DTO.
type dtoField struct {
	name   string      // field name in the component
	dto    string      // field name in the DTO
	typ    string      // DTO field type expression
	nested bool        // an embedded component: converted with Dto/FromDto
	expr   syntax.Expr // the DTO field type, for the generated EcsRemapIds (D62)
}

// localDtos returns the DTO fields of every local struct that has a DTO:
// one with ecs:"dto" fields or with an embedded component that has a DTO.
// An embedded imported component counts when its package declares the
// generated <Name>Dto type.
func localDtos(files []*syntax.File, structDecl map[string]*syntax.TypeDecl, structFile map[string]*syntax.File, ext *importedTypes, sink gone.Sink) map[string][]dtoField {
	aliases := localAliases(files, structDecl)
	out := make(map[string][]dtoField)
	done := make(map[string]bool)
	var visit func(name string, visiting map[string]bool) []dtoField
	visit = func(name string, visiting map[string]bool) []dtoField {
		if done[name] || visiting[name] {
			return out[name]
		}
		td := structDecl[name]
		st, _ := td.Type.(*syntax.StructType)
		if st == nil {
			return nil
		}
		visiting[name] = true
		defer delete(visiting, name)
		var fields []dtoField
		// add appends f unless its name in the DTO is taken: only the
		// exported name of an embedded unexported type can clash (R43).
		add := func(pos syntax.Pos, f dtoField) {
			for _, g := range fields {
				if g.dto == f.dto {
					sink.Errorf(pos, "ecs: component %s: fields %s and %s are both %s in the DTO; rename one of them (D39)", name, g.name, f.name, f.dto)
					return
				}
			}
			fields = append(fields, f)
		}
		for i, f := range st.FieldList {
			if f == nil {
				continue
			}
			flags := fieldFlagsAt(st, i)
			if f.Name == nil {
				embedded := embeddedFieldName(f.Type)
				dto := embedded
				if !token.IsExported(dto) {
					dto = upperCamel(dto)
				}
				// Embedded by value: nested when it has a DTO.
				var nested syntax.Expr
				if local, key := embeddedComponent(f.Type, structFile[name], structDecl, aliases, ext); local != "" {
					if len(visit(local, visiting)) > 0 {
						nested = syntax.NewName(f.Pos(), local+"Dto")
					}
				} else if ext.hasDto(key) {
					path, typ, _ := splitKey(key)
					if !token.IsExported(typ) {
						sink.Errorf(f.Pos(), "ecs: component %s embeds %s, an alias of the unexported %s, whose DTO cannot be named here; export the type (D39)", name, embedded, key)
						continue
					}
					pkg := importQualifier(f.Type, structFile[name], path)
					nested = syntax.NewSelectorExpr(f.Pos(), syntax.NewName(f.Pos(), pkg), syntax.NewName(f.Pos(), typ+"Dto"))
				}
				if nested == nil && flags&flagDto == 0 {
					continue
				}
				if flags&flagDto != 0 && flags&flagTransient != 0 {
					sink.Errorf(f.Pos(), "ecs: component %s field %s is both ecs:\"dto\" and ecs:\"transient\"; a transient field is never saved", name, embedded)
					continue
				}
				if !token.IsExported(dto) {
					sink.Errorf(f.Pos(), "ecs: component %s embeds %s, which has no exported form of its name; a save cannot write it (D39)", name, embedded)
					continue
				}
				if nested != nil {
					add(f.Pos(), dtoField{name: embedded, dto: dto, typ: syntax.String(nested), nested: true, expr: nested})
				} else {
					add(f.Pos(), dtoField{name: embedded, dto: dto, typ: syntax.String(f.Type), expr: f.Type})
				}
				continue
			}
			if flags&flagDto == 0 {
				continue
			}
			if flags&flagTransient != 0 {
				sink.Errorf(f.Pos(), "ecs: component %s field %s is both ecs:\"dto\" and ecs:\"transient\"; a transient field is never saved", name, f.Name.Value)
				continue
			}
			if !token.IsExported(f.Name.Value) {
				sink.Errorf(f.Pos(), "ecs: component %s field %s is ecs:\"dto\" but unexported; a save cannot write it (D39)", name, f.Name.Value)
				continue
			}
			add(f.Pos(), dtoField{name: f.Name.Value, dto: f.Name.Value, typ: syntax.String(f.Type), expr: f.Type})
		}
		if len(fields) > 0 && td.TParamList != nil {
			sink.Errorf(td.Pos(), "ecs: generic component %s cannot have a DTO (D39)", name)
			fields = nil
		}
		if len(fields) > 0 && td.Alias {
			sink.Errorf(td.Pos(), "ecs: component %s is an alias of a struct type and cannot have a DTO: declare it as a type, without = (D39)", name)
			fields = nil
		}
		done[name] = true
		out[name] = fields
		return fields
	}
	names := make([]string, 0, len(structDecl))
	for name := range structDecl {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		visit(name, map[string]bool{})
	}
	for name, fields := range out {
		if len(fields) == 0 {
			delete(out, name)
		}
	}
	return out
}

// importQualifier returns the name of package path in file for the DTO of the
// embedded type t: the one t itself uses, or else that of an import of path,
// added when an alias of another file or package led to it. It is the plain
// name, not a CodeAlias marker: EcsRemapIds of the DTO looks the type up by
// it.
func importQualifier(t syntax.Expr, file *syntax.File, path string) string {
	if sel, ok := unparen(t).(*syntax.SelectorExpr); ok {
		if pkg, ok := sel.X.(*syntax.Name); ok {
			if p, ok := gone.ImportsOf(file).PathOf(pkg.Value); ok && p == path {
				return pkg.Value
			}
		}
	}
	if pkg, ok := gone.ImportAlias(file, path, ""); ok {
		return pkg
	}
	return addImport(file, path, "")
}

// localAliases returns the aliases of files that name another type. An alias
// of a struct type is in structDecl.
func localAliases(files []*syntax.File, structDecl map[string]*syntax.TypeDecl) map[string]localAlias {
	out := make(map[string]localAlias)
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			if td, ok := d.(*syntax.TypeDecl); ok && td.Name != nil && td.Alias && len(td.TParamList) == 0 && structDecl[td.Name.Value] == nil {
				out[td.Name.Value] = localAlias{td.Type, f}
			}
		}
	}
	return out
}

// localAlias is the type an alias of the package stands for, in its file.
type localAlias struct {
	typ  syntax.Expr
	file *syntax.File
}

// embeddedComponent resolves the type t, embedded in a struct of file,
// through aliases of this and other packages: to the local struct type it
// names, or to the key ("path.Name") of an imported type.
func embeddedComponent(t syntax.Expr, file *syntax.File, structDecl map[string]*syntax.TypeDecl, aliases map[string]localAlias, ext *importedTypes) (local, key string) {
	for range 16 { // Go has no alias cycles; broken code may
		switch x := unparen(t).(type) {
		case *syntax.Name:
			if structDecl[x.Value] != nil {
				return x.Value, ""
			}
			a, ok := aliases[x.Value]
			if !ok {
				return "", ""
			}
			t, file = a.typ, a.file
		case *syntax.SelectorExpr:
			pkg, ok := x.X.(*syntax.Name)
			if !ok || x.Sel == nil {
				return "", ""
			}
			key := importKey(file, pkg.Value, x.Sel.Value)
			a, err := ext.aliasOf(key)
			if err != nil || a == nil {
				return "", key
			}
			t, file = a.typ, a.file
		default:
			return "", ""
		}
	}
	return "", ""
}

// hasDto reports whether the imported component key ("path.Name") has a
// generated DTO: its package declares the struct type NameDto.
func (t *importedTypes) hasDto(key string) bool {
	if t.imports == nil {
		return false
	}
	path, name, ok := splitKey(key)
	if !ok {
		return false
	}
	_, ok = t.imports.Struct(path, name+"Dto")
	return ok
}

// renderDto declares the DTO of the local component name and its Dto and
// FromDto methods.
func renderDto(pkg string, td *syntax.TypeDecl, name string, fields []dtoField, jsonAlias, fmtAlias string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	gone.Line(&b, td.Pos())
	fmt.Fprintf(&b, "type %sDto struct {\n", name)
	for _, f := range fields {
		fmt.Fprintf(&b, "\t%s %s\n", f.dto, f.typ)
	}
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "func (c *%s) Dto() %sDto {\n\treturn %sDto{\n", name, name, name)
	for _, f := range fields {
		if f.nested {
			fmt.Fprintf(&b, "\t\t%s: c.%s.Dto(),\n", f.dto, f.name)
		} else {
			fmt.Fprintf(&b, "\t\t%s: c.%s,\n", f.dto, f.name)
		}
	}
	b.WriteString("\t}\n}\n\n")

	fmt.Fprintf(&b, "func (c *%s) FromDto(d %sDto) {\n", name, name)
	for _, f := range fields {
		if f.nested {
			fmt.Fprintf(&b, "\tc.%s.FromDto(d.%s)\n", f.name, f.dto)
		} else {
			fmt.Fprintf(&b, "\tc.%s = d.%s\n", f.name, f.dto)
		}
	}
	b.WriteString("}\n")

	// The DTO is also the external debug/json view of the saved data (D58):
	// Debug prints the Go value, JSON uses the exported DTO fields.
	// A field of that name takes the place of the method (R70).
	has := func(field string) bool {
		return slices.ContainsFunc(fields, func(f dtoField) bool { return f.dto == field })
	}
	if jsonAlias != "" && !has("JSON") {
		fmt.Fprintf(&b, "\nfunc (d %sDto) JSON() ([]byte, error) {\n\treturn %s.Marshal(d)\n}\n", name, jsonAlias)
	}
	if fmtAlias != "" && !has("Debug") {
		fmt.Fprintf(&b, "\nfunc (d %sDto) Debug() string {\n\treturn %s.Sprintf(\"%%+v\", d)\n}\n", name, fmtAlias)
	}
	return b.String()
}

// generateDtos emits the DTO of every local component that has one, in the
// file that declares the component, so the DTO's field types need no import
// the file does not already have.
func generateDtos(dtos map[string][]dtoField, structDecl map[string]*syntax.TypeDecl, structFile map[string]*syntax.File) ([]gone.Output, error) {
	names := make([]string, 0, len(dtos))
	for name := range dtos {
		names = append(names, name)
	}
	slices.Sort(names)
	var outputs []gone.Output
	for _, name := range names {
		file := structFile[name]
		pkg := "p"
		if file != nil && file.PkgName != nil {
			pkg = file.PkgName.Value
		}
		jsonAlias, fmtAlias := "", ""
		if file != nil {
			var err error
			if jsonAlias, err = ensureImport(file, "encoding/json", "json"); err != nil {
				return nil, fmt.Errorf("ecs: DTO of %s: %v", name, err)
			}
			if fmtAlias, err = ensureImport(file, "fmt", "fmt"); err != nil {
				return nil, fmt.Errorf("ecs: DTO of %s: %v", name, err)
			}
		}
		decls, err := gone.ParseGenerated(renderDto(pkg, structDecl[name], name, dtos[name], jsonAlias, fmtAlias))
		if err != nil {
			return nil, fmt.Errorf("ecs: generated DTO of %s: %w", name, err)
		}
		outputs = append(outputs, gone.Output{File: file, Decls: decls})
	}
	return outputs, nil
}

// resolveSaved sets the DTO type of every saved column of em. A saved
// component without a DTO is an error: it would be saved empty.
func resolveSaved(em *entityMeta, dtos map[string][]dtoField, ext *importedTypes, sink gone.Sink) {
	for i := range em.components {
		c := &em.components[i]
		if !c.save {
			continue
		}
		var key string
		for _, f := range em.fields {
			if f.storage == c.field {
				key = f.key
				break
			}
		}
		ok := false
		if strings.Contains(key, ".") {
			ok = ext.hasDto(key)
		} else {
			ok = len(dtos[key]) > 0
		}
		if !ok {
			hint := ""
			if path, _, imported := splitKey(key); imported {
				hint = fmt.Sprintf("; DTOs of package %s are generated if one of its .gone files has such a tag and imports %q", path, runtimePath)
			}
			sink.Errorf(em.pos(), "ecs: entity %s saves component %s (ecs:\"save\"), but it has no DTO: tag the fields to save ecs:\"dto\" (D39)%s", em.name, c.expr, hint)
			c.save = false
			continue
		}
		c.dto = c.expr + "Dto"
		// The DTO belongs to the type itself, not to an alias of it.
		if path, name, imported := splitKey(key); imported {
			if lastTypeName(c.expr) != name || importKey(em.spec.File, strings.TrimSuffix(c.expr, "."+name), name) != key {
				c.dto = importQualifier(nil, em.spec.File, path) + "." + name + "Dto"
			}
		} else {
			c.dto = key + "Dto"
		}
	}
}
