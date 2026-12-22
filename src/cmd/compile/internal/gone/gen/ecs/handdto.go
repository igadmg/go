// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// DTOs written by hand (D108). A component whose saved data is not some of
// its fields as they are declares its DTO itself, in a .gone or .go file:
//
//	type Angle struct{ tenths int }
//
//	type AngleDto struct{ Degrees float64 }
//
//	func (a *Angle) Dto() AngleDto      { return AngleDto{float64(a.tenths) / 10} }
//	func (a *Angle) FromDto(d AngleDto) { a.tenths = int(d.Degrees * 10) }
//
// The generator adds what Load needs of it: a descriptor with a version that
// follows the fields of the DTO. What the methods do with them is not in the
// version.

import (
	"go/token"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// handDto is a component with a DTO written by hand.
type handDto struct {
	comp    *syntax.TypeDecl
	dto     *syntax.TypeDecl
	dtoFile *syntax.File

	toDto, fromDto *syntax.FuncDecl
	encodes        bool // the DTO has an encoding of its own
}

// findHandDtos returns the components that files give a DTO by hand, by
// name: C, a struct type, with a struct type CDto and the methods Dto and
// FromDto of C.
func findHandDtos(files []*syntax.File) map[string]*handDto {
	type typeIn struct {
		decl *syntax.TypeDecl
		file *syntax.File
	}
	structs := map[string]typeIn{}
	methods := map[string]*syntax.FuncDecl{}
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			switch d := d.(type) {
			case *syntax.TypeDecl:
				if _, ok := d.Type.(*syntax.StructType); ok && d.Name != nil && !d.Alias && len(d.TParamList) == 0 {
					structs[d.Name.Value] = typeIn{d, f}
				}
			case *syntax.FuncDecl:
				if d.Recv != nil && d.Name != nil {
					if t, _ := receiver(d); t != "" {
						methods[t+"."+d.Name.Value] = d
					}
				}
			}
		}
	}
	out := map[string]*handDto{}
	for name, comp := range structs {
		dto, ok := structs[name+"Dto"]
		h := &handDto{comp: comp.decl, dto: dto.decl, dtoFile: dto.file, toDto: methods[name+".Dto"], fromDto: methods[name+".FromDto"]}
		if !ok || h.toDto == nil || h.fromDto == nil {
			continue
		}
		for _, m := range []string{"GobEncode", "GobEncodeEx", "MarshalBinary"} {
			h.encodes = h.encodes || methods[name+"Dto."+m] != nil
		}
		out[name] = h
	}
	return out
}

// receiver returns the type name of the receiver of d, "" if it is not a
// plain type of the package, and whether it is a pointer.
func receiver(d *syntax.FuncDecl) (name string, pointer bool) {
	t := unparen(d.Recv.Type)
	if op, ok := t.(*syntax.Operation); ok && op.Op == syntax.Mul && op.Y == nil {
		t, pointer = unparen(op.X), true
	}
	if n, ok := t.(*syntax.Name); ok {
		return n.Value, pointer
	}
	return "", pointer
}

// check reports what of h the generated code cannot save or load.
func (h *handDto) check(sink gone.Sink) {
	name := h.comp.Name.Value
	isDto := func(params []*syntax.Field) bool {
		if len(params) != 1 {
			return false
		}
		n, ok := unparen(params[0].Type).(*syntax.Name)
		return ok && n.Value == name+"Dto"
	}
	if t := h.toDto.Type; len(t.ParamList) != 0 || !isDto(t.ResultList) {
		sink.Errorf(h.toDto.Pos(), "ecs: %s.Dto must be func (c *%s) Dto() %sDto (D108)", name, name, name)
	}
	if t := h.fromDto.Type; len(t.ResultList) != 0 || !isDto(t.ParamList) {
		sink.Errorf(h.fromDto.Pos(), "ecs: %s.FromDto must be func (c *%s) FromDto(d %sDto) (D108)", name, name, name)
	} else if _, pointer := receiver(h.fromDto); !pointer {
		sink.Errorf(h.fromDto.Pos(), "ecs: FromDto of %s has a value receiver: Load would fill a copy; use *%s (D108)", name, name)
	}
	st := h.comp.Type.(*syntax.StructType)
	for i, f := range st.FieldList {
		if f != nil && fieldFlagsAt(st, i)&flagDto != 0 {
			sink.Errorf(f.Pos(), "ecs: component %s has a DTO written by hand and ecs:\"dto\" fields; keep one of them (D108)", name)
			break
		}
	}
	if h.encodes {
		return
	}
	for _, f := range h.dto.Type.(*syntax.StructType).FieldList {
		if f == nil {
			continue
		}
		field := embeddedFieldName(f.Type)
		if f.Name != nil {
			field = f.Name.Value
		}
		if !token.IsExported(field) {
			sink.Errorf(f.Pos(), "ecs: %sDto field %s is unexported; a save cannot write it (D39)", name, field)
		}
	}
}

// handFields returns the fields of the DTO h, with the data a save writes
// for them, for the schema hash.
func (p *pkgState) handFields(h *handDto) []descField {
	fields := componentDescFields(h.dto, h.dtoFile)
	for i := range fields {
		fields[i].flags = flagDto
	}
	if types, ok := p.ctx.Imports.(gone.Shapes); ok {
		if shapes := types.FieldShapes(h.dto.Name.Value); len(shapes) == len(fields) {
			for i, s := range shapes {
				fields[i].data = s.Shape
			}
		}
	}
	return fields
}
