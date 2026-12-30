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
	f, err := syntax.Parse(syntax.NewFileBase("v.gone"), strings.NewReader(src),
		func(err error) {
			if firstErr == nil {
				firstErr = err
			}
		}, nil, syntax.Gone)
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
	gone.ResolveOutputs(outs)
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

// DF8: no operator at all on a type with a basic underlying type, also
// where the built-in operator does not apply.
func TestBasicUnderlyingRejected(t *testing.T) {
	for _, src := range []string{
		"package p\n\ntype Flag bool\n\n//gone:operator +\nfunc (f Flag) Or(o Flag) Flag { return f || o }\n",
		"package p\n\ntype Path string\n\n//gone:operator /\nfunc (p Path) Join(q Path) Path { return p + q }\n",
		"package p\n\ntype Path string\ntype Rel Path\n\n//gone:operator -\nfunc (p Rel) Neg() Rel { return p }\n",
	} {
		decls, errs := generate(t, src)
		if len(decls) != 0 || len(errs) != 1 || !strings.Contains(errs[0], "operators cannot be declared on a type with a basic underlying type") {
			t.Errorf("%q: decls = %q, errs = %q", src, decls, errs)
		}
	}
}

// Every other type may have operators, not only a struct or an array.
func TestCompositeUnderlying(t *testing.T) {
	for _, typ := range []string{"struct{ X int }", "[2]int", "[]int", "map[string]int"} {
		src := "package p\n\ntype T " + typ + "\n\n//gone:operator +\nfunc (t T) Add(o T) T { return t }\n"
		if decls, errs := generate(t, src); len(decls) != 1 || len(errs) != 0 {
			t.Errorf("%s: decls = %q, errs = %q", typ, decls, errs)
		}
	}
}

// DF9: a directive belongs to a method by the rule of //go: pragmas. A
// blank line before the method is fine; a directive inside a struct body,
// a literal, a function literal or a declaration group belongs to nothing,
// not to the method after it.
func TestDirectivePlacement(t *testing.T) {
	ok := "package p\n\ntype V struct{}\n\n//gone:operator +\n\n// Add adds.\nfunc (v V) Add(o V) V { return v }\n"
	if decls, errs := generate(t, ok); len(errs) != 0 || len(decls) != 1 {
		t.Errorf("blank line before the method: decls = %q, errs = %q", decls, errs)
	}
	for _, body := range []string{
		"type W struct {\n\tX int\n//gone:operator +\n}\n",
		"var w = struct{ X int }{\n//gone:operator +\n}\n",
		"var f = func() {\n//gone:operator +\n}\n",
		"type (\n\tA int\n//gone:operator +\n\tB int\n)\n",
	} {
		src := "package p\n\ntype V struct{}\n\n" + body + "\nfunc (v V) Add(o V) V { return v }\n"
		decls, errs := generate(t, src)
		if len(decls) != 0 || len(errs) != 1 || !strings.Contains(errs[0], "misplaced //gone:operator") {
			t.Errorf("%q: decls = %q, errs = %q", body, decls, errs)
		}
	}
}

// DF14: a helper is placed on its directive line, so a breakpoint on the
// method line resolves to the method only.
func TestHelperOnDirectiveLine(t *testing.T) {
	f := parse(t, "package p\n\ntype V struct{}\n\n//gone:operator +\nfunc (v V) Add(o V) V { return v }\n")
	outs, err := New().Generate(&gone.Context{Files: []*syntax.File{f}}, &sink{})
	gone.ResolveOutputs(outs)
	if err != nil || len(outs) != 1 || len(outs[0].Decls) != 1 {
		t.Fatalf("outputs = %v, err = %v", outs, err)
	}
	if pos := outs[0].Decls[0].Pos(); pos.RelLine() != 5 || pos.RelFilename() != "v.gone" {
		t.Fatalf("helper at %v, want v.gone:5 (the directive)", pos)
	}
}
