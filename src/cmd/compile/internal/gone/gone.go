// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"cmp"
	"slices"
	"strings"

	"cmd/compile/internal/syntax"
)

// enabled is a compile-time switch for the whole front-end. A future compiler
// flag (-gone) will be able to turn it off at run time; the constant keeps the
// M0 build honest.
const enabled = true

// Enabled reports whether the GONE front-end should run at all.
func Enabled() bool { return enabled }

// Sink receives diagnostics produced by lowering and generators.
//
// The compiler integration implements it on top of base.ErrorfAt with a posMap
// so that positions in the original source are preserved.
type Sink interface {
	Errorf(pos syntax.Pos, format string, args ...any)
}

// Warner is a Sink that also takes warnings: diagnostics that do not fail
// the build. The compiler prints them with its errors.
type Warner interface {
	Warnf(pos syntax.Pos, format string, args ...any)
}

// Warnf reports a warning to s; a Sink that is not a Warner drops it.
func Warnf(s Sink, pos syntax.Pos, format string, args ...any) {
	if w, ok := s.(Warner); ok {
		w.Warnf(pos, format, args...)
	}
}

// Plan is the GONE state of one package.
//
// It is created after all files of the package have been parsed, and before
// types2 runs. A Plan is cheap to create for packages that use neither GONE
// declarations nor annotations: NewPlan returns an empty plan and the
// compiler proceeds exactly as upstream.
type Plan struct {
	// Files is the parsed package, in compiler order.
	Files []*syntax.File

	// Specs are GONE declarations found in Files, sorted by name.
	Specs []*Spec

	// PkgPath is the import path of the package being compiled.
	PkgPath string

	// PkgDir is the source directory of the package (-gone-pkgdir, passed
	// by cmd/go), where the ECS state files are kept. Empty: the directory
	// of the first declaration's file, which is wrong for a file that cmd/go
	// copied to its work directory (cgo, -overlay).
	PkgDir string

	// DumpOnly marks a build whose only goal is a dump (-gone-dump-gen).
	// Such a build must not rewrite the source-tree schema and meta files.
	DumpOnly bool

	// ReadOnly marks a package whose source tree is not the user's to
	// change (-gone-state-readonly, set by cmd/go for packages outside the
	// main modules: dependencies, vendor, the module cache). The state
	// files are read, never written.
	ReadOnly bool

	// Test marks GONE declarations that go build does not see: one is in a
	// test file, or the package is an external p_test. cmd/go rejects
	// _test.gone files, so this guards direct compiler invocations. Such a build
	// shares the directory, and so the schema and meta files, of the
	// package proper, and must not rewrite them (DF2): they describe the
	// package as go build sees it. The test variant of a package whose
	// test files declare nothing GONE sees the same declarations as go
	// build and may write them. Set by NewPlan.
	Test bool

	// Imports reads imported packages for generators; nil in tests that
	// do not set it.
	Imports Imports

	generators []Generator
	generated  []syntax.Decl
}

// NewPlan scans files for GONE declarations and annotation-triggered
// generators.
//
// The scan is intentionally shallow: top-level declarations only. It must not
// build type information, mutate the AST, or do work proportional to the
// number of expressions in function bodies.
func NewPlan(files []*syntax.File) *Plan {
	p := &Plan{Files: files}
	p.Specs = collectSpecs(files)
	p.Test = testOnly(files, p.Specs)

	for _, g := range generators {
		if g == nil {
			continue
		}
		modes := g.Modes()
		if modes&ModeSyntax != 0 && len(p.Specs) > 0 {
			p.generators = append(p.generators, g)
			continue
		}
		if modes&ModeAnnotation != 0 && g.Applicable(files) {
			p.generators = append(p.generators, g)
		}
	}

	return p
}

// testOnly reports GONE declarations that go build does not compile: the
// package is an external p_test, or a spec is in a test file.
func testOnly(files []*syntax.File, specs []*Spec) bool {
	for _, f := range files {
		if f != nil && f.PkgName != nil && strings.HasSuffix(f.PkgName.Value, "_test") {
			return true
		}
	}
	for _, s := range specs {
		if s != nil && isTestFile(s.File) {
			return true
		}
	}
	return false
}

func isTestFile(f *syntax.File) bool {
	if f == nil || f.Pos().Base() == nil {
		return false
	}
	name := f.Pos().FileBase().Filename()
	return strings.HasSuffix(name, "_test.go") || strings.HasSuffix(name, "_test"+GoneFileExt)
}

