// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package enum

import (
	"fmt"
	"strings"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

func parse(t *testing.T, src string) *syntax.File {
	t.Helper()
	var firstErr error
	f, err := syntax.Parse(syntax.NewFileBase("demo.gone"), strings.NewReader(src),
		func(err error) {
			if firstErr == nil {
				firstErr = err
			}
		}, nil, syntax.SaveComments|syntax.Gone)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if firstErr != nil {
		t.Fatalf("parse: %v", firstErr)
	}
	return f
}

type sink struct{ errs []string }

func (s *sink) Errorf(pos syntax.Pos, format string, args ...any) {
	s.errs = append(s.errs, fmt.Sprintf(format, args...))
}

func generate(t *testing.T, src string) ([]gone.Output, *sink) {
	t.Helper()
	f := parse(t, src)
	s := new(sink)
	outs, err := New().Generate(&gone.Context{Files: []*syntax.File{f}}, s)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	gone.ResolveOutputs(outs)
	return outs, s
}

func declNames(outs []gone.Output) string {
	var names []string
	for _, out := range outs {
		for _, d := range out.Decls {
			switch d := d.(type) {
			case *syntax.TypeDecl:
				names = append(names, "type "+d.Name.Value)
			case *syntax.VarDecl:
				names = append(names, "var "+d.NameList[0].Value)
			case *syntax.FuncDecl:
				recv := ""
				if d.Recv != nil {
					recv = "(" + syntax.String(d.Recv.Type) + ") "
				}
				names = append(names, "func "+recv+d.Name.Value)
			}
		}
	}
	return strings.Join(names, "\n")
}

func full(n syntax.Node) string {
	var b strings.Builder
	syntax.Fprint(&b, n, syntax.LineForm)
	return b.String()
}

func TestGenerate(t *testing.T) {
	src := `package demo

type GoodsId uint8

// Goods of the game.
// enum:"prefix: Goods, yaml"
const (
	GoodsFood GoodsId = iota
	GoodsSugar
	_
	GoodsOre
	GoodsLast = GoodsOre
)
`
	if !New().Applicable([]*syntax.File{parse(t, src)}) {
		t.Fatal("Applicable() = false, want true")
	}
	outs, s := generate(t, src)
	if len(s.errs) != 0 {
		t.Fatalf("diagnostics: %v", s.errs)
	}
	if len(outs) != 2 {
		t.Fatalf("got %d outputs, want 2 (helpers, enum)", len(outs))
	}
	names := declNames(outs)
	for _, want := range []string{
		"type _gone_enum_table",
		"func _gone_enum_make",
		"var _gone_enum_GoodsId",
		"func (GoodsId) String",
		"func ParseGoodsId",
		"func (*GoodsId) Parse",
		"func GoodsIdValues",
		"func (GoodsId) IsValid",
		"func (GoodsId) MarshalYAML",
		"func (*GoodsId) UnmarshalYAML",
	} {
		if !strings.Contains(names, want) {
			t.Errorf("generated declarations do not contain %q:\n%s", want, names)
		}
	}

	var table *syntax.FuncDecl
	for _, d := range outs[1].Decls {
		if f, ok := d.(*syntax.FuncDecl); ok && f.Name.Value == "_gone_enum_new_GoodsId" {
			table = f
		}
	}
	if table == nil {
		t.Fatalf("no function that builds the table:\n%s", names)
	}
	got := full(table.Body)
	for _, want := range []string{"GoodsFood, GoodsSugar, GoodsOre, GoodsLast", `"Food", "Sugar", "Ore", "Last"`} {
		if !strings.Contains(got, want) {
			t.Errorf("table %s does not contain %s", got, want)
		}
	}
}

func TestNoYAML(t *testing.T) {
	outs, s := generate(t, `package demo

type Season int8

// enum:""
const (
	Spring Season = iota
	Autumn
)
`)
	if len(s.errs) != 0 {
		t.Fatalf("diagnostics: %v", s.errs)
	}
	if names := declNames(outs); strings.Contains(names, "YAML") {
		t.Errorf("yaml methods without the yaml option:\n%s", names)
	}
}

func TestNotAnnotated(t *testing.T) {
	for _, src := range []string{
		`package demo

type T int

const (
	A T = iota
)
`,
		// A blank line separates the comment from the block.
		`package demo

type T int

// enum:""

const (
	A T = iota
)
`,
	} {
		if New().Applicable([]*syntax.File{parse(t, src)}) {
			t.Errorf("Applicable() = true for\n%s", src)
		}
	}
}

func TestPlainGoIsIgnored(t *testing.T) {
	f, err := syntax.Parse(syntax.NewFileBase("demo.go"), strings.NewReader(`package demo

type T int

// enum:""
const (
	A T = iota
)
`), nil, nil, syntax.SaveComments)
	if err != nil {
		t.Fatal(err)
	}
	if New().Applicable([]*syntax.File{f}) {
		t.Error("Applicable() = true for a .go file")
	}
}

func TestSingleConst(t *testing.T) {
	outs, s := generate(t, `package demo

type T int

// enum:""
const A T = 1
`)
	if len(s.errs) != 0 {
		t.Fatalf("diagnostics: %v", s.errs)
	}
	if names := declNames(outs); !strings.Contains(names, "func (T) String") {
		t.Errorf("no String for a single annotated const:\n%s", names)
	}
}

func TestConversionAndChainedType(t *testing.T) {
	outs, s := generate(t, `package demo

type base uint16
type T base

// enum:""
const (
	A = T(1)
	B
)
`)
	if len(s.errs) != 0 {
		t.Fatalf("diagnostics: %v", s.errs)
	}
	if names := declNames(outs); !strings.Contains(names, "func (T) String") {
		t.Errorf("no String:\n%s", names)
	}
}

func TestLineComment(t *testing.T) {
	outs, s := generate(t, `package demo

type Pill int

// enum:"linecomment"
const (
	Placebo Pill = iota // placebo
	Aspirin             // aspirin
	Ibuprofen
)
`)
	if len(s.errs) != 0 {
		t.Fatalf("diagnostics: %v", s.errs)
	}
	got := full(outs[1].Decls[0].(*syntax.FuncDecl).Body)
	if want := `"placebo", "aspirin", "Ibuprofen"`; !strings.Contains(got, want) {
		t.Errorf("table %s does not contain %s", got, want)
	}
}

func TestErrors(t *testing.T) {
	for _, tc := range []struct {
		src, want string
	}{
		{`package demo

type T int

// enum:"bogus"
const (
	A T = iota
)
`, "unknown option"},
		{`package demo

type T int

// enum:""
const (
	A = 1
)
`, "untyped"},
		{`package demo

type T int
type U int

// enum:""
const (
	A T = iota
	B U = 2
)
`, "one type"},
		// A constant shifted by a typed count is untyped (R95).
		{`package demo

type T int

// enum:""
const (
	A T = iota
	B
	Mask = 1<<A | 1<<B
)
`, "Mask is untyped"},
		{`package demo

type T int

// enum:""
const (
	A T = iota
	N = len("ab") + 1
)
`, "N has type int"},
		{`package demo

type T int

// enum:""
const (
	A, B = T(1), 2
)
`, "B is untyped"},
		{`package demo

type T int

// enum:""
const (
	A T = iota
	Less = A < 2
)
`, "Less is untyped"},
		{`package demo

// enum:""
const (
	A Missing = iota
)
`, "not declared"},
		{`package demo

type T string

// enum:""
const (
	A T = "a"
)
`, "not an integer"},
		{`package demo

type T int

// enum:"prefix: A"
const (
	AX T = iota
	X
)
`, "same name"},
		{`package demo

type T int

// enum:""
const (
	A T = iota
)

// enum:""
const (
	B T = 5
)
`, "already has an enum block"},
	} {
		_, s := generate(t, tc.src)
		if len(s.errs) == 0 || !strings.Contains(s.errs[0], tc.want) {
			t.Errorf("diagnostics = %v, want one with %q for\n%s", s.errs, tc.want, tc.src)
		}
	}
}

// The type of a constant follows from its value by the rules of constant
// expressions (R95).
func TestValueTypes(t *testing.T) {
	for _, values := range []string{
		"A T = iota\n\tB = A + 1 + iota\n\tC\n\tD = 1 | B",
		"A = T(1) << 2\n\tB = -A\n\tC = (A | 1)",
		"A, B = T(1), min(3, A)",
		"A = base + 1\n\tB = other",
		"A = later\n\tlater T = 3",
		"A = (T)(1)\n\t_ = A\n\t_",
	} {
		src := "package demo\n\ntype T int\n\nconst base T = 5\n\nconst (\n\tskip = iota\n\tother = base * 2\n)\n\n// enum:\"\"\nconst (\n\t" + values + "\n)\n"
		if outs, s := generate(t, src); len(s.errs) != 0 || len(outs) != 2 {
			t.Errorf("%d outputs, diagnostics %v for\n%s", len(outs), s.errs, src)
		}
	}
}

func TestOptions(t *testing.T) {
	o, err := parseOptions("prefix: Goods, yaml, linecomment")
	if err != nil {
		t.Fatal(err)
	}
	if o != (options{prefix: "Goods", yaml: true, linecomment: true}) {
		t.Errorf("parseOptions = %+v", o)
	}
	for _, bad := range []string{"prefix", "prefix:", "yaml: 1", "json"} {
		if _, err := parseOptions(bad); err == nil {
			t.Errorf("parseOptions(%q) = nil error", bad)
		}
	}
}
