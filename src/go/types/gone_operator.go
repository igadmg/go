// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file implements GONE operator overloading for go/types
// (gone/doc/10.operators.md), so that gopls and vet built with the GONE
// toolchain understand x op y on types with //gone:operator methods.
//
// The compiler generates a helper method on *T for every directive (see
// cmd/compile/internal/gone/gen/operator); its parameters are the operands
// in source order:
//
//	//gone:operator * right
//	func (v V) ScaleI(t int) V
//
//	func (*V) _gone_op_mul_r_ScaleI(int, V) V
//
// Imported packages compiled by GONE carry these helpers in export data. For
// the package being checked from source, go/types declares the same helpers
// itself from the //gone:operator directives (goneDirectiveTargets,
// goneOperatorHelpers);
// they have no body and become ordinary methods of the type, so they also
// reach export data written from go/types packages (as gopls does).
//
// Unlike types2, go/types does not rewrite anything: it only gives the
// operation its type, or reports why no operator method applies. That part is
// gone_overload.go, generated from types2.

package types

import (
	"go/ast"
	"go/token"
	"strings"
)

var goneBinaryMnemonic = map[token.Token]string{
	token.ADD:     "add",
	token.SUB:     "sub",
	token.MUL:     "mul",
	token.QUO:     "quo",
	token.REM:     "rem",
	token.AND:     "and",
	token.OR:      "or",
	token.XOR:     "xor",
	token.AND_NOT: "andnot",
	token.LSS:     "lss",
	token.LEQ:     "leq",
	token.GTR:     "gtr",
	token.GEQ:     "geq",
}

var goneUnaryMnemonic = map[token.Token]string{
	token.SUB: "neg",
	token.ADD: "pos",
	token.XOR: "cpl",
}

var goneDirectiveBinary = map[string]string{
	"+": "add", "-": "sub", "*": "mul", "/": "quo", "%": "rem",
	"&": "and", "|": "or", "^": "xor", "&^": "andnot",
	"<": "lss", "<=": "leq", ">": "gtr", ">=": "geq",
}

var goneDirectiveUnary = map[string]string{
	"-": "neg", "+": "pos", "^": "cpl",
}

// goneHelper is an operator helper declared from a //gone:operator
// directive; recv is the receiver base type name.
type goneHelper struct {
	obj  *Func
	recv *ast.Ident
}

// goneDirectiveTargets returns the //gone: directives of file by the
// function declaration they belong to. The rule is the compiler's, which
// attaches them like //go: pragmas (syntax.SourceComment.Func): a directive
// belongs to the next top-level declaration if that is a function, with only
// comments and blank lines between; a directive inside a declaration (a
// struct body, a literal, a function body, a declaration group), before the
// package clause or after code on its line belongs to nothing (DF9). The
// compiler reports those; here they are skipped. File.Comments is empty
// unless the file was parsed with comments, and so is FuncDecl.Doc.
func (check *Checker) goneDirectiveTargets(file *ast.File) map[*ast.FuncDecl][]*ast.Comment {
	// As in the compiler, //gone: directives exist only in .gone files; in a
	// .go file they are ordinary comments.
	if !strings.HasSuffix(check.fset.Position(file.Package).Filename, ".gone") {
		return nil
	}
	var out map[*ast.FuncDecl][]*ast.Comment
	decls := file.Decls
	i := 0
	for _, g := range file.Comments {
		for _, c := range g.List {
			if !strings.HasPrefix(c.Text, "//gone:") || file.Name == nil || c.Pos() < file.Name.End() {
				continue
			}
			for i < len(decls) && decls[i].Pos() < c.Pos() {
				i++
			}
			if i == len(decls) {
				continue
			}
			if i > 0 {
				prev := decls[i-1].End()
				if prev > c.Pos() || check.fset.Position(prev).Line == check.fset.Position(c.Pos()).Line {
					continue
				}
			}
			if fd, ok := decls[i].(*ast.FuncDecl); ok {
				if out == nil {
					out = make(map[*ast.FuncDecl][]*ast.Comment)
				}
				out[fd] = append(out[fd], c)
			}
		}
	}
	return out
}