// SetPkgPath records the import path of the package being compiled.
//
// A main package is always recorded as "main". cmd/go compiles it with
// -p main for go build/run, but with its real import path for go test
// (the package is then built as a library). GONE names (schema manifest,
// package meta, registered type names, save headers) must not depend on
// which of the two builds ran, or go test would rewrite the manifest of a
// main package and a test binary could not load the program's saves.
func (p *Plan) SetPkgPath(path string) {
	if p == nil {
		return
	}
	for _, f := range p.Files {
		if f != nil && f.PkgName != nil && f.PkgName.Value == "main" {
			path = "main"
			break
		}
	}
	p.PkgPath = path
}

// Empty reports whether there is nothing for GONE to do in this package.
func (p *Plan) Empty() bool {
	return p == nil || (len(p.Specs) == 0 && len(p.generators) == 0)
}

// Lower performs syntax-only lowering of GONE declarations.
//
// It runs before any type checking, so it may only use the syntax tree. For a
// plain Go package it is not called at all.
func (p *Plan) Lower(sink Sink) {
	if p == nil {
		return
	}
	p.lower(sink)
}

// Generate runs the active generators, appends their declarations to the
// target files, and records them for dumps. Generators see syntax and the
// imported packages (Context.Imports), not types2 of the package itself.
func (p *Plan) Generate(sink Sink) {
	if p == nil {
		return
	}

	ctx := &Context{
		Files:    p.Files,
		Specs:    p.Specs,
		PkgPath:  p.PkgPath,
		PkgDir:   p.PkgDir,
		DumpOnly: p.DumpOnly,
		ReadOnly: p.ReadOnly,
		Test:     p.Test,
		Imports:  p.Imports,
	}

	p.checkReservedNames(sink)
	declared := p.topLevelNames()
	// Methods the user wrote win over generated ones with the same receiver
	// type and name (as in gogen): the generated method is skipped. Two
	// generators producing the same method is still an error.
	userMethods := p.methodKeys()
	generatedMethods := make(map[string]bool)

	for _, g := range p.generators {
		outputs, err := g.Generate(ctx, sink)
		if err != nil {
			goneErrorf(sink, firstFilePos(p.Files), "%s: %v", g.Name(), err)
			continue
		}

		prefix := LocalPrefix(g.Name())
		for _, out := range outputs {
			if out.File == nil {
				goneErrorf(sink, firstFilePos(p.Files), "%s: generated declarations without a target file", g.Name())
				continue
			}
			for _, d := range out.Decls {
				if d == nil {
					continue
				}
				// The locals of generated functions shadow no name of
				// the package; the packages generated code names are
				// put in after them (D70).
				PrefixLocals(d, prefix)
				ResolveCodeAliases(d, out.File)
				if key, ok := methodKey(d); ok {
					if userMethods[key] {
						continue
					}
					if generatedMethods[key] {
						goneErrorf(sink, d.Pos(), "%s: method %s is already generated", g.Name(), key)
						continue
					}
					generatedMethods[key] = true
					out.File.DeclList = append(out.File.DeclList, d)
					p.generated = append(p.generated, d)
					continue
				}
				names := topLevelNames(d)
				duplicate := false
				for _, name := range names {
					if declared[name] {
						duplicate = true
						break
					}
				}
				if duplicate {
					goneErrorf(sink, d.Pos(), "%s: declaration %q already exists", g.Name(), names[0])
					continue
				}
				for _, name := range names {
					declared[name] = true
				}
				out.File.DeclList = append(out.File.DeclList, d)
				p.generated = append(p.generated, d)
			}
		}
	}
}

// topLevelNames returns the package-level names declared by pkg files.
func (p *Plan) topLevelNames() map[string]bool {
	names := make(map[string]bool)
	for _, f := range p.Files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			for _, name := range topLevelNames(d) {
				names[name] = true
			}
		}
	}
	return names
}

// ReservedPrefix starts every name generated code declares: locals
// (LocalPrefix), imports the generators add, operator helpers and the
// markers of CodeAlias and Outer (D70).
const ReservedPrefix = "_gone_"

