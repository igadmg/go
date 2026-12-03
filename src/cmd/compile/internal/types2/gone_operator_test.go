// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types2_test

import (
	"strings"
	"testing"

	"cmd/compile/internal/syntax"
	. "cmd/compile/internal/types2"
)

// The helpers below are written by hand in the form that
// cmd/compile/internal/gone/gen/operator generates for //gone:operator.
const goneOpHelpers = `
type V struct{ X, Y float64 }

func (v V) Add(o V) V        { return V{v.X + o.X, v.Y + o.Y} }
func (v V) Scale(t float64) V { return V{v.X * t, v.Y * t} }
func (v V) ScaleF(t float32) V { return v.Scale(float64(t)) }
func (v V) ScaleI(t int) V    { return v.Scale(float64(t)) }
func (v V) Neg() V            { return V{-v.X, -v.Y} }
func (v V) Less(o V) bool     { return v.X < o.X }
func (v V) DivF(t float32) V  { return v }
func (v V) DivD(t float64) V  { return v }

func (*V) _gone_op_add_l_Add(gone_x V, gone_y V) V           { return gone_x.Add(gone_y) }
func (*V) _gone_op_mul_l_Scale(gone_x V, gone_y float64) V   { return gone_x.Scale(gone_y) }
func (*V) _gone_op_mul_l_ScaleF(gone_x V, gone_y float32) V  { return gone_x.ScaleF(gone_y) }
func (*V) _gone_op_mul_l_ScaleI(gone_x V, gone_y int) V      { return gone_x.ScaleI(gone_y) }
func (*V) _gone_op_mul_r_ScaleI(gone_x int, gone_y V) V      { return gone_y.ScaleI(gone_x) }
func (*V) _gone_op_neg_u_Neg(gone_x V) V                     { return gone_x.Neg() }
func (*V) _gone_op_lss_l_Less(gone_x V, gone_y V) bool       { return gone_x.Less(gone_y) }
func (*V) _gone_op_quo_l_DivF(gone_x V, gone_y float32) V    { return gone_x.DivF(gone_y) }
func (*V) _gone_op_quo_l_DivD(gone_x V, gone_y float64) V    { return gone_x.DivD(gone_y) }

// A type with a basic underlying type: the built-in operator wins.
type M float64

func (m M) Add(o M) M                                    { return m }
func (*M) _gone_op_add_l_Add(gone_x M, gone_y M) M       { return gone_x.Add(gone_y) }
`

