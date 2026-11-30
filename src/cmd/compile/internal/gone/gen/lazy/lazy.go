// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package lazy ports the annotation-driven lazy generator into the compiler.
//
// A method named lazy_<Name> on a type T becomes a lazily computed value:
//
//	type lazy_data_T struct {
//		_name lazy.Of[string]
//	}
//
//	func (lo *T) lazy_data_init() {
//		lo._name = lazy.NewRefFn((T).lazy_Name)
//	}
//
//	func (lo T) Name() string       { return lo._name.Value(lo) }
//	func (lo T) ResetName()         { lo._name.Reset() }
//
// The doc comment on the method may carry // lazy:"ref, set" to also generate
// a *T-returning getter and a setter. The generator runs on the already parsed
// syntax tree; it does not read files and does not use go/packages.
package lazy

import (
	"fmt"
	"maps"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

const (
	runtimePath  = "lazy"
	runtimeName  = "lazy"
	methodPrefix = "lazy_"
)

// Generator implements gone.Generator.
type Generator struct{}

// New returns the lazy generator.
func New() *Generator { return &Generator{} }

func (*Generator) Name() string { return "lazy" }

func (*Generator) Modes() gone.Mode { return gone.ModeAnnotation }

// NeedsTypes is false: lazy signatures are generated from the source type
// expressions, which are always valid in the same file and use the author's
// import aliases. Oracle-based type rendering is reserved for generators that
// need underlying types (see the ECS port).
func (*Generator) NeedsTypes() bool { return false }

func (*Generator) Applicable(files []*syntax.File) bool {
	for _, f := range files {
		if !isGoneFile(f) {
			continue
		}
		for _, d := range f.DeclList {
			if fd, ok := d.(*syntax.FuncDecl); ok && isLazyMethod(fd) {
				return true
			}
		}
	}
	return false
}

func (*Generator) Generate(ctx *gone.Context, sink gone.Sink) ([]gone.Output, error) {
	types := make(map[string]*lazyType)
	var order []string

	for _, f := range ctx.Files {
		if !isGoneFile(f) {
			continue
		}
		for _, d := range f.DeclList {
			fd, ok := d.(*syntax.FuncDecl)
			if !ok || !isLazyMethod(fd) {
				continue
			}

			if fd.Name.Value == methodPrefix {
				errf(sink, fd.Pos(), "lazy: method %s needs a name after the %q prefix", fd.Name.Value, methodPrefix)
				continue
			}

			base, recv, ok := receiver(fd.Recv.Type)
			if !ok {
				errf(sink, fd.Pos(), "lazy: unsupported receiver on %s", fd.Name.Value)
				continue
			}

			returns, ok := resultTypes(ctx, fd)
			if !ok || len(returns) == 0 || len(returns) > 2 {
				errf(sink, fd.Pos(), "lazy: %s must return one or two values", fd.Name.Value)
				continue
			}

			set, ref := tags(gone.DocText(f, fd.Pos()))
			if ref && len(returns) != 1 {
				errf(sink, fd.Pos(), "lazy: ref is only supported for single-value %s", fd.Name.Value)
				continue
			}

			lt := types[base]
			if lt == nil {
				lt = &lazyType{
					base: base,
					file: f,
					pos:  fd.Pos(),
				}
				types[base] = lt
				order = append(order, base)
			}
			lt.methods = append(lt.methods, &lazyMethod{
				fn:      fd,
				file:    f,
				recv:    recv,
				getter:  strings.TrimPrefix(fd.Name.Value, methodPrefix),
				returns: returns,
				set:     set,
				ref:     ref,
			})
		}
	}

	sort.Strings(order)

	var outputs []gone.Output
	for _, base := range order {
		lt := types[base]
		sort.Slice(lt.methods, func(i, j int) bool {
			return lt.methods[i].getter < lt.methods[j].getter
		})
		if !validType(lt, sink) {
			continue
		}

		// An already generated (or checked-in) lazy_data_T means the package
		// is still using the external generator. Do not add duplicates.
		if hasType(ctx.Files, "lazy_data_"+base) {
			continue
		}

		alias, ok := gone.ImportAlias(lt.file, runtimePath, runtimeName)
		if !ok {
			errf(sink, lt.pos, "lazy: add import lazy %q to this file", runtimePath)
			continue
		}

		// Embed only after validation: a failed generator must not leave the
		// user's type referring to a type that will never be generated.
		if !ctx.Embed(base, "lazy_data_"+base) {
			errf(sink, lt.pos, "lazy: type %s not found or is not a struct", base)
			continue
		}

		src, err := render(lt, alias)
		if err != nil {
			return nil, fmt.Errorf("lazy: %w", err)
		}
		decls, err := gone.ParseGenerated(src)
		if err != nil {
			return nil, fmt.Errorf("lazy: generated code for %s: %w", base, err)
		}
		outputs = append(outputs, gone.Output{File: lt.file, Decls: decls})
	}

	return outputs, nil
}

type lazyType struct {
	base    string
	file    *syntax.File
	pos     syntax.Pos
	methods []*lazyMethod
}

type lazyMethod struct {
	fn      *syntax.FuncDecl
	file    *syntax.File // file declaring fn
	recv    string
	getter  string
	returns []string
	set     bool
	ref     bool
}

// validType reports (and returns false for) lazy types the generator cannot
// emit correctly.
//
// All declarations for a type go into lt.file, but result types are copied
// as source text from each method's own file, so the qualifiers in them are
// only meaningful if that file has the same imports as lt.file. Splitting the
// output per file is not possible either: the lazy_data_T struct lists the
// result types of all methods. So methods of one type may span files only if
// those files have identical import declarations.
//
// Two methods whose getters differ only in the case of the first letter
// (lazy_Name and lazy_name) would share the field _name.
func validType(lt *lazyType, sink gone.Sink) bool {
	ok := true
	var want map[string]bool
	for _, m := range lt.methods {
		if m.file == lt.file {
			continue
		}
		if want == nil {
			want = importSet(lt.file)
		}
		if !maps.Equal(want, importSet(m.file)) {
			errf(sink, m.fn.Pos(), "lazy: %s.%s is declared in %s, but the generated code for %s goes into %s, which has different imports; move the lazy_ methods of %s into one file or use identical imports",
				lt.base, m.fn.Name.Value, fileName(m.file), lt.base, fileName(lt.file), lt.base)
			ok = false
		}
	}

	fields := make(map[string]*lazyMethod)
	for _, m := range lt.methods {
		if prev := fields[m.field()]; prev != nil {
			errf(sink, m.fn.Pos(), "lazy: %s.%s and %s.%s both need the field %s; rename one of them",
				lt.base, prev.fn.Name.Value, lt.base, m.fn.Name.Value, m.field())
			ok = false
			continue
		}
		fields[m.field()] = m
	}
	return ok
}

// importSet returns the import declarations of f as "name path" strings
// (name is empty for an import without an explicit name).
func importSet(f *syntax.File) map[string]bool {
	set := make(map[string]bool)
	for _, d := range f.DeclList {
		imp, ok := d.(*syntax.ImportDecl)
		if !ok || imp.Path == nil {
			continue
		}
		name := ""
		if imp.LocalPkgName != nil {
			name = imp.LocalPkgName.Value
		}
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			path = imp.Path.Value
		}
		set[name+" "+path] = true
	}
	return set
}

