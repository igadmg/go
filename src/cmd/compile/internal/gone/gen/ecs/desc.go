// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

type componentDesc struct {
	name     string
	fullName string
	fields   []descField
	version  int
	hash     typeHash
}

type descField struct {
	name  string
	typ   string // as declared
	flags uint32

	// inherited are the flags among flags that the base entity declares, not
	// this one: the schema hash is of what is declared.
	inherited uint32

	// data identifies the type in the schema hash (D102): what a save
	// writes for a saved field, the canonical type name for another one.
	// "" stands for typ.
	data string
}

// saved returns what the schema hash holds of the type of f.
func (f descField) saved() string {
	if f.data != "" {
		return f.data
	}
	return f.typ
}

const (
	flagA uint32 = 1 << iota
	flagDto
	flagSave
	flagVirtual
	flagAbstract
	flagTransient
	flagReference
	flagOptional
	flagAbsent
	flagSelf
	flagRef
	flagRead
	flagComputed // an entity field by value (D131); no tag sets it
)

func fieldFlagsAt(st *syntax.StructType, i int) uint32 {
	flags, _ := fieldTagAt(st, i)
	return flags
}

// optionalGroupAt returns the group name of an optional query field:
// ecs:"optional: one" names the group "one", a bare ecs:"optional" none.
// The group requires at least one of its fields to be present on the entity.
func optionalGroupAt(st *syntax.StructType, i int) string {
	if st == nil || i < 0 || i >= len(st.TagList) || st.TagList[i] == nil {
		return ""
	}
	value, err := strconv.Unquote(st.TagList[i].Value)
	if err != nil {
		return ""
	}
	o, ok := gone.ParseECSTag(value).Lookup("optional")
	if !ok || !o.HasValue {
		return ""
	}
	return o.Value
}

// accessorsOffAt reports an entity or query field tagged ecs:"a_": the
// entity gets no accessors of that component (D112). It is not a flag: it
// describes no data, and the descriptors do not carry it.
func accessorsOffAt(st *syntax.StructType, i int) bool {
	if st == nil || i < 0 || i >= len(st.TagList) || st.TagList[i] == nil {
		return false
	}
	return accessorsOff(st.TagList[i].Value)
}

func accessorsOff(lit string) bool {
	value, err := strconv.Unquote(lit)
	if err != nil {
		return false
	}
	_, off := gone.ParseECSTag(value).Lookup("a_")
	return off
}

// fieldTagAt returns the flags and the a:"Name" alias of field i.
func fieldTagAt(st *syntax.StructType, i int) (flags uint32, alias string) {
	if st == nil || i < 0 || i >= len(st.TagList) || st.TagList[i] == nil {
		return 0, ""
	}
	return parseFieldTag(st.TagList[i].Value)
}

func parseFieldFlags(lit string) uint32 {
	flags, _ := parseFieldTag(lit)
	return flags
}

func parseFieldTag(lit string) (uint32, string) {
	value, err := strconv.Unquote(lit)
	if err != nil {
		return 0, ""
	}
	var flags uint32
	var alias string
	for _, o := range gone.ParseECSTag(value).Options {
		switch o.Name {
		case "a":
			flags |= flagA
			if o.Value != "" {
				alias = o.Value
			}
		case "dto":
			flags |= flagDto
		case "save":
			flags |= flagSave
		case "virtual":
			flags |= flagVirtual
		case "abstract":
			flags |= flagAbstract
		case "transient":
			flags |= flagTransient
		case "reference":
			flags |= flagReference
		case "optional":
			flags |= flagOptional
		case "absent":
			flags |= flagAbsent
		case "self":
			flags |= flagSelf
		case "ref":
			flags |= flagRef
		case "read":
			flags |= flagRead
		}
	}
	return flags, alias
}

func fieldTypeString(expr string, pointer bool) string {
	if pointer {
		return "*" + expr
	}
	return expr
}

// componentData returns descField.data of a field of entity or query type
// expr that holds the component key: its full name, the same under every
// import name.
func componentData(pkg, key string) string {
	return "*" + canonicalMetaKey(pkg, key)
}

func entityDescFields(pkg string, em *entityMeta) []descField {
	fields := make([]descField, 0, len(em.fields))
	for _, f := range em.fields {
		d := descField{name: f.name, typ: fieldTypeString(f.expr, f.fill == nil), flags: f.flags, data: componentData(pkg, f.key)}
		if f.save {
			d.inherited = flagSave &^ f.flags
			d.flags |= flagSave
		}
		fields = append(fields, d)
	}
	return fields
}

