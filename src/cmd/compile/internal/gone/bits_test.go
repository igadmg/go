// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"fmt"
	"strings"
	"testing"

	"cmd/compile/internal/syntax"
)

type allErrorsSink struct{ errs []string }

func (s *allErrorsSink) Errorf(pos syntax.Pos, format string, args ...any) {
	s.errs = append(s.errs, fmt.Sprintf(format, args...))
}

// The ecs.Id layout: it must produce exactly the masks of the handwritten
// constants it replaces.
const idBitsSrc = `package p

type Id bits {
	Remote     bool   : 1
	Allocated  bool   : 1
	Stored     bool   : 1
	_          uint8  : 1
	Type       TypeT  : 15
	Generation uint8  : 4
	World      WorldT : 4
	Id         uint64
}
`

func TestLowerBitsLayout(t *testing.T) {
	_, f, spec := lowerOne(t, idBitsSrc)

	type want struct {
		name         string
		width, shift int
		mask         uint64
		bool         bool
	}
	wants := []want{
		{"Remote", 1, 63, 1 << 63, true},
		{"Allocated", 1, 62, 1 << 62, true},
		{"Stored", 1, 61, 1 << 61, true},
		{"_", 1, 60, 1 << 60, false},
		{"Type", 15, 45, (1<<15 - 1) << 45, false},
		{"Generation", 4, 41, 0xF << 41, false},
		{"World", 4, 37, 0xF << 37, false},
		{"Id", 37, 0, 1<<37 - 1, false},
	}
	if len(spec.Bits) != len(wants) {
		t.Fatalf("got %d fields, want %d", len(spec.Bits), len(wants))
	}
	for i, w := range wants {
		got := spec.Bits[i]
		if got.Name != w.name || got.Width != w.width || got.Shift != w.shift || got.Mask() != w.mask || (got.Kind == BitsBool) != w.bool {
			t.Errorf("field %d = {%s w%d s%d %#x bool=%v}, want {%s w%d s%d %#x bool=%v}",
				i, got.Name, got.Width, got.Shift, got.Mask(), got.Kind == BitsBool, w.name, w.width, w.shift, w.mask, w.bool)
		}
	}

	d := f.DeclList[0].(*syntax.TypeDecl)
	if d.Gone != syntax.GoneNone {
		t.Errorf("Gone = %v after lowering, want none", d.Gone)
	}
	st := d.Type.(*syntax.StructType)
	if len(st.FieldList) != 1 || st.FieldList[0].Name.Value != BitsWord || syntax.String(st.FieldList[0].Type) != "uint64" || len(st.TagList) != 0 {
		t.Errorf("lowered type = %s, want struct{ Value uint64 }", syntax.String(d.Type))
	}
	// Bits needs no runtime import.
	if len(f.DeclList) != 1 {
		t.Errorf("lowering added declarations: %d", len(f.DeclList))
	}
	if spec.Kind != syntax.GoneBits {
		t.Errorf("Spec.Kind = %v, want bits", spec.Kind)
	}
}

// The storage word is the smallest unsigned type that holds the fields.
func TestLowerBitsWordSize(t *testing.T) {
	for _, tc := range []struct {
		body   string
		word   string
		shifts []int
	}{
		{"A uint8 : 4\n\tB uint16 : 12", "uint16", []int{12, 0}},
		{"A bool : 1\n\tB uint8", "uint8", []int{7, 0}},
		{"A uint8 : 4\n\t_ uint32", "uint32", []int{28, 0}},
		{"A int8 : 3\n\tB uint8 : 5", "uint8", []int{5, 0}},
		{"A uint64 : 40\n\t_ uint64", "uint64", []int{24, 0}},
	} {
		_, f, spec := lowerOne(t, "package p\n\ntype X bits {\n\t"+tc.body+"\n}\n")
		st := f.DeclList[0].(*syntax.TypeDecl).Type.(*syntax.StructType)
		if got := syntax.String(st.FieldList[0].Type); got != tc.word {
			t.Errorf("%q: word = %s, want %s", tc.body, got, tc.word)
		}
		if want := tc.word[len("uint"):]; fmt.Sprint(spec.BitsSize) != want {
			t.Errorf("%q: BitsSize = %d, want %s", tc.body, spec.BitsSize, want)
		}
		for i, sh := range tc.shifts {
			if spec.Bits[i].Shift != sh {
				t.Errorf("%q: field %d shift = %d, want %d", tc.body, i, spec.Bits[i].Shift, sh)
			}
		}
	}
}

func TestLowerBitsFullWidthField(t *testing.T) {
	_, _, spec := lowerOne(t, "package p\n\ntype W bits {\n\tAll uint64 : 64\n}\n")
	if len(spec.Bits) != 1 || spec.Bits[0].Mask() != ^uint64(0) || spec.Bits[0].Shift != 0 {
		t.Fatalf("Bits = %+v, want one 64-bit field", spec.Bits)
	}
}

