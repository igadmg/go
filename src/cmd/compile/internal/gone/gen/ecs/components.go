// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"go/token"
	"maps"
	"slices"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// components are the types that can be components: the local structs and,
// through ext, those of other packages. A component is known by its key: the
// name of a local type, "path.Name" for an imported one, the same under every
// alias (R71).
//
// Everything that follows what a component embeds (inheritance, queries,
// DTOs, schema hashes, accessors, ClearSaveRefs) does it with embedded, so
// that a base spelled through an alias is a base for all of them.
type components struct {
	decl    map[string]*syntax.TypeDecl // local structs
	file    map[string]*syntax.File     // where they are declared
	aliases map[string]typeSource       // local aliases of other types
	ext     *importedTypes

	supers map[string][]superRef // supersOf
}

// typeSource is a type expression and the file whose imports it names.
type typeSource struct {
	typ  syntax.Expr
	file *syntax.File
}

func newComponents(files []*syntax.File, decl map[string]*syntax.TypeDecl, file map[string]*syntax.File, ext *importedTypes) *components {
	c := &components{decl: decl, file: file, aliases: make(map[string]typeSource), ext: ext, supers: make(map[string][]superRef)}
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			// An alias of a struct type is in decl.
			if td, ok := d.(*syntax.TypeDecl); ok && td.Name != nil && td.Alias && len(td.TParamList) == 0 && decl[td.Name.Value] == nil {
				c.aliases[td.Name.Value] = typeSource{td.Type, f}
			}
		}
	}
	ext.comps = c
	return c
}

// imported reports the key of a type of another package.
func imported(key string) bool {
	return strings.Contains(key, ".")
}

// unalias returns what t stands for once the aliases of this and other
// packages are looked through.
func (c *components) unalias(t typeSource) typeSource {
	for range 16 { // Go has no alias cycles; broken code may
		t.typ = unparen(t.typ)
		switch x := t.typ.(type) {
		case *syntax.Name:
			a, ok := c.aliases[x.Value]
			if !ok {
				return t
			}
			t = a
		case *syntax.SelectorExpr:
			key := selectorKey(x, t.file)
			if key == "" {
				return t
			}
			a, err := c.ext.aliasOf(key)
			if err != nil || a == nil {
				return t
			}
			t = *a
		default:
			return t
		}
	}
	return t
}

// selectorKey returns the key of the type p.T, "" for another selector.
func selectorKey(x *syntax.SelectorExpr, file *syntax.File) string {
	if pkg, ok := x.X.(*syntax.Name); ok && x.Sel != nil {
		return importKey(file, pkg.Value, x.Sel.Value)
	}
	return ""
}

// key returns the key of the type t, written in file, or "" if it is not a
// local struct or a named type of another package.
func (c *components) key(t syntax.Expr, file *syntax.File) string {
	switch x := c.unalias(typeSource{t, file}); t := x.typ.(type) {
	case *syntax.Name:
		if c.decl[t.Value] != nil {
			return t.Value
		}
	case *syntax.SelectorExpr:
		return selectorKey(t, x.file)
	}
	return ""
}

// embedding is a component embedded by value in another one.
type embedding struct {
	field    string // the field: the name of the type as it is spelled
	key      string
	index    int  // in the fields of the struct
	alias    bool // spelled through an alias (known for a local struct)
	exported bool // field is exported
}

// embedded returns the components that the component key embeds by value,
// itself, in order. An embedded type that is not a local struct or a named
// type of another package is left out.
func (c *components) embedded(key string) []embedding {
	var out []embedding
	if imported(key) {
		st, ok := c.ext.structOf(key)
		if !ok {
			return nil
		}
		for i, f := range st.Fields {
			if f.Embedded && !f.Pointer && f.TypeName != "" {
				out = append(out, embedding{field: f.Name, key: f.TypePath + "." + f.TypeName, index: i, exported: f.Exported})
			}
		}
		return out
	}
	td := c.decl[key]
	if td == nil {
		return nil
	}
	for i, f := range td.Type.(*syntax.StructType).FieldList {
		if f == nil || f.Name != nil {
			continue
		}
		sub := c.key(f.Type, c.file[key])
		if sub == "" {
			continue
		}
		spelled := embeddedFieldName(f.Type)
		if x, ok := unparen(f.Type).(*syntax.SelectorExpr); ok {
			spelled = selectorKey(x, c.file[key])
		}
		out = append(out, embedding{field: embeddedFieldName(f.Type), key: sub, index: i, alias: spelled != sub, exported: token.IsExported(embeddedFieldName(f.Type))})
	}
	return out
}

