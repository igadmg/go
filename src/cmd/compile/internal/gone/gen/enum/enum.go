// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package enum generates names, parsing and value lists for integer
// constants: the stringer tool, in the compiler (D85).
//
// A const block of a .gone file whose doc comment carries an enum tag is an
// enum of the type of its constants:
//
//	// enum:"prefix: Goods, yaml"
//	const (
//		GoodsFood GoodsId = iota
//		GoodsSugar
//	)
//
// For the type T of the block (a defined integer type of the package) it
// generates
//
//	func (T) String() string        // the name, or "T(42)"
//	func ParseT(string) (T, error)   // the value of a name
//	func (*T) Parse(string) error    // the same, into the receiver
//	func TValues() []T               // the values, in declaration order
//	func (T) IsValid() bool          // a value of a constant
//
// and, with the yaml option, MarshalYAML and the UnmarshalYAML form of
// go.yaml that takes a construct function, which needs no import.
//
// The generator runs before the type check (D81), so it does not know the
// values of the constants: the generated code builds its tables when the
// package is initialized, from the constants themselves. A call that comes
// before that, from a package-level initializer through an interface, builds
// a table for itself (R92). The code needs no import.
package enum

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

const (
	tagKey = "enum:"
	// prefix of the package-level names the generated code declares; the
	// locals of its functions get gone.LocalPrefix("enum") from Plan.Generate.
	prefix = "_gone_enum_"
)

// Generator implements gone.Generator.
type Generator struct{}

// New returns the enum generator.
func New() *Generator { return &Generator{} }

func (*Generator) Name() string { return "enum" }

func (*Generator) Modes() gone.Mode { return gone.ModeAnnotation }

func (*Generator) Applicable(files []*syntax.File) bool {
	for _, f := range files {
		if !gone.IsGoneSource(f) {
			continue
		}
		for _, b := range constBlocks(f) {
			if _, ok := tag(gone.DocText(f, b.pos)); ok {
				return true
			}
		}
	}
	return false
}

// block is one const declaration: the specs of a group, or a single spec.
type block struct {
	pos   syntax.Pos // of the "(" of a group, or of the declaration
	specs []*syntax.ConstDecl
}

// constBlocks returns the const declarations of f, a group as one block.
func constBlocks(f *syntax.File) []*block {
	var out []*block
	var last *block
	var lastGroup *syntax.Group
	for _, d := range f.DeclList {
		cd, ok := d.(*syntax.ConstDecl)
		if !ok {
			last, lastGroup = nil, nil
			continue
		}
		if cd.Group != nil && cd.Group == lastGroup && last != nil {
			last.specs = append(last.specs, cd)
			continue
		}
		pos := cd.Pos()
		if cd.Group != nil && cd.Group.Pos.IsKnown() {
			pos = cd.Group.Pos
		}
		last = &block{pos: pos, specs: []*syntax.ConstDecl{cd}}
		lastGroup = cd.Group
		out = append(out, last)
	}
	return out
}

// options of an enum tag.
type options struct {
	prefix      string
	linecomment bool
	yaml        bool
}

// tag finds the enum tag in a doc comment and returns its text, unquoted.
func tag(doc string) (string, bool) {
	for _, line := range strings.Split(doc, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, tagKey) {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, tagKey))
		v, err := strconv.Unquote(rest)
		if err != nil {
			// A malformed tag is reported by parseOptions.
			return rest, true
		}
		return v, true
	}
	return "", false
}

