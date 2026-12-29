// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/internal/gonemeta"
)

// emitQueries emits every query of the package.
func (p *pkgState) emitQueries() error {
	sink := p.sink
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
			if cd := p.componentByName[f.key]; cd != nil {
				refs[f.name] = cd.hash
			}
		}
		full := p.pkg + "." + spec.Name()
		entry, _ := p.schema.add(full, kindQuery, queryDescFields(p.pkg, fields), refs)
		matches := p.matchQuery(qm)
		decls, err := gone.ParseGenerated(renderQuery(qm, matches, alias, full, entry, p.accessOf(qm)))
		if err != nil {
			return fmt.Errorf("ecs: generated query %s: %w", spec.Name(), err)
		}
		p.outputs = append(p.outputs, gone.Output{File: spec.File, Decls: decls})
		p.descVars = append(p.descVars, "_"+spec.Name()+"Desc")
	}

	return nil
}

// queryMatch is an entity that a query finds, and how a row is made of it.
type queryMatch struct {
	entity *entityMeta
	gonemeta.Row
}

// matchQuery finds the entities of the package that the query qm applies to,
// by the rule that cmd/gone uses for the queries of other packages.
func (p *pkgState) matchQuery(qm *queryMeta) []queryMatch {
	var matches []queryMatch
	q := metaOfQuery(p.pkg, qm)
	for _, em := range p.entities {
		if em.abstract {
			continue
		}
		row, ok, problem := gonemeta.Match(p.metaOfEntity(em), q, p.pkg)
		// A component behind an unexported field of another package is that
		// package's own business: nobody here can give the query a pointer.
		if _, hidden := problem.(gonemeta.HiddenError); problem != nil && !hidden {
			p.sink.Errorf(qm.spec.Pos(), "ecs: query %s: entity %s: %v (D35)", q.Name, em.name, problem)
		}
		if ok {
			matches = append(matches, queryMatch{em, row})
		}
	}
	return matches
}

// accessOf returns the components that a task running the query qm reads and
// writes, by full name (D114). A query of a component finds it in others that
// embed it too, so whoever uses a component also uses the parts embedded in it.
func (p *pkgState) accessOf(qm *queryMeta) []componentAccess {
	var out []componentAccess
	for _, f := range qm.fields {
		if f.flags&flagAbsent == 0 {
			out = p.addAccess(out, f.key, f.flags&flagRead == 0)
		}
	}
	return out
}

// componentsOf returns the components of the entity em with their parts, as
// written ones: whoever makes or frees an entity changes all of them (D117).
func (p *pkgState) componentsOf(em *entityMeta) []componentAccess {
	var out []componentAccess
	for _, f := range em.fields {
		out = p.addAccess(out, f.key, true)
	}
	return out
}

// addAccess adds the component key and its parts to out.
func (p *pkgState) addAccess(out []componentAccess, key string, write bool) []componentAccess {
	add := func(key string, part bool) {
		name := canonicalMetaKey(p.pkg, key)
		for i := range out {
			if out[i].name == name && out[i].part == part {
				out[i].write = out[i].write || write
				return
			}
		}
		out = append(out, componentAccess{name, write, part})
	}
	add(key, false)
	for _, r := range p.comps.supersOf(key) {
		add(r.key, true)
	}
	return out
}

type componentAccess struct {
	name  string
	write bool
	part  bool // embedded in a component of the query
}

// writeAccess writes the elements of an []ecs.Access literal.
func writeAccess(b *strings.Builder, access []componentAccess) {
	for _, a := range access {
		fmt.Fprintf(b, "\t\t{Component: %q, Write: %t, Part: %t},\n", a.name, a.write, a.part)
	}
}

func renderQuery(qm *queryMeta, matches []queryMatch, alias, fullName string, entry schemaEntry, access []componentAccess) string {
	spec, fields, name := qm.spec, qm.fields, qm.spec.Name()
	q := metaOfQuery("", qm)

	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", packageName(spec))
	gone.Line(&b, spec.Pos())

	b.WriteString(renderDesc(alias, "_"+name+"Desc", fullName, "KindQuery", entry, queryDescFields("", fields), "", nil))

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
			switch {
			case f.name == "_":
				fmt.Fprintf(&b, "(*%s)(nil)", f.expr)
			case f.value: // a pointer as well, to the copy
				b.WriteString("&q." + f.name)
			default:
				b.WriteString("q." + f.name)
			}
		}
		b.WriteString("}\n}\n\n")
	}

	fmt.Fprintf(&b, "func (q %s) EcsAccess() []%s.Access {\n\treturn []%s.Access{\n", name, alias, alias)
	writeAccess(&b, access)
	b.WriteString("\t}\n}\n\n")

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
		m.Write(&b, "\t\t\t\t", q, name, alias)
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

	return b.String()
}
