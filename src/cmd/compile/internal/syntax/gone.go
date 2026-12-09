// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package syntax

import (
	"fmt"
	"strings"
)

// GoneKind identifies the contextual declaration form parsed after
// `type X ...`:
//
//	type X entity { ... }
//	type X query  { ... }
//	type X world  { ... }
//	type X bits   { ... }
//
// In .gone files (mode Gone) the words are keywords: they cannot name
// anything, and `type X entity` without '{' is a syntax error (D50). In .go
// files they are ordinary identifiers and the forms above are not recognized.
//
// The parser sets TypeDecl.Gone; the GONE front-end consumes it and is
// responsible for lowering the declaration to plain Go before types2 runs.
type GoneKind uint8

const (
	// GoneNone is a regular Go type declaration.
	GoneNone GoneKind = iota

	// GoneEntity is a GONE entity declaration.
	GoneEntity

	// GoneQuery is a GONE query declaration.
	GoneQuery

	// GoneWorld is a GONE world declaration.
	GoneWorld

	// GoneBits is a GONE bit-field declaration: a struct of C-like bit
	// fields packed into one word, the smallest of uint8, uint16, uint32
	// and uint64 that holds them. The field widths are stored in
	// StructType.TagList as integer literals (see goneBitsField).
	GoneBits
)

// IsGone reports whether k denotes a GONE declaration.
func (k GoneKind) IsGone() bool { return k != GoneNone }

// Keyword returns the contextual keyword for k, or "" for GoneNone.
func (k GoneKind) Keyword() string {
	switch k {
	case GoneEntity:
		return "entity"
	case GoneQuery:
		return "query"
	case GoneWorld:
		return "world"
	case GoneBits:
		return "bits"
	default:
		return ""
	}
}

// String implements fmt.Stringer.
func (k GoneKind) String() string {
	if kw := k.Keyword(); kw != "" {
		return kw
	}
	return "none"
}

// goneKindByKeyword maps the contextual declaration word to a GoneKind.
func goneKindByKeyword(s string) (GoneKind, bool) {
	switch s {
	case "entity":
		return GoneEntity, true
	case "query":
		return GoneQuery, true
	case "world":
		return GoneWorld, true
	case "bits":
		return GoneBits, true
	}
	return GoneNone, false
}

// goneTypeDecl parses `type X entity { ... }` (and query, world, bits) into
// a TypeDecl whose Type is a regular StructType and whose Gone field records
// the declaration kind, and reports whether it did.
//
// It is called in typeDecl where the type would be parsed, and only in .gone
// files (mode Gone): there entity, query, world and bits are keywords, so the
// declaration is recognized by the keyword, before any type is parsed. In .go
// files nothing changes: `type X entity { }` is the usual syntax error.
//
// The call sites are marked in typeDecl (see hooks.manifest).
func (p *parser) goneTypeDecl(d *TypeDecl) bool {
	if p.mode&Gone == 0 || d.Alias || p.tok != _Name {
		return false
	}
	kind, ok := goneKindByKeyword(p.lit)
	if !ok {
		return false
	}
	name := NewName(p.pos(), p.lit)
	p.next() // consume the keyword
	if p.tok != _Lbrace {
		p.syntaxError(fmt.Sprintf("expected { after %s", kind))
		d.Type = p.badExpr()
		p.advance(_Semi, _Rparen)
		return true
	}

	// The body is parsed in every case so that error recovery stays in sync;
	// the forms below are reported but still produce a GONE declaration.
	if p.fnest > 0 {
		// Lowering and generators see only package-level declarations; a
		// local declaration would silently compile as a plain struct.
		p.syntaxErrorAt(name.Pos(), fmt.Sprintf("GONE %s declarations are only allowed at package level", kind))
	} else if len(d.TParamList) > 0 {
		p.syntaxErrorAt(d.TParamList[0].Pos(), fmt.Sprintf("type parameters are not supported on GONE %s declarations", kind))
	}

	st := new(StructType)
	st.pos = name.Pos()
	p.next() // consume '{'
	p.list("GONE type", _Semi, _Rbrace, func() bool {
		if kind == GoneBits {
			p.goneBitsField(st)
		} else {
			p.fieldDecl(st)
		}
		return false
	})

	d.Gone = kind
	d.Type = st
	return true
}

// goneKeyword reports, in .gone files (mode Gone), the use of a GONE keyword
// (entity, query, world, bits) where a name is expected. The parser still
// takes it as a name, so error recovery stays in sync.
//
// The call site is marked in name (see hooks.manifest).
func (p *parser) goneKeyword() {
	if p.mode&Gone == 0 {
		return
	}
	if _, ok := goneKindByKeyword(p.lit); ok {
		p.syntaxError(fmt.Sprintf("%s is a keyword in .gone files and cannot be used as a name", p.lit))
	}
}

// goneBitsField parses one field of a bits declaration:
//
//	BitField = identifier Type [ ":" int_lit ] .
//
// The width, if any, is recorded as the field's tag (an IntLit BasicLit), so
// StructType keeps its usual FieldList/TagList shape and no new node fields
// are needed. Semantic checks (width range, total size, field types) belong
// to the GONE front-end.
func (p *parser) goneBitsField(st *StructType) {
	pos := p.pos()
	if p.tok != _Name {
		p.syntaxError("expected bit field name")
		p.advance(_Semi, _Rbrace)
		return
	}
	name := p.name()
	typ := p.type_()

	var width *BasicLit
	if p.tok == _Colon {
		p.next()
		width = p.oliteral()
		if width == nil || width.Kind != IntLit {
			p.syntaxError("expected integer bit width after ':'")
			p.advance(_Semi, _Rbrace)
			return
		}
	} else if p.tok == _Literal && p.kind == StringLit {
		p.syntaxError("struct tags are not allowed on bit fields")
		p.advance(_Semi, _Rbrace)
		return
	}
	p.addField(st, pos, name, typ, width)
}