func parseOptions(text string) (options, error) {
	var o options
	if strings.HasPrefix(text, `"`) || strings.HasPrefix(text, "`") {
		return o, fmt.Errorf("malformed tag %s", text)
	}
	for _, item := range strings.Split(text, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		key, value, hasValue := strings.Cut(item, ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch {
		case key == "prefix" && hasValue && value != "":
			o.prefix = value
		case key == "linecomment" && !hasValue:
			o.linecomment = true
		case key == "yaml" && !hasValue:
			o.yaml = true
		default:
			return o, fmt.Errorf("unknown option %q (want prefix: X, linecomment, yaml)", item)
		}
	}
	return o, nil
}

// enum is an annotated const block.
type enum struct {
	file   *syntax.File
	pos    syntax.Pos
	typ    string
	consts []constant
	opts   options
}

type constant struct {
	pos  syntax.Pos
	name string // Go name of the constant
	text string // String() of it
}

func (*Generator) Generate(ctx *gone.Context, sink gone.Sink) ([]gone.Output, error) {
	types := typeDecls(ctx.Files)
	consts := newConstTypes(ctx.Files, types)
	var enums []*enum
	byType := make(map[string]*enum)

	for _, f := range ctx.Files {
		if !gone.IsGoneSource(f) {
			continue
		}
		for _, b := range constBlocks(f) {
			text, ok := tag(gone.DocText(f, b.pos))
			if !ok {
				continue
			}
			opts, err := parseOptions(text)
			if err != nil {
				errf(sink, b.pos, "enum: %v", err)
				continue
			}
			e := collect(f, b, opts, consts, sink)
			if e == nil {
				continue
			}
			td := types[e.typ]
			if td == nil {
				errf(sink, b.pos, "enum: type %s is not declared in this package", e.typ)
				continue
			}
			if td.Alias || td.TParamList != nil {
				errf(sink, b.pos, "enum: type %s must be a defined, non-generic integer type", e.typ)
				continue
			}
			if !integer(td.Type, types) {
				errf(sink, b.pos, "enum: type %s is not an integer type", e.typ)
				continue
			}
			if prev := byType[e.typ]; prev != nil {
				errf(sink, b.pos, "enum: %s already has an enum block at %s", e.typ, prev.pos)
				continue
			}
			byType[e.typ] = e
			enums = append(enums, e)
		}
	}
	if len(enums) == 0 {
		return nil, nil
	}
	sort.SliceStable(enums, func(i, j int) bool { return enums[i].typ < enums[j].typ })

	var outputs []gone.Output
	// The shared helpers go once into the file of the first enum.
	helpers, err := gone.ParseGenerated(renderHelpers(enums[0].file))
	if err != nil {
		return nil, fmt.Errorf("enum: generated helpers: %w", err)
	}
	outputs = append(outputs, gone.Output{File: enums[0].file, Decls: helpers})
	for _, e := range enums {
		decls, err := gone.ParseGenerated(render(e))
		if err != nil {
			return nil, fmt.Errorf("enum: generated code for %s: %w", e.typ, err)
		}
		outputs = append(outputs, gone.Output{File: e.file, Decls: decls})
	}
	return outputs, nil
}

// collect reads the constants of an annotated block. Its constants must all
// have one named type: written on a spec, carried to the following specs
// without type and value (implicit repetition), or that of the value (T(1),
// A | B; see constTypes).
func collect(f *syntax.File, b *block, opts options, consts constTypes, sink gone.Sink) *enum {
	e := &enum{file: f, pos: b.pos, opts: opts}
	texts := make(map[string]string)
	for _, cd := range b.specs {
		if cd.Type != nil {
			if _, ok := cd.Type.(*syntax.Name); !ok {
				errf(sink, cd.Pos(), "enum: the type of %s must be a type of this package", cd.NameList[0].Value)
				return nil
			}
		}
		for _, n := range cd.NameList {
			typ := consts.of(n)
			if typ == "" {
				errf(sink, n.Pos(), "enum: %s is untyped; give it the type of the enum", n.Value)
				return nil
			}
			if e.typ == "" {
				e.typ = typ
			} else if typ != e.typ {
				errf(sink, n.Pos(), "enum: %s has type %s, the enum is %s; an enum block has constants of one type", n.Value, typ, e.typ)
				return nil
			}
		}
		for _, n := range cd.NameList {
			if n.Value == "_" {
				continue
			}
			text := strings.TrimPrefix(n.Value, opts.prefix)
			if opts.linecomment {
				if c, ok := lineComment(f, n.Pos()); ok {
					text = c
				}
			}
			if text == "" {
				errf(sink, n.Pos(), "enum: the name of %s is empty", n.Value)
				return nil
			}
			if prev, ok := texts[text]; ok {
				errf(sink, n.Pos(), "enum: %s and %s have the same name %q", prev, n.Value, text)
				return nil
			}
			texts[text] = n.Value
			e.consts = append(e.consts, constant{pos: n.Pos(), name: n.Value, text: text})
		}
	}
	if len(e.consts) == 0 {
		errf(sink, b.pos, "enum: the block declares no constants")
		return nil
	}
	return e
}

// constDecl is a constant of the package: its type or its value, own or of
// the spec it repeats.
type constDecl struct {
	typ, value syntax.Expr
}

// constTypes finds the types of constants without a type check, by the
// rules of constant expressions.
type constTypes struct {
	types  map[string]*syntax.TypeDecl
	decls  map[*syntax.Name]constDecl // by the declaring name: there may be many "_"
	byName map[string]constDecl
}

// newConstTypes collects the package-level constants of files.
func newConstTypes(files []*syntax.File, types map[string]*syntax.TypeDecl) constTypes {
	c := constTypes{types: types, decls: make(map[*syntax.Name]constDecl), byName: make(map[string]constDecl)}
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, b := range constBlocks(f) {
			var typ syntax.Expr
			var values []syntax.Expr
			for _, cd := range b.specs {
				if cd.Type != nil || cd.Values != nil {
					typ, values = cd.Type, nil
					if list, ok := cd.Values.(*syntax.ListExpr); ok {
						values = list.ElemList
					} else if cd.Values != nil {
						values = []syntax.Expr{cd.Values}
					}
				}
				for i, n := range cd.NameList {
					d := constDecl{typ: typ}
					if i < len(values) {
						d.value = values[i]
					}
					c.decls[n], c.byName[n.Value] = d, d
				}
			}
		}
	}
	return c
}

