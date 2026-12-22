// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"strings"

	"cmd/compile/internal/gone"
)

// emitQueries emits every query of the package.
func (p *pkgState) emitQueries() error {
	ctx, sink := p.ctx, p.sink
	entities, supers, schema := p.entities, p.supers, p.schema
	for _, qm := range p.queries {
		spec, fields := qm.spec, qm.fields
		if spec.File == nil {
			sink.Errorf(spec.Pos(), "ecs: query %q has no source file", spec.Name())
			continue
		}
		alias, ok := gone.CodeAlias(spec.File, runtimePath, runtimeName)
		if !ok {
			sink.Errorf(spec.Pos(), "ecs: query %s: add import %q", spec.Name(), runtimePath)
			continue
		}
		refs := make(map[string]typeHash)
		for _, f := range fields {
			if !strings.Contains(f.key, ".") {
				if cd := p.componentByName[f.key]; cd != nil {
					refs[f.name] = cd.hash
				}
			}
		}
		full := typeFullName(ctx, spec)
		entry, _ := schema.add(full, kindQuery, queryDescFields(ctx, spec, fields), refs)
		src, ok := renderQuery(spec, fields, entities, alias, full, entry, supers, sink)
		if !ok {
			continue
		}
		decls, err := gone.ParseGenerated(src)
		if err != nil {
			return fmt.Errorf("ecs: generated query %s: %w", spec.Name(), err)
		}
		p.outputs = append(p.outputs, gone.Output{File: spec.File, Decls: decls})
		p.descVars = append(p.descVars, "_"+spec.Name()+"Desc")
	}

	return nil
}

type queryMatch struct {
	entity *entityMeta
	fields []string // entity field per query field
	exprs  []string // row value per query field: e.F or &e.F.Path
}

// matchQuery finds the entities a query applies to. A query field takes the
// entity column of the same component, or else the only column whose
// component embeds it (D35): the row then points into the embedded part.
// Two embedding columns and no exact one are ambiguous.
// An optional field may be absent (the row gets nil); a named optional group
// matches an entity only when at least one of its fields is there.
func matchQuery(spec *gone.Spec, fields []queryField, entities []*entityMeta, supers map[string][]superRef, sink gone.Sink) []queryMatch {
	var matches []queryMatch
	groupIndex := map[string]int{}
	for _, qf := range fields {
		if qf.optionalGroup == "" {
			continue
		}
		if _, ok := groupIndex[qf.optionalGroup]; !ok {
			groupIndex[qf.optionalGroup] = len(groupIndex)
		}
	}
	for _, em := range entities {
		if em.abstract {
			continue
		}
		m := queryMatch{entity: em, fields: make([]string, len(fields)), exprs: make([]string, len(fields))}
		ok := true
		var groupHits []int
		if len(groupIndex) > 0 {
			groupHits = make([]int, len(groupIndex))
		}
		for i, qf := range fields {
			found, expr := "", ""
			var sub []string
			for _, ef := range em.fields {
				if !ef.component || ef.abstract || ef.pointer != qf.pointer {
					continue
				}
				if ef.key == qf.key {
					found, expr = ef.name, "e."+ef.name
					break
				}
				if path, isSub := superPath(supers, ef.key, qf.key); isSub && qf.pointer {
					sub = append(sub, ef.name)
					if found == "" {
						found, expr = ef.name, "&e."+ef.name+path
					}
				}
			}
			if expr != "" && expr[0] == '&' && len(sub) > 1 {
				sink.Errorf(spec.Pos(), "ecs: query %s field %s: entity %s has several fields embedding %s (%s) (D35)", spec.Name(), qf.name, em.name, fieldTypeString(qf.expr, qf.pointer), strings.Join(sub, ", "))
				ok = false
				break
			}
			if found == "" {
				if qf.flags&flagOptional != 0 {
					// The entity has no such field: the query row gets nil.
					continue
				}
				ok = false
				break
			}
			m.fields[i], m.exprs[i] = found, expr
			if qf.optionalGroup != "" {
				groupHits[groupIndex[qf.optionalGroup]]++
			}
		}
		if ok {
			for _, hits := range groupHits {
				if hits == 0 {
					// A group is optional as a whole: one of its fields must exist.
					ok = false
					break
				}
			}
		}
		if ok {
			matches = append(matches, m)
		}
	}
	return matches
}

