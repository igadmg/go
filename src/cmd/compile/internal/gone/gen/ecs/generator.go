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

const (
	runtimePath = "github.com/Mishka-Squat/goecs"
	runtimeName = "ecs"
)

// Generator is the first, deliberately small ECS generator.
//
// Entities get a typed storage:
//
//	type XStorage struct{ items []*X }
//	func NewXStorage() *XStorage
//	func (s *XStorage) Create() *X
//	func (s *XStorage) Each(func(*X))
//	func (s *XStorage) Len() int
//	func (s *XStorage) Reset()
//
// Queries get a typed row storage and one Collect<Entity> method per matching
// entity storage:
//
//	type XQueryStorage struct{ items []XQuery }
//	func (q *XQueryStorage) CollectX(s *XStorage)
//	func (q *XQueryStorage) Each(func(XQuery))
//	func (q *XQueryStorage) Len() int
//	func (q *XQueryStorage) Reset()
//
// Components are ordinary lowered structs. This is still a vertical slice:
// there are no archetype/page storages, registration or descriptors yet.
type Generator struct{}

// New returns the ECS generator.
func New() *Generator { return &Generator{} }

func (*Generator) Name() string { return "ecs" }

func (*Generator) Modes() gone.Mode { return gone.ModeSyntax }

func (*Generator) Applicable([]*syntax.File) bool { return false }

func (*Generator) NeedsTypes() bool { return false }

type entityField struct {
	name    string
	comp    string
	pointer bool
}

type entityMeta struct {
	name   string
	spec   *gone.Spec
	fields []entityField
}

type queryField struct {
	name    string
	comp    string
	pointer bool
}

func (*Generator) Generate(ctx *gone.Context, sink gone.Sink) ([]gone.Output, error) {
	components := make(map[string]bool)
	for _, spec := range ctx.Specs {
		if spec != nil && spec.Kind == syntax.GoneComponent {
			components[spec.Name()] = true
		}
	}

	var entities []*entityMeta
	for _, spec := range ctx.Specs {
		if spec == nil || spec.Kind != syntax.GoneEntity {
			continue
		}
		em := &entityMeta{name: spec.Name(), spec: spec}
		if spec.Struct != nil {
			for _, f := range spec.Struct.FieldList {
				if f == nil || f.Name == nil {
					continue
				}
				name, pointer, ok := typeName(f.Type)
				if !ok || !components[name] {
					continue
				}
				em.fields = append(em.fields, entityField{name: f.Name.Value, comp: name, pointer: pointer})
			}
		}
		entities = append(entities, em)
	}

	var outputs []gone.Output
	for _, spec := range ctx.Specs {
		if spec == nil {
			continue
		}
		switch spec.Kind {
		case syntax.GoneEntity:
			if spec.File == nil {
				sink.Errorf(spec.Pos(), "ecs: entity %q has no source file", spec.Name())
				continue
			}
			alias, ok := gone.ImportAlias(spec.File, runtimePath, runtimeName)
			if !ok {
				sink.Errorf(spec.Pos(), "ecs: entity %s: add import ecs %q", spec.Name(), runtimePath)
				continue
			}
			decls, err := gone.ParseGenerated(renderStorage(spec, alias))
			if err != nil {
				return nil, fmt.Errorf("ecs: generated storage for %s: %w", spec.Name(), err)
			}
			outputs = append(outputs, gone.Output{File: spec.File, Decls: decls})

		case syntax.GoneSystem:
			if spec.File == nil {
				sink.Errorf(spec.Pos(), "ecs: system %q has no source file", spec.Name())
				continue
			}
			alias, ok := gone.ImportAlias(spec.File, runtimePath, runtimeName)
			if !ok {
				sink.Errorf(spec.Pos(), "ecs: system %s: add import ecs %q", spec.Name(), runtimePath)
				continue
			}
			decls, err := gone.ParseGenerated(renderSystem(spec, alias))
			if err != nil {
				return nil, fmt.Errorf("ecs: generated system check for %s: %w", spec.Name(), err)
			}
			outputs = append(outputs, gone.Output{File: spec.File, Decls: decls})

		case syntax.GoneQuery:
			if spec.File == nil {
				sink.Errorf(spec.Pos(), "ecs: query %q has no source file", spec.Name())
				continue
			}
			fields := queryFields(spec, components)
			if len(fields) == 0 {
				continue
			}
			alias, ok := gone.ImportAlias(spec.File, runtimePath, runtimeName)
			if !ok {
				sink.Errorf(spec.Pos(), "ecs: query %s: add import ecs %q", spec.Name(), runtimePath)
				continue
			}
			src, ok := renderQuery(spec, fields, entities, alias, sink)
			if !ok {
				continue
			}
			decls, err := gone.ParseGenerated(src)
			if err != nil {
				return nil, fmt.Errorf("ecs: generated query for %s: %w", spec.Name(), err)
			}
			outputs = append(outputs, gone.Output{File: spec.File, Decls: decls})
		}
	}

	return outputs, nil
}

