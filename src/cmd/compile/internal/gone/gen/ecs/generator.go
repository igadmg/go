// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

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
//	type MoverStorage struct { *ecs.BaseStorage; ...components... }
//	func (s *MoverStorage) Make() Mover
//	func (s *MoverStorage) Enum() func(yield func(Mover) bool)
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
	expr      string // source type expression, e.g. Name or input.Component
	key       string // canonical component identity
	pointer   bool
	component bool
	storage   string // generated ComponentStorage field
}

type componentMeta struct {
	field    string
	expr     string
	typeName string
}

type entityMeta struct {
	name       string
	spec       *gone.Spec
	fields     []entityField
	components []componentMeta
}

type queryField struct {
	name    string
	key     string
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
				expr, key, pointer, ok := typeRef(f.Type, spec.File)
				if !ok {
					continue
				}
				component := structs[key]
				if strings.Contains(key, ".") {
					// Imported selector types are assumed to be components; local
					// names need a struct declaration in this package.
					component = true
				}
				if !component {
					sink.Errorf(spec.Pos(), "ecs: entity %s field %s is not a component (use *Struct)", em.name, f.Name.Value)
					continue
				}
				if !pointer {
					sink.Errorf(spec.Pos(), "ecs: entity %s field %s must be a pointer component", em.name, f.Name.Value)
					continue
				}
				em.fields = append(em.fields, entityField{
					name:      f.Name.Value,
					expr:      expr,
					key:       key,
					pointer:   pointer,
					component: component,
				})
			}
		}
		buildComponentStorage(em)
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
		decls, err := gone.ParseGenerated(renderStorage(em, alias, fullTypeName(ctx, em)))
		if err != nil {
			return nil, fmt.Errorf("ecs: generated storage for %s: %w", em.name, err)
		}
		outputs = append(outputs, gone.Output{File: em.spec.File, Decls: decls})
	}

	if len(entities) > 0 {
		first := entities[0]
		if first.spec.File == nil {
			sink.Errorf(first.spec.Pos(), "ecs: entity %q has no source file", first.name)
			return outputs, nil
		}
		alias, ok := gone.ImportAlias(first.spec.File, runtimePath, runtimeName)
		if !ok {
			sink.Errorf(first.spec.Pos(), "ecs: entity %s: add import %q", first.name, runtimePath)
			return outputs, nil
		}
		pkgPath := ctx.PkgPath
		if pkgPath == "" {
			pkgPath = packageName(first.spec)
		}
		var b strings.Builder
		fmt.Fprintf(&b, "package %s\n\n", packageName(first.spec))
		line(first.spec.Pos(), &b)
		b.WriteString("func RegisterWorld() {\n")
		fmt.Fprintf(&b, "\t%s.RegisterPackage(%q, []*%s.TypeId{\n", alias, pkgPath, alias)
		for _, em := range entities {
			fmt.Fprintf(&b, "\t\t&_%sType,\n", em.name)
		}
		b.WriteString("\t})\n}\n\n")
		b.WriteString("func init() { RegisterWorld() }\n")
		decls, err := gone.ParseGenerated(b.String())
		if err != nil {
			return nil, fmt.Errorf("ecs: generated RegisterWorld: %w", err)
		}
		outputs = append(outputs, gone.Output{File: first.spec.File, Decls: decls})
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

func renderStorage(em *entityMeta, alias, fullName string) string {
	name := em.name
	storage := gone.StorageTypeName(name)

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(em.spec))
	line(em.spec.Pos(), &b)

	fmt.Fprintf(&b, "var _%sType = %s.TypeId{Name: %q, Version: 1}\n\n", name, alias, fullName)

	fmt.Fprintf(&b, "type %s struct {\n\t*%s.BaseStorage\n", storage, alias)
	for _, c := range em.components {
		fmt.Fprintf(&b, "\t%s %s.ComponentStorage[%s]\n", c.field, alias, c.expr)
	}
	b.WriteString("}\n\n")

	fmt.Fprintf(&b, "func New%s() *%s {\n\treturn &%s{}\n}\n\n", storage, storage, storage)

	fmt.Fprintf(&b, "func (s *%s) initBase() {\n", storage)
	fmt.Fprintf(&b, "\tif _%sType.Id == 0 {\n", name)
	b.WriteString("\t\tRegisterWorld()\n\t}\n")
	fmt.Fprintf(&b, "\tif s.BaseStorage == nil {\n")
	fmt.Fprintf(&b, "\t\tb := %s.MakeBaseStorage(_%sType.Id)\n", alias, name)
	b.WriteString("\t\ts.BaseStorage = &b\n\t}\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) TypeName() string {\n\treturn _%sType.Name\n}\n\n", storage, name)

	fmt.Fprintf(&b, "func (s *%s) Make() %s {\n", storage, name)
	b.WriteString("\ts.initBase()\n")
	b.WriteString("\te := " + name + "{}\n")
	b.WriteString("\te.Id = s.ForgeId()\n")
	if len(em.components) > 0 {
		b.WriteString("\tindex := e.Id.GetIndex()\n")
		for _, c := range em.components {
			fmt.Fprintf(&b, "\ts.%s.Reserve(index + 1)\n", c.field)
			fmt.Fprintf(&b, "\t*s.%s.Item(index) = %s{}\n", c.field, c.expr)
		}
		for _, f := range em.fields {
			if f.component && f.pointer {
				fmt.Fprintf(&b, "\te.%s = s.%s.Item(index)\n", f.name, f.storage)
			}
		}
	}
	b.WriteString("\treturn e\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) entityAt(id %s.Id) %s {\n", storage, alias, name)
	b.WriteString("\te := " + name + "{}\n\te.Id = id\n")
	if len(em.components) > 0 {
		b.WriteString("\tindex := id.GetIndex()\n")
		for _, f := range em.fields {
			if f.component && f.pointer {
				fmt.Fprintf(&b, "\te.%s = s.%s.Item(index)\n", f.name, f.storage)
			}
		}
	}
	b.WriteString("\treturn e\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Enum() func(yield func(%s) bool) {\n", storage, name)
	fmt.Fprintf(&b, "\treturn func(yield func(%s) bool) {\n", name)
	b.WriteString("\t\tfor id := range s.EntityIds() {\n")
	b.WriteString("\t\t\tif !yield(s.entityAt(id)) {\n\t\t\t\treturn\n\t\t\t}\n\t\t}\n\t}\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Len() int {\n", storage)
	b.WriteString("\treturn int(s.EntitiesCount())\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Each(fn func(%s)) {\n", storage, name)
	b.WriteString("\tfor e := range s.Enum() {\n\t\tfn(e)\n\t}\n}\n\n")

	fmt.Fprintf(&b, "func (s *%s) Reset() {\n", storage)
	b.WriteString("\ts.initBase()\n\ts.FreeAll()\n")
	for _, c := range em.components {
		fmt.Fprintf(&b, "\ts.%s.Clear()\n", c.field)
	}
	b.WriteString("}\n\n")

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
				if !ef.component || ef.key != qf.key || ef.pointer != qf.pointer {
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
		_, key, pointer, ok := typeRef(f.Type, spec.File)
		if !ok {
			continue
		}
		if _, local := structs[key]; !local && !strings.Contains(key, ".") {
			continue
		}
		fields = append(fields, queryField{name: f.Name.Value, key: key, pointer: pointer})
	}
	return fields
}

