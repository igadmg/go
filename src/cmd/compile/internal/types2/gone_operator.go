// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file implements GONE operator overloading (gone/doc/10.operators.md):
// the part of gone_overload.go that depends on this syntax tree, and the
// calls that replace the operations.
//
// A method marked with //gone:operator gets a generated helper method on the
// pointer to its receiver type (see cmd/compile/internal/gone/gen/operator):
//
//	//gone:operator *
//	//gone:operator * right
//	func (v V) ScaleI(t int) V
//
//	func (*V) _gone_op_mul_l_ScaleI(gone_x V, gone_y int) V { return gone_x.ScaleI(gone_y) }
//	func (*V) _gone_op_mul_r_ScaleI(gone_x int, gone_y V) V { return gone_y.ScaleI(gone_x) }
//
// The helper parameters are the operands in source order, so for every form
// x op y is rewritten to the method expression call (*V).helper(nil, x, y)
// and the operands are evaluated left to right. Helpers are ordinary methods,
// so they reach importing packages through export data, which keeps all
// methods of a type.
//
// The checker records the rewritten call (with type information for its
// synthetic nodes); the unified IR writer writes it instead of the operation.

package types2

import (
	"cmd/compile/internal/syntax"
	"sync"
	"sync/atomic"
)

var goneBinaryMnemonic = map[syntax.Operator]string{
	syntax.Add:    "add",
	syntax.Sub:    "sub",
	syntax.Mul:    "mul",
	syntax.Div:    "quo",
	syntax.Rem:    "rem",
	syntax.And:    "and",
	syntax.Or:     "or",
	syntax.Xor:    "xor",
	syntax.AndNot: "andnot",
	syntax.Lss:    "lss",
	syntax.Leq:    "leq",
	syntax.Gtr:    "gtr",
	syntax.Geq:    "geq",
}

var goneUnaryMnemonic = map[syntax.Operator]string{
	syntax.Sub: "neg",
	syntax.Add: "pos",
	syntax.Xor: "cpl",
}

// goneOps holds the rewritten calls for the unified IR writer. Syntax nodes
// are unique, so one process-wide table is enough; the writer runs after the
// check of the package.
var goneOps struct {
	used    atomic.Bool
	mu      sync.Mutex
	exprs   map[syntax.Expr]*syntax.CallExpr // operation -> call
	assigns map[syntax.Expr]*syntax.CallExpr // lhs of x op= y -> call
}

func goneRecordCall(m *map[syntax.Expr]*syntax.CallExpr, key syntax.Expr, call *syntax.CallExpr) {
	goneOps.mu.Lock()
	if *m == nil {
		*m = make(map[syntax.Expr]*syntax.CallExpr)
	}
	(*m)[key] = call
	goneOps.mu.Unlock()
	goneOps.used.Store(true)
}

func goneLookupOp(m map[syntax.Expr]*syntax.CallExpr, key syntax.Expr) *syntax.CallExpr {
	if !goneOps.used.Load() {
		return nil
	}
	goneOps.mu.Lock()
	defer goneOps.mu.Unlock()
	return m[key]
}

// GoneOperatorCall returns the method call that replaces the overloaded
// operation e, or nil if e is not an overloaded operation.
func GoneOperatorCall(e syntax.Expr) *syntax.CallExpr {
	return goneLookupOp(goneOps.exprs, e)
}

// GoneOperatorAssign returns the method call whose result is assigned to lhs
// for the overloaded assignment operation lhs op= rhs, or nil.
func GoneOperatorAssign(lhs syntax.Expr) *syntax.CallExpr {
	return goneLookupOp(goneOps.assigns, lhs)
}

// goneOverloaded reports whether the already checked operation e resolved to
// an operator method. It reads the checker's own record of rewritten
// operations, not Info.Types: the compiler does not fill Info.Types
// (StoreTypesInSyntax), and the answer must not depend on what the client
// asked to record.
func (check *Checker) goneOverloaded(e syntax.Expr) bool {
	return GoneOperatorCall(e) != nil
}

// goneRecordOp records that the operation e on args resolved to helper fn.
func (check *Checker) goneRecordOp(e syntax.Expr, fn *Func, args ...syntax.Expr) {
	goneRecordCall(&goneOps.exprs, e, check.goneCall(e.Pos(), fn, args...))
}

// goneRecordAssign records that lhs op= rhs resolved to helper fn.
func (check *Checker) goneRecordAssign(lhs syntax.Expr, fn *Func, rhs syntax.Expr) {
	goneRecordCall(&goneOps.assigns, lhs, check.goneCall(lhs.Pos(), fn, lhs, rhs))
}

func goneIsReceive(e syntax.Expr) bool {
	op, ok := e.(*syntax.Operation)
	return ok && op.Op == syntax.Recv && op.Y == nil
}

// goneUninstantiated returns e without parentheses and type arguments (or an
// index, which this syntax does not tell from them).
func goneUninstantiated(e syntax.Expr) syntax.Expr {
	e = syntax.Unparen(e)
	if ix, ok := e.(*syntax.IndexExpr); ok {
		e = syntax.Unparen(ix.X)
	}
	return e
}

// goneIsTypeExpr reports whether e denotes a type, judged by syntax and scope
// alone, so that it does not depend on recorded type information.
func (check *Checker) goneIsTypeExpr(e syntax.Expr) bool {
	e = syntax.Unparen(e)
	switch e := e.(type) {
	case *syntax.ArrayType, *syntax.SliceType, *syntax.MapType, *syntax.ChanType,
		*syntax.FuncType, *syntax.StructType, *syntax.InterfaceType:
		return true
	case *syntax.Operation: // *T is a pointer type only if T is a type
		return e.Op == syntax.Mul && e.Y == nil && check.goneIsTypeExpr(e.X)
	}
	_, ok := check.goneObjectOf(e).(*TypeName)
	return ok
}

// goneCall builds (*T).helper(nil, args...) and records type information for
// its synthetic nodes. The arguments are the original operand expressions,
// which are already recorded.
func (check *Checker) goneCall(pos syntax.Pos, fn *Func, args ...syntax.Expr) *syntax.CallExpr {
	sig := fn.Type().(*Signature)
	recv := sig.Recv().Type()

	check.addDeclDep(fn.Origin())

	tname := syntax.NewName(pos, "_")
	check.recordTypeAndValue(tname, typexpr, recv, nil)

	sel := new(syntax.SelectorExpr)
	sel.SetPos(pos)
	sel.X = tname
	sel.Sel = syntax.NewName(pos, fn.name)
	obj, index, indirect := lookupFieldOrMethod(recv, false, fn.pkg, fn.name, false)
	if obj == nil {
		obj, index, indirect = fn, []int{0}, false // not reached: fn is a method of recv
	}
	check.recordSelection(sel, MethodExpr, recv, obj, index, indirect)

	params := append([]*Var{NewParam(pos, fn.pkg, "_", recv)}, sig.Params().vars...)
	check.recordTypeAndValue(sel, value, &Signature{
		recvold: methodExprSentinel,
		params:  NewTuple(params...),
		results: sig.results,
	}, nil)

	nilName := syntax.NewName(pos, "nil")
	check.recordUse(nilName, Universe.Lookup("nil"))
	check.recordTypeAndValue(nilName, nilvalue, recv, nil)

	call := new(syntax.CallExpr)
	call.SetPos(pos)
	call.Fun = sel
	call.ArgList = append([]syntax.Expr{nilName}, args...)
	check.recordTypeAndValue(call, value, sig.Results().At(0).Type(), nil)
	return call
}
