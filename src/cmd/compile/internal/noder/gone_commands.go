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
//
// gonepls has this check and checkFree too (D154):
// tools/gopls/internal/analysis/gonecheck.
func checkCommandsMake(info *types2.Info, sink gone.Sink) {
	for x, sel := range info.Selections {
		if x.Sel.Value != "Make" {
			continue
		}
		entity := commandsOf(sel)
		if entity == nil {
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

// commandsOf returns the entity T if sel is a method of ecs.Commands[T], or
// nil. T is not known in a generic function.
func commandsOf(sel *types2.Selection) *types2.Named {
	commands := receiverOf(sel)
	if commands == nil || commands.Obj().Name() != "Commands" || commands.TypeArgs().Len() != 1 {
		return nil
	}
	if pkg := commands.Obj().Pkg(); pkg == nil || pkg.Path() != "ecs" {
		return nil
	}
	entity, ok := types2.Unalias(commands.TypeArgs().At(0)).(*types2.Named)
	if !ok || entity.Obj().Pkg() == nil {
		return nil
	}
	return entity
}

// receiverOf returns the named type that declares the method sel, or nil.
func receiverOf(sel *types2.Selection) *types2.Named {
	if sel.Kind() == types2.FieldVal {
		return nil
	}
	sig, ok := sel.Obj().Type().(*types2.Signature)
	if !ok || sig.Recv() == nil {
		return nil
	}
	return namedUnder(sig.Recv().Type())
}

// checkFree reports Free of an entity that has the hook OnDispose: Free does
// not call it, and what the entity owns would stay (D152). There are two, that
// of ecs.Commands[T] and that of the storage of an entity. A hook that only an
// entity derived from T has is not seen here: Commands.Free panics (D138).
func checkFree(info *types2.Info, sink gone.Sink) {
	for x, sel := range info.Selections {
		if x.Sel.Value != "Free" {
			continue
		}
		if entity := commandsOf(sel); entity != nil {
			if hasDisposeHook(entity) {
				sink.Errorf(x.Pos(), "ecs: Commands.Free: %s has the hook OnDispose, which Free does not call: use Commands.Dispose (D152)", entity.Obj().Name())
			}
			continue
		}
		storage := receiverOf(sel)
		if storage == nil {
			continue
		}
		// func (s *XStorage) Free(e X) bool
		params := sel.Obj().Type().(*types2.Signature).Params()
		if params.Len() != 1 {
			continue
		}
		entity, ok := types2.Unalias(params.At(0).Type()).(*types2.Named)
		if !ok || storage.Obj().Name() != gone.StorageTypeName(entity.Obj().Name()) || storage.Obj().Pkg() != entity.Obj().Pkg() {
			continue
		}
		if st, ok := entity.Underlying().(*types2.Struct); !ok || rowKindOf(st) != entityRow {
			continue
		}
		if hasDisposeHook(entity) {
			sink.Errorf(x.Pos(), "ecs: %s.Free: %s has the hook OnDispose, which Free does not call: use Dispose of the entity or of a ref to it (D152)", storage.Obj().Name(), entity.Obj().Name())
		}
	}
}

// hasDisposeHook reports whether entity implements ecs.DisposeHook, itself or
// through its base.
func hasDisposeHook(entity *types2.Named) bool {
	obj, _, indirect := types2.LookupFieldOrMethod(entity, false, entity.Obj().Pkg(), "OnDispose")
	fn, ok := obj.(*types2.Func)
	if !ok || indirect {
		return false
	}
	sig := fn.Type().(*types2.Signature)
	return sig.Params().Len() == 0 && sig.Results().Len() == 0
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
