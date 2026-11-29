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
	runtimePath = "ecs"
	runtimeName = "ecs"
)

// Generator implements the ECS world generator.
//
// Components are ordinary Go structs. For every entity:
//
//	type Mover entity { ... }
//
// the generator emits a storage type:
//
//	type MoverStorage struct{ items []*Mover }
//	func (s *MoverStorage) New() *Mover
//	func (s *MoverStorage) Enum() func(yield func(*Mover) bool)
//
// A world declaration turns its entity list into storage fields:
//
//	type MainWorld world {
//	    Mover
//	}
//
// lowers to
//
//	type MainWorld struct {
//	    Mover MoverStorage
//	}
//
// so the storage is accessed through the entity name:
//
//	w := new(MainWorld)
//	e := w.Mover.New()
//	for e := range w.Mover.Enum() { ... }
//
// Queries take a storage: q.CollectMover(w.Mover).
type Generator struct{}

// New returns the ECS generator.
func New() *Generator { return &Generator{} }

func (*Generator) Name() string { return "ecs" }

func (*Generator) Modes() gone.Mode { return gone.ModeSyntax }

func (*Generator) Applicable([]*syntax.File) bool { return false }

func (*Generator) NeedsTypes() bool { return false }

type entityField struct {
	name      string
	typeName  string
	pointer   bool
	component bool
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
	special := make(map[string]bool)
	for _, spec := range ctx.Specs {
		if spec != nil {
			special[spec.Name()] = true
		}
	}

	// Components are plain structs. GONE declarations are already lowered by
	// this point, so scan the syntax tree and exclude entity/query/world names.
	structs := make(map[string]bool)
	for _, f := range ctx.Files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			td, ok := d.(*syntax.TypeDecl)
			if !ok || td.Name == nil || special[td.Name.Value] {
				continue
			}
			if _, ok := td.Type.(*syntax.StructType); ok {
				structs[td.Name.Value] = true
			}
		}
	}

	var entities []*entityMeta
	byName := make(map[string]*entityMeta)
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
				if !ok {
					continue
				}
				em.fields = append(em.fields, entityField{
					name:      f.Name.Value,
					typeName:  name,
					pointer:   pointer,
					component: structs[name],
				})
			}
		}
		entities = append(entities, em)
		byName[em.name] = em
	}

	// A world only validates and names its entities; lowering has already
	// turned the body into storage fields.
	for _, spec := range ctx.Specs {
		if spec == nil || spec.Kind != syntax.GoneWorld {
			continue
		}
		seen := make(map[string]bool)
		for _, name := range spec.WorldEntities {
			if seen[name] {
				continue
			}
			seen[name] = true
			if byName[name] == nil {
				sink.Errorf(spec.Pos(), "ecs: world %s lists unknown entity %s", spec.Name(), name)
			}
		}
	}

	var outputs []gone.Output
	for _, em := range entities {
		if em.spec.File == nil {
			sink.Errorf(em.spec.Pos(), "ecs: entity %q has no source file", em.name)
			continue
		}
		alias, ok := gone.ImportAlias(em.spec.File, runtimePath, runtimeName)
		if !ok {
			sink.Errorf(em.spec.Pos(), "ecs: entity %s: add import %q", em.name, runtimePath)
			continue
		}
		decls, err := gone.ParseGenerated(renderStorage(em, alias))
		if err != nil {
			return nil, fmt.Errorf("ecs: generated storage for %s: %w", em.name, err)
		}
		outputs = append(outputs, gone.Output{File: em.spec.File, Decls: decls})
	}

	for _, spec := range ctx.Specs {
		if spec == nil || spec.Kind != syntax.GoneQuery {
			continue
		}
		if spec.File == nil {
			sink.Errorf(spec.Pos(), "ecs: query %q has no source file", spec.Name())
			continue
		}
		fields := queryFields(spec, structs)
		if len(fields) == 0 {
			continue
		}
		alias, ok := gone.ImportAlias(spec.File, runtimePath, runtimeName)
		if !ok {
			sink.Errorf(spec.Pos(), "ecs: query %s: add import %q", spec.Name(), runtimePath)
			continue
		}
		src, ok := renderQuery(spec, fields, entities, alias, sink)
		if !ok {
			continue
		}
		decls, err := gone.ParseGenerated(src)
		if err != nil {
			return nil, fmt.Errorf("ecs: generated query %s: %w", spec.Name(), err)
		}
		outputs = append(outputs, gone.Output{File: spec.File, Decls: decls})
	}

	return outputs, nil
}

