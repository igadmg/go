// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// Accessors for component fields (D38).
//
// A component field tagged ecs:"a" gets a method on every entity that has
// the component, so a system writes e.X() instead of e.Pos.X:
//
//	type Position struct {
//		X int `ecs:"a"`
//	}
//	type Mover entity { Pos *Position }
//
//	func (e Mover) X() int     { return e.Pos.X }
//	func (e Mover) SetX(v int) { e.Pos.X = v }
//
// The set of methods follows gogen-ecs: a plain field gets a getter and a
// setter, a slice gets Get/Set/Append/Delete/Reset, ecs.Ref[T] gets
// With/Ref/Set/Defer/Reset, and []ecs.Ref[T] gets a Seq iterator. GONE typed
// refs (XRef) get Get/Ref/With/Set/Defer/Reset against the generated ref.
//
// ecs:"a: Name" renames the methods, ecs:"a_" disables them. A method the
// user declared wins over the generated one (Plan.Generate), as in gogen.
//
// The flag adds methods only: it does not describe the stored data, and the
// schema hashes ignore it (D38), so tagging a field bumps no type version.

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// asField is one ecs:"a" field of a component, with the selector path from
// the value the accessors are generated on.
type asField struct {
	field  string // declared field name, for diagnostics
	method string // method name: the field name or the a:"Name" alias
	path   string // selector path from the receiver, e.g. ".Pos.X"
	expr   syntax.Expr
	typ    string // declared type expression
	file   *syntax.File
	pos    syntax.Pos

	slice    bool   // []T or []ecs.Ref[T]
	ref      bool   // ecs.Ref[T]
	tref     bool   // generated typed ref XRef
	elem     string // T of []T, ecs.Ref[T], []ecs.Ref[T], XRef
	refType  string // XRef type expression of a typed ref
	readOnly bool   // query field held by value: a setter would write a copy
}

// asTarget is an entity or a query row that gets the accessors: the receiver
// type and variable name, the names its methods must not shadow, and the
// methods already generated, to report a conflict between two components.
type asTarget struct {
	receiver  string
	recv      string
	reserved  map[string]bool
	generated map[string]string // method -> "Component.Field" that produced it
}

// generateAs emits the ecs:"a" accessors for every entity and query of the
// package. A generated method is placed in the file that declares the field
// type, so its signature needs no import the file does not already have.
func (*Generator) generateAs(
	ctx *gone.Context,
	entities []*entityMeta,
	queries []*queryMeta,
	structDecl map[string]*syntax.TypeDecl,
	structFile map[string]*syntax.File,
	byName map[string]*entityMeta,
	ext *importedTypes,
	sink gone.Sink,
) []gone.Output {
	user := userMethods(ctx.Files)

	outByFile := make(map[*syntax.File]*strings.Builder)
	var files []*syntax.File
	add := func(file *syntax.File, src string) {
		if file == nil || src == "" {
			return
		}
		b := outByFile[file]
		if b == nil {
			b = new(strings.Builder)
			fmt.Fprintf(b, "package %s\n\n", file.PkgName.Value)
			outByFile[file] = b
			files = append(files, file)
		}
		b.WriteString(src)
	}

	// emit adds the accessors of the component key used by t through base.
	emit := func(t *asTarget, key, field, base string, readOnly bool) {
		if strings.Contains(key, ".") {
			// An imported component: its field types cannot be named
			// here without imports this package's files do not have.
			return
		}
		td := structDecl[key]
		if td == nil {
			return
		}
		st, _ := td.Type.(*syntax.StructType)
		if st == nil {
			return
		}
		for _, af := range asFieldsOf(st, structFile[key], structDecl, structFile, base) {
			af.readOnly = readOnly
			classifyAsField(&af, byName, ext)
			alias, ok := gone.ImportAlias(af.file, runtimePath, runtimeName)
			if !ok {
				alias = runtimeName
			}
			for _, m := range asMethods(t.receiver, t.recv, alias, af) {
				if t.reserved[m.name] {
					sink.Errorf(af.pos, "ecs: %s: method %s for %s.%s clashes with a field or method of the entity; rename it with ecs:\"a: Name\"", t.receiver, m.name, field, af.field)
					continue
				}
				if user[t.receiver+"."+m.name] {
					continue
				}
				if prev, ok := t.generated[m.name]; ok {
					sink.Errorf(af.pos, "ecs: %s: method %s for %s.%s is already generated for %s; rename one of them with ecs:\"a: Name\"", t.receiver, m.name, field, af.field, prev)
					continue
				}
				t.generated[m.name] = field + "." + af.field
				add(af.file, m.src)
			}
		}
	}

	for _, em := range entities {
		if em.spec == nil {
			continue
		}
		t := &asTarget{
			receiver:  em.typeName(),
			recv:      "e",
			reserved:  asReserved(),
			generated: make(map[string]string),
		}
		for _, f := range em.fields {
			t.reserved[f.name] = true
		}
		for _, a := range em.chain {
			t.reserved[a.meta.name] = true
		}
		for _, f := range em.fields {
			if !f.component {
				continue
			}
			prefix := ""
			if len(f.decls) > 0 {
				prefix = f.decls[0].prefix
			}
			emit(t, f.key, f.name, prefix+"."+f.name, false)
		}
	}

	for _, qm := range queries {
		if qm.spec == nil {
			continue
		}
		t := &asTarget{
			receiver:  qm.spec.Name(),
			recv:      "q",
			reserved:  asReserved(),
			generated: make(map[string]string),
		}
		t.reserved["EcsDesc"] = true
		for _, f := range qm.fields {
			t.reserved[f.name] = true
		}
		for _, f := range qm.fields {
			emit(t, f.key, f.name, "."+f.name, !f.pointer)
		}
	}

	outputs := make([]gone.Output, 0, len(files))
	for _, f := range files {
		decls, err := gone.ParseGenerated(outByFile[f].String())
		if err != nil {
			sink.Errorf(f.Pos(), "ecs: generated accessors: %v", err)
			continue
		}
		outputs = append(outputs, gone.Output{File: f, Decls: decls})
	}
	return outputs
}

