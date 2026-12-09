// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import "cmd/compile/internal/syntax"

// The value keywords of .gone files (D83): void is the empty struct type and
// none is its only value. They are keywords only in .gone files; a .go file
// is plain Go, where void and none are ordinary identifiers.
const (
	VoidKeyword = "void"
	NoneKeyword = "none"
)

// IsValueKeyword reports whether s is void or none.
func IsValueKeyword(s string) bool {
	return s == VoidKeyword || s == NoneKeyword
}

// LowerValueKeywords lowers void and none in the .gone files among files:
// void, in a type or an expression, becomes struct{}, and none becomes
// struct{}{}. A void or none in the place of a name being declared (a
// variable, constant, type, function, parameter, field, method, label,
// package or import name, or the left side of := and range :=) is reported:
// like entity, query, world and bits, they cannot name anything.
//
// The parser takes void and none as ordinary names, so the pass needs no
// change to it: in the syntax tree, a name being declared sits in a *Name
// field, and a type or a value in an Expr field. A selector x.none and the
// key of a composite literal are not declarations: the selector is left as
// it is (the name is declared by plain Go), the key is a value.
//
// It runs after generation, so generators and the ECS schema see the source
// text (a field of type void is described as void), and before the trees are
// materialized and type checked, which see only plain Go.
func LowerValueKeywords(files []*syntax.File, sink Sink) {
	for _, f := range files {
		if !IsGoneSource(f) {
			continue
		}
		r := keywordLowerer{sink: sink, lowered: make(map[*syntax.Name]syntax.Expr)}
		r.file(f)
	}
}

type keywordLowerer struct {
	sink Sink

	// lowered maps a keyword name to its replacement. Names declared in one
	// list share their type (identical pointers); so do their replacements.
	lowered map[*syntax.Name]syntax.Expr
}

// declName reports a keyword used as the name of a declaration.
func (r *keywordLowerer) declName(n *syntax.Name) {
	if n != nil && IsValueKeyword(n.Value) {
		r.sink.Errorf(n.Pos(), "%s is a keyword in .gone files and cannot be used as a name", n.Value)
	}
}

func (r *keywordLowerer) declNames(list []*syntax.Name) {
	for _, n := range list {
		r.declName(n)
	}
}

func (r *keywordLowerer) file(f *syntax.File) {
	r.declName(f.PkgName)
	r.decls(f.DeclList)
}

func (r *keywordLowerer) decls(list []syntax.Decl) {
	for _, d := range list {
		switch d := d.(type) {
		case *syntax.ImportDecl:
			r.declName(d.LocalPkgName)
		case *syntax.ConstDecl:
			r.declNames(d.NameList)
			d.Type = r.expr(d.Type)
			d.Values = r.expr(d.Values)
		case *syntax.TypeDecl:
			r.declName(d.Name)
			r.fields(d.TParamList)
			d.Type = r.expr(d.Type)
		case *syntax.VarDecl:
			r.declNames(d.NameList)
			d.Type = r.expr(d.Type)
			d.Values = r.expr(d.Values)
		case *syntax.FuncDecl:
			if d.Recv != nil {
				r.fields([]*syntax.Field{d.Recv})
			}
			r.declName(d.Name)
			r.fields(d.TParamList)
			r.funcType(d.Type)
			r.block(d.Body)
		}
	}
}

func (r *keywordLowerer) fields(list []*syntax.Field) {
	for _, f := range list {
		r.declName(f.Name)
		f.Type = r.expr(f.Type)
	}
}

func (r *keywordLowerer) funcType(t *syntax.FuncType) {
	if t != nil {
		r.fields(t.ParamList)
		r.fields(t.ResultList)
	}
}

func (r *keywordLowerer) exprs(list []syntax.Expr) {
	for i, x := range list {
		list[i] = r.expr(x)
	}
}

