// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package operator implements //gone:operator directives (operator
// overloading, gone/doc/10.operators.md).
//
// A directive marks the method below it as the implementation of an operator
// for the receiver type:
//
//	//gone:operator *
//	//gone:operator * right
//	func (v V) ScaleI(t int) V
//
// For every directive the generator checks the method and emits a helper
// method on *V whose parameters are the operands in source order:
//
//	func (*V) _gone_op_mul_l_ScaleI(gone_x V, gone_y int) V { return gone_x.ScaleI(gone_y) }
//	func (*V) _gone_op_mul_r_ScaleI(gone_x int, gone_y V) V { return gone_y.ScaleI(gone_x) }
//
// The type checker (types2/gone_operator.go) finds the helpers of the operand
// types, picks one and rewrites x op y into (*V).helper(nil, x, y). Helpers are
// ordinary methods, so they reach importing packages through export data.
package operator

import (
	"fmt"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// HelperPrefix starts the names of generated helpers:
// _gone_op_<mnemonic>_<form>_<method>, form is l, r or u (unary).
// Keep in sync with cmd/compile/internal/types2/gone_operator.go.
const HelperPrefix = "_gone_op_"

const directiveName = "operator"

type kind uint8

const (
	kInteger kind = 1 << iota
	kFloat
	kComplex
	kString
	kBool

	kNumeric = kInteger | kFloat | kComplex
	kOrdered = kInteger | kFloat | kString
)

type opInfo struct {
	mnemonic string
	builtin  kind // basic kinds the built-in operator accepts
	compare  bool // result must be bool
}

// Mnemonics are part of the helper names; keep in sync with types2.
var binaryOps = map[string]opInfo{
	"+":  {"add", kNumeric | kString, false},
	"-":  {"sub", kNumeric, false},
	"*":  {"mul", kNumeric, false},
	"/":  {"quo", kNumeric, false},
	"%":  {"rem", kInteger, false},
	"&":  {"and", kInteger, false},
	"|":  {"or", kInteger, false},
	"^":  {"xor", kInteger, false},
	"&^": {"andnot", kInteger, false},
	"<":  {"lss", kOrdered, true},
	"<=": {"leq", kOrdered, true},
	">":  {"gtr", kOrdered, true},
	">=": {"geq", kOrdered, true},
}

var unaryOps = map[string]opInfo{
	"-": {"neg", kNumeric, false},
	"+": {"pos", kNumeric, false},
	"^": {"cpl", kInteger, false},
}

var forbiddenOps = map[string]bool{
	"==": true, "!=": true, "&&": true, "||": true, "!": true,
	"<<": true, ">>": true, "<-": true,
}

var basicKinds = map[string]kind{
	"int": kInteger, "int8": kInteger, "int16": kInteger, "int32": kInteger, "int64": kInteger,
	"uint": kInteger, "uint8": kInteger, "uint16": kInteger, "uint32": kInteger, "uint64": kInteger,
	"uintptr": kInteger, "byte": kInteger, "rune": kInteger,
	"float32": kFloat, "float64": kFloat,
	"complex64": kComplex, "complex128": kComplex,
	"string": kString,
	"bool":   kBool,
}

// Generator implements gone.Generator.
type Generator struct{}

// New returns the operator generator.
func New() *Generator { return &Generator{} }

func (*Generator) Name() string { return "operator" }

func (*Generator) Modes() gone.Mode { return gone.ModeAnnotation }

func (*Generator) NeedsTypes() bool { return false }

// Applicable reports whether some file has a //gone: directive. The parser
// keeps those in File.Comments for every file.
func (*Generator) Applicable(files []*syntax.File) bool {
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, c := range f.Comments {
			if syntax.IsGoneDirective(c.Text) {
				return true
			}
		}
	}
	return false
}

type directive struct {
	pos   syntax.Pos
	op    string
	right bool
}

func (*Generator) Generate(ctx *gone.Context, sink gone.Sink) ([]gone.Output, error) {
	types := packageTypes(ctx.Files)
	seen := make(map[string]syntax.Pos) // base|form|op|param -> first directive

	var outputs []gone.Output
	for _, f := range ctx.Files {
		if f == nil {
			continue
		}
		methods, order := attach(f, sink)
		var b strings.Builder
		for _, fd := range order {
			for _, d := range methods[fd] {
				renderHelper(&b, fd, d, types, seen, sink)
			}
		}
		if b.Len() == 0 {
			continue
		}
		pkg := "p"
		if f.PkgName != nil {
			pkg = f.PkgName.Value
		}
		decls, err := gone.ParseGenerated("package " + pkg + "\n\n" + b.String())
		if err != nil {
			return nil, fmt.Errorf("operator: generated code: %w", err)
		}
		outputs = append(outputs, gone.Output{File: f, Decls: decls})
	}
	return outputs, nil
}

