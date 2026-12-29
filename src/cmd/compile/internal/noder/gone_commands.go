// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

import (
	"cmd/compile/internal/gone"
	"cmd/compile/internal/types2"
)

// checkCommandsMake reports the uses of ecs.Commands[T].Make for an entity T
// that cannot be made one at a time (D142):
//
//   - a T with computed fields has a place in a block, which they are computed
//     from (D131), and Make has no place to give it;
//   - an abstract T has no storage (D35).
//
// Free and Dispose of such entities are fine, and so are Commands of one of
// them, so the type of the parameter is not an error by itself. In a generic
// function T is not known: Commands.Make panics there when the task has run.
func checkCommandsMake(info *types2.Info, sink gone.Sink) {
	for x, sel := range info.Selections {
		if x.Sel.Value != "Make" || sel.Kind() == types2.FieldVal {
			continue
		}
		sig, ok := sel.Obj().Type().(*types2.Signature)
		if !ok || sig.Recv() == nil {
			continue
		}
		commands := namedUnder(sig.Recv().Type())
		if commands == nil || commands.Obj().Name() != "Commands" || commands.TypeArgs().Len() != 1 {
			continue
		}
		if pkg := commands.Obj().Pkg(); pkg == nil || pkg.Path() != "ecs" {
			continue
		}
		entity, ok := types2.Unalias(commands.TypeArgs().At(0)).(*types2.Named)
		if !ok || entity.Obj().Pkg() == nil {
			continue
		}
		name := entity.Obj().Name()
		if field := computedField(entity); field != "" {
			sink.Errorf(x.Pos(), "ecs: Commands.Make: %s is made only as a block, it computes %s from its place there (D131); call the Make of %s in a task that says BlockType(%s_Type)",
				name, field, gone.StorageTypeName(name), name)
		} else if entity.Obj().Pkg().Scope().Lookup(gone.StorageTypeName(name)) == nil {
			sink.Errorf(x.Pos(), "ecs: Commands.Make: %s is abstract, an abstract entity cannot be created (D35)", name)
		}
	}
}

// computedField returns the name of a computed field of the entity, its own or
// one of its bases, or "" if it has none.
func computedField(entity *types2.Named) string {
	st, ok := entity.Underlying().(*types2.Struct)
	if !ok || rowKindOf(st) != entityRow {
		return ""
	}
	rows := readRows{make(map[*types2.Struct]rowKind), nil}
	for i := range st.NumFields() {
		f := st.Field(i)
		if f.Embedded() {
			if base, ok := types2.Unalias(f.Type()).(*types2.Named); ok {
				if name := computedField(base); name != "" {
					return name
				}
			}
		} else if rows.readOnly(entity, st, i) != nil {
			return f.Name()
		}
	}
	return ""
}