func TestLowerBitsErrors(t *testing.T) {
	for _, tc := range []struct {
		body string
		want string
	}{
		{"A uint8 : 0\n\t_ uint64", "width 0 must be an integer in 1..64"},
		{"A uint64 : 65", "width 65 must be an integer in 1..64"},
		{"A uint8 : 9\n\t_ uint64", "9 bits do not fit in uint8"},
		{"A bool : 2\n\t_ uint64", "bool field must be 1 bit wide"},
		{"A float32 : 4\n\t_ uint64", "floating-point type float32 cannot be a bit field"},
		{"A int8 : 9\n\t_ uint64", "9 bits do not fit in int8"},
		{"A uintptr : 4\n\t_ uint64", "platform-sized type uintptr"},
		{"A *T : 4\n\t_ uint64", "type *T cannot be a bit field"},
		{"A uint64\n\tB uint8 : 1", "only the last field may omit the width"},
		{"A uint64 : 64\n\tB uint64", "no bits left"},
		{"A uint64 : 40\n\tB uint64 : 40", "fields use 80 bits, more than 64"},
		{"A uint64 : 40", "fields cover 40 bits; a bits type is 8, 16, 32 or 64 bits wide (add a trailing `_ uint64`"},
		{"A uint8 : 4\n\tB uint8 : 6", "fields cover 10 bits; a bits type is 8, 16, 32 or 64 bits wide (add a trailing `_ uint16`"},
		{"A uint16 : 12\n\t_ uint8", "no bits left in a 8-bit word"},
		{"A uint8 : 4\n\tB Unknown", "the width may be omitted only for"},
		{"A uint8 : 4\n\tA uint8 : 4\n\t_ uint64", "duplicate field A"},
		{"F bool", "fields cover 1 bits; a bits type is 8, 16, 32 or 64 bits wide"},
		{"A uint8 : 8\n\tF bool", "fields cover 9 bits"},
		{"", "no fields"},
	} {
		src := "package p\n\ntype X bits {\n\t" + tc.body + "\n}\n"
		f := mustParse(t, src)
		p := NewPlan([]*syntax.File{f})
		sink := &allErrorsSink{}
		p.Lower(sink)
		if len(sink.errs) == 0 || !strings.Contains(sink.errs[0], tc.want) {
			t.Errorf("%q: errors = %q, want %q", tc.body, sink.errs, tc.want)
			continue
		}
		spec := p.Specs[0]
		if spec.Bits != nil {
			t.Errorf("%q: Bits = %+v, want nil on error", tc.body, spec.Bits)
		}
		// The widths must never reach types2 as struct tags.
		d := f.DeclList[0].(*syntax.TypeDecl)
		if st := d.Type.(*syntax.StructType); len(st.TagList) != 0 || d.Gone != syntax.GoneNone {
			t.Errorf("%q: declaration not lowered after an error: %s", tc.body, syntax.String(d.Type))
		}
	}
}

// DF10: a field type declared in the package is checked as the predeclared
// type it is defined by.
func TestLowerBitsLocalTypes(t *testing.T) {
	const decls = `
type Color uint8
type Wide Color
type Alias = uint16
type S int8
type F float32
type P struct{ X int }
type Ext time.Duration
type Loop1 Loop2
type Loop2 Loop1
`
	for _, tc := range []struct {
		body string
		want string // "" = accepted
	}{
		{"A Color : 8\n\t_ uint64", ""},
		{"A Wide : 8\n\t_ uint64", ""},
		{"A Alias : 16\n\t_ uint64", ""},
		{"A Ext : 12\n\t_ uint64", ""},     // imported: assumed unsigned
		{"A Unknown : 12\n\t_ uint64", ""}, // types2 reports it
		{"A Color : 12\n\t_ uint64", "12 bits do not fit in Color"},
		{"A Wide : 9\n\t_ uint64", "9 bits do not fit in Wide"},
		{"A Alias : 17\n\t_ uint64", "17 bits do not fit in Alias"},
		{"A S : 4\n\t_ uint64", ""}, // signed: sign-extended
		{"A S : 9\n\t_ uint64", "9 bits do not fit in S"},
		{"A F : 4\n\t_ uint64", "floating-point type F (defined as float32)"},
		{"A P : 4\n\t_ uint64", "type P cannot be a bit field"},
		{"A Loop1 : 4\n\t_ uint64", "type Loop1"},
	} {
		src := "package p\n\nimport \"time\"\n\ntype X bits {\n\t" + tc.body + "\n}\n" + decls
		f := mustParse(t, src)
		p := NewPlan([]*syntax.File{f})
		sink := &allErrorsSink{}
		p.Lower(sink)
		got := strings.Join(sink.errs, "\n")
		if tc.want == "" {
			if got != "" || p.Specs[0].Bits == nil {
				t.Errorf("%q: errors = %q, want none", tc.body, got)
			}
			continue
		}
		if !strings.Contains(got, tc.want) {
			t.Errorf("%q: errors = %q, want %q", tc.body, got, tc.want)
		}
	}
}

func TestDumpSchemaBits(t *testing.T) {
	f := mustParse(t, "package p\n\ntype X bits {\n\tA bool : 1\n\tB uint64\n}\n")
	p := NewPlan([]*syntax.File{f})
	var b strings.Builder
	if err := DumpSchema(&b, p); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"bits X", "field A bool : 1", "field B uint64\n"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("schema %q does not contain %q", b.String(), want)
		}
	}
}