// attach parses the //gone: directives of f and attaches each to the
// declaration that follows it, like //go: directives. It reports misplaced
// and malformed directives.
func attach(f *syntax.File, sink gone.Sink) (map[*syntax.FuncDecl][]directive, []*syntax.FuncDecl) {
	methods := make(map[*syntax.FuncDecl][]directive)
	var order []*syntax.FuncDecl

	for _, c := range f.Comments {
		if !syntax.IsGoneDirective(c.Text) {
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(c.Text, syntax.GoneDirectivePrefix))
		if len(fields) == 0 || fields[0] != directiveName {
			name := ""
			if len(fields) > 0 {
				name = fields[0]
			}
			sink.Errorf(c.Pos, "unknown directive //gone:%s", name)
			continue
		}
		if !c.Blank {
			sink.Errorf(c.Pos, "misplaced //gone:operator: the directive must be on a line by itself")
			continue
		}
		if len(fields) < 2 {
			sink.Errorf(c.Pos, "usage: //gone:operator <op> [right]")
			continue
		}
		d := directive{pos: c.Pos, op: fields[1]}
		switch len(fields) {
		case 2:
		case 3:
			if fields[2] != "right" {
				sink.Errorf(c.Pos, "//gone:operator: unexpected %q (usage: //gone:operator <op> [right])", fields[2])
				continue
			}
			d.right = true
		default:
			sink.Errorf(c.Pos, "usage: //gone:operator <op> [right]")
			continue
		}

		// The parser attaches the directive like a //go: pragma (DF9): a
		// directive inside a struct body, a literal or a function body
		// belongs to nothing, not to the next method. go/types uses the
		// same rule (goneDirectiveTargets).
		fd := c.Func
		if fd == nil || fd.Recv == nil {
			sink.Errorf(c.Pos, "misplaced //gone:operator: the directive must precede a method declaration")
			continue
		}
		if _, ok := methods[fd]; !ok {
			order = append(order, fd)
		}
		methods[fd] = append(methods[fd], d)
	}
	return methods, order
}

// renderHelper checks method fd for directive d and writes its helper.
func renderHelper(b *strings.Builder, fd *syntax.FuncDecl, d directive, types map[string]*syntax.TypeDecl, seen map[string]syntax.Pos, sink gone.Sink) {
	method := fd.Name.Value

	if forbiddenOps[d.op] {
		sink.Errorf(d.pos, "//gone:operator: operator %s cannot be overloaded", d.op)
		return
	}

	base, recv, ok := receiver(fd.Recv.Type, d.pos, sink)
	if !ok {
		return
	}

	params := fd.Type.ParamList
	results := fd.Type.ResultList
	var info opInfo
	switch len(params) {
	case 0:
		if d.right {
			sink.Errorf(d.pos, "//gone:operator: right is only valid for binary operators; %s has no parameters", method)
			return
		}
		info, ok = unaryOps[d.op]
		if !ok {
			if _, bin := binaryOps[d.op]; bin {
				sink.Errorf(d.pos, "//gone:operator: %s is not a unary operator; a binary operator method needs one parameter", d.op)
			} else {
				sink.Errorf(d.pos, "//gone:operator: unknown operator %q", d.op)
			}
			return
		}
	case 1:
		info, ok = binaryOps[d.op]
		if !ok {
			if _, un := unaryOps[d.op]; un {
				sink.Errorf(d.pos, "//gone:operator: %s is not a binary operator; a unary operator method has no parameters", d.op)
			} else {
				sink.Errorf(d.pos, "//gone:operator: unknown operator %q", d.op)
			}
			return
		}
		if _, dots := params[0].Type.(*syntax.DotsType); dots {
			sink.Errorf(d.pos, "//gone:operator: method %s must not be variadic", method)
			return
		}
	default:
		sink.Errorf(d.pos, "//gone:operator: method %s must have one parameter (binary operator) or none (unary operator)", method)
		return
	}
	if len(results) != 1 {
		sink.Errorf(d.pos, "//gone:operator: method %s must have exactly one result", method)
		return
	}
	result := syntax.String(results[0].Type)
	if info.compare && result != "bool" {
		sink.Errorf(d.pos, "//gone:operator: comparison method %s must return bool", method)
		return
	}

	// DF8: operators are for value types like vectors and matrices. A type
	// with a basic underlying type gets no overloads at all: where the
	// built-in operator applies it would hide it, and where it does not
	// (type Path string with /) the checker would not use the method.
	if name, k, ok := underlyingBasic(types, base); ok {
		if k&info.builtin != 0 {
			sink.Errorf(d.pos, "//gone:operator: operator %s is already defined for %s (underlying type %s)", d.op, base, name)
		} else {
			sink.Errorf(d.pos, "//gone:operator: %s has underlying type %s; operators can be declared only on struct and array types", base, name)
		}
		return
	}

	form := "l"
	param := ""
	switch {
	case len(params) == 0:
		form = "u"
	case d.right:
		form = "r"
		param = syntax.String(params[0].Type)
	default:
		param = syntax.String(params[0].Type)
	}

	key := base + "|" + form + "|" + d.op + "|" + param
	if first, dup := seen[key]; dup {
		sink.Errorf(d.pos, "//gone:operator: duplicate operator %s for %s with operand %s (first declared at %s)", d.op, base, param, first)
		return
	}
	seen[key] = d.pos

	name := HelperPrefix + info.mnemonic + "_" + form + "_" + method
	// The helper is placed on the directive line, not the method line: a
	// breakpoint on the method line must resolve to the method only (DF14).
	// Errors in the helper still point next to the method.
	line(b, d.pos)
	switch form {
	case "u":
		fmt.Fprintf(b, "func (*%s) %s(gone_x %s) %s { return gone_x.%s() }\n", recv, name, recv, result, method)
	case "l":
		fmt.Fprintf(b, "func (*%s) %s(gone_x %s, gone_y %s) %s { return gone_x.%s(gone_y) }\n", recv, name, recv, param, result, method)
	case "r":
		fmt.Fprintf(b, "func (*%s) %s(gone_x %s, gone_y %s) %s { return gone_y.%s(gone_x) }\n", recv, name, param, recv, result, method)
	}
}

