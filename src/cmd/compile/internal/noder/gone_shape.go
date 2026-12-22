// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package noder

// The shapes of saved types (gone.Shapes, D102): what the save codec writes
// for a value of a type, read from types2 types. Those of the package being
// compiled come from a type check of its type and constant declarations
// alone: no function body and no variable is looked at.

import (
	"fmt"
	"slices"
	"strings"

	"internal/buildcfg"

	"cmd/compile/internal/base"
	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
	"cmd/compile/internal/types2"
)

var _ gone.Shapes = (*goneImports)(nil)

// localPackage type-checks the declarations of the package being compiled,
// once. Errors are ignored: a declaration may name types that are not
// generated yet, and the real type check reports the rest.
func (g *goneImports) localPackage() *types2.Package {
	if g.local != nil || len(g.files) == 0 {
		return g.local
	}
	files := make([]*syntax.File, 0, len(g.files))
	for _, f := range g.files {
		decls := make([]syntax.Decl, 0, len(f.DeclList))
		for _, d := range f.DeclList {
			switch d := d.(type) {
			case *syntax.ImportDecl, *syntax.TypeDecl, *syntax.ConstDecl:
				decls = append(decls, d)
			case *syntax.FuncDecl:
				if d.Recv != nil { // a type with its own encoding has methods
					decls = append(decls, d)
				}
			}
		}
		c := *f
		c.DeclList = decls
		files = append(files, &c)
	}
	conf := types2.Config{
		GoVersion:        base.Flag.Lang,
		IgnoreFuncBodies: true,
		Importer:         g.imp,
		Sizes:            types2.SizesFor("gc", buildcfg.GOARCH),
		Error:            func(error) {},
	}
	g.local, _ = conf.Check(base.Ctxt.Pkgpath, files, nil)
	return g.local
}

func (g *goneImports) FieldShapes(name string) []gone.FieldShape {
	pkg := g.localPackage()
	if pkg == nil {
		return nil
	}
	tn, ok := pkg.Scope().Lookup(name).(*types2.TypeName)
	if !ok {
		return nil
	}
	st, ok := tn.Type().Underlying().(*types2.Struct)
	if !ok {
		return nil
	}
	out := make([]gone.FieldShape, st.NumFields())
	for i := range out {
		t := st.Field(i).Type()
		if goneInvalid(t, nil) {
			continue
		}
		out[i] = gone.FieldShape{Type: goneTypeName(t), Shape: goneShape(t, nil)}
	}
	return out
}

func (g *goneImports) Shape(path, name string) (string, bool) {
	pkg, err := g.imp.Import(path)
	if err != nil || pkg == nil {
		return "", false
	}
	tn, ok := pkg.Scope().Lookup(name).(*types2.TypeName)
	if !ok {
		return "", false
	}
	return goneShape(tn.Type(), nil), true
}

