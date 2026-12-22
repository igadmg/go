// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file implements the resolution of overloaded operators, x op y on
// types with //gone:operator methods (gone/doc/10.operators.md). It is the
// source of the file of this name in go/types; what depends on the syntax
// tree of either package is in gone_operator.go.

package types2

import (
	"cmd/compile/internal/syntax"
	. "internal/types/errors"
	"strings"
)

// goneOpPrefix starts the names of generated operator helpers:
// _gone_op_<mnemonic>_<form>_<method>, form is l, r or u (unary).
// Keep in sync with cmd/compile/internal/gone/gen/operator.
const goneOpPrefix = "_gone_op_"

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

	if e != nil {
		check.goneRecordOp(e, fn, lhs, rhs)
		x.expr = e
	} else {
		check.goneRecordAssign(lhs, fn, rhs)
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

	desc := check.sprintf("%s (operator %s on %s)", syntax.Expr(e), e.Op, x.typ())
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

	check.goneRecordOp(e, fn, e.X)
	x.expr = e
	x.mode_ = value
	x.typ_ = sig.Results().At(0).Type()
	x.val = nil
	check.hasCallOrRecv = true
	return true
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
	switch e := goneUninstantiated(e).(type) {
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

// goneCallIsPure reports whether call is a conversion or a call of a built-in
// without side effects.
func (check *Checker) goneCallIsPure(call *syntax.CallExpr) bool {
	if check.goneIsTypeExpr(call.Fun) {
		return true
	}
	b, ok := check.goneObjectOf(call.Fun).(*Builtin)
	return ok && goneBuiltinPure[b.name]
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
		case *syntax.FuncLit:
			return false
		case syntax.Expr:
			if goneIsReceive(n) || check.goneOverloaded(n) {
				found = true
			}
		}
		return !found
	})
	return found
}