func queryDescFields(pkg string, fields []queryField) []descField {
	out := make([]descField, 0, len(fields))
	for _, f := range fields {
		d := descField{name: f.name, typ: f.typ(), flags: f.flags, data: componentData(pkg, f.key)}
		if f.optionalGroup != "" {
			d.data += " optional: " + f.optionalGroup
		}
		out = append(out, d)
	}
	return out
}

func renderDesc(alias, varName, fullName, kind string, entry schemaEntry, fields []descField, base string, components []componentAccess) string {
	var b strings.Builder
	fmt.Fprintf(&b, "var %s = &%s.TypeDesc{\n", varName, alias)
	fmt.Fprintf(&b, "\tName: %q,\n", fullName)
	fmt.Fprintf(&b, "\tKind: %s.%s,\n", alias, kind)
	fmt.Fprintf(&b, "\tVersion: %d,\n\tFields: []%s.FieldDesc{\n", entry.Version, alias)
	for _, f := range fields {
		fmt.Fprintf(&b, "\t\t{Name: %q, Type: %q, Flags: %d},\n", f.name, f.typ, f.flags)
	}
	b.WriteString("\t},\n")
	if base != "" {
		fmt.Fprintf(&b, "\tBase: %q,\n", base)
	}
	if len(components) > 0 {
		fmt.Fprintf(&b, "\tComponents: []%s.Access{\n", alias)
		writeAccess(&b, components)
		b.WriteString("\t},\n")
	}
	if kind != "KindQuery" { // a query is not saved
		fmt.Fprintf(&b, "\tHash: %q,\n", strings.TrimPrefix(entry.Hash, hashPrefix))
		if entry.Old != "" {
			fmt.Fprintf(&b, "\tOldHash: %q,\n", entry.Old)
		}
	}
	b.WriteString("}\n\n")
	return b.String()
}

func componentDescFields(td *syntax.TypeDecl, file *syntax.File) []descField {
	st, ok := td.Type.(*syntax.StructType)
	if !ok {
		return nil
	}
	var fields []descField
	for idx, f := range st.FieldList {
		if f == nil {
			continue
		}
		// An embedded ecs.MetaTag only marks the declaration: it holds no
		// data and is never saved, so it is not part of the descriptor or
		// the schema hash. Writing or removing it changes no version.
		if f.Name == nil && gone.RuntimeMarker(file, f.Type) == "MetaTag" {
			continue
		}
		// Every other field takes part in the schema hash, including embedded
		// fields (empty name) and types typeRef does not model (slices,
		// maps, generic instances...): their structure is saved too.
		name := ""
		if f.Name != nil {
			name = f.Name.Value
		}
		typ := syntax.String(f.Type)
		if expr, _, pointer, ok := typeRef(f.Type, file); ok {
			typ = fieldTypeString(expr, pointer)
		}
		flags := fieldFlagsAt(st, idx)
		if isEcsRef(f.Type, file) {
			flags |= flagRef
		}
		fields = append(fields, descField{name: name, typ: typ, flags: flags})
	}
	return fields
}

// isEcsRef reports a field of type ecs.Ref[T]: its descriptor carries
// FlagRef, so debug tools show the id and do not follow the reference (D86).
// The type is already in the hash; FlagRef is not (schemaCodegenFlags).
func isEcsRef(t syntax.Expr, file *syntax.File) bool {
	ix, ok := t.(*syntax.IndexExpr)
	if !ok {
		return false
	}
	sel, ok := ix.X.(*syntax.SelectorExpr)
	if !ok || sel.Sel == nil || sel.Sel.Value != "Ref" {
		return false
	}
	x, ok := sel.X.(*syntax.Name)
	if !ok {
		return false
	}
	alias, ok := gone.ImportAlias(file, runtimePath, runtimeName)
	return ok && x.Value == alias
}

// superHashes returns the hashes of the local components that the component
// name embeds: a change in a base component bumps its subclasses (D35). One
// embedded through an alias is in the hash of the field (componentFields).
func (p *pkgState) superHashes(name string, visiting map[string]bool) map[string]typeHash {
	refs := make(map[string]typeHash)
	if p.hand[name] != nil {
		return refs // its DTO is all that is saved
	}
	for _, e := range p.comps.embedded(name) {
		if !e.alias && !imported(e.key) {
			refs[e.key] = p.componentHash(e.key, visiting)
		}
	}
	return refs
}

