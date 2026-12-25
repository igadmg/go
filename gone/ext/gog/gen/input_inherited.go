// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"

	"gone.ext/sdk"
)

// inputTypeKey names a type across the package copies of a generation run:
// the type-checked package a generator gets for an import is not the same
// *types.Package object as the one built for that package when it is a
// target itself.
func inputTypeKey(t *types.Named) string {
	obj := t.Obj()
	if obj.Pkg() == nil {
		return obj.Name()
	}
	return obj.Pkg().Path() + "." + obj.Name()
}

// inputBase is the embedded base entity of named, or nil.
func inputBase(named *types.Named) *types.Named {
	st, ok := named.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	_, base, _ := flattenFields(named, st)
	return base
}

// resolveInputSpec returns the input spec of named with the specs of embedded
// base entities merged in, the base's items first: gogen-gog's AllFuncsSeq
// did the same.
func resolveInputSpec(ctx *sdk.Context, named *types.Named, explicit map[string]*inputSpec,
	memo map[string]*inputSpec, visiting map[string]bool) (*inputSpec, error) {
	key := inputTypeKey(named)
	if spec, ok := memo[key]; ok {
		return spec, nil
	}
	if visiting[key] {
		return nil, nil // an embedding cycle does not compile anyway
	}
	visiting[key] = true
	defer delete(visiting, key)

	var baseSpec *inputSpec
	if base := inputBase(named); base != nil {
		var err error
		baseSpec, err = resolveInputSpec(ctx, base, explicit, memo, visiting)
		if err != nil {
			return nil, err
		}
	}

	own, ok := explicit[key]
	if !ok {
		spec, err := loadInputSpec(ctx, named)
		if err != nil {
			return nil, err
		}
		own = spec
		explicit[key] = own
	}

	merged := mergeInputSpecs(baseSpec, own)
	memo[key] = merged
	return merged, nil
}

// mergeInputSpecs puts base's items before own's. The generated scheme still
// has one trigger field per name; the same trigger may have the several
// .enabled branches, as before inheritance.
func mergeInputSpecs(base, own *inputSpec) *inputSpec {
	if base == nil {
		return own
	}
	if own == nil {
		return base
	}
	out := &inputSpec{Schemes: map[string]*inputScheme{}}
	for _, spec := range []*inputSpec{base, own} {
		for name, scheme := range spec.Schemes {
			dst := out.Schemes[name]
			if dst == nil {
				dst = &inputScheme{Name: name}
				out.Schemes[name] = dst
			}
			dst.Items = append(dst.Items, scheme.Items...)
		}
	}
	return out
}

// loadInputSpec reads the gog:"input" methods of a type from the source of
// its package. The base package is usually a dependency of the current
// generation round, so it has no syntax in Context.Packages; its directory
// still comes from the run's package list.
func loadInputSpec(ctx *sdk.Context, named *types.Named) (*inputSpec, error) {
	obj := named.Obj()
	if ctx == nil || obj == nil || obj.Pkg() == nil {
		return nil, nil
	}
	dir := ctx.Dirs[obj.Pkg().Path()]
	if dir == "" {
		return nil, nil
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}

	methods := make(map[string]*types.Func, named.NumMethods())
	for i := 0; i < named.NumMethods(); i++ {
		fn := named.Method(i)
		methods[fn.Name()] = fn
	}

	fset := token.NewFileSet()
	var out *inputSpec
	for _, ent := range entries {
		name := ent.Name()
		if ent.IsDir() || strings.HasPrefix(name, "0.gen_") || strings.HasPrefix(name, "zz_gone_") {
			continue
		}
		if !strings.HasSuffix(name, ".gone") && !strings.HasSuffix(name, ".go") {
			continue
		}
		f, _ := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.ParseComments|parser.SkipObjectResolution)
		if f == nil {
			continue
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || len(fd.Recv.List) == 0 {
				continue
			}
			if receiverName(fd.Recv.List[0].Type) != obj.Name() {
				continue
			}
			fn := methods[fd.Name.Name]
			if fn == nil {
				continue
			}
			spec, err := methodInput(fd)
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", obj.Name(), fd.Name.Name, err)
			}
			if spec != nil {
				out = addMethodInput(out, fn, fd, spec)
			}
		}
	}
	return out, nil
}

// addMethodInput adds the methods items of one input spec with the method
// name and signature of fn. It is collectInputs's per-method step, shared
// with loadInputSpec.
func addMethodInput(out *inputSpec, fn *types.Func, fd *ast.FuncDecl, spec *inputSpec) *inputSpec {
	if out == nil {
		out = &inputSpec{Schemes: map[string]*inputScheme{}}
	}
	sig := signatureKey(fn)
	for name, scheme := range spec.Schemes {
		dst := out.Schemes[name]
		if dst == nil {
			dst = &inputScheme{Name: name}
			out.Schemes[name] = dst
		}
		for j := range scheme.Items {
			item := scheme.Items[j]
			item.Fn = fn.Name()
			item.Sig = sig
			item.pos = fd.Name.Pos()
			item.Condition = spec.Condition
			dst.Items = append(dst.Items, item)
		}
	}
	return out
}

func receiverName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return receiverName(e.X)
	case *ast.IndexExpr:
		return receiverName(e.X)
	case *ast.IndexListExpr:
		return receiverName(e.X)
	case *ast.ParenExpr:
		return receiverName(e.X)
	}
	return ""
}
