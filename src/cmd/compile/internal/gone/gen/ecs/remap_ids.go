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
// They follow ecs.Ref[T], local structs and named types (their own
// methods), slices, arrays, maps and anonymous structs. A map whose key
// holds ids is rebuilt, and an entry whose key loses an id (fn turns it
// into InvalidId) is dropped (D67). EcsCloneIds copies every slice and map
// on the way to an id, so Save can filter a DTO, which shares them with the
// live component, without changing the component.
//
// Pointers are not followed (D76): a pointee may be shared by several
// components or reach itself, and a pack would rewrite it twice or never
// stop. Ids behind a pointer, like raw ids, are the component's own
// business: a component type that declares
//
//	func (c *T) EcsRepackIds(fn func(ecs.Id) ecs.Id)
//
// gets it called by its storage's EcsRemapIds, that is by every pack, on
// every reserved slot (free slots are zero), after the generated rewrite.
// It is not called on Save or Load: they write and read DTOs.
//
// An entity is referenced by ecs.Ref[T] only (D64, D66). In components and
// events the generator reports as errors a raw ecs.Id, which is not
// rewritten, and a handle: a value of an entity or query type, which
// points into storage pages that pack moves. A handle lives only in a
// system or a call. A type that keeps a raw id on purpose declares both
// methods itself; a handle is an error there too.
//
// A local generic type whose fields can hold ids gets the same methods;
// a field of a type parameter goes through ecs.RemapAny and ecs.CloneAny,
// which reach an ecs.Ref and a type with the methods. A type argument that
// holds refs only in a slice, map or array is an error: RemapAny
// could not reach them. A type of another package that holds refs must
// have both methods: its package's generator emits them, a plain Go package
// declares them by hand. A field of such a type without them is an error,
// not a value left with stale ids. Interfaces, functions and channels are
// not followed: ids are not kept in them (D60). A user-declared method
// wins, and a type that declares one of the two must declare both.
//
// A storage whose components hold ids gets EcsRemapIds too: it rewrites
// every slot of those columns. Free slots are zero, so fn must keep the
// null id.

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

const (
	remapMethod  = "EcsRemapIds"
	cloneMethod  = "EcsCloneIds"
	repackMethod = "EcsRepackIds"
)

type remapGen struct {
	structs  map[string]*syntax.TypeDecl // local non-generic structs and DTOs
	generics map[string]*syntax.TypeDecl // local generic types
	named    map[string]*syntax.TypeDecl // other local non-generic types and aliases
	files    map[string]*syntax.File
	user     map[string]bool
	ext      *importedTypes
	sink     gone.Sink

	has      map[string]bool // local structs that hold ids
	foreign  map[string]bool // imported named types that hold ids
	visiting map[string]bool // local named types being expanded
	alias    string          // the runtime package in the current file

	clone    bool                // emit EcsCloneIds statements, not EcsRemapIds
	tparams  map[string]bool     // type parameters of the generic being emitted
	tpHold   bool                // a type parameter counts as holding an id
	pos      syntax.Pos          // the field being emitted, for errors
	missing  map[string]bool     // reported types of other packages
	reported map[syntax.Pos]bool // reported type arguments, raw ids and handles

	handles map[string]syntax.GoneKind // local entities and queries

	target  *syntax.File // the file the methods being emitted go to
	mapName string       // the named map type emitMap is called for, or ""

	aliases map[string]*foreignAlias // expanded aliases of other packages (R24)
}

