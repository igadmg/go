// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// EcsRemapIds rewrites every id of a value in place (D60).
//
// Ids live only in world data: components and events. Save packs the worlds
// in place and rewrites every id with one pass over the storages, so each
// component is visited once; a component refers to other entities by id,
// never by pointer, so nothing is walked through references.
//
// Every local struct that holds an id gets
//
//	func (c *T) EcsRemapIds(fn func(ecs.Id) ecs.Id)
//
// which covers every field: unexported, transient and not saved ones too.
// It follows ecs.Id, ecs.Ref[T], local structs (their own EcsRemapIds),
// local named types, pointers, slices, arrays, maps and anonymous structs.
// A map keyed by an id is rebuilt, and an entry whose key fn turns into
// InvalidId is dropped. A value of a type of another package goes through
// ecs.RemapValue: its EcsRemapIds when it has one, reflection otherwise.
// Interfaces, functions and channels are not followed: D60 does not allow
// ids in them. A user-declared EcsRemapIds wins.
//
// A storage whose components hold ids gets the same method: it rewrites
// every slot of those columns. Free slots are zero, so fn must keep the
// null id.

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

type remapGen struct {
	structs  map[string]*syntax.TypeDecl // local non-generic structs
	named    map[string]*syntax.TypeDecl // other local non-generic named types
	files    map[string]*syntax.File
	srcFiles []*syntax.File
	user     map[string]bool
	ext      *importedTypes

	has      map[string]bool // local structs that hold ids
	foreign  map[string]bool // imported named types that hold ids
	visiting map[string]bool // local named types being expanded
	alias    string          // the runtime package in the current file
}

func (g *Generator) generateRemapIds(
	ctx *gone.Context,
	entities []*entityMeta,
	structDecl map[string]*syntax.TypeDecl,
	structFile map[string]*syntax.File,
	ext *importedTypes,
	sink gone.Sink,
) []gone.Output {
	rg := &remapGen{
		structs:  make(map[string]*syntax.TypeDecl),
		named:    make(map[string]*syntax.TypeDecl),
		files:    make(map[string]*syntax.File),
		srcFiles: ctx.Files,
		user:     userMethods(ctx.Files),
		ext:      ext,
		has:      make(map[string]bool),
		foreign:  make(map[string]bool),
		visiting: make(map[string]bool),
		alias:    runtimeName,
	}
	for name, td := range structDecl {
		if len(td.TParamList) == 0 {
			rg.structs[name] = td
			rg.files[name] = structFile[name]
		}
	}
	for _, f := range ctx.Files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			td, ok := d.(*syntax.TypeDecl)
			if !ok || td.Name == nil || len(td.TParamList) != 0 {
				continue
			}
			if _, isStruct := td.Type.(*syntax.StructType); isStruct {
				continue
			}
			rg.named[td.Name.Value] = td
			rg.files[td.Name.Value] = f
		}
	}

	var names []string
	for name := range rg.structs {
		names = append(names, name)
	}
	sort.Strings(names)

	// Which structs hold ids: a fixpoint, so recursive types settle.
	for _, name := range names {
		if rg.user[name+".EcsRemapIds"] {
			rg.has[name] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, name := range names {
			if rg.has[name] {
				continue
			}
			var scratch strings.Builder
			if rg.emitStruct(&scratch, "\t", "c", rg.structs[name].Type.(*syntax.StructType), rg.files[name], 0) {
				rg.has[name] = true
				changed = true
			}
		}
	}

	outByFile := make(map[*syntax.File]*strings.Builder)
	var files []*syntax.File
	add := func(file *syntax.File, src string) {
		b := outByFile[file]
		if b == nil {
			b = new(strings.Builder)
			fmt.Fprintf(b, "package %s\n\n", file.PkgName.Value)
			outByFile[file] = b
			files = append(files, file)
		}
		b.WriteString(src)
	}
	runtimeIn := func(file *syntax.File) bool {
		alias, err := ensureImport(file, runtimePath, runtimeName)
		if err != nil {
			sink.Errorf(file.Pos(), "ecs: generated EcsRemapIds: %v", err)
			return false
		}
		rg.alias = alias
		return true
	}

	for _, name := range names {
		if !rg.has[name] || rg.user[name+".EcsRemapIds"] {
			continue
		}
		file := rg.files[name]
		if file == nil || !runtimeIn(file) {
			continue
		}
		var body strings.Builder
		rg.emitStruct(&body, "\t", "c", rg.structs[name].Type.(*syntax.StructType), file, 0)
		add(file, fmt.Sprintf("\nfunc (c *%s) EcsRemapIds(fn func(%s.Id) %s.Id) {\n%s}\n", name, rg.alias, rg.alias, body.String()))
	}

	for _, em := range entities {
		if em.spec == nil || em.spec.File == nil || em.abstract || em.imported {
			continue
		}
		storage := gone.StorageTypeName(em.name)
		if rg.user[storage+".EcsRemapIds"] || !runtimeIn(em.spec.File) {
			continue
		}
		var body strings.Builder
		for _, c := range em.components {
			var call string
			switch {
			case !strings.Contains(c.key, "."):
				if !rg.has[c.key] {
					continue
				}
				call = fmt.Sprintf("s.%s.Item(i).EcsRemapIds(fn)", c.field)
			case rg.foreignHas(c.key):
				call = fmt.Sprintf("%s.RemapValue(s.%s.Item(i), fn)", rg.alias, c.field)
			default:
				continue
			}
			fmt.Fprintf(&body, "\tfor i := range s.%s.Len() {\n\t\t%s\n\t}\n", c.field, call)
		}
		if body.Len() == 0 {
			continue
		}
		add(em.spec.File, fmt.Sprintf("\nfunc (s *%s) EcsRemapIds(fn func(%s.Id) %s.Id) {\n%s}\n", storage, rg.alias, rg.alias, body.String()))
	}

	var outputs []gone.Output
	for _, f := range files {
		decls, err := gone.ParseGenerated(outByFile[f].String())
		if err != nil {
			sink.Errorf(f.Pos(), "ecs: generated EcsRemapIds: %v", err)
			continue
		}
		outputs = append(outputs, gone.Output{File: f, Decls: decls})
	}
	return outputs
}

