// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"cmd/compile/internal/syntax"
)

// markPositions returns text, the declaration d as the syntax printer wrote
// it, with a /*line file:line:col*/ comment before every token that would
// otherwise stand at another position than in the source (D147).
//
// The printer keeps neither the blank lines nor the comments of a body, so
// the //line directive before a declaration is right for its first line only.
// That is enough for the external generators and the editor, which look at
// declarations, but not for vet, which reports what it finds in the bodies.
//
// The text is parsed again: it has the nodes of d in the same order, which
// says where each of them was printed. If it does not, text is returned as it
// is. file and line are those of the //line directive before the declaration,
// kw is the keyword of the group that text is a spec of, or "".
func markPositions(text string, d syntax.Decl, kw, file string, line int) string {
	const pkg = "package p\n"
	head := pkg
	if kw != "" {
		head += kw + "\n"
	}
	parsed, err := syntax.Parse(syntax.NewFileBase("printed.go"), strings.NewReader(head+text),
		func(error) {}, nil, 0)
	if err != nil || parsed == nil || len(parsed.DeclList) != 1 {
		return text
	}
	from, to := tokenNodes(d), tokenNodes(parsed.DeclList[0])
	if len(from) != len(to) {
		return text
	}
	// The walk is not in the order of the text (the type of a field list comes
	// first), and it visits a type that several names share for each of them.
	type token struct{ src, printed syntax.Pos }
	tokens := make([]token, len(from))
	for i, n := range from {
		if tokenKey(n) != tokenKey(to[i]) {
			return text
		}
		tokens[i] = token{n.Pos(), to[i].Pos()}
	}
	slices.SortStableFunc(tokens, func(a, b token) int {
		return cmp.Or(cmp.Compare(a.printed.Line(), b.printed.Line()), cmp.Compare(a.printed.Col(), b.printed.Col()))
	})
	tokens = slices.CompactFunc(tokens, func(a, b token) bool { return a.printed == b.printed })

	lines := strings.SplitAfter(text, "\n")
	above := uint(strings.Count(head, "\n")) // lines of head
	var out strings.Builder
	at := 0 // lines[at] is being written, from its byte done on
	done := 0

	// The position that a reader computes for a printed token: that of the
	// last mark, or on the lines after it the line counted from there.
	markLine, markCol := uint(1), uint(0) // where the last mark stands
	relLine, relCol := uint(line), uint(0)
	for _, t := range tokens {
		pos := t.src
		if !pos.IsKnown() || pos.RelLine() == 0 || pos.RelCol() == 0 || pos.RelFilename() == "" {
			continue // of lowering, or below a //line directive without a column
		}
		pl, pc := t.printed.Line()-above, t.printed.Col()
		wantFile, wantLine, wantCol := pos.RelFilename(), pos.RelLine(), pos.RelCol()
		gotLine, gotCol := relLine+pl-markLine, pc
		if pl == markLine {
			gotCol = 0 // a directive without a column
			if relCol != 0 {
				gotCol = relCol + pc - markCol
			}
		} else if relCol == 0 {
			gotCol = 0
		}
		if wantFile == file && wantLine == gotLine && wantCol == gotCol {
			continue
		}
		for ; at < int(pl)-1; at++ {
			out.WriteString(lines[at][done:])
			done = 0
		}
		out.WriteString(lines[at][done : pc-1])
		done = int(pc) - 1
		if wantFile != file {
			file = wantFile
			fmt.Fprintf(&out, "/*line %s:%d:%d*/", wantFile, wantLine, wantCol)
		} else {
			fmt.Fprintf(&out, "/*line :%d:%d*/", wantLine, wantCol)
		}
		markLine, markCol, relLine, relCol = pl, pc, wantLine, wantCol
	}
	for ; at < len(lines); at++ {
		out.WriteString(lines[at][done:])
		done = 0
	}
	return out.String()
}

// tokenNodes returns the nodes of d, in the order of the walk, whose position
// is that of their first token.
func tokenNodes(d syntax.Node) []syntax.Node {
	var out []syntax.Node
	syntax.Inspect(d, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Name, *syntax.BasicLit, *syntax.FuncLit,
			*syntax.ReturnStmt, *syntax.BranchStmt, *syntax.CallStmt,
			*syntax.IfStmt, *syntax.ForStmt, *syntax.SwitchStmt, *syntax.SelectStmt:
			out = append(out, n)
		case *syntax.Operation:
			if n.Y == nil {
				out = append(out, n)
			}
		}
		return true
	})
	return out
}

// tokenKey tells nodes of tokenNodes apart, to be sure that two lists of them
// are of the same code.
func tokenKey(n syntax.Node) string {
	switch n := n.(type) {
	case *syntax.Name:
		return "name " + n.Value
	case *syntax.BasicLit:
		return "lit " + n.Value
	case *syntax.Operation:
		return "op " + n.Op.String()
	}
	return fmt.Sprintf("%T", n)
}

// joinTagLines writes every struct tag of the .gone files on one line. A tag of
// several lines is usual there (gog), and the generators read it, but for
// reflect.StructTag, by whose rules vet goes, a line break ends the value.
func joinTagLines(files []*syntax.File) {
	for _, f := range files {
		if !IsGoneSource(f) {
			continue
		}
		syntax.Inspect(f, func(n syntax.Node) bool {
			if st, ok := n.(*syntax.StructType); ok {
				for _, tag := range st.TagList {
					if tag != nil && strings.HasPrefix(tag.Value, "`") {
						tag.Value = strings.NewReplacer("\r", "", "\n", " ").Replace(tag.Value)
					}
				}
			}
			return true
		})
	}
}
