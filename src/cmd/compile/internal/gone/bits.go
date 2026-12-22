// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"fmt"
	"strconv"

	"cmd/compile/internal/syntax"
)

// BitsWord is the name of the single field of a lowered bits type:
//
//	type Id bits { ... }  →  type Id struct { Value uint64 }
//
// The word is the smallest of uint8, uint16, uint32 and uint64 that holds
// the fields (Spec.BitsSize). It is exported so that encoders that only see
// exported fields (gob) keep working, and so that handwritten code can still
// reach the raw word.
const BitsWord = "Value"

// bitsMaxBits is the size of the largest storage word in bits.
const bitsMaxBits = 64

// BitsKind is how the accessors of a bit field convert its value.
type BitsKind int

const (
	BitsUnsigned  BitsKind = iota // unsigned integer: zero-extended
	BitsSigned                    // signed integer: sign-extended
	BitsBool                      // bool, one bit
	BitsUnchecked                 // imported type: the compiler picks the conversion, CheckBitsType checks it
)

// BitField is one field of a bits declaration after layout.
//
// Fields are packed from the most significant bit down: the first field
// occupies the highest bits of the word, the last field ends at Shift.
type BitField struct {
	Name  string      // field name; "_" for padding
	Type  syntax.Expr // declared field type
	Width int         // width in bits, 1..64
	Shift int         // position of the least significant bit
	Kind  BitsKind
	Pos   syntax.Pos

	// Result is the result type of the generated getter, set by the bits
	// generator. The compiler checks its type after types2
	// (CheckBitsType): an imported field type is known only then.
	Result syntax.Expr
}

// Padding reports whether f only reserves bits and gets no accessors.
func (f BitField) Padding() bool { return f.Name == "_" }

// Mask returns the field mask in place (already shifted).
func (f BitField) Mask() uint64 {
	if f.Width >= bitsMaxBits {
		return ^uint64(0)
	}
	return (uint64(1)<<f.Width - 1) << f.Shift
}

// unsignedBits and signedBits are the predeclared integer types accepted as
// bit-field types, with their size. A type declared in the package is
// followed to the predeclared type it is defined by and checked as that type
// (DF10). An imported type is checked after types2 (CheckBitsType).
var unsignedBits = map[string]int{
	"uint":   64,
	"uint8":  8,
	"byte":   8,
	"uint16": 16,
	"uint32": 32,
	"uint64": 64,
}

var signedBits = map[string]int{
	"int":   64,
	"int8":  8,
	"int16": 16,
	"int32": 32,
	"int64": 64,
	"rune":  32,
}

// rejectedBitTypes are predeclared types that cannot hold a bit field.
var rejectedBitTypes = map[string]string{
	"uintptr":    "platform-sized",
	"float32":    "floating-point",
	"float64":    "floating-point",
	"complex64":  "complex",
	"complex128": "complex",
	"string":     "string",
	"any":        "interface",
	"error":      "interface",
}

// bitsWordSize returns the smallest storage word size (8, 16, 32, 64) that
// holds n bits, or 0 if n > 64.
func bitsWordSize(n int) int {
	for _, w := range []int{8, 16, 32, 64} {
		if n <= w {
			return w
		}
	}
	return 0
}

