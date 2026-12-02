// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"strings"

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

// GeneratedFileName is the file of generated declarations that have no
// //line directive. It is not a file on disk, but it must be a valid file
// name: the compiler makes it absolute, and a debugger or IDE given a path
// with <> in it fails on Windows (DF14).
const GeneratedFileName = "zz_gone_generated.go"

// ParseGenerated parses a complete Go file produced by a generator and
// returns its declarations.
//
// This is the text->parse emission backend: generators that are ports of the
// existing .go.el templates can build source text, parse it in memory, and
// return the declarations. No file is written and no source is re-read from
// disk. Generated text may contain //line directives to map positions back to
// the original declarations.
func ParseGenerated(src string) ([]syntax.Decl, error) {
	var firstErr error
	f, err := syntax.Parse(
		syntax.NewFileBase(GeneratedFileName),
		strings.NewReader(src),
		func(err error) {
			if firstErr == nil {
				firstErr = err
			}
		},
		nil,
		0,
	)
	if err != nil {
		return nil, err
	}
	if firstErr != nil {
		return nil, firstErr
	}
	if f == nil {
		return nil, nil
	}
	return f.DeclList, nil
}

// TODO(M2+): add an AST builder backend here.
//
// The AST backend needs constructors for nodes with unexported positions. They
// belong in src/cmd/compile/internal/syntax/builder.go, which is the only
// package allowed to set those fields.
//
// The text->parse backend is the migration path for the existing .go.el
// templates: print Go text into memory, run syntax.Parse, merge the resulting
// declarations into the target file. It avoids writing to disk and keeps the
// templates almost unchanged.
