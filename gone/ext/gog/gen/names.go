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

	"gone.ext/sdk"
)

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
		if pkg == nil {
			return name + dot
		}
		q := sdk.Outer(p.qualify(pkg))
		if member {
			return q + "." + name + dot
		}
		return q + dot
	})
	return src, err
}

// packageOf returns the package that name stands for in the file at pos, if
// it may be a qualifier, or else the dot-imported one it is a member of. It
// is nil for any other name.
func (p *printer) packageOf(pos token.Pos, name string, qualifier bool) (found *types.Package, member bool, err error) {
	if p.pkg.Scope().Lookup(name) != nil {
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
	for _, imp := range p.pkg.Imports() {
		if imp.Path() == path {
			return imp
		}
	}
	return nil
}