// goneOperatorHelpers declares the helpers for the //gone:operator
// directives of method decl (goneDirectiveTargets). The compiler reports
// malformed directives; here they are skipped. The caller associates the
// helpers with their receiver base type like source methods.
func (check *Checker) goneOperatorHelpers(decl *ast.FuncDecl, directives []*ast.Comment, fileScope *Scope) []goneHelper {
	if len(directives) == 0 || decl.Recv == nil || len(decl.Recv.List) != 1 || decl.Name == nil {
		return nil
	}
	var out []goneHelper
	seen := make(map[string]bool)
	for _, c := range directives {
		text, ok := strings.CutPrefix(c.Text, "//gone:")
		if !ok {
			continue
		}
		fields := strings.Fields(text)
		if len(fields) < 2 || len(fields) > 3 || fields[0] != "operator" {
			continue
		}
		right := len(fields) == 3
		if right && fields[2] != "right" {
			continue
		}
		fd, base := goneHelperDecl(decl, fields[1], right, c.Pos())
		if fd == nil || seen[fd.Name.Name] {
			continue
		}
		seen[fd.Name.Name] = true

		obj := NewFunc(fd.Name.Pos(), check.pkg, fd.Name.Name, nil) // signature set later
		check.objMap[obj] = &declInfo{file: fileScope, version: check.version, fdecl: fd}
		obj.setOrder(uint32(len(check.objMap)))
		out = append(out, goneHelper{obj, base})
	}
	return out
}

// goneHelperDecl builds the helper declaration for one directive, or returns
// nil if the method or directive does not have a supported shape. All nodes
// are new and positioned at the directive.
func goneHelperDecl(decl *ast.FuncDecl, op string, right bool, pos token.Pos) (*ast.FuncDecl, *ast.Ident) {
	recv := ast.Unparen(decl.Recv.List[0].Type)
	var base *ast.Ident
	switch t := recv.(type) {
	case *ast.Ident:
		base = t
	case *ast.IndexExpr:
		base, _ = t.X.(*ast.Ident)
		if !goneNamedTypeParams([]ast.Expr{t.Index}) {
			return nil, nil
		}
	case *ast.IndexListExpr:
		base, _ = t.X.(*ast.Ident)
		if !goneNamedTypeParams(t.Indices) {
			return nil, nil
		}
	}
	if base == nil {
		return nil, nil // pointer or invalid receiver
	}

	params := goneFlatten(decl.Type.Params)
	results := goneFlatten(decl.Type.Results)
	if len(results) != 1 {
		return nil, nil
	}

	var mnemonic, form string
	switch len(params) {
	case 0:
		if right {
			return nil, nil
		}
		mnemonic, form = goneDirectiveUnary[op], "u"
	case 1:
		if _, dots := params[0].(*ast.Ellipsis); dots {
			return nil, nil
		}
		mnemonic, form = goneDirectiveBinary[op], "l"
		if right {
			form = "r"
		}
	}
	if mnemonic == "" {
		return nil, nil
	}

	cp := func(e ast.Expr) ast.Expr { return goneCopyExpr(e, pos) }
	recvT := cp(recv)
	resT := cp(results[0])
	if recvT == nil || resT == nil {
		return nil, nil
	}
	var operands []ast.Expr
	switch form {
	case "u":
		operands = []ast.Expr{recvT}
	case "l":
		operands = []ast.Expr{recvT, cp(params[0])}
	case "r":
		operands = []ast.Expr{cp(params[0]), cp(recv)}
	}
	plist := &ast.FieldList{Opening: pos, Closing: pos}
	for _, t := range operands {
		if t == nil {
			return nil, nil
		}
		plist.List = append(plist.List, &ast.Field{Type: t})
	}

	fd := &ast.FuncDecl{
		Recv: &ast.FieldList{Opening: pos, Closing: pos, List: []*ast.Field{{Type: &ast.StarExpr{Star: pos, X: cp(recv)}}}},
		Name: &ast.Ident{NamePos: pos, Name: goneOpPrefix + mnemonic + "_" + form + "_" + decl.Name.Name},
		Type: &ast.FuncType{
			Func:    pos,
			Params:  plist,
			Results: &ast.FieldList{List: []*ast.Field{{Type: resT}}},
		},
	}
	return fd, &ast.Ident{NamePos: pos, Name: base.Name}
}

func goneNamedTypeParams(list []ast.Expr) bool {
	for _, e := range list {
		id, ok := e.(*ast.Ident)
		if !ok || id.Name == "_" {
			return false
		}
	}
	return true
}