// printGoneType prints the body of a GONE declaration as
// `entity { ... }`, `query { ... }`, `world { ... }` or `bits { ... }`.
//
// It mirrors the *StructType case in printer.go; keeping it here avoids
// touching more of the printer than the single call in printNode.
func (p *printer) printGoneType(d *TypeDecl) {
	p.print(_Name, d.Gone.Keyword())

	st, _ := d.Type.(*StructType)
	if st == nil {
		p.print(_Lbrace, _Rbrace)
		return
	}
	if len(st.FieldList) > 0 && p.linebreaks {
		p.print(blank)
	}
	p.print(_Lbrace)
	if len(st.FieldList) > 0 {
		list := p.printFieldList
		if d.Gone == GoneBits {
			list = p.printBitFieldList
		}
		if p.linebreaks {
			p.print(newline, indent)
			list(st.FieldList, st.TagList, _Semi)
			p.print(outdent, newline)
		} else {
			list(st.FieldList, st.TagList, _Semi)
		}
	}
	p.print(_Rbrace)
}

// printBitFieldList prints bits fields one per line as `Name Type : width`.
func (p *printer) printBitFieldList(fields []*Field, tags []*BasicLit, sep token) {
	for i, f := range fields {
		if i > 0 {
			p.print(sep, newline)
		}
		p.printNode(f.Name)
		p.print(blank)
		p.printNode(f.Type)
		if i < len(tags) && tags[i] != nil {
			p.print(blank, _Colon, blank)
			p.printNode(tags[i])
		}
	}
}

// Constructors used by the GONE front-end when it lowers declarations and
// adds runtime imports.
//
// These live in package syntax because only this package may set the
// unexported position fields of syntax nodes.

// NewImportDecl returns a single import declaration.
func NewImportDecl(pos Pos, localPkgName *Name, path *BasicLit) *ImportDecl {
	d := &ImportDecl{
		LocalPkgName: localPkgName,
		Path:         path,
	}
	d.pos = pos
	return d
}

// NewBasicLit returns a literal node. value is the literal text as it appears
// in source, including quotes or backticks.
func NewBasicLit(pos Pos, kind LitKind, value string) *BasicLit {
	lit := &BasicLit{
		Value: value,
		Kind:  kind,
	}
	lit.pos = pos
	return lit
}

// NewSelectorExpr returns an X.Sel expression.
func NewSelectorExpr(pos Pos, x Expr, sel *Name) *SelectorExpr {
	e := &SelectorExpr{
		X:   x,
		Sel: sel,
	}
	e.pos = pos
	return e
}

// NewField returns a struct field or embedded field. A nil name means the
// field is embedded.
func NewField(pos Pos, name *Name, typ Expr) *Field {
	f := &Field{
		Name: name,
		Type: typ,
	}
	f.pos = pos
	return f
}

// SaveComments makes the parser retain source comments in File.Comments.
// It is used for GONE files so annotation generators can read doc tags
// without re-reading or re-parsing the source.
const SaveComments Mode = 1 << 1

// Gone marks a GONE source file (.gone): entity, query, world and bits are
// keywords, type declarations may use them, and //gone: directives are
// recognized. Without it the parser accepts plain Go only, and a //gone:
// comment is an ordinary comment.
const Gone Mode = 1 << 2

// SourceComment is a source comment retained in File.Comments: every
// comment when SaveComments is set, and the //gone: directives of a .gone
// file (mode Gone). Text does not include the // or /* */ delimiters.
type SourceComment struct {
	Pos   Pos
	Text  string
	Blank bool // the comment is the first token on its line (only whitespace precedes it)

	// Directive reports a //gone: directive: a line comment starting with
	// gone: in a .gone file. A /*gone:...*/ block comment and a //gone:
	// comment of a .go file are ordinary comments.
	Directive bool

	// Func is the function declaration a //gone: directive belongs to, by
	// the rule of //go: pragmas: the directive precedes the declaration
	// with only comments and blank lines between, and is not inside
	// another declaration, a function body or a literal. It is nil for a
	// misplaced directive and for other comments.
	Func *FuncDecl
}

// EndLine returns the last source line occupied by the comment.
func (c SourceComment) EndLine() uint {
	return c.Pos.Line() + uint(strings.Count(c.Text, "\n"))
}

// NewStructType returns an empty struct type node at pos.
//
// GONE lowering uses it for world declarations: the listed entity names are
// metadata consumed by the generator, not real struct fields.
func NewStructType(pos Pos) *StructType {
	st := new(StructType)
	st.pos = pos
	return st
}

// NewCompositeLit returns a typ{} composite literal with no elements at pos.
//
// GONE lowering uses it for the none keyword of .gone files: struct{}{}.
func NewCompositeLit(pos Pos, typ Expr) *CompositeLit {
	lit := &CompositeLit{Type: typ, Rbrace: pos}
	lit.pos = pos
	return lit
}

// NewPointerType returns a *T type expression.
func NewPointerType(pos Pos, elem Expr) *Operation {
	op := &Operation{Op: Mul, X: elem}
	op.pos = pos
	return op
}