// asReserved are the names every entity and query row already uses.
func asReserved() map[string]bool {
	return map[string]bool{
		"Id":         true, // ecs.Archetype / ecs.Query
		"Ref":        true,
		"EcsFields":  true,
		"EcsLoad":    true, // ecs.Entity[T] (D40)
		"EcsRelease": true,
		"EcsHeldBy":  true,
		"_store":     true, // added by lowering
	}
}

// asFieldsOf collects the ecs:"a" fields of a component, descending into
// components it embeds by value. It yields nothing for an imported embedding:
// the field tags of a foreign type are not available here.
func asFieldsOf(
	st *syntax.StructType,
	file *syntax.File,
	structDecl map[string]*syntax.TypeDecl,
	structFile map[string]*syntax.File,
	base string,
) []asField {
	var out []asField
	visiting := make(map[string]bool)
	var walk func(st *syntax.StructType, file *syntax.File, base string)
	walk = func(st *syntax.StructType, file *syntax.File, base string) {
		for i, f := range st.FieldList {
			if f == nil {
				continue
			}
			if f.Name == nil {
				name, ok := embeddedName(f.Type)
				if !ok || visiting[name] {
					continue
				}
				td := structDecl[name]
				if td == nil {
					continue
				}
				sub, _ := td.Type.(*syntax.StructType)
				if sub == nil {
					continue
				}
				visiting[name] = true
				walk(sub, structFile[name], base+"."+name)
				delete(visiting, name)
				continue
			}
			flags, alias := fieldTagAt(st, i)
			if flags&flagA == 0 {
				continue
			}
			method := alias
			if method == "" {
				// As gogen-ecs: an unexported field gets exported accessors
				// (zoomFn: ZoomFn, SetZoomFn).
				method = upperFirst(f.Name.Value)
			}
			out = append(out, asField{
				field:  f.Name.Value,
				method: method,
				path:   base + "." + f.Name.Value,
				expr:   f.Type,
				typ:    syntax.String(f.Type),
				file:   file,
				pos:    f.Pos(),
			})
		}
	}
	walk(st, file, base)
	return out
}

// upperFirst capitalizes the first letter of a field name.
func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// embeddedName returns the local type name of an embedded field.
func embeddedName(t syntax.Expr) (string, bool) {
	n, ok := t.(*syntax.Name)
	if !ok {
		return "", false
	}
	return n.Value, true
}

// classifyAsField decides which methods the field gets.
func classifyAsField(af *asField, byName map[string]*entityMeta, ext *importedTypes) {
	if st, ok := af.expr.(*syntax.SliceType); ok {
		af.slice = true
		if elem, ok := asRefElem(st.Elem, af.file); ok {
			af.ref = true
			af.elem = elem
			return
		}
		af.elem = syntax.String(st.Elem)
		return
	}
	if elem, ok := asRefElem(af.expr, af.file); ok {
		af.ref = true
		af.elem = elem
		return
	}
	if refType, elem, ok := asTypedRef(af.expr, af.file, byName, ext); ok {
		af.tref = true
		af.refType, af.elem = refType, elem
	}
}

