// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sdk

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"strings"
)

// LocalPrefix is the prefix of every name a generator's function declares:
// "_gone_" + generator name + "_", as the compiler's generators do (D70).
func LocalPrefix(generator string) string {
	return "_gone_" + generator + "_"
}

// PrefixFileLocals renames, in every function of the Go source src, the
// names the function declares to prefix+name, and their uses. Names of the
// package, imports, fields, selectors, struct literal keys and labels are
// left. Main applies it to every generated file, so a local of generated
// code never shadows a name of the package it refers to.
func PrefixFileLocals(src, prefix string) (string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "gen.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return "", err
	}
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			PrefixLocals(fd, prefix)
		} else {
			stripOuter(d)
		}
	}
	var b bytes.Buffer
	if err := format.Node(&b, fset, f); err != nil {
		return "", err
	}
	return b.String(), nil
}

// PrefixLocals renames the names fd declares and their uses (see
// PrefixFileLocals).
//
// Generated code declares no local types, so where a type is expected a
// local value is skipped: new(loc) after loc := ... names the package's
// type loc.
func PrefixLocals(fd *ast.FuncDecl, prefix string) {
	r := &localRenamer{prefix: prefix}
	r.push()
	if fd.Type.TypeParams != nil {
		r.declareFields(fd.Type.TypeParams, true)
	}
	if fd.Recv != nil {
		for _, f := range fd.Recv.List {
			r.recvTypeParams(f.Type)
		}
	}
	// The receiver, parameters and results are in scope in the body only:
	// their types are resolved first.
	r.fieldTypes(fd.Type.TypeParams)
	r.fieldTypes(fd.Recv)
	r.signatureTypes(fd.Type)
	r.declareFields(fd.Recv, false)
	r.declareSignature(fd.Type)
	if fd.Body != nil {
		r.stmts(fd.Body.List)
	}
	r.pop()
	stripOuter(fd)
}

// OuterPrefix marks a name of generated code that refers to a
// package-level name or an import, never to a local: x in the conversion
// x(v) where the package declares type x and the function has a local x.
// PrefixLocals leaves a marked name to the package and removes the mark,
// as the compiler's copy does (R31).
const OuterPrefix = "_gone_outer_"

// Outer returns name marked as a package-level name (see OuterPrefix).
func Outer(name string) string { return OuterPrefix + name }

// stripOuter removes the OuterPrefix marks in n.
func stripOuter(n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			id.Name = strings.TrimPrefix(id.Name, OuterPrefix)
		}
		return true
	})
}

type localRenamer struct {
	prefix string
	// scopes map a local name to whether it is a type (a type parameter
	// or a local type) rather than a value.
	scopes []map[string]bool
}

func (r *localRenamer) push() { r.scopes = append(r.scopes, make(map[string]bool)) }
func (r *localRenamer) pop()  { r.scopes = r.scopes[:len(r.scopes)-1] }

func (r *localRenamer) declare(n *ast.Ident, isType bool) {
	if n == nil || n.Name == "_" || n.Name == "" {
		return
	}
	r.scopes[len(r.scopes)-1][n.Name] = isType
	n.Name = r.prefix + n.Name
}

// use renames n if it refers to a local; where a type is expected
// (typeCtx) a local value is skipped.
func (r *localRenamer) use(n *ast.Ident, typeCtx bool) {
	if n == nil {
		return
	}
	for i := len(r.scopes) - 1; i >= 0; i-- {
		isType, ok := r.scopes[i][n.Name]
		if ok && (isType || !typeCtx) {
			n.Name = r.prefix + n.Name
			return
		}
	}
}

func (r *localRenamer) recvTypeParams(t ast.Expr) {
	for {
		switch x := t.(type) {
		case *ast.ParenExpr:
			t = x.X
			continue
		case *ast.StarExpr:
			t = x.X
			continue
		case *ast.IndexExpr:
			if n, ok := x.Index.(*ast.Ident); ok {
				r.declare(n, true)
			}
		case *ast.IndexListExpr:
			for _, a := range x.Indices {
				if n, ok := a.(*ast.Ident); ok {
					r.declare(n, true)
				}
			}
		}
		return
	}
}

// signature resolves the types of a function's parameters and results,
// then declares their names.
func (r *localRenamer) signature(ft *ast.FuncType) {
	r.signatureTypes(ft)
	r.declareSignature(ft)
}

func (r *localRenamer) signatureTypes(ft *ast.FuncType) {
	if ft == nil {
		return
	}
	r.fieldTypes(ft.Params)
	r.fieldTypes(ft.Results)
}

func (r *localRenamer) declareSignature(ft *ast.FuncType) {
	if ft == nil {
		return
	}
	r.declareFields(ft.Params, false)
	r.declareFields(ft.Results, false)
}

func (r *localRenamer) fieldTypes(fl *ast.FieldList) {
	if fl == nil {
		return
	}
	for _, f := range fl.List {
		r.typ(f.Type)
	}
}