// checkReservedNames reports a name with ReservedPrefix declared in a .gone
// file: an import name, a package-level name or a method. It could clash
// with a name generated code declares or be taken for a marker (R36).
// Plain .go files are not checked: external generators and
// -gone-materialize write theirs with such names.
func (p *Plan) checkReservedNames(sink Sink) {
	check := func(n *syntax.Name) {
		if n != nil && strings.HasPrefix(n.Value, ReservedPrefix) {
			goneErrorf(sink, n.Pos(), "%s: names starting with %s are reserved for generated code (D70)", n.Value, ReservedPrefix)
		}
	}
	for _, f := range p.Files {
		if !IsGoneSource(f) {
			continue
		}
		for _, d := range f.DeclList {
			switch d := d.(type) {
			case *syntax.ImportDecl:
				check(d.LocalPkgName)
			case *syntax.ConstDecl:
				for _, n := range d.NameList {
					check(n)
				}
			case *syntax.VarDecl:
				for _, n := range d.NameList {
					check(n)
				}
			case *syntax.TypeDecl:
				check(d.Name)
			case *syntax.FuncDecl:
				check(d.Name)
			}
		}
	}
}

// methodKeys returns "Type.Method" for every method declared in the package
// files before generation.
func (p *Plan) methodKeys() map[string]bool {
	keys := make(map[string]bool)
	for _, f := range p.Files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			if key, ok := methodKey(d); ok {
				keys[key] = true
			}
		}
	}
	return keys
}

// methodKey returns "Type.Method" for a method declaration. The receiver
// type is taken syntactically: T, *T, T[P], *T[P] and parenthesized forms.
func methodKey(d syntax.Decl) (string, bool) {
	fd, ok := d.(*syntax.FuncDecl)
	if !ok || fd.Recv == nil || fd.Name == nil {
		return "", false
	}
	t := fd.Recv.Type
	for {
		switch x := t.(type) {
		case *syntax.ParenExpr:
			t = x.X
			continue
		case *syntax.Operation:
			if x.Op == syntax.Mul && x.Y == nil {
				t = x.X
				continue
			}
		case *syntax.IndexExpr:
			t = x.X
			continue
		}
		break
	}
	name, ok := t.(*syntax.Name)
	if !ok {
		return "", false
	}
	return name.Value + "." + fd.Name.Value, true
}

// topLevelNames returns the package-level names introduced by d. Methods and
// imports have no package-level name for duplicate detection here.
func topLevelNames(d syntax.Decl) []string {
	switch d := d.(type) {
	case *syntax.TypeDecl:
		if d.Name != nil {
			return []string{d.Name.Value}
		}
	case *syntax.FuncDecl:
		// init and _ functions declare no package-level name: a package may
		// have any number of them, so a generated init never collides with
		// the user's.
		if d.Name != nil && d.Recv == nil && d.Name.Value != "init" && d.Name.Value != "_" {
			return []string{d.Name.Value}
		}
	case *syntax.VarDecl:
		return valueNames(d.NameList)
	case *syntax.ConstDecl:
		return valueNames(d.NameList)
	}
	return nil
}

// valueNames returns non-blank names declared by a var/const declaration.
// The blank identifier may be repeated and is never a package-level name.
func valueNames(list []*syntax.Name) []string {
	names := make([]string, 0, len(list))
	for _, n := range list {
		if n != nil && n.Value != "_" {
			names = append(names, n.Value)
		}
	}
	return names
}

func firstFilePos(files []*syntax.File) syntax.Pos {
	for _, f := range files {
		if f != nil && f.Pos().IsKnown() {
			return f.Pos()
		}
	}
	return syntax.Pos{}
}

// Generated returns declarations produced by Generate.
func (p *Plan) Generated() []syntax.Decl {
	if p == nil {
		return nil
	}
	return p.generated
}

func collectSpecs(files []*syntax.File) []*Spec {
	var specs []*Spec
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			td, ok := d.(*syntax.TypeDecl)
			if !ok || !td.Gone.IsGone() {
				continue
			}
			specs = append(specs, newSpec(f, td))
		}
	}

	// Keep generation deterministic even if the compiler's file order ever
	// changes. Names are unique in a valid package; Pos is a tie-breaker for
	// the error case only.
	cmpSpec := func(a, b *Spec) int {
		return cmp.Or(
			cmp.Compare(a.Name(), b.Name()),
			cmp.Compare(a.Pos().Line(), b.Pos().Line()),
			cmp.Compare(a.Pos().Col(), b.Pos().Col()),
		)
	}
	slices.SortFunc(specs, cmpSpec)
	return specs
}

func firstSpecPos(specs []*Spec) syntax.Pos {
	if len(specs) == 0 {
		return syntax.Pos{}
	}
	return specs[0].Pos()
}