// goneFlatten returns one type expression per parameter.
func goneFlatten(list *ast.FieldList) []ast.Expr {
	if list == nil {
		return nil
	}
	var out []ast.Expr
	for _, f := range list.List {
		n := len(f.Names)
		if n == 0 {
			n = 1
		}
		for range n {
			out = append(out, f.Type)
		}
	}
	return out
}

// goneCopyExpr deep-copies a type expression with all positions set to pos,
// or returns nil for expressions it does not handle.
func goneCopyExpr(e ast.Expr, pos token.Pos) ast.Expr {
	cp := func(e ast.Expr) ast.Expr { return goneCopyExpr(e, pos) }
	switch e := e.(type) {
	case nil:
		return nil
	case *ast.Ident:
		return &ast.Ident{NamePos: pos, Name: e.Name}
	case *ast.BasicLit:
		return &ast.BasicLit{ValuePos: pos, Kind: e.Kind, Value: e.Value}
	case *ast.SelectorExpr:
		x := cp(e.X)
		if x == nil {
			return nil
		}
		return &ast.SelectorExpr{X: x, Sel: &ast.Ident{NamePos: pos, Name: e.Sel.Name}}
	case *ast.ParenExpr:
		return goneNonNil(cp(e.X), func(x ast.Expr) ast.Expr { return &ast.ParenExpr{Lparen: pos, X: x, Rparen: pos} })
	case *ast.StarExpr:
		return goneNonNil(cp(e.X), func(x ast.Expr) ast.Expr { return &ast.StarExpr{Star: pos, X: x} })
	case *ast.Ellipsis:
		if e.Elt == nil { // [...]T
			return &ast.Ellipsis{Ellipsis: pos}
		}
		return goneNonNil(cp(e.Elt), func(x ast.Expr) ast.Expr { return &ast.Ellipsis{Ellipsis: pos, Elt: x} })
	case *ast.UnaryExpr:
		return goneNonNil(cp(e.X), func(x ast.Expr) ast.Expr { return &ast.UnaryExpr{OpPos: pos, Op: e.Op, X: x} })
	case *ast.BinaryExpr:
		x, y := cp(e.X), cp(e.Y)
		if x == nil || y == nil {
			return nil
		}
		return &ast.BinaryExpr{X: x, OpPos: pos, Op: e.Op, Y: y}
	case *ast.IndexExpr:
		x, i := cp(e.X), cp(e.Index)
		if x == nil || i == nil {
			return nil
		}
		return &ast.IndexExpr{X: x, Lbrack: pos, Index: i, Rbrack: pos}
	case *ast.IndexListExpr:
		x := cp(e.X)
		if x == nil {
			return nil
		}
		out := &ast.IndexListExpr{X: x, Lbrack: pos, Rbrack: pos}
		for _, i := range e.Indices {
			c := cp(i)
			if c == nil {
				return nil
			}
			out.Indices = append(out.Indices, c)
		}
		return out
	// An array length may be any constant expression: len([...]int{1, 2}),
	// unsafe.Sizeof(T{}). The compiler prints and parses the types, so it
	// takes them all.
	case *ast.CallExpr:
		fun := cp(e.Fun)
		args, ok := goneCopyList(e.Args, pos)
		if fun == nil || !ok {
			return nil
		}
		out := &ast.CallExpr{Fun: fun, Lparen: pos, Args: args, Rparen: pos}
		if e.Ellipsis.IsValid() {
			out.Ellipsis = pos
		}
		return out
	case *ast.CompositeLit:
		var typ ast.Expr
		if e.Type != nil {
			if typ = cp(e.Type); typ == nil {
				return nil
			}
		}
		elts, ok := goneCopyList(e.Elts, pos)
		if !ok {
			return nil
		}
		return &ast.CompositeLit{Type: typ, Lbrace: pos, Elts: elts, Rbrace: pos}
	case *ast.KeyValueExpr:
		k, v := cp(e.Key), cp(e.Value)
		if k == nil || v == nil {
			return nil
		}
		return &ast.KeyValueExpr{Key: k, Colon: pos, Value: v}
	case *ast.ArrayType:
		elt := cp(e.Elt)
		if elt == nil {
			return nil
		}
		var n ast.Expr
		if e.Len != nil {
			if n = cp(e.Len); n == nil {
				return nil
			}
		}
		return &ast.ArrayType{Lbrack: pos, Len: n, Elt: elt}
	case *ast.MapType:
		k, v := cp(e.Key), cp(e.Value)
		if k == nil || v == nil {
			return nil
		}
		return &ast.MapType{Map: pos, Key: k, Value: v}
	case *ast.ChanType:
		return goneNonNil(cp(e.Value), func(x ast.Expr) ast.Expr { return &ast.ChanType{Begin: pos, Arrow: pos, Dir: e.Dir, Value: x} })
	case *ast.FuncType:
		params, ok1 := goneCopyFields(e.Params, pos)
		results, ok2 := goneCopyFields(e.Results, pos)
		if !ok1 || !ok2 {
			return nil
		}
		return &ast.FuncType{Func: pos, Params: params, Results: results}
	case *ast.StructType:
		fields, ok := goneCopyFields(e.Fields, pos)
		if !ok {
			return nil
		}
		return &ast.StructType{Struct: pos, Fields: fields}
	case *ast.InterfaceType:
		methods, ok := goneCopyFields(e.Methods, pos)
		if !ok {
			return nil
		}
		return &ast.InterfaceType{Interface: pos, Methods: methods}
	}
	return nil
}