// emitStruct writes the statements that rewrite the fields of x, a struct
// value, and reports whether there were any.
func (g *remapGen) emitStruct(b *strings.Builder, ind, x string, st *syntax.StructType, file *syntax.File, depth int) bool {
	found := false
	for _, f := range st.FieldList {
		if f == nil {
			continue
		}
		name := ""
		if f.Name != nil {
			name = f.Name.Value
		} else {
			name = embeddedFieldName(f.Type)
		}
		if name == "" || name == "_" {
			continue
		}
		if g.emit(b, ind, x+"."+name, f.Type, file, depth) {
			found = true
		}
	}
	return found
}

// embeddedFieldName is the field name of an embedded T, *T, p.T or T[A].
func embeddedFieldName(t syntax.Expr) string {
	for {
		switch x := t.(type) {
		case *syntax.ParenExpr:
			t = x.X
		case *syntax.Operation:
			if x.Op != syntax.Mul || x.Y != nil {
				return ""
			}
			t = x.X
		case *syntax.IndexExpr:
			t = x.X
		case *syntax.SelectorExpr:
			if x.Sel == nil {
				return ""
			}
			return x.Sel.Value
		case *syntax.Name:
			return x.Value
		default:
			return ""
		}
	}
}

// emit writes the statements that rewrite the ids in x, an addressable
// expression of type t, and reports whether there were any.
func (g *remapGen) emit(b *strings.Builder, ind, x string, t syntax.Expr, file *syntax.File, depth int) bool {
	switch t := t.(type) {
	case *syntax.ParenExpr:
		return g.emit(b, ind, x, t.X, file, depth)

	case *syntax.Name:
		if g.structs[t.Value] != nil {
			if !g.has[t.Value] {
				return false
			}
			fmt.Fprintf(b, "%s%s.EcsRemapIds(fn)\n", ind, x)
			return true
		}
		td := g.named[t.Value]
		if td == nil || g.visiting[t.Value] {
			return false // builtin, generic or recursive through itself
		}
		if g.user[t.Value+".EcsRemapIds"] {
			fmt.Fprintf(b, "%s%s.EcsRemapIds(fn)\n", ind, x)
			return true
		}
		g.visiting[t.Value] = true
		defer delete(g.visiting, t.Value)
		return g.emit(b, ind, x, td.Type, g.files[t.Value], depth)

	case *syntax.SelectorExpr:
		pkg, ok := t.X.(*syntax.Name)
		if !ok || t.Sel == nil {
			return false
		}
		key := importKey(file, pkg.Value, t.Sel.Value)
		if key == runtimePath+".Id" {
			fmt.Fprintf(b, "%s%s = fn(%s)\n", ind, x, x)
			return true
		}
		if g.foreignHas(key) {
			fmt.Fprintf(b, "%s%s.RemapValue(&%s, fn)\n", ind, g.alias, x)
			return true
		}
		return false

	case *syntax.IndexExpr:
		if _, ok := asRefElem(t, file); ok {
			fmt.Fprintf(b, "%s%s.Id = fn(%s.Id)\n", ind, x, x)
			return true
		}
		// An instance of a generic type: by reflection, when the type or
		// one of its arguments may hold an id.
		if g.genericHas(t, file) {
			fmt.Fprintf(b, "%s%s.RemapValue(&%s, fn)\n", ind, g.alias, x)
			return true
		}
		return false

	case *syntax.Operation:
		if t.Op != syntax.Mul || t.Y != nil {
			return false
		}
		var inner strings.Builder
		elem := "(*" + x + ")"
		if n, ok := t.X.(*syntax.Name); ok && g.structs[n.Value] != nil {
			elem = x // a method call goes through the pointer
		}
		if !g.emit(&inner, ind+"\t", elem, t.X, file, depth) {
			return false
		}
		fmt.Fprintf(b, "%sif %s != nil {\n%s%s}\n", ind, x, inner.String(), ind)
		return true

	case *syntax.SliceType:
		return g.emitLoop(b, ind, x, t.Elem, file, depth)
	case *syntax.ArrayType:
		return g.emitLoop(b, ind, x, t.Elem, file, depth)

	case *syntax.MapType:
		return g.emitMap(b, ind, x, t, file, depth)

	case *syntax.StructType:
		return g.emitStruct(b, ind, x, t, file, depth)
	}
	// Interfaces, functions, channels: D60 keeps ids out of them.
	return false
}

