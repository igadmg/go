// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package codegen

import (
	"go/token"
	"go/types"
	"strings"
	"unicode"
	"unicode/utf8"
)

// IsEntity reports an entity: its struct, or the struct of an embedded base,
// has the ecs.MetaTag marker with ecs:"archetype" that GONE lowering keeps. It
// does not repeat the marker in a subclass that only embeds its base.
func IsEntity(st *types.Struct) bool {
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Embedded() {
			continue
		}
		named, ok := f.Type().(*types.Named)
		if !ok {
			continue
		}
		if named.Obj().Name() == "MetaTag" {
			if EcsTagHas(st.Tag(i), "archetype") {
				return true
			}
			continue
		}
		if base, ok := named.Underlying().(*types.Struct); ok && IsEntity(base) {
			return true
		}
	}
	return false
}

// StorageType returns the XStorage of a concrete entity X, a base with
// subclasses included, or nil for an abstract one, which has no storage and
// cannot be made or resolved by id.
func StorageType(entity *types.Named) *types.Named {
	pkg := entity.Obj().Pkg()
	if pkg == nil {
		return nil
	}
	tn, ok := pkg.Scope().Lookup(entity.Obj().Name() + "Storage").(*types.TypeName)
	if !ok || tn.IsAlias() {
		return nil
	}
	storage, _ := tn.Type().(*types.Named)
	return storage
}

// UpperFirst returns s with its first letter in upper case.
func UpperFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

// ExportName returns an exported name for s.
func ExportName(s string) string {
	if u := UpperFirst(s); token.IsExported(u) {
		return u
	}
	return "P" + s // _x, or a letter without case
}

// EcsTagHas reports word in the ecs tag of a struct tag, which may be a list
// (`ecs:"archetype, transient"`) or a flow map (`ecs:"component: { transient }"`).
func EcsTagHas(tag, word string) bool {
	v, _, _ := LookupTag(tag, "ecs")
	for w := range strings.FieldsFuncSeq(v, func(r rune) bool { return strings.ContainsRune(",:{} \t\n", r) }) {
		if w == word {
			return true
		}
	}
	return false
}
