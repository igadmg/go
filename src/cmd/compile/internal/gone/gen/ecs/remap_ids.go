// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// EcsRemapIds rewrites every id of a value in place (D60); EcsCloneIds
// unshares what holds them (D62). No id is ever rewritten by reflection.
//
// Ids live only in world data: components and events. Save packs the worlds
// in place and rewrites every id with one pass over the storages, so each
// component is visited once.
//
// Every local struct that holds an id, and every generated DTO that does,
// gets
//
//	func (c *T) EcsRemapIds(fn func(ecs.Id) ecs.Id)
//	func (c *T) EcsCloneIds()
//
// which cover every field: unexported, transient and not saved ones too.
// They follow ecs.Id, ecs.Ref[T], local structs (their own methods), local
// named types, pointers, slices, arrays, maps and anonymous structs. A map
// whose key holds ids is rebuilt, and an entry whose key loses an id (fn
// turns it into InvalidId) is dropped. EcsCloneIds copies every slice, map
// and pointer on the way to an id, so Save can filter a DTO, which shares
// them with the live component, without changing the component.
//
// A local generic struct whose fields can hold ids gets the same methods;
// a field of a type parameter goes through ecs.RemapAny and ecs.CloneAny,
// type switches on the instantiated type. A type of another package that
// holds ids must have both methods: its package's generator emits them, a
// plain Go package declares them by hand. A field of such a type without
// them is an error, not a value left with stale ids. Interfaces, functions
// and channels are not followed: ids are not kept in them (D60). A
// user-declared method wins.
//
// A storage whose components hold ids gets EcsRemapIds too: it rewrites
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

const (
	remapMethod = "EcsRemapIds"
	cloneMethod = "EcsCloneIds"
)

type remapGen struct {
	structs  map[string]*syntax.TypeDecl // local non-generic structs and DTOs
	generics map[string]*syntax.TypeDecl // local generic structs
	named    map[string]*syntax.TypeDecl // other local non-generic named types
	files    map[string]*syntax.File
	user     map[string]bool
	ext      *importedTypes
	sink     gone.Sink

	has      map[string]bool // local structs that hold ids
	foreign  map[string]bool // imported named types that hold ids
	visiting map[string]bool // local named types being expanded
	alias    string          // the runtime package in the current file

	clone   bool            // emit EcsCloneIds statements, not EcsRemapIds
	tparams map[string]bool // type parameters of the generic being emitted
	tpHold  bool            // a type parameter counts as holding an id
	pos     syntax.Pos      // the field being emitted, for errors
	missing map[string]bool // reported types of other packages
}

func (g *remapGen) method() string {
	if g.clone {
		return cloneMethod
	}
	return remapMethod
}

// call is the call of the method on x.
func (g *remapGen) call(x string) string {
	if g.clone {
		return x + "." + cloneMethod + "()"
	}
	return x + "." + remapMethod + "(fn)"
}