func renderStorage(em *entityMeta, alias string) string {
	name := em.name
	storage := gone.StorageTypeName(name)

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(em.spec))
	line(em.spec.Pos(), &b)

	fmt.Fprintf(&b, "type %s struct {\n\titems []*%s\n}\n\n", storage, name)
	fmt.Fprintf(&b, "func New%s() *%s {\n\treturn &%s{}\n}\n\n", storage, storage, storage)

	fmt.Fprintf(&b, "func (s *%s) New() *%s {\n", storage, name)
	fmt.Fprintf(&b, "\te := &%s{}\n", name)
	fmt.Fprintf(&b, "\te.Id = %s.MakeId(len(s.items)+1, 0, 0).Allocate()\n", alias)
	for _, f := range em.fields {
		if f.component && f.pointer {
			fmt.Fprintf(&b, "\te.%s = &%s{}\n", f.name, f.typeName)
		}
	}
	b.WriteString("\ts.items = append(s.items, e)\n\treturn e\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Enum() func(yield func(*%s) bool) {\n", storage, name)
	b.WriteString("\treturn func(yield func(*" + name + ") bool) {\n")
	b.WriteString("\t\tfor _, e := range s.items {\n")
	b.WriteString("\t\t\tif !yield(e) {\n\t\t\t\treturn\n\t\t\t}\n\t\t}\n\t}\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Len() int {\n\treturn len(s.items)\n}\n\n", storage)
	fmt.Fprintf(&b, "func (s *%s) Each(fn func(*%s)) {\n", storage, name)
	b.WriteString("\tfor _, e := range s.items {\n\t\tfn(e)\n\t}\n}\n\n")
	fmt.Fprintf(&b, "func (s *%s) Reset() {\n\ts.items = s.items[:0]\n}\n\n", storage)

	return b.String()
}

func renderQuery(spec *gone.Spec, fields []queryField, entities []*entityMeta, alias string, sink gone.Sink) (string, bool) {
	name := spec.Name()

	type match struct {
		entity *entityMeta
		fields []string
	}
	var matches []match

	for _, em := range entities {
		names := make([]string, len(fields))
		ok := true
		for i, qf := range fields {
			found := ""
			for _, ef := range em.fields {
				if !ef.component || ef.typeName != qf.comp || ef.pointer != qf.pointer {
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
	fmt.Fprintf(&b, "package %s\n\n", packageName(spec))
	line(spec.Pos(), &b)

	fmt.Fprintf(&b, "type %sStorage struct {\n\titems []%s\n}\n\n", name, name)
	fmt.Fprintf(&b, "func New%sStorage() *%sStorage {\n\treturn &%sStorage{}\n}\n\n", name, name, name)
	fmt.Fprintf(&b, "func (q *%sStorage) Reset() {\n\tq.items = q.items[:0]\n}\n\n", name)
	fmt.Fprintf(&b, "func (q *%sStorage) Len() int {\n\treturn len(q.items)\n}\n\n", name)
	fmt.Fprintf(&b, "func (q *%sStorage) Each(fn func(%s)) {\n", name, name)
	b.WriteString("\tfor _, row := range q.items {\n\t\tfn(row)\n\t}\n}\n\n")

	for _, m := range matches {
		line(spec.Pos(), &b)
		fmt.Fprintf(&b, "func (q *%sStorage) Collect%s(s %s) {\n", name, m.entity.name, gone.StorageTypeName(m.entity.name))
		b.WriteString("\tq.items = q.items[:0]\n")
		b.WriteString("\tfor e := range s.Enum() {\n")

		var conds []string
		for i, qf := range fields {
			if qf.pointer {
				conds = append(conds, fmt.Sprintf("e.%s == nil", m.fields[i]))
			}
		}
		if len(conds) > 0 {
			fmt.Fprintf(&b, "\t\tif %s {\n\t\t\tcontinue\n\t\t}\n", strings.Join(conds, " || "))
		}

		fmt.Fprintf(&b, "\t\tq.items = append(q.items, %s{\n", name)
		fmt.Fprintf(&b, "\t\t\tQuery: %s.Query{Id: e.Id},\n", alias)
		for i, qf := range fields {
			fmt.Fprintf(&b, "\t\t\t%s: e.%s,\n", qf.name, m.fields[i])
		}
		b.WriteString("\t\t})\n")
		b.WriteString("\t}\n}\n\n")
	}

	return b.String(), true
}

func queryFields(spec *gone.Spec, structs map[string]bool) []queryField {
	if spec == nil || spec.Struct == nil {
		return nil
	}
	var fields []queryField
	for _, f := range spec.Struct.FieldList {
		if f == nil || f.Name == nil {
			continue
		}
		name, pointer, ok := typeName(f.Type)
		if !ok || !structs[name] {
			continue
		}
		fields = append(fields, queryField{name: f.Name.Value, comp: name, pointer: pointer})
	}
	return fields
}

func typeName(e syntax.Expr) (name string, pointer bool, ok bool) {
	switch t := e.(type) {
	case *syntax.Name:
		return t.Value, false, true
	case *syntax.Operation:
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
