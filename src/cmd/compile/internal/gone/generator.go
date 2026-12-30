// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"cmd/compile/internal/syntax"
)

// Mode describes how a generator is triggered.
type Mode uint8

const (
	// ModeAnnotation generators live on struct tags and doc comments. They
	// do not introduce new syntax and never require parser hooks. This is
	// the mode used by gog, lazy and net.
	ModeAnnotation Mode = 1 << iota

	// ModeSyntax generators participate in GONE lowering and receive Specs.
	// This is the mode used by the ECS language.
	ModeSyntax
)

func (m Mode) String() string {
	switch m {
	case ModeAnnotation:
		return "annotation"
	case ModeSyntax:
		return "syntax"
	case ModeAnnotation | ModeSyntax:
		return "annotation+syntax"
	default:
		return "none"
	}
}

// Generator is implemented by packages under gen/.
//
// Implementations must be deterministic and must not touch the file system,
// but for the state files of gen/ecs (0.gone_schema.json, 0.gone_meta.json).
type Generator interface {
	// Name is a stable identifier used in diagnostics and golden tests.
	Name() string

	// Modes reports the modes the generator supports. ECS supports both:
	// ModeSyntax for entities, queries and worlds, ModeAnnotation for a
	// package that declares only event types or components with a DTO.
	Modes() Mode

	// Applicable is a cheap, side-effect-free check for annotation work in
	// files. Syntax-only generators return false.
	Applicable(files []*syntax.File) bool

	// Generate returns declarations to add to the package. It must not
	// write files or mutate the AST directly; all mutations of
	// File.DeclList are done by the caller. Use Context.Embed for
	// generated embeds.
	Generate(ctx *Context, sink Sink) ([]Output, error)
}

// Output is a set of declarations produced for one source file.
//
// A generator may return declarations for several files; the caller appends
// them to File.DeclList in order and records them in Plan.Generated.
type Output struct {
	File  *syntax.File
	Decls []syntax.Decl
}

// Context is passed to generators.
type Context struct {
	// Files is the parsed package.
	Files []*syntax.File

	// Specs are GONE declarations in this package. It is empty for a
	// package that uses only annotations.
	Specs []*Spec

	// PkgPath is the import path of the package being compiled.
	PkgPath string

	// PkgDir is the source directory of the package, or empty (Plan.PkgDir).
	PkgDir string

	// DumpOnly is set for -gone-dump-gen builds. Generators must not write
	// source-tree artifacts (schema manifest, package meta) then: a dump must
	// leave the tree as it found it.
	DumpOnly bool

	// ReadOnly is set for packages outside the main modules (Plan.ReadOnly).
	// Generators must not write source-tree artifacts then.
	ReadOnly bool

	// Test is set when some GONE declaration is not seen by go build (see
	// Plan.Test). Generators must not write source-tree artifacts then.
	Test bool

	// Imports reads the export data of imported packages. It may be nil
	// (unit tests); a generator that needs it reports an error then.
	Imports Imports

	// Checked is Plan.Checked.
	Checked func(f func())
}

// AfterCheck runs f once the package has passed the type check, and never if
// it does not pass. Generators run before the check, on declarations that may
// name types which do not exist (yet): what they record for later builds from
// those declarations must wait for it (D113).
func (ctx *Context) AfterCheck(f func()) {
	if ctx.Checked == nil {
		f() // a unit test
		return
	}
	ctx.Checked(f)
}

// Embed adds an embedded field of type fieldName to the named package-level
// type, if it is not embedded already.
//
// Generators whose generated type must be embedded in a user type call this
// instead of mutating the AST directly. It runs during generation, before the
// type check, so the user's source does not need to mention the
// generated type. It returns false if the type declaration is not found or is
// not a struct.
func (ctx *Context) Embed(typeName, fieldName string) bool {
	for _, f := range ctx.Files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			td, ok := d.(*syntax.TypeDecl)
			if !ok || td.Name == nil || td.Name.Value != typeName {
				continue
			}
			st, ok := td.Type.(*syntax.StructType)
			if !ok {
				return false
			}
			for _, fld := range st.FieldList {
				if fld == nil || fld.Name != nil {
					continue
				}
				if n, ok := fld.Type.(*syntax.Name); ok && n.Value == fieldName {
					return true
				}
			}
			st.FieldList = append(st.FieldList, syntax.NewField(td.Pos(), nil, syntax.NewName(td.Pos(), fieldName)))
			return true
		}
	}
	return false
}

var generators []Generator

// Register adds a generator to the compiler-wide set.
//
// All registrations are in the init function of noder/gone.hook.go, so the
// active set and its order are visible in one place. It must happen before the
// first NewPlan call.
func Register(g Generator) {
	if g == nil {
		panic("gone: Register(nil)")
	}
	if g.Name() == "" {
		panic("gone: generator with empty name")
	}
	// The locals of a generator are _gone_<name>_<x> (LocalPrefix): a
	// name of the markers would make them markers (R36).
	switch g.Name() {
	case "pkg", "outer":
		panic("gone: generator name " + g.Name() + " is reserved")
	}
	for _, old := range generators {
		if old.Name() == g.Name() {
			panic("gone: duplicate generator " + g.Name())
		}
	}
	generators = append(generators, g)
}

// Generators returns a copy of the registered generators, in registration
// order.
func Generators() []Generator {
	out := make([]Generator, len(generators))
	copy(out, generators)
	return out
}
