// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	pathpkg "path"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"cmd/compile/internal/syntax"
)

// packageNames resolves the name the package of an import path declares,
// from export data; the noder sets it (SetPackageNames).
var packageNames func(path string) (string, bool)

// SetPackageNames sets how PackageName learns the name a package declares.
func SetPackageNames(fn func(path string) (string, bool)) { packageNames = fn }

// PackageName returns the name the package of path declares: the name an
// import of path without an alias brings in. Without export data it is the
// name goimports assumes: the last path element, or the one before a major
// version element (v2), without a "go-" prefix, cut at the first character
// that cannot be in a name (yaml.v3, go-json).
func PackageName(path string) string {
	if packageNames != nil {
		if name, ok := packageNames(path); ok && name != "" {
			return name
		}
	}
	base := pathpkg.Base(path)
	if len(base) > 1 && base[0] == 'v' {
		if _, err := strconv.Atoi(base[1:]); err == nil {
			if dir := pathpkg.Dir(path); dir != "." {
				base = pathpkg.Base(dir)
			}
		}
	}
	base = strings.TrimPrefix(base, "go-")
	if i := strings.IndexFunc(base, func(r rune) bool {
		return !(r == '_' || '0' <= r && r <= '9' || unicode.IsLetter(r))
	}); i >= 0 {
		base = base[:i]
	}
	return base
}

// ImportAlias returns the alias generated code should use for an imported
// package. defaultName is used when the import has no explicit alias; if it
// is empty, the package's name (PackageName).
//
// It returns false if the package is not imported in f, or if it is imported
// as "." or "_" (generated code cannot refer to it by name).
func ImportAlias(f *syntax.File, path, defaultName string) (string, bool) {
	return ImportsOf(f).Alias(path, defaultName)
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

// Shapes is implemented by an Imports that knows what a save writes for a
// value of a type, as the compiler's does (D102).
type Shapes interface {
	// FieldShapes describes the fields of the struct type name of the
	// package being compiled, in order. It returns nil if there is no such
	// type; a field whose type is not known yet is the zero FieldShape.
	FieldShapes(name string) []FieldShape
	// Shape describes the named type of an imported package.
	Shape(path, name string) (string, bool)
}

// FieldShape is the type of a struct field: its name, the same however a
// file spells it, and its shape, the same for every type whose saved data is
// the same.
type FieldShape struct {
	Type  string
	Shape string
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
	// Alias is, for an alias, the type it stands for as Go source, its
	// packages qualified by the local names of AliasImports (R24). A
	// generator walks it as a type of its own package: an alias declares
	// no methods. Empty for a defined type, a generic alias, and an alias
	// that reaches an unexported field of a struct literal type.
	Alias        string
	AliasImports map[string]string // qualifier in Alias -> import path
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

// Generated code names an imported package by a marker, not by the name
// the file imports it by: a local of generated code may have that name
// (import c "ecs" and a receiver c). Plan.Generate prefixes the locals of
// generated functions first and then replaces every marker with the
// import's name (D70), so a name of generated code is never ambiguous.
const codeMarkerPrefix = "_gone_pkg_"

var codeMarkers struct {
	sync.Mutex
	index map[codeAlias]int
	list  []codeAlias
}

type codeAlias struct{ path, name string }

func codeMarker(path, defaultName string) string {
	codeMarkers.Lock()
	defer codeMarkers.Unlock()
	if codeMarkers.index == nil {
		codeMarkers.index = make(map[codeAlias]int)
	}
	k := codeAlias{path, defaultName}
	i, ok := codeMarkers.index[k]
	if !ok {
		i = len(codeMarkers.list)
		codeMarkers.index[k] = i
		codeMarkers.list = append(codeMarkers.list, k)
	}
	return codeMarkerPrefix + strconv.Itoa(i)
}

// CodeAlias is ImportAlias for generated code: the name generated code
// writes for package path, which f imports by a name. It is a marker that
// Plan.Generate (or ResolveCodeAliases) replaces with that name.
func CodeAlias(f *syntax.File, path, defaultName string) (string, bool) {
	if _, ok := ImportAlias(f, path, defaultName); !ok {
		return "", false
	}
	return codeMarker(path, defaultName), true
}

// ResolveOutputs resolves the CodeAlias and Outer markers of a generator's
// outputs, as Plan.Generate does; for tests that call a generator directly.
func ResolveOutputs(outs []Output) {
	for _, out := range outs {
		for _, d := range out.Decls {
			if d != nil {
				stripOuter(d)
				ResolveCodeAliases(d, out.File)
			}
		}
	}
}

// ResolveCodeAliases replaces the CodeAlias markers in d, a declaration
// generated for file f, with the names f imports the packages by. A marker
// of a package f does not import by a name is left: the compiler reports it.
func ResolveCodeAliases(d syntax.Decl, f *syntax.File) {
	syntax.Inspect(d, func(n syntax.Node) bool {
		name, ok := n.(*syntax.Name)
		if !ok || !strings.HasPrefix(name.Value, codeMarkerPrefix) {
			return true
		}
		i, err := strconv.Atoi(name.Value[len(codeMarkerPrefix):])
		if err != nil {
			return true
		}
		codeMarkers.Lock()
		var k codeAlias
		if i < len(codeMarkers.list) {
			k = codeMarkers.list[i]
		}
		codeMarkers.Unlock()
		if alias, ok := ImportAlias(f, k.path, k.name); ok {
			name.Value = alias
		}
		return true
	})
}
