// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types_test

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"internal/testenv"
	"strings"
	"testing"

	. "go/types"
)

// A package with //gone:operator directives, checked from source: go/types
// declares the operator helpers itself.
const goneOpVec = `package vec

type V struct{ X, Y float64 }

// Add adds.
//
//gone:operator +
func (v V) Add(o V) V { return V{v.X + o.X, v.Y + o.Y} }

//gone:operator *
//gone:operator * right
func (v V) Scale(t float64) V { return V{v.X * t, v.Y * t} }

//gone:operator *
//gone:operator * right
func (v V) ScaleI(t int) V { return v.Scale(float64(t)) }

//gone:operator -
func (v V) Neg() V { return V{-v.X, -v.Y} }

//gone:operator <
func (v V) Less(o V) bool { return v.X < o.X }

//gone:operator /
func (v V) DivF(t float32) V { return v }

//gone:operator /
func (v V) DivD(t float64) V { return v }

//gone:operator /
func (v V) div(n int8) V { return v }

type G[T any] struct{ X T }

//gone:operator +
func (g G[T]) Add(o G[T]) G[T] { return g }

// The built-in operator wins for basic underlying types; the compiler
// rejects this declaration, go/types just ignores it.
type M float64

//gone:operator +
func (m M) Add(o M) M { return m }
`

func goneOpParse(t *testing.T, fset *token.FileSet, name, src string) *ast.File {
	t.Helper()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func goneOpCheck(t *testing.T, fset *token.FileSet, imp Importer, src string) (*Package, *Info, []string) {
	t.Helper()
	f := goneOpParse(t, fset, "p.gone", src)
	var errs []string
	conf := Config{Importer: imp, Error: func(err error) { errs = append(errs, err.Error()) }}
	info := &Info{Types: make(map[ast.Expr]TypeAndValue)}
	pkg, _ := conf.Check(f.Name.Name, fset, []*ast.File{f}, info)
	return pkg, info, errs
}

// typeOf returns the recorded type of the expression with source text s.
func goneTypeOf(fset *token.FileSet, info *Info, s string) string {
	for e, tv := range info.Types {
		if ExprString(e) == s {
			return tv.Type.String()
		}
	}
	return "<none>"
}

// DF9: go/types attaches directives by the compiler's rule (that of //go:
// pragmas), not by FuncDecl.Doc: a blank line before the method is fine, a
// directive inside a struct body belongs to nothing.
func TestGoneOperatorDirectivePlacement(t *testing.T) {
	src := `package p

type V struct{ X float64 }

type W struct {
	X int
//gone:operator -
}

func (v V) Sub(o V) V { return v }

//gone:operator +

// Add adds.
func (v V) Add(o V) V { return v }

var v, w V
var _ = v + w
var _ = v - w
`
	_, _, errs := goneOpCheck(t, token.NewFileSet(), nil, src)
	if len(errs) != 1 || !strings.Contains(errs[0], "operator - not defined") {
		t.Errorf("errors = %q, want only - undefined (its directive is in a struct body)", errs)
	}
}

func TestGoneOperatorLocal(t *testing.T) {
	fset := token.NewFileSet()
	src := goneOpVec + `
var v, w V
var f32 float32
var (
	_ = v + w
	_ = v*2 + 2.5*w
	_ = -v
	_ = v < w
	_ = v / 2.0
	_ = v / int8(2)
	_ = G[int]{} + G[int]{}
	_ = M(1) + M(2)
)

func f() {
	v += w
	v *= 3
}
`
	_, info, errs := goneOpCheck(t, fset, nil, src)
	if len(errs) != 0 {
		t.Fatalf("errors: %q", errs)
	}
	for s, want := range map[string]string{
		"v + w":               "vec.V",
		"v * 2 + 2.5 * w":     "vec.V",
		"2.5 * w":             "vec.V",
		"-v":                  "vec.V",
		"v < w":               "bool",
		"v / 2.0":             "vec.V",
		"v / int8(2)":         "vec.V",
		"G[int]{} + G[int]{}": "vec.G[int]",
		"M(1) + M(2)":         "vec.M",
	} {
		if got := goneTypeOf(fset, info, s); got != want {
			t.Errorf("%s: type %s, want %s", s, got, want)
		}
	}
}

// The array length in a parameter type is any constant expression, as for
// the compiler (R99).
func TestGoneOperatorArrayLength(t *testing.T) {
	src := `package p

import "unsafe"

type V struct{ X int32 }

//gone:operator +
func (v V) Add(o [len("ab")]V) V { return v }

//gone:operator -
func (v V) Sub(o [len([...]int{2: 1})]V) V { return v }

//gone:operator *
func (v V) Mul(o [unsafe.Sizeof(V{X: 1})]V) V { return v }

var v V
var (
	_ = v + [2]V{}
	_ = v - [3]V{}
	_ = v * [4]V{}
)
`
	if _, _, errs := goneOpCheck(t, token.NewFileSet(), importer.Default(), src); len(errs) != 0 {
		t.Errorf("errors: %q", errs)
	}
}

func TestGoneOperatorErrors(t *testing.T) {
	tests := []struct{ body, want string }{
		{"var _ = V{} / 2", "ambiguous //gone:operator methods DivF(V, float32), DivD(V, float64), div(V, int8)"},
		{"var _ = V{} + 1", "no //gone:operator method accepts these operands (have Add(V, V))"},
		{"var _ = V{} * \"s\"", "no //gone:operator method accepts"},
		{"var _ = V{} - V{}", "operator - not defined"},
		{"func g() int { return 0 }\nfunc f() { a := []V{{}}; a[g()] += V{} }", "must not contain calls"},
		// DF1: an overloaded operation is a method call too.
		{"func f() { m := map[V]V{}; a, b := V{}, V{}; m[a+b] += V{} }", "must not contain calls"},
		{"func f() { m := map[V]V{}; a := V{}; m[-a] += V{} }", "must not contain calls"},
		{"var _ int = V{} + V{}", "cannot use V{} + V{}"},
	}
	for _, tc := range tests {
		_, _, errs := goneOpCheck(t, token.NewFileSet(), nil, goneOpVec+"\n"+tc.body+"\n")
		if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), tc.want) {
			t.Errorf("%q:\nerrors = %q\nwant %q", tc.body, errs, tc.want)
		}
	}
}

