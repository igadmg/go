// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strconv"

	"cmd/compile/internal/syntax"
)

// addImport imports path into f under a name made from base that no import
// of f uses, and returns the name. The locals of generated code shadow no
// import: Plan.Generate prefixes them (D70).
func addImport(f *syntax.File, path, base string) string {
	used := make(map[string]bool)
	for _, d := range f.DeclList {
		imp, ok := d.(*syntax.ImportDecl)
		if !ok || imp.Path == nil {
			continue
		}
		if imp.LocalPkgName != nil {
			used[imp.LocalPkgName.Value] = true
		} else if p, err := strconv.Unquote(imp.Path.Value); err == nil {
			used[lastElem(p)] = true
		}
	}
	alias := base
	for i := 2; used[alias]; i++ {
		alias = base + "_" + strconv.Itoa(i)
	}
	imp := &syntax.ImportDecl{
		Path:         &syntax.BasicLit{Value: strconv.Quote(path), Kind: syntax.StringLit},
		LocalPkgName: syntax.NewName(syntax.Pos{}, alias),
	}
	f.DeclList = append([]syntax.Decl{imp}, f.DeclList...)
	return alias
}

func lastElem(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[i+1:]
		}
	}
	return path
}