func (g *remapGen) emitLoop(b *strings.Builder, ind, x string, elem syntax.Expr, file *syntax.File, depth int) bool {
	i := fmt.Sprintf("i%d", depth)
	var inner strings.Builder
	if !g.emit(&inner, ind+"\t", x+"["+i+"]", elem, file, depth+1) {
		return false
	}
	fmt.Fprintf(b, "%sfor %s := range %s {\n%s%s}\n", ind, i, x, inner.String(), ind)
	return true
}

func (g *remapGen) emitMap(b *strings.Builder, ind, x string, t *syntax.MapType, file *syntax.File, depth int) bool {
	k, v := fmt.Sprintf("k%d", depth), fmt.Sprintf("v%d", depth)

	// The key: an id or a ref is rewritten and the map rebuilt; another
	// key type that holds ids is left to reflection.
	keyExpr := ""
	switch kt := unparen(t.Key).(type) {
	case *syntax.SelectorExpr:
		if pkg, ok := kt.X.(*syntax.Name); ok && kt.Sel != nil && importKey(file, pkg.Value, kt.Sel.Value) == runtimePath+".Id" {
			keyExpr = k
		}
	case *syntax.IndexExpr:
		if _, ok := asRefElem(kt, file); ok {
			keyExpr = k + ".Id"
		}
	}
	if keyExpr == "" {
		var scratch strings.Builder
		if g.emit(&scratch, "", k, t.Key, file, depth+1) {
			fmt.Fprintf(b, "%s%s.RemapValue(&%s, fn)\n", ind, g.alias, x)
			return true
		}
	}

	var val strings.Builder
	valInd := ind + "\t"
	if keyExpr != "" {
		valInd = ind + "\t\t"
	}
	hasVal := g.emit(&val, valInd, v, t.Value, file, depth+1)

	if keyExpr == "" {
		if !hasVal {
			return false
		}
		fmt.Fprintf(b, "%sfor %s, %s := range %s {\n%s%s\t%s[%s] = %s\n%s}\n",
			ind, k, v, x, val.String(), ind, x, k, v, ind)
		return true
	}

	m := fmt.Sprintf("m%d", depth)
	fmt.Fprintf(b, "%sif len(%s) > 0 {\n", ind, x)
	fmt.Fprintf(b, "%s\t%s := make(%s, len(%s))\n", ind, m, syntax.String(t), x)
	fmt.Fprintf(b, "%s\tfor %s, %s := range %s {\n", ind, k, v, x)
	fmt.Fprintf(b, "%s\t\tvar ok bool\n", ind)
	fmt.Fprintf(b, "%s\t\tif %s, ok = %s.RemapKey(%s, fn); !ok {\n%s\t\t\tcontinue\n%s\t\t}\n", ind, keyExpr, g.alias, keyExpr, ind, ind)
	b.WriteString(val.String())
	fmt.Fprintf(b, "%s\t\t%s[%s] = %s\n", ind, m, k, v)
	fmt.Fprintf(b, "%s\t}\n%s\t%s = %s\n%s}\n", ind, ind, x, m, ind)
	return true
}