func renderQuery(spec *gone.Spec, fields []queryField, entities []*entityMeta, alias, fullName string, entry schemaEntry, supers map[string][]superRef, sink gone.Sink) (string, bool) {
	name := spec.Name()
	matches := matchQuery(spec, fields, entities, supers, sink)

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(spec))
	gone.Line(&b, spec.Pos())

	b.WriteString(renderDesc(alias, "_"+name+"Desc", fullName, "KindQuery", entry, queryDescFields(nil, spec, fields), ""))

	fmt.Fprintf(&b, "func (q %s) EcsDesc() *%s.TypeDesc {\n\treturn _%sDesc\n}\n\n", name, alias, name)

	fmt.Fprintf(&b, "func (q %s) EcsFields() []any {\n", name)
	if len(fields) == 0 {
		b.WriteString("\treturn nil\n}\n\n")
	} else {
		b.WriteString("\treturn []any{")
		for i, f := range fields {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString("q." + f.name)
		}
		b.WriteString("}\n}\n\n")
	}

	params := make([]string, len(matches))
	for i, m := range matches {
		params[i] = fmt.Sprintf("s%d *%s", i, gone.StorageTypeName(m.entity.name))
	}
	gone.Line(&b, spec.Pos())
	fmt.Fprintf(&b, "func Each%s(%s) %s.Seq[%s] {\n", name, strings.Join(params, ", "), alias, name)
	fmt.Fprintf(&b, "\treturn func(yield func(%s) bool) {\n", name)

	for i, m := range matches {
		gone.Line(&b, spec.Pos())
		fmt.Fprintf(&b, "\t\tif s%d != nil {\n", i)
		fmt.Fprintf(&b, "\t\t\tfor e := range s%d.Enum() {\n", i)

		var conds []string
		for j, qf := range fields {
			if qf.pointer && m.exprs[j] != "" {
				conds = append(conds, fmt.Sprintf("e.%s == nil", m.fields[j]))
			}
		}
		if len(conds) > 0 {
			fmt.Fprintf(&b, "\t\t\t\tif !(%s) {\n", strings.Join(conds, " || "))
		}

		fmt.Fprintf(&b, "\t\t\t\t\tif !yield(%s{\n", name)
		fmt.Fprintf(&b, "\t\t\t\t\t\tQuery: %s.Query{Id: e.Id},\n", alias)
		for j, qf := range fields {
			expr := m.exprs[j]
			if expr == "" {
				expr = "nil"
			}
			fmt.Fprintf(&b, "\t\t\t\t\t\t%s: %s,\n", qf.name, expr)
		}
		b.WriteString("\t\t\t\t\t}) {\n\t\t\t\t\t\treturn\n\t\t\t\t\t}\n")
		if len(conds) > 0 {
			b.WriteString("\t\t\t\t}\n")
		}
		b.WriteString("\t\t\t}\n\t\t}\n")
	}

	b.WriteString("\t}\n}\n\n")

	// The world form resolves the storages by type id, so a caller that runs
	// the query against a world does not repeat the storage lookup by hand.
	// The storage form above stays: a query may run against storages that are
	// not bound to any world.
	gone.Line(&b, spec.Pos())
	args := make([]string, len(matches))
	fmt.Fprintf(&b, "func Each%sIn(w %s.WorldT) %s.Seq[%s] {\n", name, alias, alias, name)
	if len(matches) == 0 {
		b.WriteString("\t_ = w\n")
	}
	for i, m := range matches {
		gone.Line(&b, spec.Pos())
		fmt.Fprintf(&b, "\ts%d, _ := %s.StorageFor(w, %s_Type.Id).(*%s)\n",
			i, alias, m.entity.name, gone.StorageTypeName(m.entity.name))
		args[i] = fmt.Sprintf("s%d", i)
	}
	fmt.Fprintf(&b, "\n\treturn Each%s(%s)\n}\n\n", name, strings.Join(args, ", "))

	return b.String(), true
}
