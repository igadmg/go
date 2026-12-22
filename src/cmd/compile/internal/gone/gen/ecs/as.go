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
// With/Ref/Set/Defer/Reset, and []ecs.Ref[T] gets a Seq iterator.
//
// ecs:"a: Name" renames the methods, ecs:"a_" disables them. A method the
// user declared wins over the generated one (Plan.Generate), as in gogen.
//
// The flag adds methods only: it does not describe the stored data, and the
// schema hashes ignore it (D38), so tagging a field bumps no type version.

import (
	"fmt"
	"go/token"
	"sort"
	"strconv"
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

	slice bool   // []T or []ecs.Ref[T]
	ref   bool   // ecs.Ref[T]
	elem  string // T of []T, ecs.Ref[T], []ecs.Ref[T]
}

// asTarget is an entity or a query row that gets the accessors: the receiver
// type and variable name, the names its methods must not shadow, and the
// methods already generated, to report a conflict between two components.
type asTarget struct {
	receiver  string
	recv      string
	reserved  map[string]bool
	generated map[string]string // method -> "Component.Field" that produced it

	// inherits reports that the entity has the accessor method of the field
	// at path in component key from its base; nil for a query.
	inherits func(method, key, path string) bool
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
	aliases := asAliasesOf(ctx.Files)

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
	// A local component places them in the file that declares its fields; an
	// imported one has no syntax here, so they go in the entity's file and
	// its field types must be nameable with that file's imports.
	emit := func(t *asTarget, key, field, base string, file *syntax.File, pos syntax.Pos) {
		var fields []asField
		if strings.Contains(key, ".") {
			fields = importedAsFields(ext, key, base, file, pos, sink)
		} else {
			td := structDecl[key]
			if td == nil {
				return
			}
			st, _ := td.Type.(*syntax.StructType)
			if st == nil {
				return
			}
			fields = asFieldsOf(st, structFile[key], structDecl, structFile, base)
		}
		for _, af := range fields {
			classifyAsField(&af, aliases)
			alias, ok := gone.CodeAlias(af.file, runtimePath, runtimeName)
			if !ok {
				alias = runtimeName
			}
			for _, m := range asMethods(t.receiver, t.recv, alias, af) {
				if t.reserved[m.name] {
					sink.Errorf(af.pos, "ecs: %s: method %s for %s.%s clashes with a field or method of the entity; rename it with ecs:\"a: Name\"", t.receiver, m.name, field, af.field)
					continue
				}
				if user[t.receiver+"."+m.name] || t.inherits != nil && t.inherits(m.name, key, af.path[len(base):]) {
					continue
				}
				if prev, ok := t.generated[m.name]; ok {
					sink.Errorf(af.pos, "ecs: %s: method %s for %s.%s is already generated for %s; rename one of them with ecs:\"a: Name\"", t.receiver, m.name, field, af.field, prev)
					continue
				}
				t.generated[m.name] = field + "." + af.field
				// The accessor is positioned at the field it reads, so
				// that definition of e.Field() leads to the field in the
				// component (an imported one: to the entity).
				var line strings.Builder
				gone.LineCol(&line, af.pos)
				add(af.file, line.String()+m.src)
			}
		}
	}

	for _, em := range entities {
		if em.spec == nil {
			continue
		}
		t := &asTarget{
			receiver:  em.name,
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
			t.inherits = func(method, key, path string) bool {
				return ext.inheritsAccessor(em, user, f.name, method, key, path)
			}
			emit(t, f.key, f.name, prefix+"."+f.name, em.spec.File, em.spec.Pos())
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
			emit(t, f.key, f.name, "."+f.name, qm.spec.File, qm.spec.Pos())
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

// inheritsAccessor reports whether em has from a base entity the method that
// reads the field at path of component key, which em keeps in field name: a
// method the user declared on the base would be bypassed by one generated for
// em (R75). Methods of a base in another package are known by name only, not
// who wrote them: there the base's own one is taken whenever it is about the
// same field, for a field of a component that em put in place of the base's
// (D35) is not one of the base.
func (t *importedTypes) inheritsAccessor(em *entityMeta, user map[string]bool, name, method, key, path string) bool {
	for _, a := range em.chain {
		if !a.meta.imported {
			if user[a.meta.name+"."+method] {
				return true
			}
			continue
		}
		if t.imports == nil {
			continue
		}
		st, ok := t.imports.Struct(a.meta.pkgPath, a.meta.name)
		if !ok || !st.HasMethod(method) {
			continue
		}
		for _, f := range a.meta.fields {
			if f.name != name {
				continue
			}
			if sub, ok := superPath(t.supers, key, f.key); ok && strings.HasPrefix(path, sub+".") {
				return true
			}
		}
	}
	return false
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

// embeddedName returns the local type of a field embedded by value, T:
// not *T, p.T or T[A], which the walks that use it do not follow. It is not
// embeddedFieldName, the field name of any embedded form.
func embeddedName(t syntax.Expr) (string, bool) {
	n, ok := t.(*syntax.Name)
	if !ok {
		return "", false
	}
	return n.Value, true
}

// asAlias is a non-generic type alias of the package and its file.
type asAlias struct {
	typ  syntax.Expr
	file *syntax.File
}

// asAliasesOf returns the non-generic type aliases of the package by name.
func asAliasesOf(files []*syntax.File) map[string]asAlias {
	out := make(map[string]asAlias)
	for _, f := range files {
		for _, d := range f.DeclList {
			td, ok := d.(*syntax.TypeDecl)
			if ok && td.Alias && td.TParamList == nil && td.Name != nil {
				out[td.Name.Value] = asAlias{typ: td.Type, file: f}
			}
		}
	}
	return out
}

// resolveAsAlias returns what t stands for once the package's aliases are
// looked through, and the file that spells it. Like the shared Id classifier
// (D64), it sees ecs.Ref[T] and []T behind an alias; a defined type is its
// own type and keeps the plain accessors.
func resolveAsAlias(t syntax.Expr, file *syntax.File, aliases map[string]asAlias) (syntax.Expr, *syntax.File) {
	seen := make(map[string]bool)
	for {
		t = unparen(t)
		n, ok := t.(*syntax.Name)
		if !ok || seen[n.Value] {
			return t, file
		}
		a, ok := aliases[n.Value]
		if !ok {
			return t, file
		}
		seen[n.Value] = true
		t, file = a.typ, a.file
	}
}

// classifyAsField decides which methods the field gets. Behind an alias it
// takes the slice or ref only if the element type is spelled the same in the
// field's file, where the accessors are placed.
func classifyAsField(af *asField, aliases map[string]asAlias) {
	t, file := resolveAsAlias(af.expr, af.file, aliases)
	if st, ok := t.(*syntax.SliceType); ok {
		et, efile := resolveAsAlias(st.Elem, file, aliases)
		if elem, ok := asRefElem(et, efile); ok {
			if !asNameable(et.(*syntax.IndexExpr).Index, efile, af.file) {
				return
			}
			af.slice = true
			af.ref = true
			af.elem = elem
			return
		}
		if !asNameable(st.Elem, file, af.file) {
			return
		}
		af.slice = true
		af.elem = syntax.String(st.Elem)
		return
	}
	if elem, ok := asRefElem(t, file); ok && asNameable(t.(*syntax.IndexExpr).Index, file, af.file) {
		af.ref = true
		af.elem = elem
	}
}

// asNameable reports whether type expression t, written in file from, means
// the same in file to: every package it names is imported there under the
// same name.
func asNameable(t syntax.Expr, from, to *syntax.File) bool {
	if from == to {
		return true
	}
	fromImports, toImports := gone.ImportsOf(from), gone.ImportsOf(to)
	ok := true
	syntax.Inspect(t, func(n syntax.Node) bool {
		sel, isSel := n.(*syntax.SelectorExpr)
		if !isSel || !ok {
			return ok
		}
		pkg, isName := sel.X.(*syntax.Name)
		if !isName {
			return true
		}
		p1, ok1 := fromImports.PathOf(pkg.Value)
		p2, ok2 := toImports.PathOf(pkg.Value)
		ok = ok1 && ok2 && p1 == p2
		return false
	})
	return ok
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
	name string
	src  string
}

// asMethods renders the accessors of one component field. Every method is
// separate, so an overridden getter does not take its generated setter with
// it (as in gogen).
func asMethods(receiver, recv, alias string, af asField) []asMethod {
	var out []asMethod
	add := func(name, format string, args ...any) {
		out = append(out, asMethod{name: name, src: fmt.Sprintf(format, args...)})
	}
	val := recv + af.path
	refType := alias + ".Ref[" + af.elem + "]"

	switch {
	case af.ref && af.slice:
		add(af.method, "func (%s %s) %s() []%s {\n\treturn %s\n}\n\n", recv, receiver, af.method, refType, val)
		add(af.method+"Seq", "func (%s %s) %sSeq() %s.Seq[%s] {\n\treturn func(yield func(%s) bool) {\n\t\tfor _, u := range %s {\n\t\t\tif !yield(u.Get()) {\n\t\t\t\treturn\n\t\t\t}\n\t\t}\n\t}\n}\n\n", recv, receiver, af.method, alias, af.elem, af.elem, val)
		add("Get"+af.method, "func (%s %s) Get%s(i int) %s {\n\treturn %s[i].Get()\n}\n\n", recv, receiver, af.method, af.elem, val)
		add("Get"+af.method+"Ref", "func (%s %s) Get%sRef(i int) %s {\n\treturn %s[i]\n}\n\n", recv, receiver, af.method, refType, val)
		add("Set"+af.method, "func (%s %s) Set%s(i int, v %s) {\n\t%s[i] = v\n}\n\n", recv, receiver, af.method, refType, val)
		add("Append"+af.method, "func (%s %s) Append%s(v %s) {\n\t%s = append(%s, v)\n}\n\n", recv, receiver, af.method, refType, val, val)
		add("Delete"+af.method, "func (%s %s) Delete%s(v %s) bool {\n\tr := %s\n\tfor i := range r {\n\t\tif r[i].Id == v.Id {\n\t\t\t%s = append(r[:i], r[i+1:]...)\n\t\t\treturn true\n\t\t}\n\t}\n\treturn false\n}\n\n", recv, receiver, af.method, refType, val, val)
		add("Reset"+af.method, "func (%s %s) Reset%s(v []%s) {\n\t%s = v\n}\n\n", recv, receiver, af.method, refType, val)

	case af.ref:
		add(af.method, "func (%s %s) %s() %s {\n\treturn %s.Get()\n}\n\n", recv, receiver, af.method, af.elem, val)
		add(af.method+"Ref", "func (%s %s) %sRef() %s {\n\treturn %s\n}\n\n", recv, receiver, af.method, refType, val)
		add("With"+af.method, "func (%s %s) With%s(fn func(%s)) bool {\n\treturn %s.With(fn)\n}\n\n", recv, receiver, af.method, af.elem, val)
		add("Set"+af.method, "func (%s %s) Set%s(v %s) {\n\t%s = v\n}\n\n", recv, receiver, af.method, refType, val)
		add("Defer"+af.method, "func (%s *%s) Defer%s() {\n\t%s = %s.Defer()\n}\n\n", recv, receiver, af.method, val, val)
		add("Reset"+af.method, "func (%s %s) Reset%s() {\n\t%s.Id = %s.InvalidId\n}\n\n", recv, receiver, af.method, val, alias)

	case af.slice:
		add(af.method, "func (%s %s) %s() []%s {\n\treturn %s\n}\n\n", recv, receiver, af.method, af.elem, val)
		add("Get"+af.method, "func (%s %s) Get%s(i int) %s {\n\treturn %s[i]\n}\n\n", recv, receiver, af.method, af.elem, val)
		add("Set"+af.method, "func (%s %s) Set%s(i int, v %s) {\n\t%s[i] = v\n}\n\n", recv, receiver, af.method, af.elem, val)
		add("Append"+af.method, "func (%s %s) Append%s(v %s) {\n\t%s = append(%s, v)\n}\n\n", recv, receiver, af.method, af.elem, val, val)
		add("Delete"+af.method, "func (%s %s) Delete%s(v %s) bool {\n\tr := %s\n\tfor i := range r {\n\t\tif r[i] == v {\n\t\t\t%s = append(r[:i], r[i+1:]...)\n\t\t\treturn true\n\t\t}\n\t}\n\treturn false\n}\n\n", recv, receiver, af.method, af.elem, val, val)
		add("Reset"+af.method, "func (%s %s) Reset%s(v []%s) {\n\t%s = v\n}\n\n", recv, receiver, af.method, af.elem, val)

	default:
		add(af.method, "func (%s %s) %s() %s {\n\treturn %s\n}\n\n", recv, receiver, af.method, af.typ, val)
		add("Set"+af.method, "func (%s %s) Set%s(v %s) {\n\t%s = v\n}\n\n", recv, receiver, af.method, af.typ, val)
	}

	return out
}

// importedAsFields collects the ecs:"a" fields of an imported component. The
// declaration comes from export data, so the methods are emitted into the
// entity's file and the field types must be nameable with that file's
// imports (D38: the generator does not add imports).
func importedAsFields(ext *importedTypes, key, base string, file *syntax.File, pos syntax.Pos, sink gone.Sink) []asField {
	if ext == nil || ext.imports == nil || file == nil {
		return nil
	}
	var out []asField
	visiting := make(map[string]bool)
	var walk func(key, base string)
	walk = func(key, base string) {
		if visiting[key] {
			return
		}
		path, name, ok := splitKey(key)
		if !ok {
			return
		}
		st, ok := ext.imports.Struct(path, name)
		if !ok {
			return
		}
		visiting[key] = true
		defer delete(visiting, key)
		for _, f := range st.Fields {
			if !f.Exported {
				// Out of reach here: the component's own package has the
				// accessor, or none (R70).
				continue
			}
			if f.Embedded {
				if f.Pointer || f.TypePath == "" || f.TypeName == "" {
					continue
				}
				walk(f.TypePath+"."+f.TypeName, base+"."+f.TypeName)
				continue
			}
			flags, alias := parseFieldTag(strconv.Quote(f.Tag))
			if flags&flagA == 0 {
				continue
			}
			typ, err := importedFieldType(file, f.Type, f.TypePackages)
			if err != nil {
				sink.Errorf(pos, "ecs: imported component %s field %s: %v", key, f.Name, err)
				continue
			}
			expr, err := parseTypeExpr(typ)
			if err != nil {
				sink.Errorf(pos, "ecs: imported component %s field %s: %v", key, f.Name, err)
				continue
			}
			if namesUnexported(expr) {
				continue
			}
			method := alias
			if method == "" {
				method = upperFirst(f.Name)
			}
			out = append(out, asField{
				field:  f.Name,
				method: method,
				path:   base + "." + f.Name,
				expr:   expr,
				typ:    typ,
				file:   file,
				pos:    pos,
			})
		}
	}
	walk(key, base)
	return out
}

// namesUnexported reports a type of another package that t names and this
// package cannot.
func namesUnexported(t syntax.Expr) bool {
	found := false
	syntax.Inspect(t, func(n syntax.Node) bool {
		if sel, ok := n.(*syntax.SelectorExpr); ok && !token.IsExported(sel.Sel.Value) {
			found = true
		}
		return !found
	})
	return found
}

// importedFieldType rewrites the package paths of an exported field type to
// the names file imports them by, importing the packages it does not yet
// (ensureImport): "example.com/x/realtime.Clock" becomes a CodeAlias marker
// of that package followed by ".Clock". Only the packages the type names
// are rewritten, and a path only where a qualifier can start, so a path
// that ends another one (time, example.com/x/realtime) is not rewritten
// inside it (O2).
func importedFieldType(file *syntax.File, typ string, pkgs []gone.ImportedPackage) (string, error) {
	if typ == "" {
		return "", fmt.Errorf("type is not available in export data")
	}
	type qual struct{ path, code string }
	var quals []qual
	for _, pkg := range pkgs {
		if pkg.Path == "" {
			continue
		}
		code, err := ensureImport(file, pkg.Path, pkg.Name)
		if err != nil {
			return "", err
		}
		quals = append(quals, qual{pkg.Path, code})
	}
	// Longer paths first: example.com/x/time before time.
	sort.Slice(quals, func(i, j int) bool { return len(quals[i].path) > len(quals[j].path) })
	var b strings.Builder
	for i := 0; i < len(typ); {
		if i == 0 || !isPathByte(typ[i-1]) {
			matched := false
			for _, q := range quals {
				if strings.HasPrefix(typ[i:], q.path+".") {
					b.WriteString(q.code)
					b.WriteByte('.')
					i += len(q.path) + 1
					matched = true
					break
				}
			}
			if matched {
				continue
			}
		}
		b.WriteByte(typ[i])
		i++
	}
	out := b.String()
	if strings.Contains(out, "/") {
		return "", fmt.Errorf("type %s names a package the file does not import", typ)
	}
	return out, nil
}

// isPathByte reports a byte that can be in an import path, so a qualifier
// cannot start right after it.
func isPathByte(c byte) bool {
	return c == '/' || c == '.' || c == '-' || c == '_' || c == '~' ||
		'0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// ensureImport adds path to file unless it is already imported and returns
// the alias generated code must use. The package must already be a
// (transitive) dependency of the package: the go command puts transitive
// package files into the compiler import config, so the added import
// resolves without a source-file import.
func ensureImport(file *syntax.File, path, defaultName string) (string, error) {
	if file == nil {
		return "", fmt.Errorf("no file for import %q", path)
	}
	if alias, ok := gone.CodeAlias(file, path, defaultName); ok {
		return alias, nil
	}
	// Not imported, or only as "." or "_": a named import of its own.
	alias := addImport(file, path, defaultName)
	code, _ := gone.CodeAlias(file, path, alias)
	return code, nil
}

// parseTypeExpr parses one Go type expression, used for a field type read
// from export data.
func parseTypeExpr(typ string) (syntax.Expr, error) {
	decls, err := gone.ParseGenerated("package p\n\nvar _ " + typ + "\n")
	if err != nil {
		return nil, fmt.Errorf("parsing type %s: %v", typ, err)
	}
	if len(decls) != 1 {
		return nil, fmt.Errorf("parsing type %s: no declaration", typ)
	}
	vd, ok := decls[0].(*syntax.VarDecl)
	if !ok || vd.Type == nil {
		return nil, fmt.Errorf("parsing type %s: not a type", typ)
	}
	return vd.Type, nil
}
