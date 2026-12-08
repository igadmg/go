// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"strings"

	"cmd/compile/internal/syntax"
)

// LocalPrefix is the prefix of every name a generator's function declares
// (receiver, parameters, results, type parameters, locals): "_gone_" +
// generator name + "_", for example "_gone_ecs_c". A local of generated code
// then never shadows a package-level name or an import that the code refers
// to, and a generated name is easy to find in a dump (D70).
func LocalPrefix(generator string) string {
	return "_gone_" + generator + "_"
}

// PrefixLocals renames every name declared inside the function d, if d is
// one, to prefix+name, and every use of it, by the scopes of Go. A name that
// refers to something outside the function (a package-level name, an
// import, a builtin) is left as it is. Field and method names, selectors,
// struct literal keys and labels are not names of locals and are left too.
//
// Generated code declares no local types, so where a type is expected a
// local value is skipped: new(loc) after loc := ... names the package's
// type loc. Generated code names imported packages by CodeAlias markers,
// which are no locals either.
func PrefixLocals(d syntax.Decl, prefix string) {
	fd, ok := d.(*syntax.FuncDecl)
	if !ok {
		if d != nil {
			stripOuter(d)
		}
		return
	}
	r := &localRenamer{prefix: prefix}
	r.push()
	// Type parameters, of the function or of the receiver, are in scope
	// in the whole signature. The receiver, parameters and results are in
	// scope in the body only: their types are resolved first.
	for _, f := range fd.TParamList {
		r.declare(f.Name, true)
	}
	if fd.Recv != nil {
		r.recvTypeParams(fd.Recv.Type)
	}
	for _, f := range fd.TParamList {
		r.typ(f.Type)
	}
	if fd.Recv != nil {
		r.typ(fd.Recv.Type)
	}
	r.signatureTypes(fd.Type)
	if fd.Recv != nil {
		r.declare(fd.Recv.Name, false)
	}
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
// PrefixLocals leaves a marked name to the package and removes the mark
// (R31). Use Outer or OuterExpr to write one.
const OuterPrefix = "_gone_outer_"

// Outer returns name marked as a package-level name (see OuterPrefix).
func Outer(name string) string { return OuterPrefix + name }

// OuterExpr prints the type expression t for generated code with every
// name in it marked as package-level (see OuterPrefix): the generated
// function may declare a local of the same name. Selected names and field
// names are not marked. t is left as it was.
func OuterExpr(t syntax.Expr) string {
	var marked []*syntax.Name
	skip := make(map[*syntax.Name]bool)
	syntax.Inspect(t, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.SelectorExpr:
			skip[n.Sel] = true
		case *syntax.Field:
			if n.Name != nil {
				skip[n.Name] = true
			}
		case *syntax.Name:
			if !skip[n] && n.Value != "_" && !strings.HasPrefix(n.Value, OuterPrefix) {
				marked = append(marked, n)
			}
		}
		return true
	})
	for _, n := range marked {
		n.Value = OuterPrefix + n.Value
	}
	s := syntax.String(t)
	for _, n := range marked {
		n.Value = n.Value[len(OuterPrefix):]
	}
	return s
}