// goneSourceImporter type-checks imported packages from source with go/types,
// as gopls does.
type goneSourceImporter struct {
	fset *token.FileSet
	srcs map[string]string
	pkgs map[string]*Package
}

func (imp *goneSourceImporter) Import(path string) (*Package, error) {
	if p := imp.pkgs[path]; p != nil {
		return p, nil
	}
	src, ok := imp.srcs[path]
	if !ok {
		return nil, fmt.Errorf("no package %q", path)
	}
	f, err := parser.ParseFile(imp.fset, path+".gone", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	p, err := (&Config{Importer: imp}).Check(path, imp.fset, []*ast.File{f}, nil)
	if err != nil {
		return nil, err
	}
	imp.pkgs[path] = p
	return p, nil
}

func TestGoneOperatorImportedFromSource(t *testing.T) {
	fset := token.NewFileSet()
	imp := &goneSourceImporter{fset: fset, srcs: map[string]string{"vec": goneOpVec}, pkgs: map[string]*Package{}}
	_, info, errs := goneOpCheck(t, fset, imp, `package p

import "vec"

var v, w vec.V
var _ = v + w*2 + -v
var _ = 3 * v
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %q", errs)
	}
	if got := goneTypeOf(fset, info, "v + w * 2 + -v"); got != "vec.V" {
		t.Errorf("type %s", got)
	}

	// An unexported operator method works only in its own package.
	_, _, errs = goneOpCheck(t, fset, imp, "package p\n\nimport \"vec\"\n\nvar _ = vec.V{} / int8(2)\n")
	if len(errs) == 0 || !strings.Contains(errs[0], "no //gone:operator method accepts") {
		t.Errorf("unexported operator from another package: errors = %q", errs)
	}
}

// gamemath/vector2 compiled by the GONE compiler: the helpers come from
// export data.
func TestGoneOperatorExportData(t *testing.T) {
	testenv.MustHaveGoBuild(t)
	fset := token.NewFileSet()
	_, info, errs := goneOpCheck(t, fset, importer.ForCompiler(fset, "gc", nil), `package p

import "gamemath/vector2"

var pos, vel = vector2.MakeFloat64(1, 2), vector2.MakeFloat64(3, 4)
var p = pos + vel*2 - 2.5*vel
var q = -p
`)
	if len(errs) != 0 {
		t.Fatalf("errors: %q", errs)
	}
	if got := goneTypeOf(fset, info, "pos + vel * 2 - 2.5 * vel"); got != "gamemath/vector2.Of[float64]" {
		t.Errorf("type %s", got)
	}
}

// DF1: the left-operand check of x op= y must not depend on what the client
// records (vet and gopls pass Info.Types, other tools nothing), and must
// match types2 under the compiler.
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
	for _, tc := range tests {
		for _, withTypes := range []bool{true, false} {
			fset := token.NewFileSet()
			f := goneOpParse(t, fset, "p.gone", goneOpVec+"\n"+tc.body+"\n")
			var errs []string
			conf := Config{Error: func(err error) { errs = append(errs, err.Error()) }}
			var info *Info
			if withTypes {
				info = &Info{Types: make(map[ast.Expr]TypeAndValue)}
			}
			conf.Check(f.Name.Name, fset, []*ast.File{f}, info)
			if ok := len(errs) == 0; ok != tc.ok {
				t.Errorf("Info.Types=%v: %q: errors = %q, want ok=%v", withTypes, tc.body, errs, tc.ok)
			}
		}
	}
}
