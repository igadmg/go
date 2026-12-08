// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"strconv"

	"cmd/compile/internal/syntax"
)

// FileImport is one import declaration of a file.
type FileImport struct {
	Path string // the unquoted import path
	Name string // the explicit name ("." and "_" included), or ""
	Decl *syntax.ImportDecl
}

// LocalName is the name the file refers to the package by: the explicit
// name, or the name the package declares (PackageName). It is "." or "_"
// for such imports.
func (i FileImport) LocalName() string {
	if i.Name != "" {
		return i.Name
	}
	return PackageName(i.Path)
}

// FileImports are the import declarations of one file, in order. Lowering
// and the generators look imports up through it (C3), so a path is
// unquoted, and an unaliased import named, the same way everywhere. It is a
// snapshot: an import added to the file later is not in it.
type FileImports []FileImport

// ImportsOf returns the import declarations of f; nil for a nil f. A
// declaration whose path does not unquote is left out.
func ImportsOf(f *syntax.File) FileImports {
	if f == nil {
		return nil
	}
	var out FileImports
	for _, d := range f.DeclList {
		imp, ok := d.(*syntax.ImportDecl)
		if !ok || imp.Path == nil {
			continue
		}
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		name := ""
		if imp.LocalPkgName != nil {
			name = imp.LocalPkgName.Value
		}
		out = append(out, FileImport{Path: path, Name: name, Decl: imp})
	}
	return out
}

// ByPath returns the first import of path.
func (fi FileImports) ByPath(path string) (FileImport, bool) {
	for _, i := range fi {
		if i.Path == path {
			return i, true
		}
	}
	return FileImport{}, false
}

// PathOf returns the path of the package the file refers to as name: an
// explicit name first matches, else the declared name of an unaliased
// import.
func (fi FileImports) PathOf(name string) (string, bool) {
	for _, i := range fi {
		if i.Name != "" {
			if i.Name == name {
				return i.Path, true
			}
			continue
		}
		if PackageName(i.Path) == name {
			return i.Path, true
		}
	}
	return "", false
}

// Alias returns the name generated code uses for path: the explicit name,
// or for an unaliased import defaultName (the package's name if empty). It
// is false when path is not imported, or only as "." or "_": generated code
// cannot name it.
func (fi FileImports) Alias(path, defaultName string) (string, bool) {
	i, ok := fi.ByPath(path)
	if !ok {
		return "", false
	}
	switch i.Name {
	case "":
		if defaultName == "" {
			return PackageName(path), true
		}
		return defaultName, true
	case ".", "_":
		return "", false
	}
	return i.Name, true
}

// ExplicitNames returns the explicit names of the imports.
func (fi FileImports) ExplicitNames() map[string]bool {
	names := make(map[string]bool, len(fi))
	for _, i := range fi {
		if i.Name != "" {
			names[i.Name] = true
		}
	}
	return names
}