// stripOuter removes the OuterPrefix marks in n.
func stripOuter(n syntax.Node) {
	syntax.Inspect(n, func(n syntax.Node) bool {
		if name, ok := n.(*syntax.Name); ok {
			name.Value = strings.TrimPrefix(name.Value, OuterPrefix)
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

// declare declares n in the innermost scope and renames it.
func (r *localRenamer) declare(n *syntax.Name, isType bool) {
	if n == nil || n.Value == "_" || n.Value == "" {
		return
	}
	r.scopes[len(r.scopes)-1][n.Value] = isType
	n.Value = r.prefix + n.Value
}

// declared reports whether name is declared in the innermost scope.
func (r *localRenamer) declared(name string) bool {
	_, ok := r.scopes[len(r.scopes)-1][name]
	return ok
}

// use renames n if it refers to a local. Where a type is expected
// (typeCtx) a local value is skipped.
func (r *localRenamer) use(n *syntax.Name, typeCtx bool) {
	if n == nil {
		return
	}
	for i := len(r.scopes) - 1; i >= 0; i-- {
		isType, ok := r.scopes[i][n.Value]
		if ok && (isType || !typeCtx) {
			n.Value = r.prefix + n.Value
			return
		}
	}
}

// recvTypeParams declares the type parameters of a receiver T[A, B].
func (r *localRenamer) recvTypeParams(t syntax.Expr) {
	for {
		switch x := t.(type) {
		case *syntax.ParenExpr:
			t = x.X
			continue
		case *syntax.Operation:
			if x.Y == nil {
				t = x.X
				continue
			}
		case *syntax.IndexExpr:
			for _, a := range exprList(x.Index) {
				if n, ok := a.(*syntax.Name); ok {
					r.declare(n, true)
				}
			}
		}
		return
	}
}

// signature resolves the types of a function's parameters and results,
// then declares their names: the types are outside the function's scope.
func (r *localRenamer) signature(ft *syntax.FuncType) {
	r.signatureTypes(ft)
	r.declareSignature(ft)
}

func (r *localRenamer) signatureTypes(ft *syntax.FuncType) {
	if ft == nil {
		return
	}
	r.fieldTypes(ft.ParamList)
	r.fieldTypes(ft.ResultList)
}

func (r *localRenamer) declareSignature(ft *syntax.FuncType) {
	if ft == nil {
		return
	}
	for _, f := range ft.ParamList {
		r.declare(f.Name, false)
	}
	for _, f := range ft.ResultList {
		r.declare(f.Name, false)
	}
}

// fieldTypes resolves the types of fields; fields of one list share the
// type, which is resolved once.
func (r *localRenamer) fieldTypes(fields []*syntax.Field) {
	var last syntax.Expr
	for _, f := range fields {
		if f == nil || f.Type == last {
			continue
		}
		last = f.Type
		r.typ(f.Type)
	}
}

func (r *localRenamer) stmts(list []syntax.Stmt) {
	for _, s := range list {
		r.stmt(s)
	}
}

func (r *localRenamer) block(b *syntax.BlockStmt) {
	if b == nil {
		return
	}
	r.push()
	r.stmts(b.List)
	r.pop()
}

func (r *localRenamer) stmt(s syntax.Stmt) {
	switch s := s.(type) {
	case nil:
	case *syntax.BlockStmt:
		r.block(s)
	case *syntax.ExprStmt:
		r.expr(s.X)
	case *syntax.SendStmt:
		r.expr(s.Chan)
		r.expr(s.Value)
	case *syntax.DeclStmt:
		for _, d := range s.DeclList {
			r.localDecl(d)
		}
	case *syntax.AssignStmt:
		r.expr(s.Rhs)
		if s.Op == syntax.Def {
			// := declares the names new in this scope; the others are
			// assigned.
			for _, l := range exprList(s.Lhs) {
				n, ok := l.(*syntax.Name)
				if !ok {
					r.expr(l)
					continue
				}
				if r.declared(n.Value) {
					r.use(n, false)
				} else {
					r.declare(n, false)
				}
			}
			return
		}
		r.expr(s.Lhs)
	case *syntax.LabeledStmt:
		r.stmt(s.Stmt)
	case *syntax.BranchStmt:
	case *syntax.CallStmt:
		r.expr(s.Call)
	case *syntax.ReturnStmt:
		r.expr(s.Results)
	case *syntax.IfStmt:
		r.push()
		r.stmt(s.Init)
		r.expr(s.Cond)
		r.block(s.Then)
		r.stmt(s.Else)
		r.pop()
	case *syntax.ForStmt:
		r.push()
		if rc, ok := s.Init.(*syntax.RangeClause); ok {
			r.expr(rc.X)
			for _, l := range exprList(rc.Lhs) {
				if n, ok := l.(*syntax.Name); ok && rc.Def {
					r.declare(n, false)
				} else {
					r.expr(l)
				}
			}
		} else {
			r.stmt(s.Init)
		}
		r.expr(s.Cond)
		r.stmt(s.Post)
		r.block(s.Body)
		r.pop()
	case *syntax.SwitchStmt:
		r.push()
		r.stmt(s.Init)
		guardStmt, isTypeSwitch := s.Tag.(*syntax.TypeSwitchGuard)
		var guard *syntax.Name
		if isTypeSwitch {
			r.expr(guardStmt.X)
			guard = guardStmt.Lhs
		} else {
			r.expr(s.Tag)
		}
		renamed := guard != nil && guard.Value != "_"
		for _, c := range s.Body {
			if isTypeSwitch {
				for _, t := range exprList(c.Cases) {
					r.typ(t)
				}
			} else {
				r.expr(c.Cases)
			}
			r.push()
			if renamed {
				// The guard is declared in every clause; its one Name
				// is renamed once.
				r.scopes[len(r.scopes)-1][guard.Value] = false
			}
			r.stmts(c.Body)
			r.pop()
		}
		if renamed {
			guard.Value = r.prefix + guard.Value
		}
		r.pop()
	case *syntax.SelectStmt:
		for _, c := range s.Body {
			r.push()
			r.stmt(c.Comm)
			r.stmts(c.Body)
			r.pop()
		}
	case *syntax.RangeClause:
		r.expr(s.X)
		r.expr(s.Lhs)
	}
}

// localDecl declares a var, const or type declared in a function.
func (r *localRenamer) localDecl(d syntax.Decl) {
	switch d := d.(type) {
	case *syntax.VarDecl:
		r.typ(d.Type)
		r.expr(d.Values)
		for _, n := range d.NameList {
			r.declare(n, false)
		}
	case *syntax.ConstDecl:
		r.typ(d.Type)
		r.expr(d.Values)
		for _, n := range d.NameList {
			r.declare(n, false)
		}
	case *syntax.TypeDecl:
		r.declare(d.Name, true) // in scope in its own type
		r.push()
		for _, f := range d.TParamList {
			r.declare(f.Name, true)
		}
		for _, f := range d.TParamList {
			r.typ(f.Type)
		}
		r.typ(d.Type)
		r.pop()
	}
}

func exprList(x syntax.Expr) []syntax.Expr {
	if x == nil {
		return nil
	}
	if l, ok := x.(*syntax.ListExpr); ok {
		return l.ElemList
	}
	return []syntax.Expr{x}
}

func (r *localRenamer) expr(x syntax.Expr) {
	switch x := x.(type) {
	case nil:
	case *syntax.Name:
		r.use(x, false)
	case *syntax.BasicLit, *syntax.BadExpr:
	case *syntax.CompositeLit:
		r.compositeLit(x, x.Type)
	case *syntax.KeyValueExpr:
		r.expr(x.Key)
		r.expr(x.Value)
	case *syntax.FuncLit:
		r.push()
		r.signature(x.Type)
		if x.Body != nil {
			r.stmts(x.Body.List)
		}
		r.pop()
	case *syntax.ParenExpr:
		r.expr(x.X)
	case *syntax.SelectorExpr:
		r.expr(x.X)
	case *syntax.IndexExpr:
		r.expr(x.X)
		r.expr(x.Index)
	case *syntax.SliceExpr:
		r.expr(x.X)
		for _, i := range x.Index {
			r.expr(i)
		}
	case *syntax.AssertExpr:
		r.expr(x.X)
		r.typ(x.Type)
	case *syntax.TypeSwitchGuard:
		r.expr(x.X)
	case *syntax.Operation:
		r.expr(x.X)
		r.expr(x.Y)
	case *syntax.CallExpr:
		args := x.ArgList
		switch fun := x.Fun.(type) {
		case *syntax.Name:
			// new(T) and make(T, ...) take a type first.
			r.use(fun, false)
			if (fun.Value == "new" || fun.Value == "make") && len(args) > 0 {
				r.typ(args[0])
				args = args[1:]
			}
		case *syntax.ParenExpr:
			// A conversion to (*T).
			if op, ok := fun.X.(*syntax.Operation); ok && op.Op == syntax.Mul && op.Y == nil {
				r.typ(fun)
			} else {
				r.expr(fun)
			}
		default:
			r.expr(fun)
		}
		for _, a := range args {
			r.expr(a)
		}
	case *syntax.ListExpr:
		for _, e := range x.ElemList {
			r.expr(e)
		}
	case *syntax.ArrayType, *syntax.SliceType, *syntax.DotsType, *syntax.StructType,
		*syntax.InterfaceType, *syntax.FuncType, *syntax.MapType, *syntax.ChanType:
		r.typ(x)
	}
}

// compositeLit resolves the literal x of type t: its own type, or, when x
// elides it ({...} inside an outer literal), the element type of the outer
// literal (R32). A key of a map literal is an expression; a key of any
// other literal is a field name. Without types a named literal type is
// taken to be a struct.
func (r *localRenamer) compositeLit(x *syntax.CompositeLit, t syntax.Expr) {
	r.typ(x.Type)
	var keyType, elemType syntax.Expr
	isMap := false
	switch lt := unparenExpr(t).(type) {
	case *syntax.MapType:
		isMap, keyType, elemType = true, lt.Key, lt.Value
	case *syntax.ArrayType:
		elemType = lt.Elem
	case *syntax.SliceType:
		elemType = lt.Elem
	}
	for _, e := range x.ElemList {
		kv, ok := e.(*syntax.KeyValueExpr)
		if !ok {
			r.elem(e, elemType)
			continue
		}
		if _, field := kv.Key.(*syntax.Name); !field || isMap {
			r.elem(kv.Key, keyType)
		}
		r.elem(kv.Value, elemType)
	}
}

// elem resolves e, an element or key of a literal whose element type is
// t: an elided literal gets t, through a pointer for &T elided as {...}.
func (r *localRenamer) elem(e, t syntax.Expr) {
	lit, ok := e.(*syntax.CompositeLit)
	if !ok || lit.Type != nil || t == nil {
		r.expr(e)
		return
	}
	if op, ok := unparenExpr(t).(*syntax.Operation); ok && op.Op == syntax.Mul && op.Y == nil {
		t = op.X
	}
	r.compositeLit(lit, t)
}

// typ resolves x where a type is expected.
func (r *localRenamer) typ(x syntax.Expr) {
	switch x := x.(type) {
	case nil:
	case *syntax.Name:
		r.use(x, true)
	case *syntax.SelectorExpr:
		// pkg.T: a local value has no types.
		r.typ(x.X)
	case *syntax.ParenExpr:
		r.typ(x.X)
	case *syntax.Operation:
		if x.Op == syntax.Mul && x.Y == nil {
			r.typ(x.X)
			return
		}
		r.expr(x)
	case *syntax.IndexExpr:
		r.typ(x.X)
		for _, a := range exprList(x.Index) {
			r.typ(a)
		}
	case *syntax.ArrayType:
		r.expr(x.Len)
		r.typ(x.Elem)
	case *syntax.SliceType:
		r.typ(x.Elem)
	case *syntax.DotsType:
		r.typ(x.Elem)
	case *syntax.StructType:
		r.fieldTypes(x.FieldList)
	case *syntax.InterfaceType:
		r.fieldTypes(x.MethodList)
	case *syntax.FuncType:
		// A function type: its parameter names declare nothing here.
		r.fieldTypes(x.ParamList)
		r.fieldTypes(x.ResultList)
	case *syntax.MapType:
		r.typ(x.Key)
		r.typ(x.Value)
	case *syntax.ChanType:
		r.typ(x.Elem)
	default:
		r.expr(x)
	}
}

func unparenExpr(x syntax.Expr) syntax.Expr {
	for {
		p, ok := x.(*syntax.ParenExpr)
		if !ok {
			return x
		}
		x = p.X
	}
}
