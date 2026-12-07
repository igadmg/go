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
// A component that embeds a component with a DTO by value (D35) carries it
// as a nested field named after the embedded type. ecs.Id values inside a
// DTO (ecs.Ref, typed refs) are packed and re-mapped like any saved id.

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
	name   string      // field name in the component and in the DTO
	typ    string      // DTO field type expression
	nested bool        // an embedded component: converted with Dto/FromDto
	expr   syntax.Expr // the DTO field type, for the generated EcsRemapIds (D62)
}

// localDtos returns the DTO fields of every local struct that has a DTO:
// one with ecs:"dto" fields or with an embedded component that has a DTO.
// An embedded imported component counts when its package declares the
// generated <Name>Dto type.
func localDtos(structDecl map[string]*syntax.TypeDecl, structFile map[string]*syntax.File, ext *importedTypes, sink gone.Sink) map[string][]dtoField {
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
		for i, f := range st.FieldList {
			if f == nil {
				continue
			}
			if f.Name == nil {
				// Embedded by value: nested when it has a DTO.
				switch t := f.Type.(type) {
				case *syntax.Name:
					if structDecl[t.Value] != nil && len(visit(t.Value, visiting)) > 0 {
						fields = append(fields, dtoField{name: t.Value, typ: t.Value + "Dto", nested: true, expr: syntax.NewName(f.Pos(), t.Value+"Dto")})
					}
				case *syntax.SelectorExpr:
					if pkg, ok := t.X.(*syntax.Name); ok && t.Sel != nil {
						key := importKey(structFile[name], pkg.Value, t.Sel.Value)
						if ext.hasDto(key) {
							fields = append(fields, dtoField{name: t.Sel.Value, typ: pkg.Value + "." + t.Sel.Value + "Dto", nested: true, expr: syntax.NewSelectorExpr(f.Pos(), syntax.NewName(f.Pos(), pkg.Value), syntax.NewName(f.Pos(), t.Sel.Value+"Dto"))})
						}
					}
				}
				continue
			}
			flags := fieldFlagsAt(st, i)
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
			fields = append(fields, dtoField{name: f.Name.Value, typ: syntax.String(f.Type), expr: f.Type})
		}
		if len(fields) > 0 && td.TParamList != nil {
			sink.Errorf(td.Pos(), "ecs: generic component %s cannot have a DTO (D39)", name)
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
	line(td.Pos(), &b)
	fmt.Fprintf(&b, "type %sDto struct {\n", name)
	for _, f := range fields {
		fmt.Fprintf(&b, "\t%s %s\n", f.name, f.typ)
	}
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "func (c *%s) Dto() %sDto {\n\treturn %sDto{\n", name, name, name)
	for _, f := range fields {
		if f.nested {
			fmt.Fprintf(&b, "\t\t%s: c.%s.Dto(),\n", f.name, f.name)
		} else {
			fmt.Fprintf(&b, "\t\t%s: c.%s,\n", f.name, f.name)
		}
	}
	b.WriteString("\t}\n}\n\n")

	fmt.Fprintf(&b, "func (c *%s) FromDto(d %sDto) {\n", name, name)
	for _, f := range fields {
		if f.nested {
			fmt.Fprintf(&b, "\tc.%s.FromDto(d.%s)\n", f.name, f.name)
		} else {
			fmt.Fprintf(&b, "\tc.%s = d.%s\n", f.name, f.name)
		}
	}
	b.WriteString("}\n")

	// The DTO is also the external debug/json view of the saved data (D58):
	// Debug prints the Go value, JSON uses the exported DTO fields.
	if jsonAlias != "" {
		fmt.Fprintf(&b, "\nfunc (d %sDto) JSON() ([]byte, error) {\n\treturn %s.Marshal(d)\n}\n", name, jsonAlias)
	}
	if fmtAlias != "" {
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
			sink.Errorf(em.pos(), "ecs: entity %s saves component %s (ecs:\"save\"), but it has no DTO: tag the fields to save ecs:\"dto\" (D39)", em.name, c.expr)
			c.save = false
			continue
		}
		c.dto = c.expr + "Dto"
	}
}
