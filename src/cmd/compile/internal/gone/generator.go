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
// Implementations must be deterministic and must not touch the file system.
type Generator interface {
	// Name is a stable identifier used in diagnostics and golden tests.
	Name() string

	// Modes reports the modes the generator supports. ECS supports both
	// during migration: annotated structs and GONE declarations must
	// produce the same specs.
	Modes() Mode

	// Applicable is a cheap, side-effect-free check for annotation work in
	// files. Syntax-only generators return false.
	Applicable(files []*syntax.File) bool

	// NeedsTypes reports whether Generate needs a shallow type check.
	NeedsTypes() bool

	// Generate returns declarations to add to the package. It must not
	// write files or mutate the AST in place; all mutations of
	// File.DeclList are done by the caller.
	Generate(ctx *Context, sink Sink) ([]syntax.Decl, error)
}

// Context is passed to generators.
type Context struct {
	// Files is the parsed package.
	Files []*syntax.File

	// Specs are GONE declarations in this package. It is empty for a
	// package that uses only annotations.
	Specs []*Spec

	// Oracle is nil unless at least one generator requested types.
	Oracle Oracle
}

var generators []Generator

// Register adds a generator to the compiler-wide set.
//
// Registration is explicit, from noder/gone.hook.go, so that the active set is
// visible in one place. It must happen before the first NewPlan call.
func Register(g Generator) {
	if g == nil {
		panic("gone: Register(nil)")
	}
	if g.Name() == "" {
		panic("gone: generator with empty name")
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
