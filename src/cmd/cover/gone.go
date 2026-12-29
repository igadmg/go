// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"go/token"

	"cmd/internal/gonetext"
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
	if !gonetext.IsFile(name) {
		return content
	}
	toks := gonetext.Tokens(content)
	out := bytes.Clone(content)
	for _, d := range gonetext.Decls(content, toks) {
		first, last := d.Name, d.Rbrace
		if first > 0 && toks[first-1].Tok == token.TYPE {
			first-- // not in a group, whose "type (" stays
		}
		if last+1 < len(toks) && toks[last+1].Tok == token.SEMICOLON {
			last++
		}
		for i := toks[first].Start; i < toks[last].End; i++ {
			if out[i] != '\n' && out[i] != '\r' {
				out[i] = ' '
			}
		}
	}
	return out
}
