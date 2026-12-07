// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// Generated code declares short local names: receivers, parameters, loop
// variables (c, fn, loc, k0, ...). Such a name shadows a package-level name
// of the same spelling in the generated function, and generated code names
// two kinds of package-level things: imported packages and the types of
// world data. So (R10, D69):
//
//   - an import whose name is one of them is not used by generated code:
//     importAlias adds a second import of the package under a free name;
//   - a type of world data (an entity, a component, a type a component
//     holds) named like one of them is an error.

import (
	"regexp"
	"strconv"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// reservedNames are the local names generated code declares.
var reservedNames = map[string]bool{
	"all": true, "b": true, "block": true, "blocks": true, "c": true,
	"commit": true, "commits": true, "d": true, "dec": true, "e": true,
	"enc": true, "err": true, "filter": true, "fn": true, "i": true,
	"id": true, "ids": true, "j": true, "loc": true, "m": true, "n": true,
	"name": true, "ok": true, "perm": true, "q": true, "r": true,
	"remap": true, "restored": true, "rs": true, "s": true, "saved": true,
	"seen": true, "size": true, "st": true, "u": true, "v": true, "w": true,
	"world": true, "x": true, "yield": true,
}

// reservedNumbered matches the numbered local names: per nesting depth or
// per column.
var reservedNumbered = regexp.MustCompile(`^(i|k|v|m|p|s|present|vals)[0-9]+$`)

// reservedLocal reports whether generated code may declare name locally.
func reservedLocal(name string) bool {
	return reservedNames[name] || reservedNumbered.MatchString(name)
}

// importAlias is gone.ImportAlias for generated code: the name f imports
// path by, unless a local of generated code could shadow it; then path is
// imported once more under a free name, which is returned.
func importAlias(f *syntax.File, path, defaultName string) (string, bool) {
	alias, ok := gone.ImportAlias(f, path, defaultName)
	if !ok || !reservedLocal(alias) {
		return alias, ok
	}
	// Imported under a free name too (a second import, added before)?
	for _, d := range f.DeclList {
		imp, ok := d.(*syntax.ImportDecl)
		if !ok || imp.Path == nil || imp.LocalPkgName == nil || reservedLocal(imp.LocalPkgName.Value) {
			continue
		}
		if p, err := strconv.Unquote(imp.Path.Value); err == nil && p == path {
			return imp.LocalPkgName.Value, true
		}
	}
	base := defaultName
	if base == "" {
		base = lastElem(path)
	}
	return addImport(f, path, base), true
}

// addImport imports path into f under a name made from base that no
// import of f uses and no generated local shadows, and returns the name.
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
	if reservedLocal(alias) {
		alias = base + "_"
	}
	for i := 2; used[alias] || reservedLocal(alias); i++ {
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