// of returns the name of the type of the constant declared by n, or "" if
// it is untyped or not known.
func (c constTypes) of(n *syntax.Name) string {
	return c.decl(c.decls[n], make(map[string]bool))
}

func (c constTypes) decl(d constDecl, busy map[string]bool) string {
	if d.typ != nil {
		return syntax.String(d.typ)
	}
	return c.expr(d.value, busy)
}

// expr returns the type of the constant expression x. busy are the constants
// whose types are being found: a constant may not refer to itself.
func (c constTypes) expr(x syntax.Expr, busy map[string]bool) string {
	switch x := x.(type) {
	case *syntax.ParenExpr:
		return c.expr(x.X, busy)
	case *syntax.Name:
		if d, ok := c.byName[x.Value]; ok && !busy[x.Value] {
			busy[x.Value] = true
			defer delete(busy, x.Value)
			return c.decl(d, busy)
		}
	case *syntax.Operation:
		switch x.Op {
		case syntax.Eql, syntax.Neq, syntax.Lss, syntax.Leq, syntax.Gtr, syntax.Geq:
			return "" // an untyped bool
		case syntax.Shl, syntax.Shr:
			return c.expr(x.X, busy) // whatever the count is
		}
		if t := c.expr(x.X, busy); t != "" || x.Y == nil {
			return t
		}
		return c.expr(x.Y, busy)
	case *syntax.CallExpr:
		// A conversion, or a builtin.
		fun := syntax.Unparen(x.Fun)
		if s, ok := fun.(*syntax.SelectorExpr); ok {
			if pkg, ok := s.X.(*syntax.Name); ok && pkg.Value == "unsafe" {
				return "uintptr"
			}
		}
		n, ok := fun.(*syntax.Name)
		if !ok || c.types[n.Value] != nil {
			return syntax.String(fun)
		}
		switch n.Value {
		case "min", "max":
			for _, arg := range x.ArgList {
				if t := c.expr(arg, busy); t != "" {
					return t
				}
			}
			return ""
		case "len", "cap":
			return "int"
		case "real", "imag", "complex":
			return ""
		}
		return n.Value
	}
	return "" // a literal, iota, or a constant of another package
}