func fileName(f *syntax.File) string {
	if pos := f.Pos(); pos.IsKnown() && pos.Base() != nil {
		return pos.RelFilename()
	}
	return "?"
}

func (m *lazyMethod) field() string { return "_" + lowerCamel(m.getter) }

func (m *lazyMethod) lazyType() string {
	if len(m.returns) == 1 {
		return "Of"
	}
	return "Of2"
}

func (m *lazyMethod) lazyNew() string {
	if len(m.returns) == 1 {
		return "NewRefFn"
	}
	return "New2RefFn"
}

func (m *lazyMethod) dataType() string {
	return strings.Join(m.returns, ", ")
}

func (m *lazyMethod) returnList() string {
	if len(m.returns) == 1 {
		return m.returns[0]
	}
	return "(" + strings.Join(m.returns, ", ") + ")"
}

func render(lt *lazyType, alias string) (string, error) {
	var b strings.Builder
	pkg := "p"
	if lt.file != nil && lt.file.PkgName != nil {
		pkg = lt.file.PkgName.Value
	}

	fmt.Fprintf(&b, "package %s\n\n", pkg)

	line(lt.pos, &b)
	fmt.Fprintf(&b, "type lazy_data_%s struct {\n", lt.base)
	for _, m := range lt.methods {
		fmt.Fprintf(&b, "\t%s %s.%s[%s]\n", m.field(), alias, m.lazyType(), m.dataType())
	}
	b.WriteString("}\n\n")

	line(lt.pos, &b)
	fmt.Fprintf(&b, "func (lo *%s) lazy_data_init() {\n", lt.base)
	for _, m := range lt.methods {
		fmt.Fprintf(&b, "\tlo.%s = %s.%s((%s).%s)\n", m.field(), alias, m.lazyNew(), m.recv, m.fn.Name.Value)
	}
	b.WriteString("}\n\n")

	for _, m := range lt.methods {
		line(m.fn.Pos(), &b)
		fmt.Fprintf(&b, "func (lo %s) %s() %s {\n", m.recv, m.getter, m.returnList())
		fmt.Fprintf(&b, "\treturn lo.%s.Value(lo)\n}\n\n", m.field())

		if m.ref {
			line(m.fn.Pos(), &b)
			fmt.Fprintf(&b, "func (lo %s) %sRef() *%s {\n", m.recv, m.getter, m.returns[0])
			fmt.Fprintf(&b, "\treturn lo.%s.ValueRef(lo)\n}\n\n", m.field())
		}

		if len(m.returns) == 1 {
			if elem := strings.TrimPrefix(m.returns[0], "[]"); elem != m.returns[0] {
				line(m.fn.Pos(), &b)
				fmt.Fprintf(&b, "func (lo %s) %sSeq() func(yield func(%s) bool) {\n", m.recv, m.getter, elem)
				fmt.Fprintf(&b, "\treturn func(yield func(%s) bool) {\n", elem)
				fmt.Fprintf(&b, "\t\tfor _, v := range lo.%s() {\n", m.getter)
				b.WriteString("\t\t\tif !yield(v) {\n\t\t\t\treturn\n\t\t\t}\n\t\t}\n\t}\n}\n\n")
			}
		}

		if m.set {
			line(m.fn.Pos(), &b)
			if len(m.returns) == 1 {
				fmt.Fprintf(&b, "func (lo %s) Set%s(value %s) {\n", m.recv, m.getter, m.returns[0])
				fmt.Fprintf(&b, "\tlo.%s.(%s.OfM[%s]).SetValue(value)\n}\n\n", m.field(), alias, m.returns[0])
			} else {
				fmt.Fprintf(&b, "func (lo %s) Set%s(value1 %s, value2 %s) {\n", m.recv, m.getter, m.returns[0], m.returns[1])
				fmt.Fprintf(&b, "\tlo.%s.(%s.Of2M[%s, %s]).SetValue(value1, value2)\n}\n\n", m.field(), alias, m.returns[0], m.returns[1])
			}
		}

		line(m.fn.Pos(), &b)
		fmt.Fprintf(&b, "func (lo %s) Reset%s() {\n", m.recv, m.getter)
		fmt.Fprintf(&b, "\tlo.%s.Reset()\n}\n\n", m.field())
	}

	return b.String(), nil
}

