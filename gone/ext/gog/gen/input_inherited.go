// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strconv"

	"gone.ext/internal/codegen"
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
func resolveInputSpec(sources *inputSources, named *types.Named, explicit map[string]*inputSpec,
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
		baseSpec, err = resolveInputSpec(sources, base, explicit, memo, visiting)
		if err != nil {
			return nil, err
		}
	}

	own, ok := explicit[key]
	if !ok {
		spec, err := sources.load(named)
		if err != nil {
			return nil, err
		}
		own = spec
		explicit[key] = own
	}
	if own != nil {
		source := sources.of(named.Obj().Pkg().Path())
		for _, scheme := range own.Schemes {
			for i := range scheme.Items {
				scheme.Items[i].source = source
			}
		}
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

// inputSources are the packages that declare input methods. The names in a
// tag mean what they do there, also for an entity of another package that
// inherits the method (D126).
type inputSources struct {
	ctx *sdk.Context
	by  map[string]*inputSource
}

// inputSource is one of them.
type inputSource struct {
	ctx   *sdk.Context
	path  string
	files []*ast.File // of this build

	done    bool // the two below are set
	pkg     *types.Package
	imports []*types.Package // of files, sorted by path
}

func newInputSources(ctx *sdk.Context) *inputSources {
	return &inputSources{ctx: ctx, by: map[string]*inputSource{}}
}

// add adds a package of the run with its files.
func (ss *inputSources) add(path string, files []*ast.File) {
	ss.by[path] = &inputSource{ctx: ss.ctx, path: path, files: files}
}

// of returns the package path, or nil if nobody added or loaded it.
func (ss *inputSources) of(path string) *inputSource { return ss.by[path] }

// load reads the gog:"input" methods of a type from the source of its
// package. The base package is usually a dependency of the current generation
// round, so it has no syntax in Context.Packages.
func (ss *inputSources) load(named *types.Named) (*inputSpec, error) {
	obj := named.Obj()
	if obj.Pkg() == nil {
		return nil, nil
	}
	path := obj.Pkg().Path()
	source := ss.by[path]
	if source == nil {
		files, err := ss.ctx.Source(path)
		if err != nil {
			return nil, err
		}
		ss.add(path, files)
		source = ss.by[path]
	}

	methods := make(map[string]*types.Func, named.NumMethods())
	for fn := range named.Methods() {
		methods[fn.Name()] = fn
	}
	var out *inputSpec
	for _, f := range source.files {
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
				return nil, codegen.Errorf(fd.Name.Pos(), "%s.%s: %v", obj.Name(), fd.Name.Name, err)
			}
			if spec != nil {
				out = addMethodInput(out, fn, fd, spec)
			}
		}
	}
	return out, nil
}

// packages returns the package itself and the ones that its files import, or
// nil if it has no export data.
func (s *inputSource) packages() (*types.Package, []*types.Package) {
	if s.done {
		return s.pkg, s.imports
	}
	s.done = true
	if s.pkg = s.load(s.path); s.pkg == nil {
		return nil, nil
	}
	paths := map[string]bool{}
	for _, f := range s.files {
		for _, imp := range f.Imports {
			if path, err := strconv.Unquote(imp.Path.Value); err == nil {
				paths[path] = true
			}
		}
	}
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		if pkg := s.load(path); pkg != nil {
			s.imports = append(s.imports, pkg)
		}
	}
	return s.pkg, s.imports
}

// load returns the whole package path, or nil without its export data.
func (s *inputSource) load(path string) *types.Package {
	if s.ctx.Importer == nil {
		return nil
	}
	pkg, err := s.ctx.Importer.Import(path)
	if err != nil {
		return nil
	}
	return pkg
}

// complete returns pkg with its imports and all its declarations: one that
// the entity's package does not import itself has only those that the export
// data of another package needed. s may be nil.
func (s *inputSource) complete(pkg *types.Package) *types.Package {
	if s == nil || pkg == nil {
		return pkg
	}
	if whole := s.load(pkg.Path()); whole != nil && !s.inRun(pkg) {
		return whole
	}
	return pkg
}

// inRun reports a package that was type-checked from source: its entities
// are not those of the export data.
func (s *inputSource) inRun(pkg *types.Package) bool {
	return slices.ContainsFunc(s.ctx.Packages, func(p *sdk.Package) bool { return p.Types == pkg })
}

// expr writes the expression src, of the tag of the method at pos in this
// package, for the file of p, which is of another package.
func (s *inputSource) expr(p *printer, pos token.Pos, src string) (string, error) {
	own, _ := s.packages()
	var file *ast.File
	for _, f := range s.files {
		if f.FileStart <= pos && pos < f.FileEnd {
			file = f
		}
	}
	if own == nil || file == nil {
		return src, fmt.Errorf("cannot import %s, which has the tag", s.path)
	}
	var err error
	out := replaceNames(src, func(name string, selector bool) string {
		if slices.Contains(inputLocals, name) {
			return name
		}
		if s.declares(name) {
			if !token.IsExported(name) && err == nil {
				err = fmt.Errorf("the tag is inherited from package %s and uses its %s, which is not exported", s.path, name)
			}
			return p.Name(own, name)
		}
		for _, imp := range file.Imports {
			path, e := strconv.Unquote(imp.Path.Value)
			if e != nil {
				continue
			}
			pkg := s.load(path)
			if pkg == nil {
				continue
			}
			as := pkg.Name()
			if imp.Name != nil {
				as = imp.Name.Name
			}
			switch {
			case as == ".":
				if token.IsExported(name) && pkg.Scope().Lookup(name) != nil {
					return p.Name(pkg, name)
				}
			case as == name && selector:
				return p.Qualify(pkg)
			}
		}
		return name
	})
	return out, err
}

// declares reports a declaration of the package, exported or not.
func (s *inputSource) declares(name string) bool {
	for _, f := range s.files {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil && d.Name.Name == name {
					return true
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						if spec.Name.Name == name {
							return true
						}
					case *ast.ValueSpec:
						if slices.ContainsFunc(spec.Names, func(id *ast.Ident) bool { return id.Name == name }) {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

// inherited reports an item whose method another package declares.
func (g *inputGen) inherited(item *inputItem) bool {
	return item.source != nil && item.source.path != g.e.pkg.Path()
}

// addMethodInput adds the methods items of one input spec with the method
// name and signature of fn. It is collectInputs's per-method step, shared
// with inputSources.load.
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
			item.Group = spec.Group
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
