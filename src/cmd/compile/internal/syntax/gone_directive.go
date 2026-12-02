// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package syntax

import "strings"

// GoneDirectivePrefix starts the text of a GONE directive comment
// (//gone:operator ...), without the leading //.
const GoneDirectivePrefix = "gone:"

// IsGoneDirective reports whether the comment text (without // or /*) is a
// GONE directive.
func IsGoneDirective(text string) bool {
	return strings.HasPrefix(text, GoneDirectivePrefix)
}

// goneDirective is called by the scanner in directives mode after a line
// comment started with //go but the next character is not ':'. It recognizes
// //gone: directives and reports them like //go: directives. The parser
// keeps them in File.Comments in every file (not only with SaveComments), so
// GONE generators can read them; see gone/doc/10.operators.md.
//
// It returns false if the comment is not a GONE directive; the caller then
// skips the rest of the line.
func (s *scanner) goneDirective() bool {
	for _, m := range "ne:" {
		if s.ch != m {
			return false
		}
		s.nextch()
	}
	s.skipLine()
	s.comment(string(s.segment()))
	return true
}

// goneAttach attaches the //gone: directives scanned since the last call
// to f, or to nothing if f is nil. The parser calls it where it takes or
// clears //go: pragmas, so a //gone: directive belongs to the same function
// declaration a //go: pragma in its place would (SourceComment.Func).
func (p *parser) goneAttach(f *FuncDecl) {
	for i := p.goneNext; i < len(p.comments); i++ {
		if f != nil && IsGoneDirective(p.comments[i].Text) {
			p.comments[i].Func = f
		}
	}
	p.goneNext = len(p.comments)
}
