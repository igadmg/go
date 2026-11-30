// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package bits generates accessors for GONE bit-field declarations.
//
// Lowering turns
//
//	type Id bits {
//		Remote bool   : 1
//		Type   TypeT  : 15
//		Index  uint64
//	}
//
// into `type Id struct{ Value uint64 }` and records the layout in
// gone.Spec.Bits. For every field except the "_" padding this generator
// emits, in the file of the declaration:
//
//	const (
//		IdTypeBits  = 15                 // width
//		IdTypeShift = 48                 // position of the lowest bit
//		IdTypeMask  = 0x7fff000000000000 // mask in place
//	)
//	func (x Id) GetType() TypeT
//	func (x Id) SetType(v TypeT) Id
//
// Accessors use value receivers; setters return the updated copy, like the
// handwritten ecs.Id methods they replace. Setters truncate the value to the
// field width, as C bit fields do. Getters convert the extracted bits with
// T(...), so a field type must be bool or an unsigned integer type (named
// types are not sign-extended).
package bits

import (
	"fmt"
	"strings"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// Generator implements gone.Generator for bits declarations.
type Generator struct{}

// New returns the bits generator.
func New() *Generator { return &Generator{} }

func (*Generator) Name() string { return "bits" }

func (*Generator) Modes() gone.Mode { return gone.ModeSyntax }

func (*Generator) Applicable([]*syntax.File) bool { return false }

func (*Generator) NeedsTypes() bool { return false }

func (*Generator) Generate(ctx *gone.Context, sink gone.Sink) ([]gone.Output, error) {
	var outputs []gone.Output
	for _, spec := range ctx.Specs {
		if spec == nil || spec.Kind != syntax.GoneBits || spec.Bits == nil || spec.File == nil {
			continue
		}
		src := Render(spec)
		decls, err := gone.ParseGenerated(src)
		if err != nil {
			return nil, fmt.Errorf("bits: generated accessors for %s: %w", spec.Name(), err)
		}
		outputs = append(outputs, gone.Output{File: spec.File, Decls: decls})
	}
	return outputs, nil
}

// Render returns the generated source for one bits declaration.
func Render(spec *gone.Spec) string {
	typ := spec.Name()
	word := "x." + gone.BitsWord

	var b strings.Builder
	pkg := "p"
	if spec.File != nil && spec.File.PkgName != nil {
		pkg = spec.File.PkgName.Value
	}
	fmt.Fprintf(&b, "package %s\n\n", pkg)

	for _, f := range spec.Bits {
		if f.Padding() {
			continue
		}
		c := typ + f.Name
		line(f.Pos, &b)
		fmt.Fprintf(&b, "const (\n\t%sBits = %d\n\t%sShift = %d\n\t%sMask = %#x\n)\n\n",
			c, f.Width, c, f.Shift, c, f.Mask())
	}

	for _, f := range spec.Bits {
		if f.Padding() {
			continue
		}
		mask := typ + f.Name + "Mask"
		shift := typ + f.Name + "Shift"
		ft := syntax.String(f.Type)

		line(f.Pos, &b)
		if f.Bool {
			fmt.Fprintf(&b, "func (x %s) Get%s() bool { return %s&%s != 0 }\n\n", typ, f.Name, word, mask)
		} else {
			fmt.Fprintf(&b, "func (x %s) Get%s() %s { return %s((%s & %s) >> %s) }\n\n", typ, f.Name, ft, ft, word, mask, shift)
		}

		line(f.Pos, &b)
		if f.Bool {
			fmt.Fprintf(&b, "func (x %s) Set%s(v bool) %s {\n\tif v {\n\t\t%s |= %s\n\t} else {\n\t\t%s &^= %s\n\t}\n\treturn x\n}\n\n",
				typ, f.Name, typ, word, mask, word, mask)
		} else {
			fmt.Fprintf(&b, "func (x %s) Set%s(v %s) %s {\n\t%s = %s&^%s | (uint64(v)<<%s)&%s\n\treturn x\n}\n\n",
				typ, f.Name, ft, typ, word, word, mask, shift, mask)
		}
	}
	return b.String()
}

// line points the following generated declaration at pos, so diagnostics in
// generated code name the bits field that produced it.
func line(pos syntax.Pos, b *strings.Builder) {
	if !pos.IsKnown() || pos.Base() == nil {
		return
	}
	name := pos.RelFilename()
	if name == "" {
		return
	}
	fmt.Fprintf(b, "//line %s:%d\n", name, pos.Line())
}