// goneInvalid reports whether t, as written, names a type that is not known.
func goneInvalid(t types2.Type, seen []types2.Type) bool {
	switch t := types2.Unalias(t).(type) {
	case *types2.Basic:
		return t.Kind() == types2.Invalid
	case *types2.Named:
		for i := 0; i < t.TypeArgs().Len(); i++ {
			if goneInvalid(t.TypeArgs().At(i), seen) {
				return true
			}
		}
	case *types2.Pointer:
		return goneInvalid(t.Elem(), seen)
	case *types2.Slice:
		return goneInvalid(t.Elem(), seen)
	case *types2.Array:
		return t.Len() < 0 || goneInvalid(t.Elem(), seen)
	case *types2.Map:
		return goneInvalid(t.Key(), seen) || goneInvalid(t.Elem(), seen)
	case *types2.Struct:
		for i := 0; i < t.NumFields(); i++ {
			if goneInvalid(t.Field(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

// goneTypeName names t the same however a file spells it: packages by their
// paths, aliases by the types they stand for.
func goneTypeName(t types2.Type) string {
	switch t := types2.Unalias(t).(type) {
	case *types2.Named:
		obj := t.Obj()
		name := obj.Name()
		if obj.Pkg() != nil {
			name = obj.Pkg().Path() + "." + name
		}
		if n := t.TypeArgs().Len(); n > 0 {
			args := make([]string, n)
			for i := range args {
				args[i] = goneTypeName(t.TypeArgs().At(i))
			}
			name += "[" + strings.Join(args, ",") + "]"
		}
		return name
	case *types2.Pointer:
		return "*" + goneTypeName(t.Elem())
	case *types2.Slice:
		return "[]" + goneTypeName(t.Elem())
	case *types2.Array:
		return fmt.Sprintf("[%d]%s", t.Len(), goneTypeName(t.Elem()))
	case *types2.Map:
		return "map[" + goneTypeName(t.Key()) + "]" + goneTypeName(t.Elem())
	case *types2.Struct:
		var b strings.Builder
		b.WriteString("struct{")
		for i := 0; i < t.NumFields(); i++ {
			f := t.Field(i)
			fmt.Fprintf(&b, "%s %s;", f.Name(), goneTypeName(f.Type()))
		}
		b.WriteString("}")
		return b.String()
	case *types2.Basic:
		if k := t.Kind(); int(k) < len(types2.Typ) {
			return types2.Typ[k].Name() // byte is uint8
		}
		return t.Name()
	default:
		return types2.TypeString(t, func(p *types2.Package) string { return p.Path() })
	}
}

// goneShape describes what the save codec (goex/gobex) writes for a value of
// type t. Two types of one shape read each other's data, so the names of the
// types are left out: a rename changes nothing in a save. Fields that the
// codec skips, unexported ones, functions and channels, are left out too,
// and the rest is sorted, since the codec goes by names.
//
// A type with its own encoding is its name: how its bytes follow from its
// fields is not known. stack holds the named types that t is inside of.
func goneShape(t types2.Type, stack []*types2.Named) string {
	switch t := types2.Unalias(t).(type) {
	case *types2.Named:
		obj := t.Obj()
		if obj.Pkg() == nil {
			return obj.Name() // error, comparable
		}
		if obj.Pkg().Path() == goneEcsPath && (obj.Name() == "Ref" || obj.Name() == "Id") || goneOwnCodec(t) {
			return "codec " + goneTypeName(t)
		}
		for i, s := range stack {
			if types2.Identical(s, t) {
				return fmt.Sprintf("up%d", len(stack)-i)
			}
		}
		if len(stack) > 64 { // a generic type that grows with every level
			return goneTypeName(t)
		}
		return goneShape(t.Underlying(), append(stack[:len(stack):len(stack)], t))
	case *types2.Pointer:
		return "*" + goneShape(t.Elem(), stack)
	case *types2.Slice:
		return "[]" + goneShape(t.Elem(), stack)
	case *types2.Array:
		return fmt.Sprintf("[%d]%s", t.Len(), goneShape(t.Elem(), stack))
	case *types2.Map:
		return "map[" + goneShape(t.Key(), stack) + "]" + goneShape(t.Elem(), stack)
	case *types2.Interface:
		return "interface"
	case *types2.Struct:
		var fields []string
		for i := 0; i < t.NumFields(); i++ {
			f := t.Field(i)
			if !f.Exported() {
				continue
			}
			switch types2.Unalias(f.Type()).Underlying().(type) {
			case *types2.Signature, *types2.Chan:
				continue
			}
			fields = append(fields, f.Name()+" "+goneShape(f.Type(), stack))
		}
		slices.Sort(fields)
		return "struct{" + strings.Join(fields, ";") + "}"
	default:
		return goneTypeName(t)
	}
}

// goneOwnCodec reports whether t encodes itself, by the rules of gobex.
func goneOwnCodec(t *types2.Named) bool {
	if types2.IsInterface(t) {
		return false
	}
	for _, name := range []string{"GobEncode", "GobEncodeEx", "MarshalBinary"} {
		obj, _, _ := types2.LookupFieldOrMethod(types2.NewPointer(t), true, nil, name)
		if _, ok := obj.(*types2.Func); ok {
			return true
		}
	}
	return false
}
