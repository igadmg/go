// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"go/scanner"
	"go/token"
	"strings"
)

// goneSource returns what go/parser is to read of the file name with the given
// content (D148). The declarations of a .gone file that are not Go,
//
//	type X entity { ... }
//
// and the like of query, world and bits, have no statements to count. They are
// blanked, so that the rest is Go with every byte at its offset: the edits made
// by the parsed tree go into the content itself, which the compiler reads as a
// .gone file. A plain Go file is returned as it is.
func goneSource(name string, content []byte) []byte {
	if !strings.HasSuffix(name, ".gone") {
		return content
	}
	type tok struct {
		tok        token.Token
		start, end int
		lit        string
	}
	var toks []tok
	file := token.NewFileSet().AddFile(name, -1, len(content))
	var s scanner.Scanner
	s.Init(file, content, func(token.Position, string) {}, 0) // the parser reports errors
	for {
		pos, t, lit := s.Scan()
		if t == token.EOF {
			break
		}
		start := file.Offset(pos)
		text := lit
		if text == "" {
			text = t.String()
		}
		end := start + len(text)
		if t == token.SEMICOLON && lit == "\n" {
			end = start // inserted, there is nothing in the text
		}
		toks = append(toks, tok{t, start, min(end, len(content)), lit})
	}

	var out []byte
	for i := 0; i+2 < len(toks); i++ {
		if toks[i].tok != token.IDENT || toks[i+1].tok != token.IDENT || toks[i+2].tok != token.LBRACE {
			continue
		}
		switch toks[i+1].lit {
		case "entity", "query", "world", "bits":
		default:
			continue
		}
		first := i
		if i > 0 && toks[i-1].tok == token.TYPE {
			first-- // not in a group, whose "type (" stays
		}
		last, depth := i+2, 0
		for ; last < len(toks); last++ {
			if toks[last].tok == token.LBRACE {
				depth++
			} else if toks[last].tok == token.RBRACE {
				if depth--; depth == 0 {
					break
				}
			}
		}
		if last == len(toks) {
			break // no closing brace: a syntax error
		}
		if last+1 < len(toks) && toks[last+1].tok == token.SEMICOLON {
			last++
		}
		if out == nil {
			out = append(out, content...)
		}
		for j := toks[first].start; j < toks[last].end; j++ {
			if out[j] != '\n' && out[j] != '\r' {
				out[j] = ' '
			}
		}
		i = last
	}
	if out == nil {
		return content
	}
	return out
}
