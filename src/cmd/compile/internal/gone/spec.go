// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"cmd/compile/internal/syntax"
)

// Spec is the normalized form of one GONE declaration.
//
// It is built from syntax only. Generators that need type information obtain
// it through Oracle, not through Spec.
type Spec struct {
	Kind   syntax.GoneKind
	Decl   *syntax.TypeDecl
	Struct *syntax.StructType
	File   *syntax.File

	// WorldEntities are the entity storage fields listed in a world body.
	WorldEntities []WorldEntity

	// Bits is the layout of a bits declaration, set by lowering. It is nil
	// for other kinds and for a bits declaration with layout errors.
	Bits []BitField

	// BitsSize is the size in bits of the storage word of a bits
	// declaration (8, 16, 32 or 64), set with Bits.
	BitsSize int
}

// WorldEntity is one entry of a world body. Field is the storage field name;
// Type is the entity type as written (for example "player.Player"); Pos is
// the position of the entry, where errors about it are reported.
type WorldEntity struct {
	Field string
	Type  string
	Pkg   string
	Name  string
	Pos   syntax.Pos
}

func makeWorldEntity(f *syntax.Field) (WorldEntity, bool) {
	if f == nil || f.Type == nil {
		return WorldEntity{}, false
	}
	we := WorldEntity{Pos: f.Pos()}
	switch t := f.Type.(type) {
	case *syntax.Name:
		we.Type = t.Value
		we.Name = t.Value
	case *syntax.SelectorExpr:
		pkg, ok := t.X.(*syntax.Name)
		if !ok || t.Sel == nil {
			return WorldEntity{}, false
		}
		we.Pkg = pkg.Value
		we.Name = t.Sel.Value
		we.Type = we.Pkg + "." + we.Name
	default:
		return WorldEntity{}, false
	}
	if f.Name != nil {
		we.Field = f.Name.Value
	} else {
		we.Field = we.Name
	}
	return we, true
}

func newSpec(file *syntax.File, td *syntax.TypeDecl) *Spec {
	s := &Spec{
		Kind: td.Gone,
		Decl: td,
		File: file,
	}
	if st, ok := td.Type.(*syntax.StructType); ok {
		s.Struct = st
		if td.Gone == syntax.GoneWorld {
			for _, f := range st.FieldList {
				if f == nil {
					continue
				}
				if we, ok := makeWorldEntity(f); ok {
					s.WorldEntities = append(s.WorldEntities, we)
				}
			}
		}
	}
	return s
}

// Name returns the declared type name, or "" for a malformed declaration.
func (s *Spec) Name() string {
	if s == nil || s.Decl == nil || s.Decl.Name == nil {
		return ""
	}
	return s.Decl.Name.Value
}

// Pos returns the position of the declaration.
func (s *Spec) Pos() syntax.Pos {
	if s == nil || s.Decl == nil {
		return syntax.Pos{}
	}
	return s.Decl.Pos()
}

// IsGone reports whether the spec describes a GONE declaration.
func (s *Spec) IsGone() bool {
	return s != nil && s.Kind.IsGone()
}