// bitsLayout checks the body of a bits declaration and computes its layout.
//
// Rules:
//   - one name per field; "_" reserves bits and gets no accessors;
//   - a field type is bool, an integer type (a signed field is
//     sign-extended), or a type defined by one;
//   - a width is an integer literal 1..64 and must fit the field type;
//   - bool fields are one bit wide;
//   - only the last field may omit the width; it takes the rest of a word as
//     large as its type (`_ uint64` after 4 bits takes 60 bits, `_ uint16`
//     takes 12);
//   - the fields cover the storage word exactly, and the word is 8, 16, 32 or
//     64 bits wide, so the position of every field is explicit in the source.
//
// All problems are reported; ok is false if there was any. size is the
// storage word size in bits.
//
// types are the type declarations of the package by name (PackageTypes),
// used to follow a field type declared in the package to a predeclared one.
func bitsLayout(spec *Spec, types map[string]*syntax.TypeDecl, sink Sink) (fields []BitField, size int, ok bool) {
	st := spec.Struct
	ok = true
	fail := func(pos syntax.Pos, format string, args ...any) {
		goneErrorf(sink, pos, "GONE bits %s: "+format, append([]any{spec.Name()}, args...)...)
		ok = false
	}

	if len(st.FieldList) == 0 {
		fail(spec.Pos(), "no fields")
		return nil, 0, false
	}

	seen := make(map[string]bool)
	used := 0
	for i, f := range st.FieldList {
		if f == nil || f.Name == nil {
			fail(spec.Pos(), "field %d has no name", i)
			continue
		}
		name := f.Name.Value
		if name != "_" {
			if seen[name] {
				fail(f.Pos(), "duplicate field %s", name)
			}
			seen[name] = true
		}

		bf := BitField{Name: name, Type: f.Type, Pos: f.Pos()}

		maxWidth := 0 // size of the field type in bits; 0 if not known yet
		switch t := f.Type.(type) {
		case *syntax.Name:
			basic, unchecked, found := bitsUnderlying(types, t.Value)
			typ := t.Value
			if basic != t.Value {
				typ = fmt.Sprintf("%s (defined as %s)", t.Value, basic)
			}
			switch {
			case unchecked:
				// An imported type, or not a type of this package (types2
				// reports an unknown name): checked after types2.
				bf.Kind = BitsUnchecked
			case !found:
				fail(f.Pos(), "field %s: type %s cannot be a bit field (use bool or an integer type)", name, typ)
				continue
			case basic == "bool":
				bf.Kind = BitsBool
				maxWidth = 1
			default:
				if n, ok := unsignedBits[basic]; ok {
					maxWidth = n
				} else if n, ok := signedBits[basic]; ok {
					bf.Kind = BitsSigned
					maxWidth = n
				} else if why, ok := rejectedBitTypes[basic]; ok {
					fail(f.Pos(), "field %s: %s type %s cannot be a bit field (use bool or an integer type)", name, why, typ)
					continue
				}
			}
		case *syntax.SelectorExpr:
			bf.Kind = BitsUnchecked
		default:
			fail(f.Pos(), "field %s: type %s cannot be a bit field (use bool or an integer type)", name, syntax.String(f.Type))
			continue
		}

		var lit *syntax.BasicLit
		if i < len(st.TagList) {
			lit = st.TagList[i]
		}
		if lit == nil {
			if i != len(st.FieldList)-1 {
				fail(f.Pos(), "field %s: only the last field may omit the width", name)
				continue
			}
			if maxWidth == 0 {
				fail(f.Pos(), "field %s: the width may be omitted only for a predeclared type or a type of this package", name)
				continue
			}
			if bf.Kind == BitsBool {
				bf.Width = 1 // the word comes from the sum of the widths
			} else {
				size = maxWidth
				bf.Width = size - used
				if bf.Width <= 0 {
					fail(f.Pos(), "field %s: no bits left in a %d-bit word", name, size)
					continue
				}
			}
		} else {
			w, err := strconv.ParseUint(lit.Value, 0, 64)
			if lit.Kind != syntax.IntLit || err != nil || w == 0 || w > bitsMaxBits {
				fail(lit.Pos(), "field %s: width %s must be an integer in 1..%d", name, lit.Value, bitsMaxBits)
				continue
			}
			bf.Width = int(w)
		}
		if maxWidth != 0 && bf.Width > maxWidth {
			if bf.Kind == BitsBool {
				fail(f.Pos(), "field %s: bool field must be 1 bit wide, not %d", name, bf.Width)
			} else {
				fail(f.Pos(), "field %s: %d bits do not fit in %s", name, bf.Width, syntax.String(f.Type))
			}
			continue
		}

		used += bf.Width
		if used > bitsMaxBits {
			fail(f.Pos(), "field %s: fields use %d bits, more than %d", name, used, bitsMaxBits)
			return nil, 0, false
		}
		fields = append(fields, bf)
	}
	if !ok {
		return nil, 0, false
	}
	if size == 0 {
		size = bitsWordSize(used)
		if size != used {
			fail(spec.Pos(), "fields cover %d bits; a bits type is 8, 16, 32 or 64 bits wide (add a trailing `_ uint%d` field to leave the low bits unused)", used, size)
			return nil, 0, false
		}
	}
	// Pack from the most significant bit down.
	top := size
	for i := range fields {
		top -= fields[i].Width
		fields[i].Shift = top
	}
	return fields, size, true
}