// asRefElem returns T of ecs.Ref[T].
func asRefElem(t syntax.Expr, file *syntax.File) (string, bool) {
	idx, ok := t.(*syntax.IndexExpr)
	if !ok || idx.Index == nil {
		return "", false
	}
	sel, ok := idx.X.(*syntax.SelectorExpr)
	if !ok || sel.Sel == nil {
		return "", false
	}
	pkg, ok := sel.X.(*syntax.Name)
	if !ok {
		return "", false
	}
	if importKey(file, pkg.Value, sel.Sel.Value) != runtimePath+".Ref" {
		return "", false
	}
	return syntax.String(idx.Index), true
}

// asTypedRef recognizes a generated typed reference XRef to a known entity
// and returns it with the referenced entity type.
func asTypedRef(t syntax.Expr, file *syntax.File, byName map[string]*entityMeta, ext *importedTypes) (refType, elem string, ok bool) {
	expr, key, pointer, ok := typeRef(t, file)
	if !ok || pointer {
		return "", "", false
	}
	target, found := strings.CutSuffix(key, "Ref")
	if !found || target == "" {
		return "", "", false
	}
	if !strings.Contains(target, ".") {
		if byName[target] == nil {
			return "", "", false
		}
	} else {
		if ext == nil || ext.imports == nil {
			return "", "", false
		}
		path, name, ok := splitKey(target)
		if !ok {
			return "", "", false
		}
		st, ok := ext.imports.Struct(path, name)
		if !ok || !isEntityStruct(st) {
			return "", "", false
		}
	}
	return expr, strings.TrimSuffix(expr, "Ref"), true
}

// userMethods returns "Type.Method" for every method declared in the package,
// so a generated accessor steps aside for the user's own (as in gogen).
func userMethods(files []*syntax.File) map[string]bool {
	keys := make(map[string]bool)
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			fd, ok := d.(*syntax.FuncDecl)
			if !ok || fd.Recv == nil || fd.Name == nil {
				continue
			}
			t := fd.Recv.Type
			for {
				switch x := t.(type) {
				case *syntax.ParenExpr:
					t = x.X
					continue
				case *syntax.Operation:
					if x.Op == syntax.Mul && x.Y == nil {
						t = x.X
						continue
					}
				case *syntax.IndexExpr:
					t = x.X
					continue
				}
				break
			}
			if name, ok := t.(*syntax.Name); ok {
				keys[name.Value+"."+fd.Name.Value] = true
			}
		}
	}
	return keys
}

// asMethod is one generated accessor: the name the user may have overridden
// and the method source.
type asMethod struct {
	name    string
	src     string
	mutates bool // writes through the field; dropped for read-only targets
}

