// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// Generator is the first, deliberately small ECS generator.
//
// It turns each `type X entity { ... }` declaration into a typed entity
// storage:
//
//	type XStorage struct{ items []*X }
//	func NewXStorage() *XStorage
//	func (s *XStorage) Create() *X
//	func (s *XStorage) Each(func(*X))
//	func (s *XStorage) Len() int
//	func (s *XStorage) Reset()
//
// Components are ordinary lowered structs and are accessed through the entity
// fields for now. Queries parse and lower but are not generated yet; this is
// the first vertical slice of the ECS port, not the final storage engine.
type Generator struct{}

// New returns the ECS generator.
func New() *Generator { return &Generator{} }

func (*Generator) Name() string { return "ecs" }

func (*Generator) Modes() gone.Mode { return gone.ModeSyntax }

func (*Generator) Applicable([]*syntax.File) bool { return false }

func (*Generator) NeedsTypes() bool { return false }

func (*Generator) Generate(ctx *gone.Context, sink gone.Sink) ([]gone.Output, error) {
	var outputs []gone.Output

	for _, spec := range ctx.Specs {
		if spec == nil || spec.Kind != syntax.GoneEntity {
			continue
		}
		if spec.File == nil {
			sink.Errorf(spec.Pos(), "ecs: entity %q has no source file", spec.Name())
			continue
		}

		src := render(spec)
		decls, err := gone.ParseGenerated(src)
		if err != nil {
			return nil, fmt.Errorf("ecs: generated storage for %s: %w", spec.Name(), err)
		}
		outputs = append(outputs, gone.Output{File: spec.File, Decls: decls})
	}

	return outputs, nil
}

func render(spec *gone.Spec) string {
	name := spec.Name()
	pkg := "p"
	if spec.File != nil && spec.File.PkgName != nil {
		pkg = spec.File.PkgName.Value
	}

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	line(spec.Pos(), &b)

	fmt.Fprintf(&b, "type %sStorage struct {\n\titems []*%s\n}\n\n", name, name)
	fmt.Fprintf(&b, "func New%sStorage() *%sStorage {\n\treturn &%sStorage{}\n}\n\n", name, name, name)
	fmt.Fprintf(&b, "func (s *%sStorage) Create() *%s {\n", name, name)
	fmt.Fprintf(&b, "\te := &%s{}\n", name)
	b.WriteString("\te.Id = len(s.items) + 1\n")
	b.WriteString("\ts.items = append(s.items, e)\n\treturn e\n}\n\n")
	fmt.Fprintf(&b, "func (s *%sStorage) Each(fn func(*%s)) {\n", name, name)
	b.WriteString("\tfor _, e := range s.items {\n\t\tfn(e)\n\t}\n}\n\n")
	fmt.Fprintf(&b, "func (s *%sStorage) Len() int {\n\treturn len(s.items)\n}\n\n", name)
	fmt.Fprintf(&b, "func (s *%sStorage) Reset() {\n\ts.items = s.items[:0]\n}\n\n", name)

	return b.String()
}

func line(pos syntax.Pos, b *strings.Builder) {
	if !pos.IsKnown() || pos.Base() == nil {
		return
	}
	name := pos.RelFilename()
	if name == "" {
		return
	}
	fmt.Fprintf(b, "//line %s:%d\n", name, pos.Line())
}