func renderStorage(spec *gone.Spec, alias string) string {
	name := spec.Name()
	pkg := packageName(spec)

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	line(spec.Pos(), &b)

	fmt.Fprintf(&b, "type %sStorage struct {\n\titems []*%s\n}\n\n", name, name)
	fmt.Fprintf(&b, "func New%sStorage() *%sStorage {\n\treturn &%sStorage{}\n}\n\n", name, name, name)
	fmt.Fprintf(&b, "func (s *%sStorage) Create() *%s {\n", name, name)
	fmt.Fprintf(&b, "\te := &%s{}\n", name)
	fmt.Fprintf(&b, "\te.Id = %s.Id(len(s.items) + 1)\n", alias)
	b.WriteString("\ts.items = append(s.items, e)\n\treturn e\n}\n\n")
	fmt.Fprintf(&b, "func (s *%sStorage) Each(fn func(*%s)) {\n", name, name)
	b.WriteString("\tfor _, e := range s.items {\n\t\tfn(e)\n\t}\n}\n\n")
	fmt.Fprintf(&b, "func (s *%sStorage) Len() int {\n\treturn len(s.items)\n}\n\n", name)
	fmt.Fprintf(&b, "func (s *%sStorage) Reset() {\n\ts.items = s.items[:0]\n}\n\n", name)

	return b.String()
}

func renderSystem(spec *gone.Spec, alias string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(spec))
	line(spec.Pos(), &b)
	fmt.Fprintf(&b, "var _ %s.SystemI = (*%s)(nil)\n", alias, spec.Name())
	return b.String()
}

func renderQuery(spec *gone.Spec, fields []queryField, entities []*entityMeta, alias string, sink gone.Sink) (string, bool) {
	name := spec.Name()
	pkg := packageName(spec)

	type match struct {
		entity *entityMeta
		fields []string // entity field names, aligned with fields
	}
	var matches []match

	for _, em := range entities {
		names := make([]string, len(fields))
		ok := true
		for i, qf := range fields {
			found := ""
			for _, ef := range em.fields {
				if ef.comp != qf.comp || ef.pointer != qf.pointer {
					continue
				}
				found = ef.name
				break
			}
			if found == "" {
				ok = false
				break
			}
			names[i] = found
		}
		if ok {
			matches = append(matches, match{entity: em, fields: names})
		}
	}

	if len(matches) == 0 {
		sink.Errorf(spec.Pos(), "ecs: query %s has no matching entity", name)
		return "", false
	}

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	line(spec.Pos(), &b)

	fmt.Fprintf(&b, "type %sStorage struct {\n\titems []%s\n}\n\n", name, name)
	fmt.Fprintf(&b, "func New%sStorage() *%sStorage {\n\treturn &%sStorage{}\n}\n\n", name, name, name)
	fmt.Fprintf(&b, "func (q *%sStorage) Reset() {\n\tq.items = q.items[:0]\n}\n\n", name)
	fmt.Fprintf(&b, "func (q *%sStorage) Len() int {\n\treturn len(q.items)\n}\n\n", name)
	fmt.Fprintf(&b, "func (q *%sStorage) Each(fn func(%s)) {\n", name, name)
	b.WriteString("\tfor _, row := range q.items {\n\t\tfn(row)\n\t}\n}\n\n")

	for _, m := range matches {
		fmt.Fprintf(&b, "func (q *%sStorage) Collect%s(s *%sStorage) {\n", name, m.entity.name, m.entity.name)
		b.WriteString("\tq.items = q.items[:0]\n")
		fmt.Fprintf(&b, "\ts.Each(func(e *%s) {\n", m.entity.name)

		var conds []string
		for i, qf := range fields {
			if qf.pointer {
				conds = append(conds, fmt.Sprintf("e.%s == nil", m.fields[i]))
			}
		}
		if len(conds) > 0 {
			fmt.Fprintf(&b, "\t\tif %s {\n\t\t\treturn\n\t\t}\n", strings.Join(conds, " || "))
		}

		fmt.Fprintf(&b, "\t\tq.items = append(q.items, %s{\n", name)
		fmt.Fprintf(&b, "\t\t\tQuery: %s.Query{Id: e.Id},\n", alias)
		for i, qf := range fields {
			fmt.Fprintf(&b, "\t\t\t%s: e.%s,\n", qf.name, m.fields[i])
		}
		b.WriteString("\t\t})\n")
		b.WriteString("\t})\n}\n\n")
	}

	return b.String(), true
}

func queryFields(spec *gone.Spec, components map[string]bool) []queryField {
	if spec == nil || spec.Struct == nil {
		return nil
	}
	var fields []queryField
	for _, f := range spec.Struct.FieldList {
		if f == nil || f.Name == nil {
			continue
		}
		name, pointer, ok := typeName(f.Type)
		if !ok || !components[name] {
			continue
		}
		fields = append(fields, queryField{name: f.Name.Value, comp: name, pointer: pointer})
	}
	return fields
}

// typeName returns the local type name of a field type and whether it is a
// pointer. Imported/qualified component types are not supported in this slice.
func typeName(e syntax.Expr) (name string, pointer bool, ok bool) {
	switch t := e.(type) {
	case *syntax.Name:
		return t.Value, false, true
	case *syntax.Operation:
		// Unary *T stores the element type in X and leaves Y nil.
		if t.Op == syntax.Mul && t.Y == nil {
			if n, ok := t.X.(*syntax.Name); ok {
				return n.Value, true, true
			}
		}
	}
	return "", false, false
}

func packageName(spec *gone.Spec) string {
	if spec != nil && spec.File != nil && spec.File.PkgName != nil {
		return spec.File.PkgName.Value
	}
	return "p"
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