// expr lowers the keywords in x, a type or a value, and returns x or its
// replacement.
func (r *keywordLowerer) expr(x syntax.Expr) syntax.Expr {
	switch x := x.(type) {
	case nil:
		return nil
	case *syntax.Name:
		return r.keyword(x)
	case *syntax.CompositeLit:
		x.Type = r.expr(x.Type)
		r.exprs(x.ElemList)
	case *syntax.KeyValueExpr:
		x.Key = r.expr(x.Key)
		x.Value = r.expr(x.Value)
	case *syntax.FuncLit:
		r.funcType(x.Type)
		r.block(x.Body)
	case *syntax.ParenExpr:
		x.X = r.expr(x.X)
	case *syntax.SelectorExpr:
		x.X = r.expr(x.X)
	case *syntax.IndexExpr:
		x.X = r.expr(x.X)
		x.Index = r.expr(x.Index)
	case *syntax.SliceExpr:
		x.X = r.expr(x.X)
		for i := range x.Index {
			x.Index[i] = r.expr(x.Index[i])
		}
	case *syntax.AssertExpr:
		x.X = r.expr(x.X)
		x.Type = r.expr(x.Type)
	case *syntax.TypeSwitchGuard:
		r.declName(x.Lhs)
		x.X = r.expr(x.X)
	case *syntax.Operation:
		x.X = r.expr(x.X)
		x.Y = r.expr(x.Y)
	case *syntax.CallExpr:
		x.Fun = r.expr(x.Fun)
		r.exprs(x.ArgList)
	case *syntax.ListExpr:
		r.exprs(x.ElemList)
	case *syntax.ArrayType:
		x.Len = r.expr(x.Len)
		x.Elem = r.expr(x.Elem)
	case *syntax.SliceType:
		x.Elem = r.expr(x.Elem)
	case *syntax.DotsType:
		x.Elem = r.expr(x.Elem)
	case *syntax.StructType:
		r.fields(x.FieldList)
	case *syntax.InterfaceType:
		r.fields(x.MethodList)
	case *syntax.FuncType:
		r.funcType(x)
	case *syntax.MapType:
		x.Key = r.expr(x.Key)
		x.Value = r.expr(x.Value)
	case *syntax.ChanType:
		x.Elem = r.expr(x.Elem)
	}
	return x
}

// keyword returns the replacement of a void or none name, and n itself for
// any other name.
func (r *keywordLowerer) keyword(n *syntax.Name) syntax.Expr {
	if !IsValueKeyword(n.Value) {
		return n
	}
	if x, ok := r.lowered[n]; ok {
		return x
	}
	var x syntax.Expr = syntax.NewStructType(n.Pos())
	if n.Value == NoneKeyword {
		x = syntax.NewCompositeLit(n.Pos(), x)
	}
	r.lowered[n] = x
	return x
}

// defined reports the keywords among the names a := or range := declares and
// lowers the rest of lhs.
func (r *keywordLowerer) defined(lhs syntax.Expr) syntax.Expr {
	list := []syntax.Expr{lhs}
	if l, ok := lhs.(*syntax.ListExpr); ok {
		list = l.ElemList
	}
	for i, x := range list {
		if n, ok := x.(*syntax.Name); ok {
			r.declName(n)
			continue
		}
		list[i] = r.expr(x)
	}
	if _, ok := lhs.(*syntax.ListExpr); ok {
		return lhs
	}
	return list[0]
}

func (r *keywordLowerer) block(b *syntax.BlockStmt) {
	if b != nil {
		r.stmts(b.List)
	}
}

func (r *keywordLowerer) stmts(list []syntax.Stmt) {
	for _, s := range list {
		r.stmt(s)
	}
}

func (r *keywordLowerer) stmt(s syntax.Stmt) {
	switch s := s.(type) {
	case nil:
	case *syntax.LabeledStmt:
		r.declName(s.Label)
		r.stmt(s.Stmt)
	case *syntax.BlockStmt:
		r.block(s)
	case *syntax.ExprStmt:
		s.X = r.expr(s.X)
	case *syntax.SendStmt:
		s.Chan = r.expr(s.Chan)
		s.Value = r.expr(s.Value)
	case *syntax.DeclStmt:
		r.decls(s.DeclList)
	case *syntax.AssignStmt:
		if s.Op == syntax.Def {
			s.Lhs = r.defined(s.Lhs)
		} else {
			s.Lhs = r.expr(s.Lhs)
		}
		s.Rhs = r.expr(s.Rhs)
	case *syntax.CallStmt:
		s.Call = r.expr(s.Call)
	case *syntax.ReturnStmt:
		s.Results = r.expr(s.Results)
	case *syntax.IfStmt:
		r.stmt(s.Init)
		s.Cond = r.expr(s.Cond)
		r.block(s.Then)
		r.stmt(s.Else)
	case *syntax.ForStmt:
		r.stmt(s.Init)
		s.Cond = r.expr(s.Cond)
		r.stmt(s.Post)
		r.block(s.Body)
	case *syntax.SwitchStmt:
		r.stmt(s.Init)
		s.Tag = r.expr(s.Tag)
		for _, c := range s.Body {
			c.Cases = r.expr(c.Cases)
			r.stmts(c.Body)
		}
	case *syntax.SelectStmt:
		for _, c := range s.Body {
			r.stmt(c.Comm)
			r.stmts(c.Body)
		}
	case *syntax.RangeClause:
		if s.Def {
			s.Lhs = r.defined(s.Lhs)
		} else {
			s.Lhs = r.expr(s.Lhs)
		}
		s.X = r.expr(s.X)
	}
}
