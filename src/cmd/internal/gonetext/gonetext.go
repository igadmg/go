// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package gonetext finds what is not Go in the text of a .gone file, for the
// tools that work on the text with go/parser: gofmt and cover.
package gonetext

import (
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