func (g *Generator) generateRemapIds(
	ctx *gone.Context,
	entities []*entityMeta,
	structDecl map[string]*syntax.TypeDecl,
	structFile map[string]*syntax.File,
	dtos map[string][]dtoField,
	ext *importedTypes,
	sink gone.Sink,
) []gone.Output {
	if ctx.PkgPath == runtimePath {
		// Package ecs declares the methods of its types by hand
		// (remap_runtime.go): generated code there would import itself.
		return nil
	}
	rg := &remapGen{
		structs:  make(map[string]*syntax.TypeDecl),
		generics: make(map[string]*syntax.TypeDecl),
		named:    make(map[string]*syntax.TypeDecl),
		files:    make(map[string]*syntax.File),
		user:     userMethods(ctx.Files),
		ext:      ext,
		sink:     sink,
		has:      make(map[string]bool),
		foreign:  make(map[string]bool),
		visiting: make(map[string]bool),
		alias:    runtimeName,
		missing:  make(map[string]bool),
	}
	for name, td := range structDecl {
		if len(td.TParamList) == 0 {
			rg.structs[name] = td
		} else {
			rg.generics[name] = td
		}
		rg.files[name] = structFile[name]
	}
	// The DTOs are generated next to their components: the same file, the
	// fields of the component (D39).
	for name, fields := range dtos {
		td := structDecl[name]
		if td == nil || len(fields) == 0 {
			continue
		}
		st := syntax.NewStructType(td.Pos())
		for _, f := range fields {
			st.FieldList = append(st.FieldList, syntax.NewField(td.Pos(), syntax.NewName(td.Pos(), f.name), f.expr))
		}
		dto := &syntax.TypeDecl{Name: syntax.NewName(td.Pos(), name+"Dto"), Type: st}
		dto.SetPos(td.Pos())
		rg.structs[name+"Dto"] = dto
		rg.files[name+"Dto"] = structFile[name]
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

	names := sortedKeys(rg.structs)
	genericNames := sortedKeys(rg.generics)

	// Which structs hold ids: a fixpoint, so recursive types settle.
	for _, name := range names {
		if rg.user[name+"."+remapMethod] {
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
	// methods emits both methods of the struct type st, with receiver recv,
	// unless the user declared them.
	methods := func(name, recv string, st *syntax.StructType, file *syntax.File) {
		for _, clone := range []bool{false, true} {
			rg.clone = clone
			if rg.user[name+"."+rg.method()] {
				continue
			}
			var body strings.Builder
			rg.emitStruct(&body, "\t", "c", st, file, 0)
			if clone {
				add(file, fmt.Sprintf("\nfunc (c *%s) %s() {\n%s}\n", recv, cloneMethod, body.String()))
			} else {
				add(file, fmt.Sprintf("\nfunc (c *%s) %s(fn func(%s.Id) %s.Id) {\n%s}\n", recv, remapMethod, rg.alias, rg.alias, body.String()))
			}
		}
		rg.clone = false
	}

	for _, name := range names {
		if !rg.has[name] {
			continue
		}
		file := rg.files[name]
		if file == nil || !runtimeIn(file) {
			continue
		}
		methods(name, name, rg.structs[name].Type.(*syntax.StructType), file)
	}

	// A local generic struct gets the methods when a field can hold an id
	// for some type arguments: an instance holds ids only for some of them,
	// and the instances are not all in this package.
	for _, name := range genericNames {
		td := rg.generics[name]
		st, ok := td.Type.(*syntax.StructType)
		file := rg.files[name]
		if !ok || file == nil || !rg.localGenericHas(name, true) || !runtimeIn(file) {
			continue
		}
		var params []string
		for _, p := range td.TParamList {
			if p != nil && p.Name != nil {
				params = append(params, p.Name.Value)
			}
		}
		rg.tparams, rg.tpHold = make(map[string]bool), true
		for _, p := range params {
			rg.tparams[p] = true
		}
		methods(name, name+"["+strings.Join(params, ", ")+"]", st, file)
		rg.tparams, rg.tpHold = nil, false
	}

	for _, em := range entities {
		if em.spec == nil || em.spec.File == nil || em.abstract || em.imported {
			continue
		}
		storage := gone.StorageTypeName(em.name)
		if rg.user[storage+"."+remapMethod] || !runtimeIn(em.spec.File) {
			continue
		}
		rg.pos = em.spec.Pos()
		var body strings.Builder
		for _, c := range em.components {
			var call string
			switch {
			case !strings.Contains(c.key, "."):
				if !rg.has[c.key] {
					continue
				}
				call = fmt.Sprintf("c.%s(fn)", remapMethod)
			case rg.foreignHas(c.key):
				rg.requireMethods(c.key)
				call = fmt.Sprintf("c.%s(fn)", remapMethod)
			default:
				continue
			}
			// Every reserved component, the pages of blocks too (D63).
			fmt.Fprintf(&body, "\tfor c := range s.%s.All() {\n\t\t%s\n\t}\n", c.field, call)
		}
		if body.Len() == 0 {
			continue
		}
		add(em.spec.File, fmt.Sprintf("\nfunc (s *%s) %s(fn func(%s.Id) %s.Id) {\n%s}\n", storage, remapMethod, rg.alias, rg.alias, body.String()))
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

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// requireMethods reports, once per type, a type of another package that
// holds ids but lacks EcsRemapIds or EcsCloneIds: its ids could not be
// rewritten, and reflection is not used for them (D62).
func (g *remapGen) requireMethods(key string) {
	if g.ext == nil || g.ext.imports == nil || g.missing[key] {
		return
	}
	path, name, ok := splitKey(key)
	if !ok {
		return
	}
	st, ok := g.ext.imports.Struct(path, name)
	if !ok || st.HasMethod(remapMethod) && st.HasMethod(cloneMethod) {
		return
	}
	g.missing[key] = true
	g.sink.Errorf(g.pos, "ecs: %s holds ecs ids but has no %s and %s; its package must declare them (a GONE package generates them), or the ids must not be kept in it (D62)", key, remapMethod, cloneMethod)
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
		g.pos = f.Pos()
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

// emit writes the statements that rewrite (or, with g.clone, unshare) the
// ids in x, an addressable expression of type t, and reports whether x
// holds ids. A value that holds ids may need no statement to unshare.
func (g *remapGen) emit(b *strings.Builder, ind, x string, t syntax.Expr, file *syntax.File, depth int) bool {
	switch t := t.(type) {
	case *syntax.ParenExpr:
		return g.emit(b, ind, x, t.X, file, depth)

	case *syntax.Name:
		if g.tparams[t.Value] {
			if !g.tpHold {
				return false
			}
			if g.clone {
				fmt.Fprintf(b, "%s%s.CloneAny(&%s)\n", ind, g.alias, x)
			} else {
				fmt.Fprintf(b, "%s%s.RemapAny(&%s, fn)\n", ind, g.alias, x)
			}
			return true
		}
		if g.structs[t.Value] != nil {
			if !g.has[t.Value] {
				return false
			}
			fmt.Fprintf(b, "%s%s\n", ind, g.call(x))
			return true
		}
		td := g.named[t.Value]
		if td == nil || g.visiting[t.Value] {
			return false // builtin, generic or recursive through itself
		}
		if g.user[t.Value+"."+g.method()] {
			fmt.Fprintf(b, "%s%s\n", ind, g.call(x))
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
			if !g.clone {
				fmt.Fprintf(b, "%s%s = fn(%s)\n", ind, x, x)
			}
			return true
		}
		if g.foreignHas(key) {
			g.requireMethods(key)
			fmt.Fprintf(b, "%s%s\n", ind, g.call(x))
			return true
		}
		return false

	case *syntax.IndexExpr:
		if _, ok := asRefElem(t, file); ok {
			if !g.clone {
				fmt.Fprintf(b, "%s%s.Id = fn(%s.Id)\n", ind, x, x)
			}
			return true
		}
		// An instance of a generic type: through its own methods.
		switch g.genericHas(t, file) {
		case genericMethods:
			fmt.Fprintf(b, "%s%s\n", ind, g.call(x))
			return true
		case genericDynamic:
			if g.clone {
				fmt.Fprintf(b, "%s%s.CloneAny(&%s)\n", ind, g.alias, x)
			} else {
				fmt.Fprintf(b, "%s%s.RemapAny(&%s, fn)\n", ind, g.alias, x)
			}
			return true
		}
		return false

	case *syntax.Operation:
		if t.Op != syntax.Mul || t.Y != nil {
			return false
		}
		if g.clone {
			// The pointee is copied: the value no longer shares it.
			p := fmt.Sprintf("p%d", depth)
			var inner strings.Builder
			if !g.emit(&inner, ind+"\t", p, t.X, file, depth+1) {
				return false
			}
			fmt.Fprintf(b, "%sif %s != nil {\n%s\t%s := *%s\n%s%s\t%s = &%s\n%s}\n",
				ind, x, ind, p, x, inner.String(), ind, x, p, ind)
			return true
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
		var inner strings.Builder
		i := fmt.Sprintf("i%d", depth)
		if !g.emit(&inner, ind+"\t", x+"["+i+"]", t.Elem, file, depth+1) {
			return false
		}
		if g.clone {
			fmt.Fprintf(b, "%s%s = %s.CloneSlice(%s)\n", ind, x, g.alias, x)
		}
		if inner.Len() > 0 {
			fmt.Fprintf(b, "%sfor %s := range %s {\n%s%s}\n", ind, i, x, inner.String(), ind)
		}
		return true

	case *syntax.ArrayType:
		var inner strings.Builder
		i := fmt.Sprintf("i%d", depth)
		if !g.emit(&inner, ind+"\t", x+"["+i+"]", t.Elem, file, depth+1) {
			return false
		}
		if inner.Len() > 0 {
			fmt.Fprintf(b, "%sfor %s := range %s {\n%s%s}\n", ind, i, x, inner.String(), ind)
		}
		return true

	case *syntax.MapType:
		return g.emitMap(b, ind, x, t, file, depth)

	case *syntax.StructType:
		return g.emitStruct(b, ind, x, t, file, depth)
	}
	// Interfaces, functions, channels: D60 keeps ids out of them.
	return false
}

func (g *remapGen) emitMap(b *strings.Builder, ind, x string, t *syntax.MapType, file *syntax.File, depth int) bool {
	k, v, m := fmt.Sprintf("k%d", depth), fmt.Sprintf("v%d", depth), fmt.Sprintf("m%d", depth)

	// The key: an id or a ref through RemapKey, another key that holds
	// ids through its statements and RemapKeyFunc.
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
	var key strings.Builder
	keyHas := keyExpr != ""
	if !keyHas {
		clone := g.clone
		g.clone = false // a key is a value: it is only rewritten
		keyHas = g.emit(&key, ind+"\t\t\t", k, t.Key, file, depth+1)
		g.clone = clone
	}

	var val strings.Builder
	valInd := ind + "\t"
	if keyHas || g.clone {
		valInd = ind + "\t\t"
	}
	hasVal := g.emit(&val, valInd, v, t.Value, file, depth+1)
	if !keyHas && !hasVal {
		return false
	}

	if g.clone {
		// A new map with the same keys; the values are unshared.
		fmt.Fprintf(b, "%sif %s != nil {\n", ind, x)
		fmt.Fprintf(b, "%s\t%s := make(%s, len(%s))\n", ind, m, syntax.String(t), x)
		fmt.Fprintf(b, "%s\tfor %s, %s := range %s {\n", ind, k, v, x)
		b.WriteString(val.String())
		fmt.Fprintf(b, "%s\t\t%s[%s] = %s\n", ind, m, k, v)
		fmt.Fprintf(b, "%s\t}\n%s\t%s = %s\n%s}\n", ind, ind, x, m, ind)
		return true
	}

	if !keyHas {
		fmt.Fprintf(b, "%sfor %s, %s := range %s {\n%s%s\t%s[%s] = %s\n%s}\n",
			ind, k, v, x, val.String(), ind, x, k, v, ind)
		return true
	}

	fmt.Fprintf(b, "%sif len(%s) > 0 {\n", ind, x)
	fmt.Fprintf(b, "%s\t%s := make(%s, len(%s))\n", ind, m, syntax.String(t), x)
	fmt.Fprintf(b, "%s\tfor %s, %s := range %s {\n", ind, k, v, x)
	if keyExpr != "" {
		fmt.Fprintf(b, "%s\t\tvar ok bool\n", ind)
		fmt.Fprintf(b, "%s\t\tif %s, ok = %s.RemapKey(%s, fn); !ok {\n%s\t\t\tcontinue\n%s\t\t}\n", ind, keyExpr, g.alias, keyExpr, ind, ind)
	} else {
		fmt.Fprintf(b, "%s\t\tif !%s.RemapKeyFunc(fn, func(fn func(%s.Id) %s.Id) {\n%s%s\t\t}) {\n%s\t\t\tcontinue\n%s\t\t}\n",
			ind, g.alias, g.alias, g.alias, key.String(), ind, ind, ind)
	}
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

// generic is how an instance of a generic type is rewritten.
type generic int

const (
	genericNone    generic = iota // it holds no id
	genericMethods                // through the methods of the generic type
	genericDynamic                // through ecs.RemapAny / ecs.CloneAny
)

// genericHas reports how an instance of a generic type is rewritten. A
// local generic holds ids when a field does whatever the type arguments
// are, or when a type argument holds ids and the generic has a field of a
// type parameter. One of another package holds them when its declaration
// does, or when a type argument does: then it must have the methods
// (requireMethods). Inside a generic, an argument that holds ids only as a
// type parameter is known when the generic is instantiated: the instance
// of another package is then rewritten dynamically, which does nothing when
// it has no methods, and is not an error here.
func (g *remapGen) genericHas(t *syntax.IndexExpr, file *syntax.File) generic {
	var args []syntax.Expr
	if l, ok := t.Index.(*syntax.ListExpr); ok {
		args = l.ElemList
	} else {
		args = []syntax.Expr{t.Index}
	}
	argHas, argConcrete := false, false
	for _, a := range args {
		var scratch strings.Builder
		if g.emit(&scratch, "", "x", a, file, 0) {
			argHas = true
			hold := g.tpHold
			g.tpHold = false
			if g.emit(&scratch, "", "x", a, file, 0) {
				argConcrete = true
			}
			g.tpHold = hold
		}
	}
	switch base := t.X.(type) {
	case *syntax.Name:
		if g.generics[base.Value] == nil {
			return genericNone
		}
		if g.localGenericHas(base.Value, false) || argHas && g.localGenericHas(base.Value, true) {
			return genericMethods
		}
	case *syntax.SelectorExpr:
		if pkg, ok := base.X.(*syntax.Name); ok && base.Sel != nil {
			key := importKey(file, pkg.Value, base.Sel.Value)
			if argConcrete || g.foreignHas(key) {
				g.requireMethods(key)
				return genericMethods
			}
			if argHas {
				return genericDynamic
			}
		}
	}
	return genericNone
}

// localGenericHas reports whether a field of the local generic type name
// holds ids; with tpHold, a field of a type parameter counts as one.
func (g *remapGen) localGenericHas(name string, tpHold bool) bool {
	td := g.generics[name]
	if td == nil || g.visiting[name] {
		return false
	}
	st, ok := td.Type.(*syntax.StructType)
	if !ok {
		return false
	}
	g.visiting[name] = true
	saved, savedHold, savedClone, savedPos := g.tparams, g.tpHold, g.clone, g.pos
	g.tparams, g.tpHold, g.clone = make(map[string]bool), tpHold, false
	for _, p := range td.TParamList {
		if p != nil && p.Name != nil {
			g.tparams[p.Name.Value] = true
		}
	}
	var scratch strings.Builder
	has := g.emitStruct(&scratch, "", "x", st, g.files[name], 0)
	g.tparams, g.tpHold, g.clone, g.pos = saved, savedHold, savedClone, savedPos
	delete(g.visiting, name)
	return has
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
