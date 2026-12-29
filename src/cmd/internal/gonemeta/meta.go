// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gonemeta is the description of the ECS declarations of a GONE
// package, and the rule by which a query finds entities.
//
// The compiler matches the queries of the package it compiles and writes the
// description to objabi.GoneMetaFile. The gone driver reads the files of all
// packages of a module and matches the queries of one with the entities of
// another. Match is the only copy of the rule.
package gonemeta

import (
	"fmt"
	"go/token"
	"strings"
)

// Package is the content of a meta file. It is a build-time description: it
// contains no runtime state.
type Package struct {
	Package     string   `json:"package"`
	PackageName string   `json:"package_name"`
	Entities    []Entity `json:"entities"`
	Queries     []Query  `json:"queries"`
	Worlds      []World  `json:"worlds"`

	Dir string `json:"-"` // where the file was read
}

type Entity struct {
	Name       string      `json:"name"` // with the package path
	LocalName  string      `json:"local"`
	Storage    string      `json:"storage"`
	Components []Component `json:"components"`
}

// Component is a column of an entity. Key is the full name of its type,
// "path.Name", the same however a file spells it.
type Component struct {
	Field  string  `json:"field"`
	Key    string  `json:"key"`
	Type   string  `json:"type"`
	Flags  uint32  `json:"flags,omitempty"`
	Supers []Super `json:"supers,omitempty"`
	Value  bool    `json:"value,omitempty"` // computed, not stored (D131)
}

// Super is a component embedded in the component of a column (D35): a query
// for it takes &e.Field + Path.
type Super struct {
	Key  string `json:"key"`
	Path string `json:"path"`
	// Several reports another path as short as Path: Go has no field that
	// means both.
	Several bool `json:"several,omitempty"`
}

type Query struct {
	Name    string  `json:"name"`
	Package string  `json:"package"`
	Fields  []Field `json:"fields"`
}

type Field struct {
	Name  string `json:"name"`
	Key   string `json:"key"`
	Type  string `json:"type"`
	Flags uint32 `json:"flags,omitempty"`

	Optional bool   `json:"optional,omitempty"` // ecs:"optional"
	Group    string `json:"group,omitempty"`    // the name of its group, or ""
	Absent   bool   `json:"absent,omitempty"`   // ecs:"absent"
	Value    bool   `json:"value,omitempty"`    // a copy of the component, not a pointer (D130)
}

type World struct {
	Name     string        `json:"name"`
	Entities []WorldEntity `json:"entities"`
}

type WorldEntity struct {
	Field   string `json:"field"`
	Name    string `json:"name"`
	Package string `json:"package,omitempty"`
}

// Row is how the row of a query is made of an entity e. Fields and Exprs are,
// for every field of the query, the entity field and the value of the row:
// e.F, or &e.F.Path for an embedded component. Both are "" where the row has
// nothing: an optional field the entity does not have, or an absent one. For a
// computed field, which Computed marks, the value is &e.F: only a query field
// by value takes it, and there is nothing in it to be nil.
type Row struct {
	Fields   []string
	Exprs    []string
	Computed []bool
}

// Match reports whether q finds the entity ent, for code of package pkg.
//
// A field of the query takes the column of the same component, or else the
// only column whose component embeds it (D35). An optional field may have
// none; a named optional group needs one of its fields. An absent field needs
// that there is none, embedded ones included.
//
// A computed field of the entity (D131) has the component for a field by value
// and for an absent one. A pointer to it would be one to a copy, so a field
// that is a pointer finds only what is stored.
//
// problem says why an entity that has the components of the query is left
// out: several columns embed one of them, or code of pkg cannot name it.
func Match(ent Entity, q Query, pkg string) (row Row, ok bool, problem error) {
	row = Row{Fields: make([]string, len(q.Fields)), Exprs: make([]string, len(q.Fields)), Computed: make([]bool, len(q.Fields))}
	groups := map[string]bool{} // whether a field of the group is there
	for i, f := range q.Fields {
		col := findColumn(ent, f, pkg)
		if f.Absent {
			if col.there {
				return Row{}, false, nil
			}
			continue
		}
		if col.field == "" && !f.Optional && col.problem == nil {
			return Row{}, false, nil // whatever the other fields are
		}
		if problem == nil && (!f.Optional || col.several) {
			problem = col.problem
		}
		row.Fields[i], row.Exprs[i], row.Computed[i] = col.field, col.expr, col.computed
		if f.Group != "" {
			groups[f.Group] = groups[f.Group] || col.field != ""
		}
	}
	for _, there := range groups {
		if !there {
			return Row{}, false, nil
		}
	}
	if problem != nil {
		return Row{}, false, problem
	}
	return row, true, nil
}

// HiddenError is the problem of a component that code of the package cannot
// name.
type HiddenError string

func (e HiddenError) Error() string { return string(e) }

// column is where an entity has the component of a query field.
type column struct {
	field, expr string // "" if there is none that code of the package can name
	there       bool   // the entity has the component
	several     bool   // embedded in several columns
	computed    bool   // the entity field is computed
	problem     error  // why field is "" though it is there, or not the only one
}

func findColumn(ent Entity, f Field, pkg string) column {
	var out column
	var embeds []string
	imported := PackageOf(ent.Name) != pkg
	for _, c := range ent.Components {
		if c.Value && !f.Value && !f.Absent {
			continue
		}
		// Unexported fields of an entity of another package are not
		// accessible from this one: its own package yields the entity.
		hidden := imported && !token.IsExported(c.Field)
		if c.Key == f.Key {
			out.there = true
			if hidden {
				continue
			}
			expr := "e." + c.Field
			if c.Value {
				expr = "&" + expr
			}
			return column{field: c.Field, expr: expr, there: true, computed: c.Value}
		}
		for _, sup := range c.Supers {
			if sup.Key != f.Key {
				continue
			}
			out.there = true
			if hidden {
				break
			}
			if name := hiddenField(c, sup, pkg); name != "" {
				out.problem = HiddenError(fmt.Sprintf("the component of %s is embedded in %s through the unexported %s", f.Name, c.Field, name))
				break
			}
			embeds = append(embeds, c.Field)
			if sup.Several {
				out.several = true
				out.problem = fmt.Errorf("%s embeds the component of %s in several places", c.Field, f.Name)
			}
			if out.field == "" {
				out.field, out.expr, out.computed = c.Field, "&e."+c.Field+sup.Path, c.Value
			}
			break
		}
	}
	if out.field != "" && !out.several {
		out.problem = nil
	}
	if len(embeds) > 1 {
		out.several = true
		out.problem = fmt.Errorf("several fields embed the component of %s: %s", f.Name, strings.Join(embeds, ", "))
	}
	return out
}

// hiddenField returns the first unexported field on the way from the
// component of column c to the one it embeds, sup, that code of package pkg
// cannot name, or "". Every step of the path is a component of Supers.
func hiddenField(c Component, sup Super, pkg string) string {
	owner, done := c.Key, ""
	for _, name := range strings.Split(strings.TrimPrefix(sup.Path, "."), ".") {
		if !token.IsExported(name) && PackageOf(owner) != pkg {
			return name
		}
		done += "." + name
		for _, s := range c.Supers {
			if s.Path == done {
				owner = s.Key
				break
			}
		}
	}
	return ""
}

// PackageOf returns the package of a full name or key, "path.Name".
func PackageOf(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return name[:i]
	}
	return ""
}
