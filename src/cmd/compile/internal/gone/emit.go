// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"cmd/compile/internal/syntax"
)

// Generated is a small accumulator for declarations produced by a generator.
type Generated struct {
	Decls []syntax.Decl
}

// Add appends declarations, ignoring nil entries.
func (g *Generated) Add(decls ...syntax.Decl) {
	for _, d := range decls {
		if d != nil {
			g.Decls = append(g.Decls, d)
		}
	}
}

// AppendTo appends collected declarations to dst and returns the result.
func (g *Generated) AppendTo(dst []syntax.Decl) []syntax.Decl {
	return append(dst, g.Decls...)
}

// TODO(M2): add an AST builder backend and a text->parse backend here.
//
// The AST backend needs constructors for nodes with unexported positions. They
// belong in src/cmd/compile/internal/syntax/builder.go, which is the only
// package allowed to set those fields.
//
// The text->parse backend is the migration path for the existing .go.el
// templates: print Go text into memory, run syntax.Parse, merge the resulting
// declarations into the target file. It avoids writing to disk and keeps the
// templates almost unchanged.
