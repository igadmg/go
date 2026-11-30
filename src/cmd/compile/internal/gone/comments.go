// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"strings"

	"cmd/compile/internal/syntax"
)

// DocText returns the doc comment group immediately preceding pos.
//
// The compiler's syntax tree retains comments only for GONE files (see
// syntax.SaveComments). The text is returned without // or /* */ delimiters,
// grouped exactly like Go doc comments: only comments that stand on their own
// lines directly above the declaration count; comments separated from it by a
// blank line, and trailing comments of a preceding line of code, are not part
// of the group.
//
// It is the annotation-mode replacement for go/ast's FuncDecl.Doc: annotation
// generators must not re-read or re-parse source files.
func DocText(f *syntax.File, pos syntax.Pos) string {
	if f == nil || !pos.IsKnown() {
		return ""
	}

	line := pos.Line()
	var group []string
	want := line

	for i := len(f.Comments) - 1; i >= 0; i-- {
		c := f.Comments[i]
		if c.Pos.Line() >= line {
			// A comment at or after the declaration (for example inside the
			// body) is not part of its doc group.
			continue
		}
		if c.EndLine()+1 != want {
			// Blank line, non-adjacent comment, or start of the file.
			break
		}
		if !c.Blank {
			// A trailing comment of the previous line (`x := 1 // c`)
			// belongs to that line, not to the declaration below it.
			break
		}
		group = append(group, strings.TrimPrefix(c.Text, " "))
		want = c.Pos.Line()
	}

	for i, j := 0, len(group)-1; i < j; i, j = i+1, j-1 {
		group[i], group[j] = group[j], group[i]
	}

	return strings.TrimSpace(strings.Join(group, "\n"))
}