func unparen(t syntax.Expr) syntax.Expr {
	for {
		p, ok := t.(*syntax.ParenExpr)
		if !ok {
			return t
		}
		t = p.X
	}
}

// genericHas reports whether an instance of a generic type may hold an id:
// one of its type arguments does, or its declaration does.
func (g *remapGen) genericHas(t *syntax.IndexExpr, file *syntax.File) bool {
	var args []syntax.Expr
	if l, ok := t.Index.(*syntax.ListExpr); ok {
		args = l.ElemList
	} else {
		args = []syntax.Expr{t.Index}
	}
	for _, a := range args {
		var scratch strings.Builder
		if g.emit(&scratch, "", "x", a, file, 0) {
			return true
		}
	}
	switch base := t.X.(type) {
	case *syntax.Name:
		// A local generic type: its fields, with the type parameters
		// unknown names.
		return g.localGenericHas(base.Value)
	case *syntax.SelectorExpr:
		if pkg, ok := base.X.(*syntax.Name); ok && base.Sel != nil {
			return g.foreignHas(importKey(file, pkg.Value, base.Sel.Value))
		}
	}
	return false
}

// localGenericHas reports whether the local generic type name declares a
// field that holds an id whatever its type arguments are.
func (g *remapGen) localGenericHas(name string) bool {
	if g.visiting[name] {
		return false
	}
	for _, file := range g.srcFiles {
		for _, d := range file.DeclList {
			td, ok := d.(*syntax.TypeDecl)
			if !ok || td.Name == nil || td.Name.Value != name || len(td.TParamList) == 0 {
				continue
			}
			g.visiting[name] = true
			defer delete(g.visiting, name)
			var scratch strings.Builder
			return g.emit(&scratch, "", "x", td.Type, file, 0)
		}
	}
	return false
}

// runtimeIdRe matches ecs.Id and ecs.Ref in a type string of export data.
var runtimeIdRe = regexp.MustCompile(`(?:^|[^\w./])` + regexp.QuoteMeta(runtimePath) + `\.(?:Id|Ref)\b`)

// foreignHas reports whether the imported named type key ("path.Name")
// holds an id: one of its fields is an ecs.Id or ecs.Ref, or a named type
// that holds one. Only struct types are described by export data, so a
// named non-struct type of another package is taken to hold none.
func (g *remapGen) foreignHas(key string) bool {
	if v, ok := g.foreign[key]; ok {
		return v
	}
	g.foreign[key] = false // a recursive type settles on its other fields
	if g.ext == nil || g.ext.imports == nil {
		return false
	}
	path, name, ok := splitKey(key)
	if !ok {
		return false
	}
	st, ok := g.ext.imports.Struct(path, name)
	if !ok {
		return false
	}
	for _, f := range st.Fields {
		if runtimeIdRe.MatchString(f.Type) {
			g.foreign[key] = true
			return true
		}
		for _, p := range f.TypePackages {
			for _, ref := range qualifiedNames(f.Type, p.Path) {
				if g.foreignHas(p.Path + "." + ref) {
					g.foreign[key] = true
					return true
				}
			}
		}
	}
	return false
}

// qualifiedNames returns the names that typ qualifies with path.
func qualifiedNames(typ, path string) []string {
	var out []string
	prefix := path + "."
	for i := 0; ; {
		j := strings.Index(typ[i:], prefix)
		if j < 0 {
			return out
		}
		j += i
		start := j + len(prefix)
		if j > 0 {
			c := typ[j-1]
			if c == '/' || c == '.' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
				i = start
				continue
			}
		}
		end := start
		for end < len(typ) {
			c := typ[end]
			if c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80 {
				end++
				continue
			}
			break
		}
		if end > start {
			out = append(out, typ[start:end])
		}
		i = end
	}
}
