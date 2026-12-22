// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bits

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

func TestMain(m *testing.M) {
	gone.Register(New())
	os.Exit(m.Run())
}

type sink struct{ errs []string }

func (s *sink) Errorf(pos syntax.Pos, format string, args ...any) {
	s.errs = append(s.errs, fmt.Sprintf(format, args...))
}

func plan(t *testing.T, src string) (*gone.Plan, *syntax.File, *sink) {
	t.Helper()
	var firstErr error
	f, err := syntax.Parse(syntax.NewFileBase("bits.gone"), strings.NewReader(src),
		func(err error) {
			if firstErr == nil {
				firstErr = err
			}
		}, nil, syntax.Gone)
	if err == nil {
		err = firstErr
	}
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	p := gone.NewPlan([]*syntax.File{f})
	s := &sink{}
	p.Lower(s)
	return p, f, s
}

func TestGenerate(t *testing.T) {
	p, f, s := plan(t, `package p

import "q"

type Id bits {
	Remote bool    : 1
	_      uint8   : 1
	Seen   Flag    : 1
	Kind   q.Kind  : 5
	Index  uint64
}

type Flag bool
`)
	outs, err := New().Generate(&gone.Context{Files: p.Files, Specs: p.Specs}, s)
	gone.ResolveOutputs(outs)
	if err != nil || len(s.errs) != 0 {
		t.Fatalf("Generate: %v %v", err, s.errs)
	}
	if len(outs) != 1 || outs[0].File != f {
		t.Fatalf("got %d outputs, want 1 for the declaring file", len(outs))
	}

	var got strings.Builder
	for _, d := range outs[0].Decls {
		got.WriteString(syntax.String(d))
		got.WriteString("\n")
	}
	for _, want := range []string{
		"Id_Remote_Bits = 1", "Id_Remote_Shift = 63", "Id_Remote_Mask = 0x8000000000000000",
		"Id_Kind_Bits = 5", "Id_Kind_Shift = 56", "Id_Kind_Mask = 0x1f00000000000000",
		"Id_Index_Bits = 56", "Id_Index_Shift = 0", "Id_Index_Mask = 0xffffffffffffff",
		"func (x Id) GetRemote() bool",
		"func (x Id) SetRemote(v bool) Id",
		"func (x Id) GetSeen() Flag",
		"func (x Id) SetSeen(v Flag) Id",
		// An imported type: both conversions, picked by a folded condition.
		"func (x Id) GetKind() q.Kind { if v := q.Kind(0); v - 1 < v { return q.Kind(int64(uint64(x.Value) << (64 - Id_Kind_Shift - Id_Kind_Bits)) >> (64 - Id_Kind_Bits)) }; return q.Kind((x.Value & Id_Kind_Mask) >> Id_Kind_Shift) }",
		"func (x Id) SetKind(v q.Kind) Id",
		"x.Value = x.Value &^ Id_Kind_Mask | (uint64(v) << Id_Kind_Shift) & Id_Kind_Mask",
		"func (x Id) GetIndex() uint64 { return uint64((x.Value & Id_Index_Mask) >> Id_Index_Shift) }",
	} {
		if !strings.Contains(got.String(), want) {
			t.Errorf("generated code does not contain %q:\n%s", want, got.String())
		}
	}
	// Padding gets neither constants nor accessors.
	if strings.Contains(got.String(), "Id___") || strings.Contains(got.String(), "Get_") {
		t.Errorf("padding produced declarations:\n%s", got.String())
	}
}

// A signed field is sign-extended; the setter converts to the storage word,
// which is the smallest one that holds the fields.
func TestGenerateSignedSmallWord(t *testing.T) {
	p, _, s := plan(t, "package p\n\ntype P bits {\n\tA int8 : 4\n\tB uint16 : 12\n}\n")
	outs, err := New().Generate(&gone.Context{Files: p.Files, Specs: p.Specs}, s)
	gone.ResolveOutputs(outs)
	if err != nil || len(s.errs) != 0 || len(outs) != 1 {
		t.Fatalf("Generate: %v %v", err, s.errs)
	}
	var got strings.Builder
	for _, d := range outs[0].Decls {
		got.WriteString(syntax.String(d))
		got.WriteString("\n")
	}
	for _, want := range []string{
		"P_A_Shift = 12", "P_A_Mask = 0xf000",
		"func (x P) GetA() int8 { return int8(int64(uint64(x.Value) << (64 - P_A_Shift - P_A_Bits)) >> (64 - P_A_Bits)) }",
		"x.Value = x.Value &^ P_A_Mask | (uint16(v) << P_A_Shift) & P_A_Mask",
		"func (x P) GetB() uint16 { return uint16((x.Value & P_B_Mask) >> P_B_Shift) }",
	} {
		if !strings.Contains(got.String(), want) {
			t.Errorf("generated code does not contain %q:\n%s", want, got.String())
		}
	}
	// The getters of non-bool fields are recorded for the check after types2.
	for _, f := range p.Specs[0].Bits {
		if f.Result == nil {
			t.Errorf("field %s: Result not recorded", f.Name)
		}
	}
}

