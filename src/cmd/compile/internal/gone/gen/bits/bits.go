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
// into `type Id struct{ Value uint64 }` (the smallest unsigned word that
// holds the fields: uint8, uint16, uint32 or uint64) and records the layout
// in gone.Spec.Bits. For every field except the "_" padding this generator
// emits, in the file of the declaration:
//
//	const (
//		Id_Type_Bits  = 15                 // width
//		Id_Type_Shift = 48                 // position of the lowest bit
//		Id_Type_Mask  = 0x7fff000000000000 // mask in place
//	)
//	func (x Id) GetType() TypeT
//	func (x Id) SetType(v TypeT) Id
//
// The constants join the type and field names with "_" (D71). A generated
// name that is already a name of the package, a method the type already
// has, or a name generated for another field (A_B.C and A.B_C) is an error
// at the field.
//
// Accessors use value receivers; setters return the updated copy, like the
// handwritten ecs.Id methods they replace. Setters truncate the value to the
// field width, as C bit fields do. Getters zero-extend an unsigned field and
// sign-extend a signed one. For an imported field type, unknown before type
// checking, the getter has both forms behind a condition on T that the
// compiler folds; the compiler then checks that T is an integer type that
// holds the field (gone.CheckBitsType).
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
	names := packageNames(ctx.Files)
	generated := make(map[string]string) // generated constant -> Type.Field
	for _, spec := range ctx.Specs {
		if spec == nil || spec.Kind != syntax.GoneBits || spec.Bits == nil || spec.File == nil {
			continue
		}
		if !checkNames(spec, names, generated, sink) {
			continue
		}
		src := Render(spec)
		decls, err := gone.ParseGenerated(src)
		if err != nil {
			return nil, fmt.Errorf("bits: generated accessors for %s: %w", spec.Name(), err)
		}
		recordResults(spec, decls)
		outputs = append(outputs, gone.Output{File: spec.File, Decls: decls})
	}
	return outputs, nil
}

// recordResults points BitField.Result of every field at the result type of
// its generated getter, for the check after types2.
func recordResults(spec *gone.Spec, decls []syntax.Decl) {
	getters := make(map[string]syntax.Expr)
	for _, d := range decls {
		fd, ok := d.(*syntax.FuncDecl)
		if !ok || fd.Recv == nil || fd.Type == nil || len(fd.Type.ResultList) != 1 {
			continue
		}
		getters[fd.Name.Value] = fd.Type.ResultList[0].Type
	}
	for i := range spec.Bits {
		f := &spec.Bits[i]
		if !f.Padding() && f.Kind != gone.BitsBool {
			f.Result = getters["Get"+f.Name]
		}
	}
}

