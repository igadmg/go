// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"strconv"

	"cmd/compile/internal/syntax"
)

// ImportAlias returns the alias generated code should use for an imported
// package. defaultName is used when the import has no explicit alias.
//
// It returns false if the package is not imported in f, or if it is imported
// as "." or "_" (generated code cannot refer to it by name).
func ImportAlias(f *syntax.File, path, defaultName string) (string, bool) {
	if f == nil {
		return "", false
	}
	for _, d := range f.DeclList {
		imp, ok := d.(*syntax.ImportDecl)
		if !ok || imp.Path == nil {
			continue
		}
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil || p != path {
			continue
		}
		if imp.LocalPkgName == nil {
			return defaultName, true
		}
		switch imp.LocalPkgName.Value {
		case ".", "_":
			return "", false
		default:
			return imp.LocalPkgName.Value, true
		}
	}
	return "", false
}