// FollowType follows name through types, the type declarations of a package,
// as long as a type is defined by the name of another one: type Color uint8
// leads from Color to uint8. It returns the name that is not declared there,
// predeclared or unknown, or "" and the last declaration: of a type defined
// by something else than a name, or on a cycle.
func FollowType(types map[string]*syntax.TypeDecl, name string) (basic string, last *syntax.TypeDecl) {
	seen := make(map[string]bool)
	for {
		td := types[name]
		if td == nil {
			return name, nil
		}
		n, ok := syntax.Unparen(td.Type).(*syntax.Name)
		if !ok || td.Gone.IsGone() || len(td.TParamList) > 0 || seen[name] {
			return "", td
		}
		seen[name] = true
		name = n.Value
	}
}

// PackageTypes returns the type declarations of files by name.
func PackageTypes(files []*syntax.File) map[string]*syntax.TypeDecl {
	types := make(map[string]*syntax.TypeDecl)
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, d := range f.DeclList {
			if td, ok := d.(*syntax.TypeDecl); ok && td.Name != nil {
				types[td.Name.Value] = td
			}
		}
	}
	return types
}

// bitsUnderlying follows name through the type declarations of the package
// to the predeclared type it is defined by: type Color uint8 gives uint8.
// unchecked is set when the chain ends in an imported type or in a name that
// is neither declared in the package nor predeclared (types2 reports it).
// found is false for a type that is not defined by a type name (a struct, a
// pointer, a GONE declaration) and for a cycle.
func bitsUnderlying(types map[string]*syntax.TypeDecl, name string) (basic string, unchecked, found bool) {
	basic, last := FollowType(types, name)
	if last != nil {
		_, imported := syntax.Unparen(last.Type).(*syntax.SelectorExpr)
		return last.Name.Value, imported, imported
	}
	_, unsigned := unsignedBits[basic]
	_, signed := signedBits[basic]
	_, rejected := rejectedBitTypes[basic]
	return basic, basic != "bool" && !unsigned && !signed && !rejected, true
}

// lowerBits replaces the body of a bits declaration with the storage word:
//
//	type Id struct { Value uint64 }
//
// The word is the smallest unsigned integer type that holds the fields
// (Spec.BitsSize). The accessors and constants are emitted by the bits
// generator from Spec.Bits. No runtime import is needed.
func lowerBits(spec *Spec, types map[string]*syntax.TypeDecl, sink Sink) {
	// On a layout error Spec.Bits stays nil and no accessors are generated,
	// but the body is still replaced: the field widths live in TagList and
	// must never reach types2 as struct tags.
	size := bitsMaxBits
	if fields, n, ok := bitsLayout(spec, types, sink); ok {
		spec.Bits = fields
		spec.BitsSize = n
		size = n
	}

	pos := spec.Pos()
	st := syntax.NewStructType(pos)
	st.FieldList = []*syntax.Field{
		syntax.NewField(pos, syntax.NewName(pos, BitsWord), syntax.NewName(pos, fmt.Sprintf("uint%d", size))),
	}
	spec.Decl.Type = st
	spec.Decl.Gone = syntax.GoneNone
}

// BitsTypeInfo describes the type of a bit field after type checking, for
// CheckBitsType. The compiler fills it from types2.
type BitsTypeInfo struct {
	Type     string // the type as types2 prints it
	Integer  bool   // the underlying type is an integer type
	Platform bool   // the underlying type is uintptr
	Size     int    // size in bits of an integer type
	What     string // what a non-integer underlying type is ("floating-point", ...)
}

// CheckBitsType checks the type of bit field f of spec once types2 knows
// it. The layout checks the types of this package (DF10); an imported type
// is known only here. The generated accessors compile for any numeric type,
// so without this check a floating-point field would silently lose its
// fraction.
func CheckBitsType(spec *Spec, f BitField, t BitsTypeInfo, sink Sink) {
	fail := func(format string, args ...any) {
		goneErrorf(sink, f.Pos, "GONE bits %s: field %s: "+format, append([]any{spec.Name(), f.Name}, args...)...)
	}
	switch {
	case t.Platform:
		fail("platform-sized type %s cannot be a bit field (use bool or an integer type)", t.Type)
	case !t.Integer:
		fail("%s type %s cannot be a bit field (use bool or an integer type)", t.What, t.Type)
	case f.Width > t.Size:
		fail("%d bits do not fit in %s", f.Width, t.Type)
	}
}