// lineComment returns the trailing comment on the line of pos.
func lineComment(f *syntax.File, pos syntax.Pos) (string, bool) {
	for _, c := range f.Comments {
		if c.Blank || c.Directive || c.Pos.Line() != pos.Line() || c.Pos.Col() < pos.Col() {
			continue
		}
		if text := strings.TrimSpace(c.Text); text != "" {
			return text, true
		}
	}
	return "", false
}

func typeDecls(files []*syntax.File) map[string]*syntax.TypeDecl {
	types := make(map[string]*syntax.TypeDecl)
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			if td, ok := d.(*syntax.TypeDecl); ok && td.Name != nil {
				types[td.Name.Value] = td
			}
		}
	}
	return types
}

var basic = map[string]bool{
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true, "rune": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true, "byte": true,
}

// integer reports whether t, the type of a declaration, is an integer type.
// A type of the package is followed; an imported one cannot be seen before
// the type check and is refused.
func integer(t syntax.Expr, types map[string]*syntax.TypeDecl) bool {
	for range 16 {
		n, ok := t.(*syntax.Name)
		if !ok {
			return false
		}
		td := types[n.Value]
		if td == nil {
			return basic[n.Value]
		}
		t = td.Type
	}
	return false
}

func renderHelpers(f *syntax.File) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n\n", f.PkgName.Value)
	b.WriteString(helpers)
	return b.String()
}

// helpers are declared once per package. The table is built at package
// initialization: values in declaration order, without repeated values (the
// first name of a value wins, as in stringer); a dense index when the values
// span a short range, a map otherwise.
const helpers = `type _gone_enum_int interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr
}

type _gone_enum_table[T _gone_enum_int] struct {
	typ    string
	values []T
	names  []string
	min    T
	dense  []int32
	sparse map[T]int32
	byName map[string]T
}

func _gone_enum_make[T _gone_enum_int](typ string, values []T, names []string) *_gone_enum_table[T] {
	t := &_gone_enum_table[T]{typ: typ, byName: make(map[string]T, len(names))}
	seen := make(map[T]bool, len(values))
	for i, v := range values {
		t.byName[names[i]] = v
		if seen[v] {
			continue
		}
		seen[v] = true
		t.values = append(t.values, v)
		t.names = append(t.names, names[i])
	}
	if len(t.values) == 0 {
		return t
	}
	lo, hi := t.values[0], t.values[0]
	for _, v := range t.values {
		if v < lo {
			lo = v
		}
		if v > hi {
			hi = v
		}
	}
	t.min = lo
	// hi-lo wraps around for a signed type whose values span more than
	// half its range: then it is a huge uint64 and the map is used.
	if span := uint64(hi - lo); span < uint64(2*len(t.values)+8) {
		t.dense = make([]int32, span+1)
		for i, v := range t.values {
			t.dense[uint64(v-lo)] = int32(i + 1)
		}
		return t
	}
	t.sparse = make(map[T]int32, len(t.values))
	for i, v := range t.values {
		t.sparse[v] = int32(i + 1)
	}
	return t
}

func (t *_gone_enum_table[T]) index(v T) int {
	if t.dense != nil {
		// v-t.min of a v beyond the range wraps around to a huge uint64.
		if v >= t.min {
			if d := uint64(v - t.min); d < uint64(len(t.dense)) {
				return int(t.dense[d]) - 1
			}
		}
		return -1
	}
	if i, ok := t.sparse[v]; ok {
		return int(i) - 1
	}
	return -1
}

func (t *_gone_enum_table[T]) name(v T) string {
	if i := t.index(v); i >= 0 {
		return t.names[i]
	}
	return t.typ + "(" + _gone_enum_itoa(v) + ")"
}

func (t *_gone_enum_table[T]) parse(s string) (T, error) {
	if v, ok := t.byName[s]; ok {
		return v, nil
	}
	var zero T
	return zero, &_gone_enum_error{typ: t.typ, value: s}
}

func _gone_enum_itoa[T _gone_enum_int](v T) string {
	var u uint64
	neg := v < 0
	if neg {
		u = uint64(-(v + 1)) + 1
	} else {
		u = uint64(v)
	}
	var b [21]byte
	i := len(b)
	for {
		i--
		b[i] = byte('0' + u%10)
		u /= 10
		if u == 0 {
			break
		}
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

type _gone_enum_error struct {
	typ   string
	value string
}

func (e *_gone_enum_error) Error() string {
	return "invalid " + e.typ + " value: \"" + e.value + "\""
}
`

