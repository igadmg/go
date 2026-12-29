// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"strconv"
	"strings"

	"cmd/compile/internal/gone"
)

// renderEnumRuns writes the loop of Enum over the storage s (D115): the pages
// of the columns are looked up once per run of entities (ecs.Runs), and an
// entity is made of pointers into them. There is one call of yield: with two
// the compiler would not inline the body of the user's loop. The entity is a
// literal in that call, not a variable assigned before it: the compiler then
// keeps it in registers, and the loop is several times faster.
//
// runs is what starts the loop, a call of a method of s.
func renderEnumRuns(b *strings.Builder, em *entityMeta, alias string, comps *components, runs string) {
	pages := pageNames(em)
	fmt.Fprintf(b, "\t\tfor r := s.%s; r.Next(); {\n", runs)
	if len(pages) > 0 {
		fmt.Fprintf(b, "\t\t\tn, %s := s.pagesAt(r.Loc())\n", strings.Join(pages, ", "))
	} else {
		b.WriteString("\t\t\tn := r.Loc().Len\n")
	}
	renderFirstCell(b, em)
	b.WriteString("\t\t\tfor j := range r.Take(n) {\n")
	renderNextCell(b, em)
	b.WriteString("\t\t\t\tid := r.Id(j)\n")
	b.WriteString("\t\t\t\tif id.IsNull() {\n\t\t\t\t\tcontinue\n\t\t\t\t}\n")
	byStorage := map[string]string{}
	for i, c := range em.components {
		byStorage[c.field] = pages[i]
	}
	at := func(f entityField) string {
		if f.fill != nil {
			return f.fill.value(em.spec.File, "y")
		}
		return alias + ".PageItem(" + byStorage[f.storage] + ", j)"
	}
	if len(em.chain) == 0 {
		fmt.Fprintf(b, "\t\t\t\tif !yield(%s{\n\t\t\t\t\tArchetype: %s.Archetype{Id: id},\n", em.name, alias)
		for _, f := range em.fields {
			fmt.Fprintf(b, "\t\t\t\t\t%s: %s,\n", f.name, at(f))
		}
		b.WriteString("\t\t\t\t}) {\n")
	} else {
		fmt.Fprintf(b, "\t\t\t\te := %s{}\n\t\t\t\te.Id = id\n", em.name)
		for _, f := range em.fields {
			fmt.Fprintf(b, "\t\t\t\te.%s = %s\n", f.name, at(f))
		}
		renderBaseAssignments(b, em, comps)
		b.WriteString("\t\t\t\tif !yield(e) {\n")
	}
	b.WriteString("\t\t\t\t\tr.Stop()\n\t\t\t\t\treturn\n\t\t\t\t}\n")
	b.WriteString("\t\t\t}\n\t\t}\n")
}

// renderPagesAt writes pagesAt: the components of every column from l on, and
// n, how many entities in a row have all of them. The pages of the columns
// have different lengths, so n ends with the shortest one. It is a method of
// its own to keep the loop of Enum small enough for the inliner.
func renderPagesAt(b *strings.Builder, em *entityMeta, alias string) {
	pages := pageNames(em)
	fmt.Fprintf(b, "func (s *%s) pagesAt(l %s.Loc) (n int", gone.StorageTypeName(em.name), alias)
	for i, c := range em.components {
		fmt.Fprintf(b, ", %s []%s", pages[i], c.expr)
	}
	b.WriteString(") {\n\tn = l.Len\n")
	for i, c := range em.components {
		fmt.Fprintf(b, "\t%s = s.%s.Page(l)\n\tn = min(n, len(%s))\n", pages[i], c.field, pages[i])
	}
	fmt.Fprintf(b, "\treturn n, %s\n}\n\n", strings.Join(pages, ", "))
}

func pageNames(em *entityMeta) []string {
	names := make([]string, len(em.components))
	for i := range names {
		names[i] = "c" + strconv.Itoa(i)
	}
	return names
}
