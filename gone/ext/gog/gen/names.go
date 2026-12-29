// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

// Names in the expressions of gog tags ('#gfx.LayerAuto'). They mean what
// they do in the file of the tag, but are copied into the generated file,
// which has imports and import names of its own. So a name is marked with the
// position of its tag when the tag is read, and once the code is complete the
// marks become what the generated file calls the same thing: gfx is the
// package that the tag's file imports by that name, Second is time.Second if
// the file has import . "time" (R103).

import (
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"go/types"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gone.ext/internal/codegen"
)

// printer writes one generated file. Every name in it that gog chooses comes
// from a registry (codegen.Names): the package's, with the names of the
// imports, a type's or a function's.
type printer struct {
	*codegen.Printer
	files   []*ast.File // the package's files, for the names in tag expressions
	members map[*types.Named]*codegen.Names
	news    map[string]*entity // the constructors to generate, by name
	err     error              // the first name clash
}

func newPrinter(pkg *types.Package) *printer {
	return &printer{Printer: codegen.NewPrinter(pkg), members: map[*types.Named]*codegen.Names{}, news: map[string]*entity{}}
}

func (p *printer) fail(err error) {
	if p.err == nil {
		p.err = err
	}
}

// newMethod reports whether to generate method name of t, and takes the name:
// a method that the user declared wins. A field of that name leaves no way to
// declare the method.
func (p *printer) newMethod(t *types.Named, name string) bool {
	if hasOwnMethod(t, name) {
		return false
	}
	names := p.members[t]
	if names == nil {
		names = codegen.MemberNames(t)
		p.members[t] = names
	}
	owner := t.Obj().Name()
	if err := names.Declare(name, owner); err != nil {
		pos := t.Obj().Pos()
		if f, ok := structField(t, name); ok {
			pos = f.pos
		}
		p.fail(codegen.Errorf(pos, "%v: rename it, gog needs a method %s", err, name))
		return false
	}
	return true
}

// declareConstructors chooses the constructors to generate: those that the
// user did not declare. A name that two of them could have is NewX of its
// entity: with entities Tile and TileBlock, NewTileBlock makes a TileBlock, and
// a block of tiles is made with TileStorage.Make(length).
func (p *printer) declareConstructors(entities []*entity) {
	take := func(name string, e *entity) {
		if p.Names.Take(name, e.name) {
			p.news[name] = e
		}
	}
	for _, e := range entities {
		if e.storage != nil && blockSizes(e.storage) == nil {
			take("New"+e.name, e)
		}
	}
	for _, e := range entities {
		if e.storage == nil || storageEcsPkg(e) == nil {
			continue // the pool and block constructors need the ECS runtime
		}
		if e.typeVar() != "" && blockSizes(e.storage) == nil {
			take("NewFromPool"+e.name, e)
		}
		take("New"+e.name+"Block", e)
	}
}

// reservedParams are the names that the generated functions have for
// themselves: receivers e, the storage s, the reentry set rs, and the
// predeclared names that a function with parameters uses.
var reservedParams = []string{"e", "s", "rs", "new", "nil"}

// safeParamName returns name as the name of the i-th parameter of a generated
// function, if it can be one, or else a name that can.
func safeParamName(name string, i int) string {
	if name == "" || name == "_" {
		return fmt.Sprintf("arg%d", i)
	}
	if token.IsKeyword(name) || slices.Contains(reservedParams, name) {
		return name + "_"
	}
	return name
}

// argNames returns the registry of a function whose body has the names in
// args.
func argNames(args []arg) *codegen.Names {
	names := codegen.LocalNames()
	for _, a := range args {
		names.Take(a.param, "a parameter")
		replaceNames(unmarkNames(a.expr), func(name string, _ bool) string {
			names.Take(name, "a name in a tag")
			return name
		})
	}
	return names
}