func (r *localRenamer) declareFields(fl *ast.FieldList, isType bool) {
	if fl == nil {
		return
	}
	for _, f := range fl.List {
		for _, n := range f.Names {
			r.declare(n, isType)
		}
	}
}

func (r *localRenamer) stmts(list []ast.Stmt) {
	for _, s := range list {
		r.stmt(s)
	}
}

func (r *localRenamer) block(b *ast.BlockStmt) {
	if b == nil {
		return
	}
	r.push()
	r.stmts(b.List)
	r.pop()
}

// define declares the new names of a := and uses the others.
func (r *localRenamer) define(lhs []ast.Expr) {
	for _, l := range lhs {
		n, ok := l.(*ast.Ident)
		if !ok {
			r.expr(l)
			continue
		}
		if _, ok := r.scopes[len(r.scopes)-1][n.Name]; ok {
			r.use(n, false)
		} else {
			r.declare(n, false)
		}
	}
}

func (r *localRenamer) stmt(s ast.Stmt) {
	switch s := s.(type) {
	case nil:
	case *ast.BlockStmt:
		r.block(s)
	case *ast.ExprStmt:
		r.expr(s.X)
	case *ast.SendStmt:
		r.expr(s.Chan)
		r.expr(s.Value)
	case *ast.IncDecStmt:
		r.expr(s.X)
	case *ast.DeclStmt:
		r.genDecl(s.Decl)
	case *ast.AssignStmt:
		r.exprs(s.Rhs)
		if s.Tok == token.DEFINE {
			r.define(s.Lhs)
			return
		}
		r.exprs(s.Lhs)
	case *ast.LabeledStmt:
		r.stmt(s.Stmt)
	case *ast.BranchStmt:
	case *ast.GoStmt:
		r.expr(s.Call)
	case *ast.DeferStmt:
		r.expr(s.Call)
	case *ast.ReturnStmt:
		r.exprs(s.Results)
	case *ast.IfStmt:
		r.push()
		r.stmt(s.Init)
		r.expr(s.Cond)
		r.block(s.Body)
		r.stmt(s.Else)
		r.pop()
	case *ast.ForStmt:
		r.push()
		r.stmt(s.Init)
		r.expr(s.Cond)
		r.stmt(s.Post)
		r.block(s.Body)
		r.pop()
	case *ast.RangeStmt:
		r.push()
		r.expr(s.X)
		if s.Tok == token.DEFINE {
			for _, l := range []ast.Expr{s.Key, s.Value} {
				if n, ok := l.(*ast.Ident); ok {
					r.declare(n, false)
				}
			}
		} else {
			r.expr(s.Key)
			r.expr(s.Value)
		}
		r.block(s.Body)
		r.pop()
	case *ast.SwitchStmt:
		r.push()
		r.stmt(s.Init)
		r.expr(s.Tag)
		for _, c := range s.Body.List {
			cc := c.(*ast.CaseClause)
			r.exprs(cc.List)
			r.push()
			r.stmts(cc.Body)
			r.pop()
		}
		r.pop()
	case *ast.TypeSwitchStmt:
		r.push()
		r.stmt(s.Init)
		var guard *ast.Ident
		switch a := s.Assign.(type) {
		case *ast.AssignStmt:
			r.exprs(a.Rhs)
			if len(a.Lhs) == 1 {
				guard, _ = a.Lhs[0].(*ast.Ident)
			}
		case *ast.ExprStmt:
			r.expr(a.X)
		}
		renamed := guard != nil && guard.Name != "_"
		for _, c := range s.Body.List {
			cc := c.(*ast.CaseClause)
			for _, t := range cc.List {
				r.typ(t)
			}
			r.push()
			if renamed {
				r.scopes[len(r.scopes)-1][guard.Name] = false
			}
			r.stmts(cc.Body)
			r.pop()
		}
		if renamed {
			guard.Name = r.prefix + guard.Name
		}
		r.pop()
	case *ast.SelectStmt:
		for _, c := range s.Body.List {
			cc := c.(*ast.CommClause)
			r.push()
			r.stmt(cc.Comm)
			r.stmts(cc.Body)
			r.pop()
		}
	}
}

func (r *localRenamer) genDecl(d ast.Decl) {
	gd, ok := d.(*ast.GenDecl)
	if !ok {
		return
	}
	for _, sp := range gd.Specs {
		switch sp := sp.(type) {
		case *ast.ValueSpec:
			r.typ(sp.Type)
			r.exprs(sp.Values)
			for _, n := range sp.Names {
				r.declare(n, false)
			}
		case *ast.TypeSpec:
			r.declare(sp.Name, true) // in scope in its own type
			r.push()
			r.declareFields(sp.TypeParams, true)
			r.fieldTypes(sp.TypeParams)
			r.typ(sp.Type)
			r.pop()
		}
	}
}

func (r *localRenamer) exprs(list []ast.Expr) {
	for _, x := range list {
		r.expr(x)
	}
}

