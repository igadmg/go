// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"fmt"
	"strings"
	"sync"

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

// GoneFileExt is the extension of GONE source files. A .gone file is GONE
// source (syntax.Gone); a .go file is plain Go.
const GoneFileExt = ".gone"

// IsGoneFile reports whether the file name is a GONE source file.
func IsGoneFile(name string) bool {
	return strings.HasSuffix(name, GoneFileExt)
}

// goneSources holds the names of the files the compiler parsed as GONE
// source. Under -overlay cmd/go hands the compiler a replacement file whose
// name need not end in .gone; the noder decides by the name the file has in
// the package (the -trimpath rewrite) and records the name it parsed here.
var goneSources sync.Map // string -> struct{}

// MarkGoneSource records that the file named name was parsed as GONE source.
func MarkGoneSource(name string) {
	goneSources.Store(name, struct{}{})
}

// IsGoneSource reports whether f was parsed as GONE source: its name ends
// in .gone or the noder marked it (MarkGoneSource).
func IsGoneSource(f *syntax.File) bool {
	if f == nil {
		return false
	}
	pos := f.Pos()
	if !pos.IsKnown() || pos.Base() == nil {
		return false
	}
	name := pos.FileBase().Filename() // not the name of a //line before package (R93)
	if IsGoneFile(name) {
		return true
	}
	_, ok := goneSources.Load(name)
	return ok
}

// ParseGenerated parses a complete Go file produced by a generator and
// returns its declarations.
//
// This is the text->parse emission backend: a generator builds source text,
// parses it in memory, and returns the declarations. No file is written
// and no source is re-read from disk. Generated text may contain //line directives to map positions back to
// the original declarations.
//
// A //line directive positions all the lines after it, up to the next
// directive, at its own line: generated code has no lines of its own in
// the source, so a stack trace or a debugger shows the declaration it
// comes from (see pinLines).
func ParseGenerated(src string) ([]syntax.Decl, error) {
	var firstErr error
	f, err := syntax.Parse(
		syntax.NewFileBase(GeneratedFileName),
		strings.NewReader(pinLines(src)),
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

// pinLines repeats every //line directive of src before each following
// line, up to the next directive. A //line directive positions only the
// line after it; the lines below are numbered on from there, so a chunk of
// generated code anchored at a declaration ran on into unrelated source
// lines and past the end of the file. Lines inside a raw string literal
// are left alone: a directive there would become part of the string.
func pinLines(src string) string {
	if !strings.Contains(src, "//line ") {
		return src
	}
	var b strings.Builder
	b.Grow(len(src) * 2)
	directive := ""
	inRaw := false
	for len(src) > 0 {
		line, rest, _ := strings.Cut(src, "\n")
		src = rest
		switch {
		case !inRaw && strings.HasPrefix(line, "//line "):
			directive = line
		case !inRaw && directive != "" && strings.TrimSpace(line) != "":
			b.WriteString(directive)
			b.WriteByte('\n')
		}
		b.WriteString(line)
		b.WriteByte('\n')
		inRaw = endsInRawString(line, inRaw)
	}
	return b.String()
}

// endsInRawString reports whether a raw string literal is still open at the
// end of line, given whether one was open at its start. It skips
// interpreted strings, rune literals and comments.
func endsInRawString(line string, inRaw bool) bool {
	for i := 0; i < len(line); i++ {
		c := line[i]
		if inRaw {
			if c == '`' {
				inRaw = false
			}
			continue
		}
		switch c {
		case '`':
			inRaw = true
		case '"', '\'':
			for i++; i < len(line) && line[i] != c; i++ {
				if line[i] == '\\' {
					i++
				}
			}
		case '/':
			if i+1 < len(line) {
				switch line[i+1] {
				case '/':
					return false
				case '*':
					end := strings.Index(line[i+2:], "*/")
					if end < 0 {
						return false
					}
					i += 2 + end + 1
				}
			}
		}
	}
	return inRaw
}

// Line writes a //line directive for pos to b, so the generated lines after
// it are positioned at the declaration they come from (see ParseGenerated).
// It writes nothing for an unknown position or one with no file name.
func Line(b *strings.Builder, pos syntax.Pos) {
	if !pos.IsKnown() || pos.Base() == nil {
		return
	}
	name := pos.RelFilename()
	if name == "" {
		return
	}
	fmt.Fprintf(b, "//line %s:%d\n", name, pos.Line())
}

// LineCol is Line with the column of pos: the generated declaration after it
// starts at that column, so a tool that leads from generated code to its
// source (gopls definition) lands on the identifier at pos, not at the start
// of its line.
func LineCol(b *strings.Builder, pos syntax.Pos) {
	if !pos.IsKnown() || pos.Base() == nil {
		return
	}
	name := pos.RelFilename()
	if name == "" {
		return
	}
	fmt.Fprintf(b, "//line %s:%d:%d\n", name, pos.RelLine(), pos.RelCol())
}
