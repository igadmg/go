// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file implements GONE operator overloading (gone/doc/10.operators.md).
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
	"strings"
	"sync"
	"sync/atomic"

	. "internal/types/errors"
)

// goneOpPrefix starts the names of generated operator helpers:
// _gone_op_<mnemonic>_<form>_<method>, form is l, r or u (unary).
// Keep in sync with cmd/compile/internal/gone/gen/operator.
const goneOpPrefix = "_gone_op_"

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

func goneRecordOp(m *map[syntax.Expr]*syntax.CallExpr, key syntax.Expr, call *syntax.CallExpr) {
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

// goneCandidates returns the operator helpers of the given mnemonic and form
// declared on t, or nil. Types with a basic underlying type never get
// overloaded operators: the built-in operator wins.
func (check *Checker) goneCandidates(t Type, mnemonic string, form byte) []*Func {
	named, ok := Unalias(t).(*Named)
	if !ok {
		return nil
	}
	if _, basic := named.Underlying().(*Basic); basic {
		return nil
	}
	prefix := goneOpPrefix + mnemonic + "_" + string(form) + "_"
	var out []*Func
	for i := range named.NumMethods() {
		m := named.Method(i)
		if !strings.HasPrefix(m.name, prefix) {
			continue
		}
		// An unexported operator method works only in its own package,
		// like the method itself.
		target := m.name[len(prefix):]
		if !isExported(target) && m.pkg != check.pkg {
			continue
		}
		if m.pkg == check.pkg {
			check.objDecl(m.Origin())
		}
		out = append(out, m)
	}
	return out
}

// goneTarget returns the user method name and form of a helper for messages.
func goneTarget(f *Func) string {
	rest := strings.TrimPrefix(f.name, goneOpPrefix)
	parts := strings.SplitN(rest, "_", 3)
	if len(parts) != 3 {
		return f.name
	}
	if parts[1] == "r" {
		return parts[2] + " right"
	}
	return parts[2]
}

// goneFits reports whether operand x can be passed as a parameter of type T,
// and whether it is an exact match (identical type, or the default type of an
// untyped constant).
func (check *Checker) goneFits(x *operand, T Type) (ok, exact bool) {
	if isUntyped(x.typ()) {
		if _, _, code := check.implicitTypeAndValue(x, T); code != 0 {
			return false, false
		}
		if x.mode() == constant_ && x.val != nil && !isTypeParam(T) {
			if t, ok := Unalias(T).Underlying().(*Basic); ok && t.info&IsConstType != 0 {
				if !representableConst(x.val, check, t, nil) {
					return false, false
				}
			}
		}
		return true, Identical(Default(x.typ()), T)
	}
	ok, _ = x.assignableTo(check, T, nil)
	return ok, ok && Identical(x.typ(), T)
}

type goneMatch struct {
	fn    *Func
	exact bool
}

// goneSelect picks the helper among cands that accepts the operands. It
// reports ambiguity and missing matches and returns nil then.
func (check *Checker) goneSelect(at poser, desc string, cands []*Func, operands ...*operand) *Func {
	var matches []goneMatch
	for _, f := range cands {
		sig, ok := f.Type().(*Signature)
		if !ok || sig.Params().Len() != len(operands) || sig.Results().Len() != 1 {
			continue
		}
		exact := true
		fits := true
		for i, x := range operands {
			ok, ex := check.goneFits(x, sig.Params().At(i).Type())
			if !ok {
				fits = false
				break
			}
			exact = exact && ex
		}
		if fits {
			matches = append(matches, goneMatch{f, exact})
		}
	}

	if len(matches) > 1 {
		var exact []goneMatch
		for _, m := range matches {
			if m.exact {
				exact = append(exact, m)
			}
		}
		if len(exact) == 1 {
			matches = exact
		}
	}

	switch len(matches) {
	case 1:
		return matches[0].fn
	case 0:
		check.errorf(at, UndefinedOp, invalidOp+"%s: no //gone:operator method accepts these operands (have %s)", desc, check.goneList(cands))
	default:
		fns := make([]*Func, len(matches))
		for i, m := range matches {
			fns[i] = m.fn
		}
		check.errorf(at, AmbiguousSelector, invalidOp+"%s: ambiguous //gone:operator methods %s", desc, check.goneList(fns))
	}
	return nil
}

// goneList describes helpers by user method name and operand types in source
// order, for example "Add(Float64, Float64)" or "ScaleI right(int, Float64)".
func (check *Checker) goneList(fns []*Func) string {
	var b strings.Builder
	for i, f := range fns {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(goneTarget(f))
		b.WriteByte('(')
		if sig, ok := f.Type().(*Signature); ok {
			for j := range sig.Params().Len() {
				if j > 0 {
					b.WriteString(", ")
				}
				b.WriteString(check.sprintf("%s", sig.Params().At(j).Type()))
			}
		}
		b.WriteByte(')')
	}
	return b.String()
}

// goneBinary handles x op y (e != nil) and x op= y (e == nil) when an operand
// type declares the operator. It reports whether it handled the operation;
// on false the caller continues with the built-in operators.
func (check *Checker) goneBinary(x, y *operand, e syntax.Expr, lhs, rhs syntax.Expr, op syntax.Operator) bool {
	mnemonic, ok := goneBinaryMnemonic[op]
	if !ok {
		return false
	}
	cands := append(check.goneCandidates(x.typ(), mnemonic, 'l'), check.goneCandidates(y.typ(), mnemonic, 'r')...)
	if len(cands) == 0 {
		return false
	}

	var desc string
	if e != nil {
		desc = check.sprintf("%s (operator %s on %s and %s)", e, op, x.typ(), y.typ())
	} else {
		desc = check.sprintf("%s %s= %s (operator %s on %s and %s)", lhs, op, rhs, op, x.typ(), y.typ())
	}

	fn := check.goneSelect(x, desc, cands, x, y)
	if fn == nil {
		x.invalidate()
		return true
	}

	if e == nil && check.goneHasCall(lhs) {
		check.errorf(x, UndefinedOp, invalidOp+"%s: the left operand of an overloaded assignment operation must not contain calls", desc)
		x.invalidate()
		return true
	}

	sig := fn.Type().(*Signature)
	check.assignment(x, sig.Params().At(0).Type(), "operand")
	check.assignment(y, sig.Params().At(1).Type(), "operand")
	if !x.isValid() || !y.isValid() {
		x.invalidate()
		return true
	}

	pos := lhs.Pos()
	if e != nil {
		pos = e.Pos()
	}
	call := check.goneCall(pos, fn, lhs, rhs)
	if e != nil {
		goneRecordOp(&goneOps.exprs, e, call)
		x.expr = e
	} else {
		goneRecordOp(&goneOps.assigns, lhs, call)
		x.expr = lhs
	}
	x.mode_ = value
	x.typ_ = sig.Results().At(0).Type()
	x.val = nil
	check.hasCallOrRecv = true
	return true
}

// goneUnary handles op x when the operand type declares the operator.
func (check *Checker) goneUnary(x *operand, e *syntax.Operation) bool {
	mnemonic, ok := goneUnaryMnemonic[e.Op]
	if !ok {
		return false
	}
	cands := check.goneCandidates(x.typ(), mnemonic, 'u')
	if len(cands) == 0 {
		return false
	}

	desc := check.sprintf("%s (operator %s on %s)", syntax.String(e), e.Op, x.typ())
	fn := check.goneSelect(x, desc, cands, x)
	if fn == nil {
		x.invalidate()
		return true
	}

	sig := fn.Type().(*Signature)
	check.assignment(x, sig.Params().At(0).Type(), "operand")
	if !x.isValid() {
		return true
	}

	goneRecordOp(&goneOps.exprs, e, check.goneCall(e.Pos(), fn, e.X))
	x.expr = e
	x.mode_ = value
	x.typ_ = sig.Results().At(0).Type()
	x.val = nil
	check.hasCallOrRecv = true
	return true
}

// goneOverloaded reports whether the already checked operation e resolved to
// an operator method. It reads the checker's own record of rewritten
// operations, not Info.Types: the compiler does not fill Info.Types
// (StoreTypesInSyntax), and the answer must not depend on what the client
// asked to record.
func (check *Checker) goneOverloaded(e *syntax.Operation) bool {
	return GoneOperatorCall(e) != nil
}

// goneBuiltinPure lists the built-ins without side effects: evaluating a
// call of one of them twice is safe in the left operand of x op= y.
var goneBuiltinPure = map[string]bool{
	"len": true, "cap": true, "min": true, "max": true,
	"real": true, "imag": true, "complex": true,
	"Sizeof": true, "Alignof": true, "Offsetof": true, // unsafe
}

// goneObjectOf resolves a (possibly qualified or instantiated) name in the
// current scope; it returns nil for any other expression.
func (check *Checker) goneObjectOf(e syntax.Expr) Object {
	e = syntax.Unparen(e)
	if ix, ok := e.(*syntax.IndexExpr); ok { // generic type or function instance
		e = syntax.Unparen(ix.X)
	}
	switch e := e.(type) {
	case *syntax.Name:
		return check.lookup(e.Value)
	case *syntax.SelectorExpr:
		if x, ok := syntax.Unparen(e.X).(*syntax.Name); ok {
			if pkg, ok := check.lookup(x.Value).(*PkgName); ok {
				return pkg.imported.Scope().Lookup(e.Sel.Value)
			}
		}
	}
	return nil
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

// goneCallIsPure reports whether call is a conversion or a call of a built-in
// without side effects.
func (check *Checker) goneCallIsPure(call *syntax.CallExpr) bool {
	if check.goneIsTypeExpr(call.Fun) {
		return true
	}
	b, ok := check.goneObjectOf(call.Fun).(*Builtin)
	return ok && goneBuiltinPure[b.name]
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

// goneHasCall reports whether e contains a function call, a receive or an
// overloaded operation, which is a method call too (DF1): m[a+b] += v with
// an overloaded + on the key would call it twice. Conversions and the
// built-ins without side effects (len, cap, min, max, ...) are not calls;
// their arguments are inspected.
func (check *Checker) goneHasCall(e syntax.Expr) bool {
	found := false
	syntax.Inspect(e, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.CallExpr:
			if check.goneCallIsPure(n) {
				// Skip Fun: a type or built-in name contains no call,
				// and (*T) must not be taken for a dereference.
				for _, a := range n.ArgList {
					if check.goneHasCall(a) {
						found = true
						break
					}
				}
				return false
			}
			found = true
		case *syntax.Operation:
			if n.Op == syntax.Recv && n.Y == nil || check.goneOverloaded(n) {
				found = true
			}
		case *syntax.FuncLit:
			return false
		}
		return !found
	})
	return found
}
