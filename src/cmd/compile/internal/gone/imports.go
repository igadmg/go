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

// Imports resolves declarations of imported packages from their export data.
// The ECS generator uses it for a base entity declared in another package
// and for the components embedded in imported components (D35).
//
// It is available without a shallow type check of the package being
// compiled: only dependencies are read.
type Imports interface {
	// Struct describes the named struct type name of package path, as
	// the compiled package (after GONE lowering and generation) declares
	// it. The second result is false if it is not a struct type.
	Struct(path, name string) (*ImportedStruct, bool)
}

// NamedTypes is implemented by an Imports that sees the types of imported
// packages, as the compiler's does. It describes any named type, not only a
// struct, from its types rather than from type strings (R12).
type NamedTypes interface {
	// Named describes the named type name of package path. The second
	// result is false if there is none.
	Named(path, name string) (ImportedNamed, bool)
}

// ImportedNamed is what a generator needs of an imported named type.
type ImportedNamed struct {
	// Methods are the names of the methods declared on the type, sorted.
	Methods []string
	// HoldsRefs reports a value that holds ecs ids the way EcsRemapIds
	// follows them: the type has EcsRemapIds and EcsCloneIds, or an
	// ecs.Ref, or a type that has both, is reached through fields (all of
	// them), pointers, slices, arrays and maps. Functions, channels,
	// interfaces, type parameters and a raw ecs.Id are not followed (D60,
	// D64).
	HoldsRefs bool
}

// HasMethod reports whether the type declares the method name.
func (n ImportedNamed) HasMethod(name string) bool {
	for _, m := range n.Methods {
		if m == name {
			return true
		}
	}
	return false
}

// ImportedStruct is the field list of an imported named struct type.
type ImportedStruct struct {
	PkgName string // name of the declaring package
	Fields  []ImportedField
	// Methods are the names of the methods declared on the type (value
	// and pointer receivers), sorted. A generator checks with them that a
	// type of another package has a method it calls (D62).
	Methods []string
}

// HasMethod reports whether the type declares the method name.
func (s *ImportedStruct) HasMethod(name string) bool {
	for _, m := range s.Methods {
		if m == name {
			return true
		}
	}
	return false
}

// ImportedPackage is a package named by an imported field's type.
type ImportedPackage struct {
	Path string
	Name string
}

// ImportedField is one field of an ImportedStruct.
type ImportedField struct {
	Name     string
	Embedded bool
	Exported bool
	Tag      string // unquoted struct tag
	// Type is the field's Go type with package paths as qualifiers
	// ("github.com/x/y.T"), for generators that must name it. Builtin types
	// have no qualifier. TypePackages are the packages named by Type, in
	// order; a generator can add their imports.
	Type         string
	TypePackages []ImportedPackage
	// Pointer reports a *T field; TypePath and TypeName name T when it is
	// a non-generic named type, and are empty otherwise.
	Pointer     bool
	TypePath    string
	TypePkgName string
	TypeName    string
}
