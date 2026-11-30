// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package operator

import (
	"fmt"
	"strings"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

type sink struct{ errs []string }

func (s *sink) Errorf(pos syntax.Pos, format string, args ...any) {
	s.errs = append(s.errs, fmt.Sprintf("%d: ", pos.Line())+fmt.Sprintf(format, args...))
}

func parse(t *testing.T, src string) *syntax.File {
	t.Helper()
	var firstErr error
	f, err := syntax.Parse(syntax.NewFileBase("v.go"), strings.NewReader(src),
		func(err error) {
			if firstErr == nil {
				firstErr = err
			}
		}, nil, 0)
	if err == nil {
		err = firstErr
	}
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func generate(t *testing.T, src string) ([]string, []string) {
	t.Helper()
	f := parse(t, src)
	g := New()
	if !g.Applicable([]*syntax.File{f}) {
		return nil, nil
	}
	s := &sink{}
	outs, err := g.Generate(&gone.Context{Files: []*syntax.File{f}}, s)
	if err != nil {
		t.Fatal(err)
	}
	var decls []string
	for _, out := range outs {
		if out.File != f {
			t.Errorf("output for another file")
		}
		for _, d := range out.Decls {
			decls = append(decls, syntax.String(d))
		}
	}
	return decls, s.errs
}

func TestHelpers(t *testing.T) {
	const src = `package p

type V[T any] struct{ X, Y T }

// Add adds; the directive may follow the doc comment.
//gone:operator +
func (v V[T]) Add(o V[T]) V[T] { return v }

//gone:operator *
//gone:operator * right
func (v V[T]) ScaleI(t int) V[T] { return v }

//gone:operator -
func (v V[T]) Neg() V[T] { return v }

type W struct{}

//gone:operator <
// The directive may also precede the doc comment.
func (w W) Less(o W) bool { return false }
`
	decls, errs := generate(t, src)
	if len(errs) != 0 {
		t.Fatalf("errors: %q", errs)
	}
	want := []string{
		"func (*V[T]) _gone_op_add_l_Add(gone_x V[T], gone_y V[T]) V[T] { return gone_x.Add(gone_y) }",
		"func (*V[T]) _gone_op_mul_l_ScaleI(gone_x V[T], gone_y int) V[T] { return gone_x.ScaleI(gone_y) }",
		"func (*V[T]) _gone_op_mul_r_ScaleI(gone_x int, gone_y V[T]) V[T] { return gone_y.ScaleI(gone_x) }",
		"func (*V[T]) _gone_op_neg_u_Neg(gone_x V[T]) V[T] { return gone_x.Neg() }",
		"func (*W) _gone_op_lss_l_Less(gone_x W, gone_y W) bool { return gone_x.Less(gone_y) }",
	}
	if len(decls) != len(want) {
		t.Fatalf("got %d decls:\n%s", len(decls), strings.Join(decls, "\n"))
	}
	for i := range want {
		got := strings.Join(strings.Fields(decls[i]), " ")
		if got != want[i] {
			t.Errorf("decl %d:\ngot  %s\nwant %s", i, got, want[i])
		}
	}
}

func TestNotApplicable(t *testing.T) {
	decls, errs := generate(t, "package p\n\n// gone:operator + (not a directive: space after //)\nfunc f() {}\n")
	if decls != nil || errs != nil {
		t.Errorf("decls = %q, errs = %q", decls, errs)
	}
}

func TestErrors(t *testing.T) {
	tests := []struct {
		body, want string
	}{
		{"//gone:operator ==\nfunc (v V) Eq(o V) bool { return true }", "operator == cannot be overloaded"},
		{"//gone:operator <<\nfunc (v V) Shl(o V) V { return v }", "operator << cannot be overloaded"},
		{"//gone:operator %%\nfunc (v V) M(o V) V { return v }", `unknown operator "%%"`},
		{"//gone:operator +\nfunc (v *V) Add(o V) V { return *v }", "must have a value receiver"},
		{"//gone:operator +\nfunc (v V) Add(a, b V) V { return v }", "one parameter (binary operator) or none"},
		{"//gone:operator +\nfunc (v V) Add(o ...V) V { return v }", "must not be variadic"},
		{"//gone:operator +\nfunc (v V) Add(o V) (V, bool) { return v, true }", "exactly one result"},
		{"//gone:operator +\nfunc (v V) Add(o V) {}", "exactly one result"},
		{"//gone:operator <\nfunc (v V) Less(o V) int { return 0 }", "must return bool"},
		{"//gone:operator - right\nfunc (v V) Neg() V { return v }", "right is only valid for binary operators"},
		{"//gone:operator *\nfunc (v V) Neg() V { return v }", "is not a unary operator"},
		{"//gone:operator !\nfunc (v V) Not() V { return v }", "cannot be overloaded"},
		{"//gone:operator + left\nfunc (v V) Add(o V) V { return v }", `unexpected "left"`},
		{"//gone:operator\nfunc (v V) Add(o V) V { return v }", "usage: //gone:operator"},
		{"//gone:frob\nfunc (v V) Add(o V) V { return v }", "unknown directive //gone:frob"},
		{"//gone:operator +\nfunc Add(a, b V) V { return a }", "must precede a method declaration"},
		{"//gone:operator +\ntype X struct{}", "must precede a method declaration"},
		{"func f() {\n//gone:operator +\n}\nfunc (v V) Add(o V) V { return v }", "must precede a method declaration"},
		{"func (v V) Add(o V) V { return v }\n//gone:operator +", "must precede a method declaration"},
		{"func (v V) Add(o V) V { return v } //gone:operator +\nfunc (v V) Sub(o V) V { return v }", "on a line by itself"},
		{"//gone:operator +\nfunc (m M) Add(o M) M { return m }", "already defined for M (underlying type float64)"},
		{"//gone:operator +\nfunc (m M2) Add(o M2) M2 { return m }", "already defined for M2 (underlying type float64)"},
		{"//gone:operator +\nfunc (s S) Add(o S) S { return s }", "already defined for S (underlying type string)"},
		{"//gone:operator +\nfunc (v V) Add(o V) V { return v }\n//gone:operator +\nfunc (v V) Plus(o V) V { return v }", "duplicate operator + for V with operand V"},
		{"//gone:operator +\n//gone:operator +\nfunc (v V) Add(o V) V { return v }", "duplicate operator + for V"},
		{"//gone:operator +\nfunc (v G[_]) Add(o G[int]) G[int] { return o }", "type parameters of G must be named"},
	}
	for _, tc := range tests {
		src := "package p\n\ntype V struct{}\ntype M float64\ntype M2 M\ntype S string\ntype G[T any] struct{}\n\n" + tc.body + "\n"
		_, errs := generate(t, src)
		if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), tc.want) {
			t.Errorf("%q:\nerrors = %q\nwant %q", tc.body, errs, tc.want)
		}
	}
}

// Operators that the built-in operator does not cover stay allowed on types
// with a basic underlying type.
func TestBasicUnderlyingAllowed(t *testing.T) {
	const src = `package p

type Flag bool

//gone:operator +
func (f Flag) Or(o Flag) Flag { return f || o }
`
	decls, errs := generate(t, src)
	if len(errs) != 0 || len(decls) != 1 {
		t.Errorf("decls = %q, errs = %q", decls, errs)
	}
}
