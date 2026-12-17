// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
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
	hash     [16]byte
}

type descField struct {
	name  string
	typ   string
	flags uint32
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

func entityDescFields(em *entityMeta) []descField {
	fields := make([]descField, 0, len(em.fields))
	for _, f := range em.fields {
		fields = append(fields, descField{name: f.name, typ: fieldTypeString(f.expr, f.pointer), flags: f.flags})
	}
	return fields
}

func queryDescFields(fields []queryField) []descField {
	out := make([]descField, 0, len(fields))
	for _, f := range fields {
		out = append(out, descField{name: f.name, typ: fieldTypeString(f.expr, f.pointer), flags: f.flags})
	}
	return out
}

func renderDesc(alias, varName, fullName, kind string, version int, fields []descField, base string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "var %s = &%s.TypeDesc{\n", varName, alias)
	fmt.Fprintf(&b, "\tName: %q,\n", fullName)
	fmt.Fprintf(&b, "\tKind: %s.%s,\n", alias, kind)
	fmt.Fprintf(&b, "\tVersion: %d,\n\tFields: []%s.FieldDesc{\n", version, alias)
	for _, f := range fields {
		fmt.Fprintf(&b, "\t\t{Name: %q, Type: %q, Flags: %d},\n", f.name, f.typ, f.flags)
	}
	b.WriteString("\t},\n")
	if base != "" {
		fmt.Fprintf(&b, "\tBase: %q,\n", base)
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
		if f.Name == nil && isMetaTag(f.Type) {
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

// emitComponents emits the descriptors and type ids of the local
// components.
func (p *pkgState) emitComponents() error {
	ctx, sink := p.ctx, p.sink
	structDecl, structFile, supers := p.structDecl, p.structFile, p.supers
	componentNames, firstSpec, schema := p.componentNames, p.firstSpec, p.schema
	// A component that embeds local components includes their structural
	// hashes, so a change in a base component bumps its subclasses (D35).
	hashMemo := p.hashMemo
	var componentHash func(name string, visiting map[string]bool) [16]byte
	var superHashes func(name string) map[string][16]byte
	superHashesV := func(name string, visiting map[string]bool) map[string][16]byte {
		var refs map[string][16]byte
		for _, r := range supers[name] {
			if structDecl[r.key] == nil || strings.Count(r.path, ".") != 1 {
				continue // imported, or not a direct embedding
			}
			if refs == nil {
				refs = make(map[string][16]byte)
			}
			refs[r.key] = componentHash(r.key, visiting)
		}
		return refs
	}
	componentHash = func(name string, visiting map[string]bool) [16]byte {
		if h, ok := hashMemo[name]; ok || visiting[name] {
			return h
		}
		visiting[name] = true
		defer delete(visiting, name)
		full := packageFullName(ctx, firstSpec) + "." + name
		h := combineHash(descriptorHash(full, kindComponent, componentDescFields(structDecl[name], structFile[name])), superHashesV(name, visiting))
		hashMemo[name] = h
		return h
	}
	superHashes = func(name string) map[string][16]byte {
		return superHashesV(name, map[string]bool{})
	}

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
				td := structDecl[name]
				if td == nil {
					continue
				}
				full := packageFullName(ctx, outSpec) + "." + name
				fields := componentDescFields(td, structFile[name])
				version, hash := schema.add(full, kindComponent, fields, superHashes(name))
				cd := &componentDesc{name: name, fullName: full, fields: fields, version: version, hash: hash}
				p.componentByName[name] = cd
				b.WriteString(renderDesc(alias, "_"+name+"Desc", full, "KindComponent", version, fields, ""))
				p.descVars = append(p.descVars, "_"+name+"Desc")
				// The component's type id for task barriers (D54):
				// task.Read(X_Type.Id), task.ReadType(X_Type).
				fmt.Fprintf(&b, "var %s_Type = &%s.TypeId{Name: %q, Version: %d}\n\n", name, alias, full, version)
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