// goneCopyList copies the expressions of list; false if goneCopyExpr does
// not handle one.
func goneCopyList(list []ast.Expr, pos token.Pos) ([]ast.Expr, bool) {
	var out []ast.Expr
	for _, e := range list {
		c := goneCopyExpr(e, pos)
		if c == nil {
			return nil, false
		}
		out = append(out, c)
	}
	return out, true
}

func goneNonNil(x ast.Expr, f func(ast.Expr) ast.Expr) ast.Expr {
	if x == nil {
		return nil
	}
	return f(x)
}

func goneCopyFields(list *ast.FieldList, pos token.Pos) (*ast.FieldList, bool) {
	if list == nil {
		return nil, true
	}
	out := &ast.FieldList{Opening: pos, Closing: pos}
	for _, f := range list.List {
		nf := &ast.Field{}
		for _, n := range f.Names {
			nf.Names = append(nf.Names, &ast.Ident{NamePos: pos, Name: n.Name})
		}
		if nf.Type = goneCopyExpr(f.Type, pos); nf.Type == nil {
			return nil, false
		}
		if f.Tag != nil {
			nf.Tag = &ast.BasicLit{ValuePos: pos, Kind: f.Tag.Kind, Value: f.Tag.Value}
		}
		out.List = append(out.List, nf)
	}
	return out, true
}

// goneRecordOp records that the operation e resolved to an operator method.
func (check *Checker) goneRecordOp(e ast.Expr, _ *Func, _ ...ast.Expr) {
	if check.goneOps == nil {
		check.goneOps = make(map[ast.Expr]bool)
	}
	check.goneOps[e] = true
}

// goneRecordAssign does nothing: nobody asks go/types about x op= y.
func (check *Checker) goneRecordAssign(ast.Expr, *Func, ast.Expr) {}

// goneOverloaded reports whether the already checked operation e resolved to
// an operator method. It reads the checker's own record, not Info.Types, so
// the answer does not depend on what the client asked to record and matches
// types2 (DF1).
func (check *Checker) goneOverloaded(e ast.Expr) bool { return check.goneOps[e] }

func goneIsReceive(e ast.Expr) bool {
	u, ok := e.(*ast.UnaryExpr)
	return ok && u.Op == token.ARROW
}

// goneUninstantiated returns e without parentheses and type arguments (or an
// index, which this syntax does not tell from them).
func goneUninstantiated(e ast.Expr) ast.Expr {
	e = ast.Unparen(e)
	switch ix := e.(type) {
	case *ast.IndexExpr:
		e = ast.Unparen(ix.X)
	case *ast.IndexListExpr:
		e = ast.Unparen(ix.X)
	}
	return e
}

// goneIsTypeExpr reports whether e denotes a type, judged by syntax and scope
// alone, so that it does not depend on recorded type information.
func (check *Checker) goneIsTypeExpr(e ast.Expr) bool {
	e = ast.Unparen(e)
	switch e := e.(type) {
	case *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.FuncType,
		*ast.StructType, *ast.InterfaceType:
		return true
	case *ast.StarExpr: // *T is a pointer type only if T is a type
		return check.goneIsTypeExpr(e.X)
	}
	_, ok := check.goneObjectOf(e).(*TypeName)
	return ok
}
