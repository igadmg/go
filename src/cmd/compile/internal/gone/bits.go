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
// It is exported so that encoders that only see exported fields (gob) keep
// working, and so that handwritten code can still reach the raw word.
const BitsWord = "Value"

// bitsWordBits is the size of the storage word in bits.
const bitsWordBits = 64

// BitField is one field of a bits declaration after layout.
//
// Fields are packed from the most significant bit down: the first field
// occupies the highest bits of the word, the last field ends at Shift.
type BitField struct {
	Name  string      // field name; "_" for padding
	Type  syntax.Expr // declared field type
	Width int         // width in bits, 1..64
	Shift int         // position of the least significant bit
	Bool  bool        // the field type is the predeclared bool
	Pos   syntax.Pos
}

// Padding reports whether f only reserves bits and gets no accessors.
func (f BitField) Padding() bool { return f.Name == "_" }

// Mask returns the field mask in place (already shifted).
func (f BitField) Mask() uint64 {
	if f.Width >= bitsWordBits {
		return ^uint64(0)
	}
	return (uint64(1)<<f.Width - 1) << f.Shift
}

// unsignedBits are the predeclared types accepted as bit-field types, with
// their size. A type declared in the package is followed to the predeclared
// type it is defined by and checked as that type (DF10). Imported types are
// accepted and assumed to be unsigned integers: the generated getters
// convert the extracted bits with T(...), so the type checker rejects
// non-integer types, but a signed type would not be sign-extended.
var unsignedBits = map[string]int{
	"uint":   64,
	"uint8":  8,
	"byte":   8,
	"uint16": 16,
	"uint32": 32,
	"uint64": 64,
}

// rejectedBitTypes are predeclared types that cannot hold a bit field.
var rejectedBitTypes = map[string]string{
	"int":        "signed",
	"int8":       "signed",
	"int16":      "signed",
	"int32":      "signed",
	"int64":      "signed",
	"rune":       "signed",
	"uintptr":    "platform-sized",
	"float32":    "floating-point",
	"float64":    "floating-point",
	"complex64":  "complex",
	"complex128": "complex",
	"string":     "string",
	"any":        "interface",
	"error":      "interface",
}

// bitsLayout checks the body of a bits declaration and computes its layout.
//
// Rules:
//   - one name per field; "_" reserves bits and gets no accessors;
//   - a width is an integer literal 1..64 and must fit the field type;
//   - bool fields are one bit wide;
//   - only the last field may omit the width; it takes the remaining bits;
//   - the fields must cover the 64-bit word exactly, so the position of every
//     field is explicit in the source (use a trailing `_ uint64` to leave the
//     low bits unused).
//
// All problems are reported; ok is false if there was any.
//
// types are the type declarations of the package by name (packageTypes),
// used to follow a field type declared in the package to a predeclared one.
func bitsLayout(spec *Spec, types map[string]*syntax.TypeDecl, sink Sink) (fields []BitField, ok bool) {
	st := spec.Struct
	ok = true
	fail := func(pos syntax.Pos, format string, args ...any) {
		goneErrorf(sink, pos, "GONE bits %s: "+format, append([]any{spec.Name()}, args...)...)
		ok = false
	}

	if len(st.FieldList) == 0 {
		fail(spec.Pos(), "no fields")
		return nil, false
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

		maxWidth := bitsWordBits
		switch t := f.Type.(type) {
		case *syntax.Name:
			basic, unchecked, found := bitsUnderlying(types, t.Value)
			typ := t.Value
			if basic != t.Value {
				typ = fmt.Sprintf("%s (defined as %s)", t.Value, basic)
			}
			switch {
			case unchecked:
				// An imported type, or not a type of this package; assumed
				// to be an unsigned integer, as an imported field type.
			case !found:
				fail(f.Pos(), "field %s: type %s cannot be a bit field (use bool or an unsigned integer type)", name, typ)
				continue
			case basic == "bool":
				bf.Bool = true
				maxWidth = 1
			default:
				if n, ok := unsignedBits[basic]; ok {
					maxWidth = n
				} else if why, ok := rejectedBitTypes[basic]; ok {
					fail(f.Pos(), "field %s: %s type %s cannot be a bit field (use an unsigned integer type)", name, why, typ)
					continue
				}
			}
		case *syntax.SelectorExpr:
			// Imported type; assumed to be an unsigned integer.
		default:
			fail(f.Pos(), "field %s: type %s cannot be a bit field (use bool or an unsigned integer type)", name, syntax.String(f.Type))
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
			bf.Width = bitsWordBits - used
			if bf.Width <= 0 {
				fail(f.Pos(), "field %s: no bits left for a field without width", name)
				continue
			}
		} else {
			w, err := strconv.ParseUint(lit.Value, 0, 64)
			if lit.Kind != syntax.IntLit || err != nil || w == 0 || w > bitsWordBits {
				fail(lit.Pos(), "field %s: width %s must be an integer in 1..%d", name, lit.Value, bitsWordBits)
				continue
			}
			bf.Width = int(w)
		}
		if bf.Width > maxWidth {
			if bf.Bool {
				fail(f.Pos(), "field %s: bool field must be 1 bit wide, not %d", name, bf.Width)
			} else {
				fail(f.Pos(), "field %s: %d bits do not fit in %s", name, bf.Width, syntax.String(f.Type))
			}
			continue
		}

		used += bf.Width
		if used > bitsWordBits {
			fail(f.Pos(), "field %s: fields use %d bits, more than %d", name, used, bitsWordBits)
			return nil, false
		}
		bf.Shift = bitsWordBits - used
		fields = append(fields, bf)
	}
	if ok && used != bitsWordBits {
		fail(spec.Pos(), "fields cover %d of %d bits (add a trailing `_ uint64` field to leave the low bits unused)", used, bitsWordBits)
	}
	if !ok {
		return nil, false
	}
	return fields, true
}

// packageTypes returns the type declarations of files by name.
func packageTypes(files []*syntax.File) map[string]*syntax.TypeDecl {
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
	seen := make(map[string]bool)
	for !seen[name] {
		seen[name] = true
		td := types[name]
		if td == nil {
			if name == "bool" {
				return name, false, true
			}
			_, unsigned := unsignedBits[name]
			_, rejected := rejectedBitTypes[name]
			return name, !unsigned && !rejected, true
		}
		if td.Gone.IsGone() || len(td.TParamList) > 0 {
			return name, false, false
		}
		switch t := syntax.Unparen(td.Type).(type) {
		case *syntax.Name:
			name = t.Value
		case *syntax.SelectorExpr:
			return name, true, true
		default:
			return name, false, false
		}
	}
	return name, false, false
}

// lowerBits replaces the body of a bits declaration with the storage word:
//
//	type Id struct { Value uint64 }
//
// The accessors and constants are emitted by the bits generator from
// Spec.Bits. No runtime import is needed.
func lowerBits(spec *Spec, types map[string]*syntax.TypeDecl, sink Sink) {
	// On a layout error Spec.Bits stays nil and no accessors are generated,
	// but the body is still replaced: the field widths live in TagList and
	// must never reach types2 as struct tags.
	if fields, ok := bitsLayout(spec, types, sink); ok {
		spec.Bits = fields
	}

	pos := spec.Pos()
	st := syntax.NewStructType(pos)
	st.FieldList = []*syntax.Field{
		syntax.NewField(pos, syntax.NewName(pos, BitsWord), syntax.NewName(pos, "uint64")),
	}
	spec.Decl.Type = st
	spec.Decl.Gone = syntax.GoneNone
}