// replaceNames replaces the identifiers of the Go fragment src, except those
// after a period and the keys of a literal. selector tells that a period
// follows: name may be a package.
func replaceNames(src string, replace func(name string, selector bool) string) string {
	type tok struct {
		offset int
		tok    token.Token
		lit    string
	}
	fset := token.NewFileSet()
	file := fset.AddFile("", -1, len(src))
	var sc scanner.Scanner
	sc.Init(file, []byte(src), nil, 0) // @ and # are no Go: ILLEGAL
	var toks []tok
	for {
		pos, t, lit := sc.Scan()
		toks = append(toks, tok{file.Offset(pos), t, lit})
		if t == token.EOF {
			break
		}
	}
	var b strings.Builder
	end := 0
	for i, t := range toks {
		if t.tok != token.IDENT || i > 0 && toks[i-1].tok == token.PERIOD || toks[i+1].tok == token.COLON {
			continue
		}
		selector := toks[i+1].tok == token.PERIOD
		name := replace(t.lit, selector)
		b.WriteString(src[end:t.offset])
		b.WriteString(name)
		end = t.offset + len(t.lit)
		if name == "" && selector {
			end = toks[i+1].offset + 1 // a name of this package
		}
	}
	b.WriteString(src[end:])
	return b.String()
}

var markedName = regexp.MustCompile(`_gog_at([0-9]+)_([\pL_][\pL\pN_]*)(\.?)`)

// markNames marks the names of the expression expr of the tag at pos, except
// the locals.
func markNames(expr string, pos token.Pos, locals ...string) string {
	if !pos.IsValid() {
		return expr
	}
	return replaceNames(expr, func(name string, _ bool) string {
		if slices.Contains(locals, name) {
			return name
		}
		return fmt.Sprintf("_gog_at%d_%s", pos, name)
	})
}

// unmarkNames returns expr as the tag has it.
func unmarkNames(expr string) string {
	return markedName.ReplaceAllString(expr, "$2$3")
}

// resolveMarks replaces the marked names in src.
func (p *printer) resolveMarks(src string) (string, error) {
	var err error
	src = markedName.ReplaceAllStringFunc(src, func(m string) string {
		sub := markedName.FindStringSubmatch(m)
		pos, _ := strconv.Atoi(sub[1])
		name, dot := sub[2], sub[3]
		pkg, member, e := p.packageOf(token.Pos(pos), name, dot != "")
		if e != nil && err == nil {
			err = e
		}
		switch {
		case p.Pkg().Scope().Lookup(name) != nil:
			return p.Name(nil, name) + dot
		case pkg == nil:
			return name + dot
		case member:
			return p.Name(pkg, name) + dot
		}
		return p.Qualify(pkg) + dot
	})
	return src, err
}

// packageOf returns the package that name stands for in the file at pos, if
// it may be a qualifier, or else the dot-imported one it is a member of. It
// is nil for any other name.
func (p *printer) packageOf(pos token.Pos, name string, qualifier bool) (found *types.Package, member bool, err error) {
	if p.Pkg().Scope().Lookup(name) != nil {
		return nil, false, nil
	}
	files := p.files
	for _, f := range p.files {
		if f.FileStart <= pos && pos < f.FileEnd {
			files = []*ast.File{f}
			break
		}
	}
	// The tag of a base entity of another package: the files here are not
	// its own, but may agree on the name.
	for _, f := range files {
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			pkg := p.imported(path)
			if pkg == nil {
				continue
			}
			as := pkg.Name()
			if imp.Name != nil {
				as = imp.Name.Name
			}
			switch {
			case as == "_":
				continue
			case as == ".":
				if !token.IsExported(name) || pkg.Scope().Lookup(name) == nil {
					continue
				}
				member = true
			case !qualifier || as != name:
				continue
			}
			if found != nil && found != pkg {
				return nil, false, fmt.Errorf("%s in a gog tag is %q in one file of the package and %q in another", name, found.Path(), pkg.Path())
			}
			found = pkg
		}
	}
	return found, member, nil
}

// imported returns the package that this one imports as path.
func (p *printer) imported(path string) *types.Package {
	for _, imp := range p.Pkg().Imports() {
		if imp.Path() == path {
			return imp
		}
	}
	return nil
}