// Render returns the generated source for one bits declaration.
func Render(spec *gone.Spec) string {
	typ := spec.Name()
	word := "x." + gone.BitsWord
	size := spec.BitsSize
	if size == 0 {
		size = 64
	}
	wordType := fmt.Sprintf("uint%d", size)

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
		bits, shift, mask := constNames(typ, f.Name)
		line(f.Pos, &b)
		fmt.Fprintf(&b, "const (\n\t%s = %d\n\t%s = %d\n\t%s = %#x\n)\n\n",
			bits, f.Width, shift, f.Shift, mask, f.Mask())
	}

	for _, f := range spec.Bits {
		if f.Padding() {
			continue
		}
		bits, shift, mask := constNames(typ, f.Name)
		ft := syntax.String(f.Type)

		// The field's top bit moved to bit 63, then shifted back down
		// arithmetically.
		signed := fmt.Sprintf("%s(int64(uint64(%s)<<(64-%s-%s)) >> (64 - %s))", ft, word, shift, bits, bits)
		unsigned := fmt.Sprintf("%s((%s & %s) >> %s)", ft, word, mask, shift)

		line(f.Pos, &b)
		switch f.Kind {
		case gone.BitsBool:
			fmt.Fprintf(&b, "func (x %s) Get%s() bool { return %s&%s != 0 }\n\n", typ, f.Name, word, mask)
		case gone.BitsSigned:
			fmt.Fprintf(&b, "func (x %s) Get%s() %s { return %s }\n\n", typ, f.Name, ft, signed)
		case gone.BitsUnchecked:
			// v-1 < v holds for a signed T only; the condition is a
			// constant after inlining and is folded away.
			fmt.Fprintf(&b, "func (x %s) Get%s() %s {\n\tif v := %s(0); v-1 < v {\n\t\treturn %s\n\t}\n\treturn %s\n}\n\n",
				typ, f.Name, ft, ft, signed, unsigned)
		default:
			fmt.Fprintf(&b, "func (x %s) Get%s() %s { return %s }\n\n", typ, f.Name, ft, unsigned)
		}

		line(f.Pos, &b)
		if f.Kind == gone.BitsBool {
			fmt.Fprintf(&b, "func (x %s) Set%s(v bool) %s {\n\tif v {\n\t\t%s |= %s\n\t} else {\n\t\t%s &^= %s\n\t}\n\treturn x\n}\n\n",
				typ, f.Name, typ, word, mask, word, mask)
		} else {
			fmt.Fprintf(&b, "func (x %s) Set%s(v %s) %s {\n\t%s = %s&^%s | (%s(v)<<%s)&%s\n\treturn x\n}\n\n",
				typ, f.Name, ft, typ, word, word, mask, wordType, shift, mask)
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

// constNames returns the names of the width, shift and mask constants of
// field of typ.
func constNames(typ, field string) (bits, shift, mask string) {
	c := typ + "_" + field + "_"
	return c + "Bits", c + "Shift", c + "Mask"
}

// pkgNames are the names a package declares: top-level names, and the
// methods declared on each type.
type pkgNames struct {
	top     map[string]bool
	methods map[string]map[string]bool // receiver base type -> method names
}

func packageNames(files []*syntax.File) pkgNames {
	n := pkgNames{top: make(map[string]bool), methods: make(map[string]map[string]bool)}
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			switch d := d.(type) {
			case *syntax.FuncDecl:
				if d.Recv == nil {
					n.top[d.Name.Value] = true
					continue
				}
				if recv := recvBase(d.Recv.Type); recv != "" {
					if n.methods[recv] == nil {
						n.methods[recv] = make(map[string]bool)
					}
					n.methods[recv][d.Name.Value] = true
				}
			case *syntax.TypeDecl:
				n.top[d.Name.Value] = true
			case *syntax.VarDecl:
				for _, name := range d.NameList {
					n.top[name.Value] = true
				}
			case *syntax.ConstDecl:
				for _, name := range d.NameList {
					n.top[name.Value] = true
				}
			}
		}
	}
	return n
}

// recvBase returns the name of the receiver's base type: T of *T or T[P].
func recvBase(t syntax.Expr) string {
	for {
		switch x := t.(type) {
		case *syntax.ParenExpr:
			t = x.X
		case *syntax.Operation:
			if x.Y != nil {
				return ""
			}
			t = x.X
		case *syntax.IndexExpr:
			t = x.X
		case *syntax.Name:
			return x.Value
		default:
			return ""
		}
	}
}

// checkNames reports the generated names of spec that are taken: by a
// name of the package, a method of the type, or a constant generated for
// another field (A_B.C and A.B_C). It records the constants of spec and
// reports whether all names are free.
func checkNames(spec *gone.Spec, names pkgNames, generated map[string]string, sink gone.Sink) bool {
	typ := spec.Name()
	ok := true
	clash := func(f gone.BitField, name, with string) {
		ok = false
		if sink != nil {
			sink.Errorf(f.Pos, "bits: %s.%s: generated %s clashes with %s; rename the field (D71)", typ, f.Name, name, with)
		}
	}
	for _, f := range spec.Bits {
		if f.Padding() {
			continue
		}
		bits, shift, mask := constNames(typ, f.Name)
		for _, c := range []string{bits, shift, mask} {
			if names.top[c] {
				clash(f, c, "a declaration of the package")
				break
			}
			if generated[c] != "" {
				clash(f, c, "the one generated for "+generated[c])
				break
			}
			generated[c] = typ + "." + f.Name
		}
		for _, m := range []string{"Get" + f.Name, "Set" + f.Name} {
			if names.methods[typ][m] {
				clash(f, m, "a method of "+typ)
			}
		}
	}
	return ok
}
