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
// like any saved id. A DTO may be written by hand too: see handdto.go.

import (
	"fmt"
	"go/token"
	"maps"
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
// <Name>Dto type. The components of hand have their DTO already.
func localDtos(comps *components, hand map[string]*handDto, sink gone.Sink) map[string][]dtoField {
	out := make(map[string][]dtoField)
	done := make(map[string]bool)
	var visit func(name string, visiting map[string]bool) []dtoField
	visit = func(name string, visiting map[string]bool) []dtoField {
		if done[name] || visiting[name] || hand[name] != nil {
			return out[name]
		}
		td := comps.decl[name]
		st := td.Type.(*syntax.StructType)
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
				if key := comps.key(f.Type, comps.file[name]); key != "" && !imported(key) {
					if hand[key] != nil || len(visit(key, visiting)) > 0 {
						nested = syntax.NewName(f.Pos(), key+"Dto")
					}
				} else if comps.ext.hasDto(key) {
					path, typ, _ := splitKey(key)
					if !token.IsExported(typ) {
						sink.Errorf(f.Pos(), "ecs: component %s embeds %s, an alias of the unexported %s, whose DTO cannot be named here; export the type (D39)", name, embedded, key)
						continue
					}
					pkg := importQualifier(f.Type, comps.file[name], path)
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
					add(f.Pos(), dtoField{name: embedded, dto: dto, typ: gone.TypeString(nested), nested: true, expr: nested})
				} else {
					add(f.Pos(), dtoField{name: embedded, dto: dto, typ: gone.TypeString(f.Type), expr: f.Type})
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
			add(f.Pos(), dtoField{name: f.Name.Value, dto: f.Name.Value, typ: gone.TypeString(f.Type), expr: f.Type})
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
	for _, name := range slices.Sorted(maps.Keys(comps.decl)) {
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

// hasDto reports whether the imported component key ("path.Name") has a DTO:
// its package declares the struct type NameDto.
func (t *importedTypes) hasDto(key string) bool {
	_, ok := t.structOf(key + "Dto")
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
func generateDtos(dtos map[string][]dtoField, comps *components) ([]gone.Output, error) {
	var outputs []gone.Output
	for _, name := range slices.Sorted(maps.Keys(dtos)) {
		file := comps.file[name]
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
		decls, err := gone.ParseGenerated(renderDto(pkg, comps.decl[name], name, dtos[name], jsonAlias, fmtAlias))
		if err != nil {
			return nil, fmt.Errorf("ecs: generated DTO of %s: %w", name, err)
		}
		outputs = append(outputs, gone.Output{File: file, Decls: decls})
	}
	return outputs, nil
}

// resolveSaved sets the DTO type of every saved column of em. A saved
// component without a DTO is an error: it would be saved empty.
func (p *pkgState) resolveSaved(em *entityMeta) {
	ext, sink := p.ext, p.sink
	for i := range em.components {
		c := &em.components[i]
		if !c.save {
			continue
		}
		key := c.key
		if len(p.dtos[key]) == 0 && p.hand[key] == nil && !ext.hasDto(key) {
			hint := ""
			if p.comps.decl[key+"Dto"] != nil {
				hint = fmt.Sprintf("; a DTO written by hand needs both methods, func (c *%s) Dto() %sDto and func (c *%s) FromDto(d %sDto) (D108)", key, key, key, key)
			}
			if path, _, ok := splitKey(key); ok {
				hint = fmt.Sprintf("; DTOs of package %s are generated if one of its .gone files has such a tag and imports %q", path, runtimePath)
			}
			sink.Errorf(em.pos(), "ecs: entity %s saves component %s (ecs:\"save\"), but it has no DTO: tag the fields to save ecs:\"dto\" (D39)%s", em.name, c.expr, hint)
			c.save = false
			continue
		}
		if path, _, ok := splitKey(key); ok {
			// Its package registers no descriptor, so Load would not find
			// the type of the data that Save wrote (D108).
			if st, ok := ext.structOf(key); ok && !st.Registered {
				sink.Errorf(em.pos(), "ecs: entity %s saves component %s (ecs:\"save\"), but package %s does not register it, and Load could not read it: add a .gone file that imports %q to the package (D108)", em.name, c.expr, path, runtimePath)
				c.save = false
				continue
			}
		}
		c.dto = c.expr + "Dto"
		// The DTO belongs to the type itself, not to an alias of it.
		if path, name, ok := splitKey(key); ok {
			if lastTypeName(c.expr) != name || importKey(em.spec.File, strings.TrimSuffix(c.expr, "."+name), name) != key {
				c.dto = importQualifier(nil, em.spec.File, path) + "." + name + "Dto"
			}
		} else {
			c.dto = key + "Dto"
		}
	}
}