// line emits a //line directive so generated code maps back to the source
// declaration in diagnostics.
func line(pos syntax.Pos, b *strings.Builder) {
	if !pos.IsKnown() || pos.Base() == nil {
		return
	}
	name := pos.RelFilename()
	if name == "" {
		return
	}
	fmt.Fprintf(b, "//line %s:%d\n", name, pos.Line())
}

func resultTypes(_ *gone.Context, fd *syntax.FuncDecl) ([]string, bool) {
	if fd.Type == nil {
		return nil, false
	}
	var out []string
	for _, f := range fd.Type.ResultList {
		if f.Type != nil {
			out = append(out, syntax.String(f.Type))
		}
	}
	return out, true
}

func tags(doc string) (set, ref bool) {
	for _, line := range strings.Split(doc, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "lazy:") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "lazy:"))
		if len(rest) < 2 || rest[0] != '"' {
			continue
		}
		i := 1
		for i < len(rest) && rest[i] != '"' {
			if rest[i] == '\\' {
				i++
			}
			i++
		}
		if i >= len(rest) {
			continue
		}
		v, err := strconv.Unquote(rest[:i+1])
		if err != nil {
			continue
		}
		for _, tag := range strings.Split(v, ",") {
			switch strings.TrimSpace(tag) {
			case "set":
				set = true
			case "ref":
				ref = true
			}
		}
	}
	return set, ref
}

func receiver(e syntax.Expr) (base, recv string, ok bool) {
	recv = syntax.String(e)
	switch t := e.(type) {
	case *syntax.Name:
		return t.Value, recv, true
	case *syntax.Operation:
		// Unary *T: newIndirect stores the element type in X and leaves Y nil.
		if t.Op == syntax.Mul && t.Y == nil {
			if n, ok := t.X.(*syntax.Name); ok {
				return n.Value, recv, true
			}
		}
	}
	return "", "", false
}

// isGoneFile reports whether f must be processed by annotation-mode
// generators. Comments are retained only for *.gone.go files, so plain .go
// annotations remain the external gogen's business.
func isGoneFile(f *syntax.File) bool {
	if f == nil {
		return false
	}
	pos := f.Pos()
	if !pos.IsKnown() || pos.Base() == nil {
		return false
	}
	return strings.HasSuffix(pos.RelFilename(), ".gone.go")
}

func isLazyMethod(fd *syntax.FuncDecl) bool {
	return fd != nil && fd.Recv != nil && fd.Name != nil && strings.HasPrefix(fd.Name.Value, methodPrefix)
}

func hasType(files []*syntax.File, name string) bool {
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			if td, ok := d.(*syntax.TypeDecl); ok && td.Name != nil && td.Name.Value == name {
				return true
			}
		}
	}
	return false
}

func lowerCamel(s string) string {
	if s == "" {
		return s
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(r)) + s[size:]
}

// errf reports a diagnostic if a sink is available. The generator is also
// exercised from unit tests, which often do not care about diagnostics.
func errf(sink gone.Sink, pos syntax.Pos, format string, args ...any) {
	if sink != nil {
		sink.Errorf(pos, format, args...)
	}
}