func typeRef(e syntax.Expr, file *syntax.File) (expr, key string, pointer bool, ok bool) {
	if op, isPtr := e.(*syntax.Operation); isPtr && op.Op == syntax.Mul && op.Y == nil {
		expr, key, _, ok = typeRef(op.X, file)
		return expr, key, true, ok
	}
	switch t := e.(type) {
	case *syntax.Name:
		return t.Value, t.Value, false, true
	case *syntax.SelectorExpr:
		if pkg, ok := t.X.(*syntax.Name); ok && t.Sel != nil {
			return pkg.Value + "." + t.Sel.Value, importKey(file, pkg.Value, t.Sel.Value), false, true
		}
	}
	return "", "", false, false
}

// importKey resolves a selector's package alias to its import path, so the
// same component imported under different aliases still matches.
func importKey(file *syntax.File, alias, name string) string {
	if file == nil {
		return alias + "." + name
	}
	for _, d := range file.DeclList {
		imp, ok := d.(*syntax.ImportDecl)
		if !ok || imp.Path == nil {
			continue
		}
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if imp.LocalPkgName != nil {
			if imp.LocalPkgName.Value == alias {
				return p + "." + name
			}
			continue
		}
		if path.Base(p) == alias {
			return p + "." + name
		}
	}
	return alias + "." + name
}

func buildComponentStorage(em *entityMeta) {
	byKey := make(map[string]string)
	used := make(map[string]bool)
	for i := range em.fields {
		f := &em.fields[i]
		if !f.component {
			continue
		}
		if field, ok := byKey[f.key]; ok {
			f.storage = field
			continue
		}
		base := "comp" + upperCamel(lastTypeName(f.expr))
		field := base
		for n := 2; used[field]; n++ {
			field = base + fmt.Sprint(n)
		}
		used[field] = true
		byKey[f.key] = field
		f.storage = field
		em.components = append(em.components, componentMeta{
			field:    field,
			expr:     f.expr,
			typeName: lastTypeName(f.expr),
		})
	}
}

func lastTypeName(expr string) string {
	if i := strings.LastIndexByte(expr, '.'); i >= 0 {
		return expr[i+1:]
	}
	return expr
}

func upperCamel(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

func fullTypeName(ctx *gone.Context, em *entityMeta) string {
	pkg := ""
	if ctx != nil {
		pkg = ctx.PkgPath
	}
	if pkg == "" {
		pkg = packageName(em.spec)
	}
	return pkg + "." + em.name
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