func render(e *enum) string {
	var b strings.Builder
	t := e.typ
	table := prefix + t               // the table, nil until the package is initialized
	newTable := prefix + "new_" + t   // builds it
	useTable := prefix + "table_" + t // the table for the methods
	fmt.Fprintf(&b, "package %s\n\n", e.file.PkgName.Value)

	gone.Line(&b, e.pos)
	fmt.Fprintf(&b, "func %s() *_gone_enum_table[%s] {\n\treturn _gone_enum_make[%s](%q, []%s{", newTable, t, t, t, t)
	for i, c := range e.consts {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(c.name)
	}
	fmt.Fprintf(&b, "}, []string{")
	for i, c := range e.consts {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Quote(c.text))
	}
	b.WriteString("})\n}\n\n")

	gone.Line(&b, e.pos)
	fmt.Fprintf(&b, "var %s = %s()\n\n", table, newTable)
	// The table is not stored here: it would race with other goroutines.
	gone.Line(&b, e.pos)
	fmt.Fprintf(&b, "func %s() *_gone_enum_table[%s] {\n\tif t := %s; t != nil {\n\t\treturn t\n\t}\n\treturn %s()\n}\n\n", useTable, t, table, newTable)

	gone.Line(&b, e.pos)
	fmt.Fprintf(&b, "func (v %s) String() string { return %s().name(v) }\n\n", t, useTable)
	gone.Line(&b, e.pos)
	fmt.Fprintf(&b, "func Parse%s(s string) (%s, error) { return %s().parse(s) }\n\n", t, t, useTable)
	gone.Line(&b, e.pos)
	fmt.Fprintf(&b, "func (v *%s) Parse(s string) error {\n\tp, err := %s().parse(s)\n\t*v = p\n\treturn err\n}\n\n", t, useTable)
	gone.Line(&b, e.pos)
	fmt.Fprintf(&b, "func %sValues() []%s { return append([]%s(nil), %s().values...) }\n\n", t, t, t, useTable)
	gone.Line(&b, e.pos)
	fmt.Fprintf(&b, "func (v %s) IsValid() bool { return %s().index(v) >= 0 }\n\n", t, useTable)

	if e.opts.yaml {
		gone.Line(&b, e.pos)
		fmt.Fprintf(&b, "func (v %s) MarshalYAML() (any, error) { return v.String(), nil }\n\n", t)
		gone.Line(&b, e.pos)
		fmt.Fprintf(&b, "func (v *%s) UnmarshalYAML(construct func(any) error) error {\n\tvar s string\n\tif err := construct(&s); err != nil {\n\t\treturn err\n\t}\n\treturn v.Parse(s)\n}\n\n", t)
	}
	return b.String()
}

func errf(sink gone.Sink, pos syntax.Pos, format string, args ...any) {
	if sink != nil {
		sink.Errorf(pos, format, args...)
	}
}