// asMethods renders the accessors of one component field. Every method is
// separate, so an overridden getter does not take its generated setter with
// it (as in gogen).
func asMethods(receiver, recv, alias string, af asField) []asMethod {
	var out []asMethod
	add := func(mutates bool, name, format string, args ...any) {
		out = append(out, asMethod{
			name:    name,
			src:     fmt.Sprintf(format, args...),
			mutates: mutates,
		})
	}
	val := recv + af.path
	refType := alias + ".Ref[" + af.elem + "]"
	get := func(name, format string, args ...any) { add(false, name, format, args...) }
	set := func(name, format string, args ...any) { add(true, name, format, args...) }

	switch {
	case af.tref:
		get(af.method, "func (%s %s) %s() (%s, bool) {\n\treturn %s.Get()\n}\n\n", recv, receiver, af.method, af.elem, val)
		get(af.method+"Ref", "func (%s %s) %sRef() %s {\n\treturn %s\n}\n\n", recv, receiver, af.method, af.refType, val)
		get("With"+af.method, "func (%s %s) With%s(fn func(%s)) bool {\n\tif v, ok := %s.Get(); ok {\n\t\tfn(v)\n\t\treturn true\n\t}\n\treturn false\n}\n\n", recv, receiver, af.method, af.elem, val)
		set("Set"+af.method, "func (%s %s) Set%s(v %s) {\n\t%s = v\n}\n\n", recv, receiver, af.method, af.refType, val)
		set("Defer"+af.method, "func (%s *%s) Defer%s() {\n\t%s.Release()\n\t%s = %s{}\n}\n\n", recv, receiver, af.method, val, val, af.refType)
		set("Reset"+af.method, "func (%s %s) Reset%s() {\n\t%s = %s{}\n}\n\n", recv, receiver, af.method, val, af.refType)

	case af.ref && af.slice:
		get(af.method, "func (%s %s) %s() []%s {\n\treturn %s\n}\n\n", recv, receiver, af.method, refType, val)
		get(af.method+"Seq", "func (%s %s) %sSeq() %s.Seq[%s] {\n\treturn func(yield func(%s) bool) {\n\t\tfor _, u := range %s {\n\t\t\tif !yield(u.Get()) {\n\t\t\t\treturn\n\t\t\t}\n\t\t}\n\t}\n}\n\n", recv, receiver, af.method, alias, af.elem, af.elem, val)
		get("Get"+af.method, "func (%s %s) Get%s(i int) %s {\n\treturn %s[i].Get()\n}\n\n", recv, receiver, af.method, af.elem, val)
		get("Get"+af.method+"Ref", "func (%s %s) Get%sRef(i int) %s {\n\treturn %s[i]\n}\n\n", recv, receiver, af.method, refType, val)
		set("Set"+af.method, "func (%s %s) Set%s(i int, v %s) {\n\t%s[i] = v\n}\n\n", recv, receiver, af.method, refType, val)
		set("Append"+af.method, "func (%s %s) Append%s(v %s) {\n\t%s = append(%s, v)\n}\n\n", recv, receiver, af.method, refType, val, val)
		set("Delete"+af.method, "func (%s %s) Delete%s(v %s) bool {\n\tr := %s\n\tfor i := range r {\n\t\tif r[i].Id == v.Id {\n\t\t\t%s = append(r[:i], r[i+1:]...)\n\t\t\treturn true\n\t\t}\n\t}\n\treturn false\n}\n\n", recv, receiver, af.method, refType, val, val)
		set("Reset"+af.method, "func (%s %s) Reset%s(v []%s) {\n\t%s = v\n}\n\n", recv, receiver, af.method, refType, val)

	case af.ref:
		get(af.method, "func (%s %s) %s() %s {\n\treturn %s.Get()\n}\n\n", recv, receiver, af.method, af.elem, val)
		get(af.method+"Ref", "func (%s %s) %sRef() %s {\n\treturn %s\n}\n\n", recv, receiver, af.method, refType, val)
		get("With"+af.method, "func (%s %s) With%s(fn func(%s)) bool {\n\treturn %s.With(fn)\n}\n\n", recv, receiver, af.method, af.elem, val)
		set("Set"+af.method, "func (%s %s) Set%s(v %s) {\n\t%s = v\n}\n\n", recv, receiver, af.method, refType, val)
		set("Defer"+af.method, "func (%s *%s) Defer%s() {\n\t%s = %s.Defer()\n}\n\n", recv, receiver, af.method, val, val)
		set("Reset"+af.method, "func (%s %s) Reset%s() {\n\t%s.Id = %s.InvalidId\n}\n\n", recv, receiver, af.method, val, alias)

	case af.slice:
		get(af.method, "func (%s %s) %s() []%s {\n\treturn %s\n}\n\n", recv, receiver, af.method, af.elem, val)
		get("Get"+af.method, "func (%s %s) Get%s(i int) %s {\n\treturn %s[i]\n}\n\n", recv, receiver, af.method, af.elem, val)
		set("Set"+af.method, "func (%s %s) Set%s(i int, v %s) {\n\t%s[i] = v\n}\n\n", recv, receiver, af.method, af.elem, val)
		set("Append"+af.method, "func (%s %s) Append%s(v %s) {\n\t%s = append(%s, v)\n}\n\n", recv, receiver, af.method, af.elem, val, val)
		set("Delete"+af.method, "func (%s %s) Delete%s(v %s) bool {\n\tr := %s\n\tfor i := range r {\n\t\tif r[i] == v {\n\t\t\t%s = append(r[:i], r[i+1:]...)\n\t\t\treturn true\n\t\t}\n\t}\n\treturn false\n}\n\n", recv, receiver, af.method, af.elem, val, val)
		set("Reset"+af.method, "func (%s %s) Reset%s(v []%s) {\n\t%s = v\n}\n\n", recv, receiver, af.method, af.elem, val)

	default:
		get(af.method, "func (%s %s) %s() %s {\n\treturn %s\n}\n\n", recv, receiver, af.method, af.typ, val)
		set("Set"+af.method, "func (%s %s) Set%s(v %s) {\n\t%s = v\n}\n\n", recv, receiver, af.method, af.typ, val)
	}

	if af.readOnly {
		kept := out[:0]
		for _, m := range out {
			if !m.mutates {
				kept = append(kept, m)
			}
		}
		out = kept
	}
	return out
}