func (p *pkgState) componentHash(name string, visiting map[string]bool) typeHash {
	if h, ok := p.hashMemo[name]; ok || visiting[name] {
		return h
	}
	visiting[name] = true
	defer delete(visiting, name)
	full := p.pkg + "." + name
	h := combineHash(descriptorHash(full, kindComponent, p.savedFields(name, visiting)), p.superHashes(name, visiting))
	p.hashMemo[name] = h
	return h
}

// savedFields returns the fields that the schema hash of the local component
// name is of: its own, or those of a DTO written by hand.
func (p *pkgState) savedFields(name string, visiting map[string]bool) []descField {
	if h := p.hand[name]; h != nil {
		return p.handFields(h)
	}
	return p.componentFields(name, visiting)
}

// componentFields returns the fields of the local component name with their
// data for the schema hash (D102).
func (p *pkgState) componentFields(name string, visiting map[string]bool) []descField {
	td, file := p.comps.decl[name], p.comps.file[name]
	fields := componentDescFields(td, file)
	types, ok := p.ctx.Imports.(gone.Shapes)
	if !ok {
		return fields // a unit test
	}
	shapes := types.FieldShapes(name)
	n := 0
	for i, f := range td.Type.(*syntax.StructType).FieldList {
		if f == nil || f.Name == nil && gone.RuntimeMarker(file, f.Type) == "MetaTag" {
			continue // as in componentDescFields
		}
		d := &fields[n]
		n++
		if i < len(shapes) {
			d.data = shapes[i].Type
			if d.flags&flagDto != 0 {
				d.data = shapes[i].Shape
			}
		}
		if f.Name != nil {
			continue
		}
		// An embedded component is saved as its DTO.
		if key := p.comps.key(f.Type, file); key != "" && !imported(key) {
			h := p.componentHash(key, visiting)
			d.data = hex.EncodeToString(h.sum[:])
		} else if p.ext.hasDto(key) {
			if shape, ok := types.Shape(cutKey(key + "Dto")); ok {
				d.data = shape
			}
		}
	}
	return fields
}

// cutKey splits an imported key as splitKey, for a key known to be one.
func cutKey(key string) (path, name string) {
	path, name, _ = splitKey(key)
	return path, name
}

// emitComponents emits the descriptors and type ids of the local
// components.
func (p *pkgState) emitComponents() error {
	sink := p.sink
	componentNames, firstSpec, schema := p.componentNames, p.firstSpec, p.schema
	if len(componentNames) > 0 {
		names := make([]string, 0, len(componentNames))
		for name := range componentNames {
			names = append(names, name)
		}
		slices.Sort(names)

		outSpec := firstSpec
		alias, ok := gone.CodeAlias(outSpec.File, runtimePath, runtimeName)
		if !ok {
			sink.Errorf(outSpec.Pos(), "ecs: component descriptors: add import %q", runtimePath)
		} else {
			var b strings.Builder
			fmt.Fprintf(&b, "package %s\n\n", packageName(outSpec))
			gone.Line(&b, outSpec.Pos())
			for _, name := range names {
				td := p.comps.decl[name]
				if td == nil {
					continue
				}
				full := p.pkg + "." + name
				fields := p.componentFields(name, map[string]bool{})
				entry, hash := schema.add(full, kindComponent, p.savedFields(name, map[string]bool{}), p.superHashes(name, map[string]bool{}))
				cd := &componentDesc{name: name, fullName: full, fields: fields, version: entry.Version, hash: hash}
				p.componentByName[name] = cd
				b.WriteString(renderDesc(alias, "_"+name+"Desc", full, "KindComponent", entry, fields, "", nil))
				p.descVars = append(p.descVars, "_"+name+"Desc")
				// The component's type id for task barriers (D54):
				// task.Read(X_Type.Id), task.ReadType(X_Type).
				fmt.Fprintf(&b, "var %s_Type = &%s.TypeId{Name: %q, Version: %d}\n\n", name, alias, full, entry.Version)
				p.componentTypeVars = append(p.componentTypeVars, name+"_Type")
			}
			decls, err := gone.ParseGenerated(b.String())
			if err != nil {
				return fmt.Errorf("ecs: generated component descriptors: %w", err)
			}
			p.outputs = append(p.outputs, gone.Output{File: outSpec.File, Decls: decls})
		}
	}

	return nil
}