// receiver returns the base type name and the receiver type text of a value
// receiver T or T[P, ...].
func receiver(e syntax.Expr, pos syntax.Pos, sink gone.Sink) (base, recv string, ok bool) {
	switch t := syntax.Unparen(e).(type) {
	case *syntax.Name:
		return t.Value, t.Value, true
	case *syntax.IndexExpr:
		n, ok := t.X.(*syntax.Name)
		if !ok {
			break
		}
		for _, p := range syntax.UnpackListExpr(t.Index) {
			pn, ok := p.(*syntax.Name)
			if !ok || pn.Value == "_" {
				sink.Errorf(pos, "//gone:operator: receiver type parameters of %s must be named", n.Value)
				return "", "", false
			}
		}
		return n.Value, syntax.String(t), true
	case *syntax.Operation:
		if t.Op == syntax.Mul && t.Y == nil {
			sink.Errorf(pos, "//gone:operator: the method must have a value receiver, not %s", syntax.String(e))
			return "", "", false
		}
	}
	sink.Errorf(pos, "//gone:operator: unsupported receiver %s", syntax.String(e))
	return "", "", false
}

// packageTypes maps package-level type names to their declarations.
func packageTypes(files []*syntax.File) map[string]*syntax.TypeDecl {
	m := make(map[string]*syntax.TypeDecl)
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			if td, ok := d.(*syntax.TypeDecl); ok && td.Name != nil {
				m[td.Name.Value] = td
			}
		}
	}
	return m
}

// underlyingBasic follows local type declarations from name and reports the
// predeclared basic type it ends in. Types defined by struct, array, generic
// or imported types are not basic (or not known here); the type checker still
// prefers built-in operators for them.
func underlyingBasic(types map[string]*syntax.TypeDecl, name string) (string, kind, bool) {
	seen := make(map[string]bool)
	for !seen[name] {
		seen[name] = true
		td := types[name]
		if td == nil {
			k, ok := basicKinds[name]
			return name, k, ok
		}
		if td.Gone.IsGone() {
			return "", 0, false
		}
		n, ok := syntax.Unparen(td.Type).(*syntax.Name)
		if !ok {
			return "", 0, false
		}
		name = n.Value
	}
	return "", 0, false
}

// line emits a //line directive so errors in generated helpers point at the
// method declaration.
func line(b *strings.Builder, pos syntax.Pos) {
	if !pos.IsKnown() || pos.Base() == nil {
		return
	}
	name := pos.RelFilename()
	if name == "" {
		return
	}
	fmt.Fprintf(b, "//line %s:%d\n", name, pos.Line())
}