// checkGoTags reports what nobody reads in the ecs tags of the components names,
// and of those embedded in them, that are declared in .go files: the generator
// reads these tags too. gone.CheckECSTags has seen the .gone files.
func (c *components) checkGoTags(names map[string]bool, sink gone.Sink) {
	seen := make(map[string]bool)
	var check func(key string)
	check = func(key string) {
		if seen[key] || c.decl[key] == nil {
			return
		}
		seen[key] = true
		if file := c.file[key]; !gone.IsGoneSource(file) {
			gone.CheckComponentTags(file, c.decl[key].Type.(*syntax.StructType), sink)
		}
		for _, e := range c.embedded(key) {
			check(e.key)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		check(name)
	}
}

// superRef is a component embedded, directly or not, in another one, with
// the selector path to it (".SubView.ScreenView"): the shortest one, which
// Go takes too.
type superRef struct {
	key     string
	path    string
	hidden  bool // the path has a field that this package cannot name
	several bool // there is another path as short as this one
}

// supersOf returns the components embedded by value, transitively, in the
// component key.
func (c *components) supersOf(key string) []superRef {
	if refs, ok := c.supers[key]; ok {
		return refs
	}
	c.supers[key] = nil // a type that embeds itself does not compile
	var refs []superRef
	add := func(r superRef) {
		i := slices.IndexFunc(refs, func(o superRef) bool { return o.key == r.key })
		if i < 0 {
			refs = append(refs, r)
			return
		}
		switch old, depth := strings.Count(refs[i].path, "."), strings.Count(r.path, "."); {
		case depth < old:
			refs[i] = r
		case depth == old:
			refs[i].several = true
		}
	}
	for _, e := range c.embedded(key) {
		hidden := imported(key) && !e.exported
		add(superRef{key: e.key, path: "." + e.field, hidden: hidden})
		for _, r := range c.supersOf(e.key) {
			r.path = "." + e.field + r.path
			r.hidden = r.hidden || hidden
			add(r)
		}
	}
	c.supers[key] = refs
	return refs
}

// superPath reports whether component sub is sup or embeds it, in one place
// that this package can name, and the selector path from a sub value to it.
func (c *components) superPath(sub, sup string) (string, bool) {
	if sub == sup {
		return "", true
	}
	for _, r := range c.supersOf(sub) {
		if r.key == sup {
			return r.path, !r.hidden && !r.several
		}
	}
	return "", false
}

// fileSources collects generated declarations by the file they go to.
type fileSources struct {
	files []*syntax.File
	src   map[*syntax.File]*strings.Builder
}

func (s *fileSources) add(file *syntax.File, src string) {
	if file == nil || src == "" {
		return
	}
	b := s.src[file]
	if b == nil {
		if s.src == nil {
			s.src = make(map[*syntax.File]*strings.Builder)
		}
		b = new(strings.Builder)
		b.WriteString("package " + file.PkgName.Value + "\n\n")
		s.src[file] = b
		s.files = append(s.files, file)
	}
	b.WriteString(src)
}

// outputs parses what was collected; what names it in an error.
func (s *fileSources) outputs(what string, sink gone.Sink) []gone.Output {
	out := make([]gone.Output, 0, len(s.files))
	for _, f := range s.files {
		decls, err := gone.ParseGenerated(s.src[f].String())
		if err != nil {
			sink.Errorf(f.Pos(), "ecs: generated %s: %v", what, err)
			continue
		}
		out = append(out, gone.Output{File: f, Decls: decls})
	}
	return out
}