// foreignAlias is the type an alias of another package stands for, parsed
// in a file of its own whose imports are the qualifiers of the type (R24).
type foreignAlias struct {
	typ  syntax.Expr
	file *syntax.File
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
	events map[string]bool,
	ext *importedTypes,
	sink gone.Sink,
) (outputs []gone.Output, holdsRefs func(name string) bool) {
	if ctx.PkgPath == runtimePath {
		// Package ecs declares the methods of its types by hand
		// (remap_runtime.go): generated code there would import itself.
		return nil, func(string) bool { return false }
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
		reported: make(map[syntax.Pos]bool),
		handles:  make(map[string]syntax.GoneKind),
	}
	for _, spec := range ctx.Specs {
		if spec != nil && (spec.Kind == syntax.GoneEntity || spec.Kind == syntax.GoneQuery) && spec.Name() != "" {
			rg.handles[spec.Name()] = spec.Kind
		}
	}
	for name, td := range structDecl {
		switch {
		case td.Alias:
			rg.named[name] = td // an alias has no methods: expanded
		case len(td.TParamList) == 0:
			rg.structs[name] = td
		default:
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
			st.FieldList = append(st.FieldList, syntax.NewField(td.Pos(), syntax.NewName(td.Pos(), f.dto), f.expr))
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
			if !ok || td.Name == nil {
				continue
			}
			if _, isStruct := td.Type.(*syntax.StructType); isStruct {
				continue
			}
			if len(td.TParamList) != 0 {
				if !td.Alias {
					rg.generics[td.Name.Value] = td
				}
			} else {
				rg.named[td.Name.Value] = td
			}
			rg.files[td.Name.Value] = f
		}
	}

	names := slices.Sorted(maps.Keys(rg.structs))
	namedNames := slices.Sorted(maps.Keys(rg.named))
	genericNames := slices.Sorted(maps.Keys(rg.generics))

	// A type that declares one of the methods must declare both: the other
	// one, generated from its fields, would not match it.
	for _, set := range []map[string]*syntax.TypeDecl{rg.structs, rg.named, rg.generics} {
		for _, name := range slices.Sorted(maps.Keys(set)) {
			if rg.user[name+"."+remapMethod] != rg.user[name+"."+cloneMethod] {
				sink.Errorf(set[name].Pos(), "ecs: %s declares only one of %s and %s; declare both (D62)", name, remapMethod, cloneMethod)
			}
		}
	}

	// Which structs and named types hold ids: a fixpoint, so recursive
	// types settle.
	for _, name := range append(append([]string(nil), names...), namedNames...) {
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
		for _, name := range namedNames {
			if rg.has[name] || !rg.ownMethods(name) {
				continue
			}
			var scratch strings.Builder
			if rg.emit(&scratch, "\t", "c", rg.named[name].Type, rg.files[name], 0) {
				rg.has[name] = true
				changed = true
			}
		}
	}

	// World data keeps neither raw ids, which are not rewritten (D64), nor
	// handles, which point into pages that pack moves (D66).
	var roots []string
	for _, em := range entities {
		if em.spec == nil || em.abstract || em.imported {
			continue
		}
		for _, c := range em.components {
			roots = append(roots, c.key)
		}
	}
	roots = append(roots, slices.Sorted(maps.Keys(events))...)
	seen := make(map[string]bool)
	for _, name := range roots {
		if !strings.Contains(name, ".") {
			rg.checkWorldData(syntax.NewName(syntax.Pos{}, name), rg.files[name], seen, false)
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
	// methods emits both methods of the type name declared as t, with
	// receiver recv, unless the user declared them.
	methods := func(name, recv string, t syntax.Expr, file *syntax.File) {
		rg.target = file
		defer func() { rg.target = nil }()
		for _, clone := range []bool{false, true} {
			rg.clone = clone
			if rg.user[name+"."+rg.method()] {
				continue
			}
			var body strings.Builder
			if st, ok := t.(*syntax.StructType); ok {
				rg.emitStruct(&body, "\t", "c", st, file, 0)
			} else {
				rg.emit(&body, "\t", receiverValue(t), t, file, 0)
			}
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
		methods(name, name, rg.structs[name].Type, file)
	}
	for _, name := range namedNames {
		file := rg.files[name]
		if !rg.has[name] || !rg.ownMethods(name) || file == nil || !runtimeIn(file) {
			continue
		}
		methods(name, name, rg.named[name].Type, file)
	}

	// A local generic type gets the methods when it can hold an id for some
	// type arguments: an instance holds ids only for some of them, and the
	// instances are not all in this package.
	for _, name := range genericNames {
		td := rg.generics[name]
		file := rg.files[name]
		if file == nil || !rg.canHaveMethods(td.Type, nil) || !rg.localGenericHas(name, true) || !runtimeIn(file) {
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
		methods(name, name+"["+strings.Join(params, ", ")+"]", td.Type, file)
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
			var calls []string
			switch {
			case !strings.Contains(c.key, "."):
				if td := rg.named[c.key]; td != nil {
					// An alias of a struct type: it has no methods, so
					// neither pack nor ClearSaveRefs reaches its refs (R46).
					var scratch strings.Builder
					if rg.emit(&scratch, "", "c", td.Type, rg.files[c.key], 0) && !rg.missing[c.key] {
						rg.missing[c.key] = true
						sink.Errorf(td.Pos(), "ecs: component %s holds refs but is an alias of a struct type, which has no methods to rewrite them: declare it as a type, without = (D62)", c.key)
					}
				} else if rg.has[c.key] {
					calls = append(calls, fmt.Sprintf("c.%s(fn)", remapMethod))
				}
			case rg.foreignHas(c.key):
				rg.requireMethods(c.key)
				calls = append(calls, fmt.Sprintf("c.%s(fn)", remapMethod))
			}
			// The component's own pass over what the generated code does
			// not follow (D76): pointers, raw ids.
			if rg.repacks(c.key) {
				calls = append(calls, fmt.Sprintf("c.%s(fn)", repackMethod))
			}
			if len(calls) == 0 {
				continue
			}
			// Every reserved component, the pages of blocks too (D63).
			fmt.Fprintf(&body, "\tfor c := range s.%s.All() {\n\t\t%s\n\t}\n", c.field, strings.Join(calls, "\n\t\t"))
		}
		if body.Len() == 0 {
			continue
		}
		add(em.spec.File, fmt.Sprintf("\nfunc (s *%s) %s(fn func(%s.Id) %s.Id) {\n%s}\n", storage, remapMethod, rg.alias, rg.alias, body.String()))
	}

	for _, f := range files {
		decls, err := gone.ParseGenerated(outByFile[f].String())
		if err != nil {
			sink.Errorf(f.Pos(), "ecs: generated EcsRemapIds: %v", err)
			continue
		}
		outputs = append(outputs, gone.Output{File: f, Decls: decls})
	}
	// A local struct that holds refs has EcsRemapIds, generated or its own.
	return outputs, func(name string) bool { return rg.has[name] && rg.structs[name] != nil }
}

// repacks reports whether the component type key (a local name or an
// imported path.Name) declares EcsRepackIds (D76).
func (g *remapGen) repacks(key string) bool {
	if !strings.Contains(key, ".") {
		return g.user[key+"."+repackMethod]
	}
	if g.ext == nil || g.ext.imports == nil {
		return false
	}
	path, name, ok := splitKey(key)
	if !ok {
		return false
	}
	if nt, ok := g.ext.imports.(gone.NamedTypes); ok {
		n, ok := nt.Named(path, name)
		return ok && n.HasMethod(repackMethod)
	}
	st, ok := g.ext.imports.Struct(path, name)
	return ok && st.HasMethod(repackMethod)
}

// foreignAlias returns the type the imported alias key stands for, or nil
// for a defined type or an alias the compiler's imports do not expand.
func (g *remapGen) foreignAlias(key string) *foreignAlias {
	if a, ok := g.aliases[key]; ok {
		return a
	}
	if g.aliases == nil {
		g.aliases = make(map[string]*foreignAlias)
	}
	a, err := g.ext.aliasOf(key)
	if err != nil {
		g.sink.Errorf(g.pos, "ecs: %v", err)
	}
	g.aliases[key] = a
	return a
}

// aliasOf returns the type the imported alias key ("path.Name") stands for,
// or nil for a defined type or an alias the compiler's imports do not
// expand.
func (t *importedTypes) aliasOf(key string) (*foreignAlias, error) {
	if t == nil || t.imports == nil {
		return nil, nil
	}
	nt, ok := t.imports.(gone.NamedTypes)
	if !ok {
		return nil, nil
	}
	path, name, ok := splitKey(key)
	if !ok {
		return nil, nil
	}
	n, ok := nt.Named(path, name)
	if !ok || n.Alias == "" {
		return nil, nil
	}
	var src strings.Builder
	src.WriteString("package _gone_alias\n")
	quals := make([]string, 0, len(n.AliasImports))
	for q := range n.AliasImports {
		quals = append(quals, q)
	}
	slices.Sort(quals)
	for _, q := range quals {
		fmt.Fprintf(&src, "import %s %q\n", q, n.AliasImports[q])
	}
	fmt.Fprintf(&src, "type _ = %s\n", n.Alias)
	f, err := syntax.Parse(syntax.NewFileBase(key), strings.NewReader(src.String()), nil, nil, 0)
	if err != nil {
		return nil, fmt.Errorf("alias %s = %s: %v", key, n.Alias, err)
	}
	td, ok := f.DeclList[len(f.DeclList)-1].(*syntax.TypeDecl)
	if !ok {
		return nil, nil
	}
	return &foreignAlias{typ: td.Type, file: f}, nil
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
	if nt, ok := g.ext.imports.(gone.NamedTypes); ok {
		n, ok := nt.Named(path, name)
		if !ok || n.HasMethod(remapMethod) && n.HasMethod(cloneMethod) {
			return
		}
	} else if st, ok := g.ext.imports.Struct(path, name); !ok || st.HasMethod(remapMethod) && st.HasMethod(cloneMethod) {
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
		if td == nil {
			return false // builtin or generic
		}
		if g.ownMethods(t.Value) {
			if !g.has[t.Value] {
				return false
			}
			fmt.Fprintf(b, "%s%s\n", ind, g.call(x))
			return true
		}
		// An alias or a pointer type: no methods, its type is expanded.
		if g.visiting[t.Value] {
			return false // recursive through itself
		}
		g.visiting[t.Value] = true
		defer delete(g.visiting, t.Value)
		if _, ok := unparen(td.Type).(*syntax.MapType); ok {
			// make writes the map type by its name: the name is valid in
			// every file of the package, the type behind it maybe not (R9).
			g.mapName = t.Value
		}
		return g.emit(b, ind, x, td.Type, g.files[t.Value], depth)

	case *syntax.SelectorExpr:
		pkg, ok := t.X.(*syntax.Name)
		if !ok || t.Sel == nil {
			return false
		}
		key := importKey(file, pkg.Value, t.Sel.Value)
		if key == runtimePath+".Id" {
			return false // a raw id is not rewritten (D64)
		}
		if g.foreignHas(key) {
			// An alias declares no methods: what it stands for is walked
			// as a type of this package (R24).
			if a := g.foreignAlias(key); a != nil {
				return g.emit(b, ind, x, a.typ, a.file, depth)
			}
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
		// A pointer is not followed (D76): a pointee may be shared by
		// several components or reach itself, and a pack would rewrite its
		// ids twice or never stop. Ids behind a pointer are the component's
		// own business: its EcsRepackIds rewrites them during a pack.
		return false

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
	typ := g.mapName
	g.mapName = ""
	if typ == "" {
		typ = g.typeIn(t, file)
	}

	// The key: a ref through RemapKey, another key that holds ids through
	// its statements and RemapKeyFunc.
	keyExpr := ""
	if kt, ok := unparen(t.Key).(*syntax.IndexExpr); ok {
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
		fmt.Fprintf(b, "%s\t%s := make(%s, len(%s))\n", ind, m, typ, x)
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
	fmt.Fprintf(b, "%s\t%s := make(%s, len(%s))\n", ind, m, typ, x)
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
			if !g.anyReaches(a) && !g.reported[a.Pos()] {
				g.reported[a.Pos()] = true
				g.sink.Errorf(a.Pos(), "ecs: type argument %s holds refs that ecs.RemapAny cannot reach: it reaches an ecs.Ref and a type with %s; declare a named type for it (D64)", syntax.String(a), remapMethod)
			}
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
	if td == nil || g.visiting[name] || !g.canHaveMethods(td.Type, nil) {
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
	var has bool
	if st, ok := td.Type.(*syntax.StructType); ok {
		has = g.emitStruct(&scratch, "", "x", st, g.files[name], 0)
	} else {
		has = g.emit(&scratch, "", "x", td.Type, g.files[name], 0)
	}
	g.tparams, g.tpHold, g.clone, g.pos = saved, savedHold, savedClone, savedPos
	delete(g.visiting, name)
	return has
}

// runtimeRefRe matches ecs.Ref in a type string of export data.
var runtimeRefRe = regexp.MustCompile(`(?:^|[^\w./])` + regexp.QuoteMeta(runtimePath) + `\.Ref\b`)

// foreignHas reports whether the imported named type key ("path.Name")
// holds an id. With the compiler's imports (gone.NamedTypes) it walks the
// types: any named type, through what EcsRemapIds follows (R12). Without
// them, from type strings: a struct whose field is an ecs.Ref or a named
// type that holds one, and a non-struct is taken to hold none. A raw
// ecs.Id does not count (D64).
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
	// The compiler sees the types: any named type, not only a struct, and
	// not by its type string (R12).
	if nt, ok := g.ext.imports.(gone.NamedTypes); ok {
		n, ok := nt.Named(path, name)
		g.foreign[key] = ok && n.HoldsRefs
		return g.foreign[key]
	}
	// An Imports without types (tests) describes structs only.
	st, ok := g.ext.imports.Struct(path, name)
	if !ok {
		return false
	}
	if st.HasMethod(remapMethod) && st.HasMethod(cloneMethod) {
		g.foreign[key] = true
		return true
	}
	for _, f := range st.Fields {
		if runtimeRefRe.MatchString(f.Type) {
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

// ownMethods reports whether the local named type name gets the methods of
// its own: it is not an alias, and its type may have methods (not a
// pointer, an interface, a function or a channel). Another one is expanded
// where it is used.
func (g *remapGen) ownMethods(name string) bool {
	td := g.named[name]
	return td != nil && !td.Alias && g.canHaveMethods(td.Type, nil)
}

// canHaveMethods reports whether a type declared as t may have methods.
func (g *remapGen) canHaveMethods(t syntax.Expr, seen map[string]bool) bool {
	switch t := unparen(t).(type) {
	case *syntax.Operation:
		return !(t.Op == syntax.Mul && t.Y == nil)
	case *syntax.InterfaceType, *syntax.FuncType, *syntax.ChanType:
		return false
	case *syntax.Name:
		td := g.named[t.Value]
		if td == nil || seen[t.Value] {
			return true
		}
		if seen == nil {
			seen = make(map[string]bool)
		}
		seen[t.Value] = true
		return g.canHaveMethods(td.Type, seen)
	}
	return true
}

// receiverValue is the value of receiver c, a pointer to a type declared as
// t, that the statements of t rewrite. A type declared as another named type
// does not have its methods: c is converted to a pointer to that one.
func receiverValue(t syntax.Expr) string {
	switch unparen(t).(type) {
	case *syntax.Name, *syntax.SelectorExpr, *syntax.IndexExpr:
		return "(*(*" + syntax.String(t) + ")(c))"
	}
	return "(*c)"
}

// anyReaches reports whether ecs.RemapAny and ecs.CloneAny reach the ids of
// a value of type argument a: an ecs.Ref, a type parameter (checked where
// it is instantiated) or a named type with the methods.
func (g *remapGen) anyReaches(a syntax.Expr) bool {
	switch a := unparen(a).(type) {
	case *syntax.Name:
		if g.tparams[a.Value] || g.structs[a.Value] != nil {
			return true
		}
		// A local alias reaches what it names: type R = ecs.Ref[A] (R34).
		// Go has no alias cycles, the depth only guards broken code.
		for depth := 0; depth < 16; depth++ {
			td := g.named[a.Value]
			if td == nil || !td.Alias {
				break
			}
			n, ok := unparen(td.Type).(*syntax.Name)
			if !ok {
				return g.anyReaches(td.Type)
			}
			if g.tparams[n.Value] || g.structs[n.Value] != nil {
				return true
			}
			a = n
		}
		return g.ownMethods(a.Value)
	case *syntax.SelectorExpr, *syntax.IndexExpr:
		return true
	}
	return false
}

// checkWorldData reports every raw ecs.Id and every handle that a value of
// type t keeps, once per field: a raw id is not rewritten on Save, Load and
// pack (D64), a handle points into storage pages that pack moves (D66).
// Inside a type that declares the methods itself (manual) raw ids are its
// own business; handles are not.
func (g *remapGen) checkWorldData(t syntax.Expr, file *syntax.File, seen map[string]bool, manual bool) {
	switch t := t.(type) {
	case *syntax.ParenExpr:
		g.checkWorldData(t.X, file, seen, manual)
	case *syntax.Name:
		if g.tparams[t.Value] {
			return
		}
		if kind, ok := g.handles[t.Value]; ok {
			g.reportHandle(t.Pos(), t.Value, kind)
			return
		}
		manual = manual || g.user[t.Value+"."+remapMethod]
		key := t.Value
		if manual {
			key += "/manual"
		}
		if seen[key] {
			return
		}
		td := g.structs[t.Value]
		if td == nil {
			td = g.named[t.Value]
		}
		if td == nil {
			td = g.generics[t.Value]
		}
		if td == nil {
			return
		}
		seen[key] = true
		if len(td.TParamList) == 0 {
			g.checkWorldData(td.Type, g.files[t.Value], seen, manual)
			return
		}
		// In a generic declaration its type parameters are no types of
		// the package: a field of type T is checked where Box[T] is
		// instantiated (checkGenericArgs), not as the package's T (R33).
		saved := g.tparams
		g.tparams = make(map[string]bool, len(td.TParamList))
		for _, p := range td.TParamList {
			if p != nil && p.Name != nil {
				g.tparams[p.Name.Value] = true
			}
		}
		g.checkWorldData(td.Type, g.files[t.Value], seen, manual)
		g.tparams = saved
	case *syntax.SelectorExpr:
		pkg, ok := t.X.(*syntax.Name)
		if !ok || t.Sel == nil {
			return
		}
		key := importKey(file, pkg.Value, t.Sel.Value)
		if key == runtimePath+".Id" {
			if manual || g.reported[t.Pos()] {
				return
			}
			g.reported[t.Pos()] = true
			g.sink.Errorf(t.Pos(), "ecs: a raw ecs.Id in world data is not supported: it is not rewritten on Save, Load and pack, and names another entity after them; keep an ecs.Ref[T] (D64, D66)")
			return
		}
		if kind, ok := g.importedHandle(key); ok {
			g.reportHandle(t.Pos(), syntax.String(t), kind)
		}
	case *syntax.IndexExpr:
		if _, ok := asRefElem(t, file); ok {
			return
		}
		g.checkWorldData(t.X, file, seen, manual)
		// A type argument is not a value of world data: whether the instance
		// keeps it is the generic declaration's business, and what it keeps
		// is rewritten by the generated methods. A local generic is checked
		// through the fields that keep the parameter (Box[T]{v T} or
		// Box[T]{v []T} with Box[Unit] keeps a handle); a generic of another
		// package is checked through genericHas and its methods.
		if base, ok := t.X.(*syntax.Name); ok {
			g.checkGenericArgs(base.Value, t.Index, file, nil, seen, manual, map[string]bool{})
		}
	case *syntax.Operation:
		// What lies behind a pointer is not world data the generated code
		// reaches (D76): neither checked nor rewritten.
	case *syntax.SliceType:
		g.checkWorldData(t.Elem, file, seen, manual)
	case *syntax.ArrayType:
		g.checkWorldData(t.Elem, file, seen, manual)
	case *syntax.MapType:
		g.checkWorldData(t.Key, file, seen, manual)
		g.checkWorldData(t.Value, file, seen, manual)
	case *syntax.StructType:
		for _, f := range t.FieldList {
			if f != nil {
				g.checkWorldData(f.Type, file, seen, manual)
			}
		}
	}
}

// typeArg is a type argument: the expression, the file it is written in,
// and, inside another generic declaration, the arguments of that one.
type typeArg struct {
	expr syntax.Expr
	file *syntax.File
	env  map[string]typeArg
}

// checkGenericArgs checks the world data of an instance of the local generic
// name, written with the type arguments index in file: an argument that the
// declaration keeps by value, in a slice, an array, a map or another local
// generic too, is checked as world data (R73). env are the arguments of the
// generic declaration that holds the instance, if any. A generic of another
// package declares in its methods what it stores.
func (g *remapGen) checkGenericArgs(name string, index syntax.Expr, file *syntax.File, env map[string]typeArg, seen map[string]bool, manual bool, visiting map[string]bool) {
	td := g.generics[name]
	if td == nil || visiting[name] {
		return
	}
	args := []syntax.Expr{index}
	if l, ok := index.(*syntax.ListExpr); ok {
		args = l.ElemList
	}
	if len(args) != len(td.TParamList) {
		return
	}
	inner := make(map[string]typeArg, len(args))
	for i, p := range td.TParamList {
		if p != nil && p.Name != nil {
			inner[p.Name.Value] = typeArg{args[i], file, env}
		}
	}
	visiting[name] = true
	g.checkTypeParams(td.Type, g.files[name], inner, seen, manual || g.user[name+"."+remapMethod], visiting)
	delete(visiting, name)
}

// checkTypeParams checks the arguments env of the type parameters that a
// value of type t, written in file, keeps. What t names itself is checked
// with its declaration.
func (g *remapGen) checkTypeParams(t syntax.Expr, file *syntax.File, env map[string]typeArg, seen map[string]bool, manual bool, visiting map[string]bool) {
	switch t := unparen(t).(type) {
	case *syntax.Name:
		arg, ok := env[t.Value]
		switch {
		case !ok:
		case arg.env == nil:
			g.checkWorldData(arg.expr, arg.file, seen, manual)
		default:
			g.checkTypeParams(arg.expr, arg.file, arg.env, seen, manual, visiting)
		}
	case *syntax.SliceType:
		g.checkTypeParams(t.Elem, file, env, seen, manual, visiting)
	case *syntax.ArrayType:
		g.checkTypeParams(t.Elem, file, env, seen, manual, visiting)
	case *syntax.MapType:
		g.checkTypeParams(t.Key, file, env, seen, manual, visiting)
		g.checkTypeParams(t.Value, file, env, seen, manual, visiting)
	case *syntax.StructType:
		for _, f := range t.FieldList {
			if f != nil {
				g.checkTypeParams(f.Type, file, env, seen, manual, visiting)
			}
		}
	case *syntax.IndexExpr:
		if _, ok := asRefElem(t, file); ok {
			return
		}
		if base, ok := t.X.(*syntax.Name); ok {
			g.checkGenericArgs(base.Value, t.Index, file, env, seen, manual, visiting)
		}
	}
}

// reportHandle reports, once per position, a handle kept in world data.
func (g *remapGen) reportHandle(pos syntax.Pos, name string, kind syntax.GoneKind) {
	if g.reported[pos] {
		return
	}
	g.reported[pos] = true
	what := "an entity handle"
	if kind == syntax.GoneQuery {
		what = "a query handle"
	}
	g.sink.Errorf(pos, "ecs: %s is %s: it points into storage pages that pack moves, so it lives only in a system or a call; world data keeps an ecs.Ref[T] (D66)", name, what)
}

// importedHandle reports whether the imported type key is an entity or a
// query: GONE lowered it with ecs.MetaTag tagged archetype or query.
func (g *remapGen) importedHandle(key string) (syntax.GoneKind, bool) {
	if g.ext == nil || g.ext.imports == nil {
		return 0, false
	}
	path, name, ok := splitKey(key)
	if !ok {
		return 0, false
	}
	st, ok := g.ext.imports.Struct(path, name)
	if !ok {
		return 0, false
	}
	for _, f := range st.Fields {
		if f.Embedded && f.TypePath == runtimePath && f.TypeName == "MetaTag" {
			switch gone.ParseECSTag(f.Tag).Kind() {
			case "archetype":
				return syntax.GoneEntity, true
			case syntax.GoneQuery.Keyword():
				return syntax.GoneQuery, true
			}
			return 0, false
		}
	}
	return 0, false
}

// typeIn writes t, a type declared in file, as the target file names it:
// the qualifiers of file become imports of the target (R9).
func (g *remapGen) typeIn(t syntax.Expr, file *syntax.File) string {
	if g.target == nil || file == nil || file == g.target {
		return syntax.String(t)
	}
	type rename struct {
		n   *syntax.Name
		old string
	}
	var renamed []rename
	syntax.Inspect(t, func(n syntax.Node) bool {
		sel, ok := n.(*syntax.SelectorExpr)
		if !ok {
			return true
		}
		pkg, ok := sel.X.(*syntax.Name)
		if !ok || sel.Sel == nil {
			return false
		}
		path, _, ok := splitKey(importKey(file, pkg.Value, sel.Sel.Value))
		if !ok || path == pkg.Value {
			return false // not an import of file
		}
		alias, err := ensureImport(g.target, path, "")
		if err != nil {
			g.sink.Errorf(sel.Pos(), "ecs: generated EcsRemapIds: %v", err)
			return false
		}
		renamed = append(renamed, rename{pkg, pkg.Value})
		pkg.Value = alias
		return false
	})
	out := syntax.String(t)
	for _, r := range renamed {
		r.n.Value = r.old
	}
	return out
}
