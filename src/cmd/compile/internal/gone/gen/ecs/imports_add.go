// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strconv"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// addImport imports path into f under the name _gone__<name>, where name is
// the package's name (name, or PackageName if empty), and returns that
// name. Names starting with _gone_ belong to generated code (D70), so the
// import clashes with no import of f and no name of the package: not with
// a var json of the package, nor with an unaliased import of another
// package that declares the same name (O9). The second underscore keeps it
// apart from the locals _gone_<generator>_<x> and the markers: package
// ecs_c is not the receiver _gone_ecs_c (R36). Two added packages of the
// same name get _gone__<name>, _gone__<name>_2, ...
func addImport(f *syntax.File, path, name string) string {
	if name == "" {
		name = gone.PackageName(path)
	}
	used := make(map[string]bool)
	for _, d := range f.DeclList {
		if imp, ok := d.(*syntax.ImportDecl); ok && imp.LocalPkgName != nil {
			used[imp.LocalPkgName.Value] = true
		}
	}
	base := "_gone__" + name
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