func TestGenerateThroughPlan(t *testing.T) {
	p, f, s := plan(t, "package p\n\ntype F bits {\n\tOn bool : 1\n\tN  uint64\n}\n")
	p.Generate(s)
	if len(s.errs) != 0 {
		t.Fatalf("errors: %v", s.errs)
	}
	var methods []string
	for _, d := range f.DeclList {
		if fd, ok := d.(*syntax.FuncDecl); ok && fd.Recv != nil {
			methods = append(methods, fd.Name.Value)
		}
	}
	if strings.Join(methods, ",") != "GetOn,SetOn,GetN,SetN" {
		t.Errorf("methods = %v, want GetOn,SetOn,GetN,SetN", methods)
	}
}

func TestGenerateSkipsBrokenLayout(t *testing.T) {
	p, _, s := plan(t, "package p\n\ntype F bits {\n\tOn bool : 1\n}\n")
	if len(s.errs) == 0 {
		t.Fatal("no layout error for an incomplete word")
	}
	outs, err := New().Generate(&gone.Context{Files: p.Files, Specs: p.Specs}, s)
	gone.ResolveOutputs(outs)
	if err != nil || len(outs) != 0 {
		t.Errorf("Generate = %d outputs, %v; want none", len(outs), err)
	}
}

func TestGenerateDuplicateConstant(t *testing.T) {
	p, _, s := plan(t, "package p\n\nconst F_On_Mask = 1\n\ntype F bits {\n\tOn bool : 1\n\t_ uint64\n}\n")
	p.Generate(s)
	if len(s.errs) == 0 || !strings.Contains(s.errs[0], "generated F_On_Mask clashes with a declaration of the package") {
		t.Errorf("errors = %v, want a duplicate declaration error", s.errs)
	}
}

// The constants and accessors of a field are at the field's line.
func TestGeneratePositions(t *testing.T) {
	p, _, s := plan(t, "package p\n\ntype X bits {\n\tOn bool : 1\n\tN  uint8 : 3\n\t_  uint8\n}\n")
	outs, err := New().Generate(&gone.Context{Files: p.Files, Specs: p.Specs}, s)
	gone.ResolveOutputs(outs)
	if err != nil || len(s.errs) != 0 || len(outs) != 1 {
		t.Fatalf("Generate: %v %v", err, s.errs)
	}
	for _, d := range outs[0].Decls {
		want := uint(4) // On
		if strings.Contains(syntax.String(d), "X_N_") || strings.Contains(syntax.String(d), "GetN") || strings.Contains(syntax.String(d), "SetN") {
			want = 5
		}
		syntax.Inspect(d, func(n syntax.Node) bool {
			if n == nil {
				return false
			}
			if pos := n.Pos(); pos.RelFilename() != "bits.gone" || pos.RelLine() != want {
				t.Errorf("%T in %s at %s:%d, want bits.gone:%d", n, syntax.String(d), pos.RelFilename(), pos.RelLine(), want)
				return false
			}
			return true
		})
	}
}

// A_B.C and A.B_C would both declare A_B_C_Bits; a generated getter that
// the type already has is a clash too (D71).
func TestGenerateNameClashes(t *testing.T) {
	p, _, s := plan(t, "package p\n\ntype A_B bits {\n\tC uint8 : 4\n\t_ uint8\n}\n\ntype A bits {\n\tB_C uint8 : 4\n\t_ uint8\n}\n\ntype G bits {\n\tN uint8\n}\n\nfunc (g G) GetN() uint8 { return 0 }\n")
	outs, err := New().Generate(&gone.Context{Files: p.Files, Specs: p.Specs}, s)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(s.errs, "\n")
	for _, want := range []string{
		"generated A_B_C_Bits clashes with the one generated for A",
		"bits: G.N: generated GetN clashes with a method of G",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("errors do not contain %q:\n%s", want, all)
		}
	}
	if len(outs) != 1 {
		t.Errorf("%d outputs, want only A_B's", len(outs))
	}
}

// A field type named like the receiver x or the parameter v stays the
// package's type after the locals are renamed (R31).
func TestGenerateFieldTypeNamedLikeLocal(t *testing.T) {
	p, f, s := plan(t, "package p\n\ntype x uint8\n\ntype v uint8\n\ntype F bits {\n\tA x : 4\n\tB v : 4\n}\n")
	p.Generate(s)
	if len(s.errs) != 0 {
		t.Fatalf("errors: %v", s.errs)
	}
	var b strings.Builder
	var decls []syntax.Decl
	for _, d := range f.DeclList {
		if fd, ok := d.(*syntax.FuncDecl); ok && fd.Recv != nil {
			decls = append(decls, d)
		}
	}
	if err := gone.DumpGenerated(&b, decls); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		"GetA() x { return x((",
		"SetA(_gone_bits_v x) F",
		"GetB() v { return v((",
		"SetB(_gone_bits_v v) F",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, gone.OuterPrefix) {
		t.Errorf("an Outer mark is left:\n%s", out)
	}
}