func (r *localRenamer) expr(x ast.Expr) {
	switch x := x.(type) {
	case nil:
	case *ast.Ident:
		r.use(x, false)
	case *ast.BasicLit, *ast.BadExpr:
	case *ast.CompositeLit:
		r.compositeLit(x, x.Type)
	case *ast.KeyValueExpr:
		r.expr(x.Key)
		r.expr(x.Value)
	case *ast.FuncLit:
		r.push()
		r.signature(x.Type)
		if x.Body != nil {
			r.stmts(x.Body.List)
		}
		r.pop()
	case *ast.ParenExpr:
		r.expr(x.X)
	case *ast.SelectorExpr:
		r.expr(x.X)
	case *ast.IndexExpr:
		r.expr(x.X)
		r.expr(x.Index)
	case *ast.IndexListExpr:
		r.expr(x.X)
		r.exprs(x.Indices)
	case *ast.SliceExpr:
		r.expr(x.X)
		r.expr(x.Low)
		r.expr(x.High)
		r.expr(x.Max)
	case *ast.TypeAssertExpr:
		r.expr(x.X)
		r.typ(x.Type)
	case *ast.CallExpr:
		args := x.Args
		switch fun := x.Fun.(type) {
		case *ast.Ident:
			// new(T) and make(T, ...) take a type first.
			r.use(fun, false)
			if (fun.Name == "new" || fun.Name == "make") && len(args) > 0 {
				r.typ(args[0])
				args = args[1:]
			}
		case *ast.ParenExpr:
			// A conversion to (*T).
			if _, ok := fun.X.(*ast.StarExpr); ok {
				r.typ(fun)
			} else {
				r.expr(fun)
			}
		default:
			r.expr(fun)
		}
		r.exprs(args)
	case *ast.StarExpr:
		r.expr(x.X)
	case *ast.UnaryExpr:
		r.expr(x.X)
	case *ast.BinaryExpr:
		r.expr(x.X)
		r.expr(x.Y)
	case *ast.ArrayType, *ast.Ellipsis, *ast.StructType, *ast.InterfaceType,
		*ast.FuncType, *ast.MapType, *ast.ChanType:
		r.typ(x)
	}
}

// compositeLit resolves the literal x of type t: its own type, or, when x
// elides it ({...} inside an outer literal), the element type of the outer
// literal (R32). A key of a map literal is an expression; a key of any
// other literal is a field name. Without types a named literal type is
// taken to be a struct.
func (r *localRenamer) compositeLit(x *ast.CompositeLit, t ast.Expr) {
	r.typ(x.Type)
	var keyType, elemType ast.Expr
	isMap := false
	switch lt := ast.Unparen(t).(type) {
	case *ast.MapType:
		isMap, keyType, elemType = true, lt.Key, lt.Value
	case *ast.ArrayType:
		elemType = lt.Elt
	}
	for _, e := range x.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			r.elem(e, elemType)
			continue
		}
		if _, field := kv.Key.(*ast.Ident); !field || isMap {
			r.elem(kv.Key, keyType)
		}
		r.elem(kv.Value, elemType)
	}
}

// elem resolves e, an element or key of a literal whose element type is
// t: an elided literal gets t, through a pointer for &T elided as {...}.
func (r *localRenamer) elem(e, t ast.Expr) {
	lit, ok := e.(*ast.CompositeLit)
	if !ok || lit.Type != nil || t == nil {
		r.expr(e)
		return
	}
	if star, ok := ast.Unparen(t).(*ast.StarExpr); ok {
		t = star.X
	}
	r.compositeLit(lit, t)
}

// typ resolves x where a type is expected.
func (r *localRenamer) typ(x ast.Expr) {
	switch x := x.(type) {
	case nil:
	case *ast.Ident:
		r.use(x, true)
	case *ast.SelectorExpr:
		// pkg.T: a local value has no types.
		r.typ(x.X)
	case *ast.ParenExpr:
		r.typ(x.X)
	case *ast.StarExpr:
		r.typ(x.X)
	case *ast.IndexExpr:
		r.typ(x.X)
		r.typ(x.Index)
	case *ast.IndexListExpr:
		r.typ(x.X)
		for _, a := range x.Indices {
			r.typ(a)
		}
	case *ast.ArrayType:
		r.expr(x.Len)
		r.typ(x.Elt)
	case *ast.Ellipsis:
		r.typ(x.Elt)
	case *ast.StructType:
		r.fieldTypes(x.Fields)
	case *ast.InterfaceType:
		r.fieldTypes(x.Methods)
	case *ast.FuncType:
		// A function type: its parameter names declare nothing here.
		r.fieldTypes(x.Params)
		r.fieldTypes(x.Results)
	case *ast.MapType:
		r.typ(x.Key)
		r.typ(x.Value)
	case *ast.ChanType:
		r.typ(x.Value)
	default:
		r.expr(x)
	}
}
