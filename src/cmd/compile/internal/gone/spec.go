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

	// WorldEntities are the entity type names listed in a world body.
	WorldEntities []string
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
				if f == nil || f.Name != nil {
					continue
				}
				switch t := f.Type.(type) {
				case *syntax.Name:
					s.WorldEntities = append(s.WorldEntities, t.Value)
				case *syntax.SelectorExpr:
					if pkg, ok := t.X.(*syntax.Name); ok && t.Sel != nil {
						s.WorldEntities = append(s.WorldEntities, pkg.Value+"."+t.Sel.Value)
					}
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