func goneOpCheck(t *testing.T, body string) (*Info, []string) {
	t.Helper()
	src := "package p\n" + goneOpHelpers + body
	f, err := syntax.Parse(syntax.NewFileBase("p.go"), strings.NewReader(src), nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var errs []string
	conf := Config{Error: func(err error) { errs = append(errs, err.Error()) }}
	info := &Info{
		Types:      make(map[syntax.Expr]TypeAndValue),
		Uses:       make(map[*syntax.Name]Object),
		Selections: make(map[*syntax.SelectorExpr]*Selection),
	}
	conf.Check("p", []*syntax.File{f}, info)
	return info, errs
}

func TestGoneOperatorResolve(t *testing.T) {
	const body = `
var v, w V
var f32 float32

var (
	add   = v + w
	scI   = v * 2      // untyped int: default type int -> ScaleI
	scD   = v * 2.5    // untyped float: float64 -> Scale
	scF   = v * f32    // typed float32 -> ScaleF
	right = 3 * v      // right form
	neg   = -v
	less  = v < w
	paren = (v + w) * 2
	builtin = M(1) + M(2) // basic underlying: built-in +
)
`
	info, errs := goneOpCheck(t, body)
	if len(errs) != 0 {
		t.Fatalf("errors: %q", errs)
	}

	want := map[string]string{
		"v + w":       "_gone_op_add_l_Add",
		"v * 2":       "_gone_op_mul_l_ScaleI",
		"v * 2.5":     "_gone_op_mul_l_Scale",
		"v * f32":     "_gone_op_mul_l_ScaleF",
		"3 * v":       "_gone_op_mul_r_ScaleI",
		"-v":          "_gone_op_neg_u_Neg",
		"v < w":       "_gone_op_lss_l_Less",
		"(v + w) * 2": "_gone_op_mul_l_ScaleI",
	}
	found := make(map[string]bool)
	for e, tv := range info.Types {
		op, ok := e.(*syntax.Operation)
		if !ok {
			continue
		}
		s := syntax.String(op)
		call := GoneOperatorCall(op)
		if s == "M(1) + M(2)" {
			if call != nil {
				t.Errorf("%s: built-in operator expected, got a call", s)
			}
			if tv.Type.String() != "p.M" {
				t.Errorf("%s: type %s", s, tv.Type)
			}
			found[s] = true
			continue
		}
		helper, ok := want[s]
		if !ok {
			continue
		}
		found[s] = true
		if call == nil {
			t.Errorf("%s: no call recorded", s)
			continue
		}
		sel := call.Fun.(*syntax.SelectorExpr)
		if sel.Sel.Value != helper {
			t.Errorf("%s: helper %s, want %s", s, sel.Sel.Value, helper)
		}
		if k := info.Selections[sel].Kind(); k != MethodExpr {
			t.Errorf("%s: selection kind %v", s, k)
		}
		ctv, ok := info.Types[call]
		if !ok || !Identical(ctv.Type, tv.Type) {
			t.Errorf("%s: call type %v, operation type %v", s, ctv.Type, tv.Type)
		}
		if len(call.ArgList) != 1+len(syntaxOperands(op)) {
			t.Errorf("%s: %d call arguments", s, len(call.ArgList))
		}
	}
	for s := range want {
		if !found[s] {
			t.Errorf("%s: operation not recorded", s)
		}
	}

	// The untyped constant operand is converted to the parameter type.
	for e, tv := range info.Types {
		if lit, ok := e.(*syntax.BasicLit); ok && lit.Value == "2.5" && tv.Type.String() != "float64" {
			t.Errorf("2.5 recorded as %s, want float64", tv.Type)
		}
	}
}

func syntaxOperands(op *syntax.Operation) []syntax.Expr {
	if op.Y == nil {
		return []syntax.Expr{op.X}
	}
	return []syntax.Expr{op.X, op.Y}
}

func TestGoneOperatorAssign(t *testing.T) {
	info, errs := goneOpCheck(t, `
func f() {
	var v, w V
	v += w
	v *= 2
	a := []V{v}
	a[0] += w
	i := 0
	a[i+0] += w // DF1: a built-in operation is not a call
	_ = a
}
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %q", errs)
	}
	n := 0
	for e := range info.Types {
		if GoneOperatorAssign(e) != nil {
			n++
		}
	}
	if n != 4 {
		t.Errorf("%d assignment operations recorded, want 4", n)
	}
}

func TestGoneOperatorErrors(t *testing.T) {
	tests := []struct {
		body, want string
	}{
		{"var _ = V{} / 2", "ambiguous //gone:operator methods DivF(V, float32), DivD(V, float64)"},
		{"var _ = V{} + 1", "no //gone:operator method accepts these operands (have Add(V, V))"},
		{"var _ = V{} * \"s\"", "no //gone:operator method accepts"},
		{"var _ = V{} * 2.5i", "no //gone:operator method accepts"},
		{"var _ = 2.5 * V{}", "no //gone:operator method accepts"},
		{"var _ = V{} - V{}", "operator - not defined"},
		{"var _ = +V{}", "operator + not defined"},
		{"func g() int { return 0 }\nfunc f() { a := []V{{}}; a[g()] += V{} }", "must not contain calls"},
		// DF1: an overloaded operation is a method call too.
		{"func f() { m := map[V]V{}; a, b := V{}, V{}; m[a+b] += V{} }", "must not contain calls"},
		{"func f() { m := map[V]V{}; a := V{}; m[-a] += V{} }", "must not contain calls"},
		{"func f() { var v V; v++ }", "non-numeric type"},
		{"var _ int = V{} + V{}", "cannot use V{} + V{}"},
	}
	for _, tc := range tests {
		_, errs := goneOpCheck(t, tc.body)
		if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), tc.want) {
			t.Errorf("%q:\nerrors = %q\nwant %q", tc.body, errs, tc.want)
		}
	}
}

// Untyped constants that fit several parameter types pick the default type;
// a float constant does not fit int.
func TestGoneOperatorUntyped(t *testing.T) {
	_, errs := goneOpCheck(t, `
var v V
var a = v / 2.0 // float64 is the default type -> DivD
var b = v * 'x' // rune is int32: fits float64, float32 and int, default rune matches none -> ambiguous
`)
	if len(errs) != 1 || !strings.Contains(errs[0], "ambiguous") || !strings.Contains(errs[0], "'x'") {
		t.Errorf("errors = %q, want one ambiguity for 'x'", errs)
	}
}

// DF1: the left-operand check of x op= y must not depend on what the client
// records. The compiler checks with StoreTypesInSyntax and no Info.Types;
// gopls and vet pass Info.Types; other clients pass nothing.
func TestGoneOperatorAssignInfoIndependent(t *testing.T) {
	tests := []struct {
		body string
		ok   bool
	}{
		{"func f() { m := map[V]V{}; a, b := V{}, V{}; m[a+b] += V{} }", false},
		{"func f() { m := map[V]V{}; a := V{}; m[-a] += V{} }", false},
		{"func g() int { return 0 }\nfunc f() { a := []V{{}}; a[g()] += V{} }", false},
		{"func g() []int { return nil }\nfunc f() { a := []V{{}}; a[len(g())] += V{} }", false},
		{"type I int\nfunc f() { a := []V{{}}; i := 0; a[int(i)] += V{}; a[I(i)] += V{} }", true},
		{"func f() { a := []V{{}}; a[len(a)-1] += V{}; a[min(len(a), 0)] += V{} }", true},
		{"func f() { a := [][]V{{{}}}; a[0][cap(a[0])-1] += V{} }", true},
		{"func f() { var p *[1]V; (*[1]V)(p)[0] += V{} }", true},
	}
	infos := []struct {
		name string
		info func() *Info
	}{
		{"Types", func() *Info { return &Info{Types: make(map[syntax.Expr]TypeAndValue)} }},
		{"StoreTypesInSyntax", func() *Info { return &Info{StoreTypesInSyntax: true} }},
		{"nil", func() *Info { return nil }},
	}
	for _, tc := range tests {
		for _, in := range infos {
			src := "package p\n" + goneOpHelpers + tc.body
			f, err := syntax.Parse(syntax.NewFileBase("p.go"), strings.NewReader(src), nil, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			var errs []string
			conf := Config{Error: func(err error) { errs = append(errs, err.Error()) }}
			conf.Check("p", []*syntax.File{f}, in.info())
			if ok := len(errs) == 0; ok != tc.ok {
				t.Errorf("%s: %q: errors = %q, want ok=%v", in.name, tc.body, errs, tc.ok)
			}
		}
	}
}
