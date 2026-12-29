// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gonetext finds what is not Go in the text of a .gone file, for the
// tools that work on the text with go/parser: gofmt, cover and gonepls.
//
// gonepls is of another module, which has a copy: tools/internal/gonetext. A
// test there compares them.
package gonetext

import (
	"bytes"
	"errors"
	"go/scanner"
	"go/token"
	"strings"
)

// IsFile reports whether name is that of a .gone file.
func IsFile(name string) bool { return strings.HasSuffix(name, ".gone") }

// A Token is a token of the text, without the semicolons that the scanner
// inserts at the end of a line.
type Token struct {
	Tok        token.Token
	Start, End int // offsets
}

// Tokens scans src; comments are left out. Errors are not reported: the text
// goes to a parser that reports them.
func Tokens(src []byte) []Token {
	file := token.NewFileSet().AddFile("", -1, len(src))
	var s scanner.Scanner
	s.Init(file, src, func(token.Position, string) {}, scanner.ScanComments)
	var toks []Token
	var starts []int // of every token and comment, and the end of src
	var kept []int   // indices in starts of toks
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && lit != ";" {
			continue
		}
		start := file.Offset(pos)
		starts = append(starts, start)
		if tok == token.COMMENT {
			continue
		}
		kept = append(kept, len(starts)-1)
		toks = append(toks, Token{Tok: tok, Start: start})
	}
	starts = append(starts, len(src))
	for i := range toks {
		// Not Start + len(lit): the scanner drops the carriage returns of a
		// raw string.
		next := starts[kept[i]+1]
		toks[i].End = toks[i].Start + len(strings.TrimRight(string(src[toks[i].Start:next]), " \t\r\n"))
	}
	return toks
}

// A Decl is a declaration of a .gone file,
//
//	type Name entity { ... }
//
// or the like of query, world or bits. The fields are indices of the tokens.
type Decl struct {
	Name, Keyword, Lbrace, Rbrace int
}

// Decls returns the GONE declarations of a .gone file, in order. One that is
// not closed is left out. The words are keywords in such a file, so nothing
// else in it has a name and one of them before a brace.
func Decls(src []byte, toks []Token) []Decl {
	var out []Decl
	for i := 0; i+2 < len(toks); i++ {
		if toks[i].Tok != token.IDENT || toks[i+1].Tok != token.IDENT || toks[i+2].Tok != token.LBRACE {
			continue
		}
		switch string(src[toks[i+1].Start:toks[i+1].End]) {
		case "entity", "query", "world", "bits":
		default:
			continue
		}
		last, depth := i+2, 0
		for ; last < len(toks); last++ {
			if toks[last].Tok == token.LBRACE {
				depth++
			} else if toks[last].Tok == token.RBRACE {
				if depth--; depth == 0 {
					break
				}
			}
		}
		if last == len(toks) {
			break
		}
		out = append(out, Decl{Name: i, Keyword: i + 1, Lbrace: i + 2, Rbrace: last})
		i = last
	}
	return out
}

// A Form is what it takes to turn the result of ToGo back into a .gone file:
// for each struct type after a name in the order of the text, the GONE word it
// stands for, or "" for a struct of the source.
type Form []string

// ToGo returns a .gone file as Go to be parsed and printed (D149). Its
// declarations are written as structs and get their words back from ToGone.
// The width of a bits field becomes a struct tag, which stands in the same
// place and is as long:
//
//	type Id bits {            type Id struct {
//		Type  TypeT : 15          Type  TypeT `15`
//		World uint8 : 4           World uint8 `4`
//	}                         }
//
// Every line keeps its number.
func ToGo(src []byte) ([]byte, Form) {
	var form Form
	toks := Tokens(src)
	decls := Decls(src, toks)
	var out []byte
	done := 0
	replace := func(start, end int, text string) {
		out = append(append(out, src[done:start]...), text...)
		done = end
	}
	for i := range toks {
		if len(decls) > 0 && decls[0].Keyword == i {
			d := decls[0]
			decls = decls[1:]
			word := string(src[toks[i].Start:toks[i].End])
			form = append(form, word)
			replace(toks[i].Start, toks[i].End, "struct")
			for j := d.Lbrace + 1; word == "bits" && j+1 < d.Rbrace; j++ {
				colon, width := toks[j], toks[j+1]
				// A comment between them has no place in a tag: the parser
				// reports the colon then.
				if colon.Tok == token.COLON && width.Tok == token.INT && len(bytes.TrimSpace(src[colon.End:width.Start])) == 0 {
					replace(colon.Start, width.End, "`"+string(src[width.Start:width.End])+"`")
				}
			}
		} else if namedStruct(toks, i) {
			form = append(form, "")
		}
	}
	return append(out, src[done:]...), form
}

// namedStruct reports whether toks[i] is the struct of "name struct {".
func namedStruct(toks []Token, i int) bool {
	return toks[i].Tok == token.STRUCT && i > 0 && toks[i-1].Tok == token.IDENT
}

// ToGone undoes ToGo in text, which was printed from its result: the struct
// types are the same, in the same order.
func (form Form) ToGone(text []byte) ([]byte, error) {
	toks := Tokens(text)
	var out []byte
	done := 0
	replace := func(start, end int, s string) {
		out = append(append(out, text[done:start]...), s...)
		done = end
	}
	for i := range toks {
		if !namedStruct(toks, i) {
			continue
		}
		if len(form) == 0 {
			return nil, errors.New("internal error: more struct types in the formatted text of a .gone file")
		}
		word := form[0]
		form = form[1:]
		if word == "" {
			continue
		}
		replace(toks[i].Start, toks[i].End, word)
		if i+1 < len(toks) && toks[i+1].Start == toks[i].End {
			replace(done, done, " ") // struct{ X } on one line
		}
		if word != "bits" {
			continue
		}
		for j := i + 2; j < len(toks) && toks[j].Tok != token.RBRACE; j++ {
			// Any other tag is of the source, which does not compile with it.
			if lit := text[toks[j].Start:toks[j].End]; toks[j].Tok == token.STRING && lit[0] == '`' && '0' <= lit[1] && lit[1] <= '9' {
				replace(toks[j].Start, toks[j].End, ": "+string(bytes.Trim(lit, "`")))
			}
		}
	}
	if len(form) != 0 {
		return nil, errors.New("internal error: fewer struct types in the formatted text of a .gone file")
	}
	return append(out, text[done:]...), nil
}
