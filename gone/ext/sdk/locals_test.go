// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sdk

import (
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The go/ast pass renames what the compiler's PrefixLocals renames (D70).
func TestPrefixFileLocals(t *testing.T) {
	src := `package p

import "ecs"

// M has a comment.
func (c *Box[T]) M(fn func(ecs.Id) ecs.Id, n int) (out []T) {
	c := c
	m := map[string]int{c.k: 1}
	s := S{c: n}
	for i, v := range c.items {
		i, w := i, v
		_ = w
	}
	switch y := any(s).(type) {
	case int:
		_ = y
	}
	f := func(a int) int { return a + n }
	_ = ecs.Ref[T]{Id: fn(c.Id)}
	_, _ = m, f
	return pkgLevel(c)
}
`
	out, err := PrefixFileLocals(src, LocalPrefix("gog"))
	if err != nil {
		t.Fatal(err)
	}
	p := "_gone_gog_"
	for _, want := range []string{
		"// M has a comment.",
		"func (" + p + "c *Box[" + p + "T]) M(" + p + "fn func(ecs.Id) ecs.Id, " + p + "n int) (" + p + "out []" + p + "T)",
		p + "c := " + p + "c",
		p + "m := map[string]int{" + p + "c.k: 1}",
		p + "s := S{c: " + p + "n}",
		"for " + p + "i, " + p + "v := range " + p + "c.items",
		p + "i, " + p + "w := " + p + "i, " + p + "v",
		"switch " + p + "y := any(" + p + "s).(type)",
		"_ = " + p + "y",
		p + "f := func(" + p + "a int) int { return " + p + "a + " + p + "n }",
		"ecs.Ref[" + p + "T]{Id: " + p + "fn(" + p + "c.Id)}",
		"return pkgLevel(" + p + "c)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, p+p) {
		t.Errorf("a name was prefixed twice:\n%s", out)
	}
}

// localsCorpus is the shared corpus of the local renaming (R32): the
// compiler's and gone/ext/sdk's copies must rename alike.
const localsCorpus = "../../../src/cmd/compile/internal/gone/testdata/locals"

// splitCase returns the source and the wanted output of a corpus file.
func splitCase(t *testing.T, name, s string) (src, want string) {
	t.Helper()
	src, want, ok := strings.Cut(s, "\n-- want --\n")
	if !ok {
		t.Fatalf("%s: no \"-- want --\" line", name)
	}
	return src, want
}

// goTokens returns the tokens of Go source src, one per line, without
// semicolons and trailing commas: the two printers lay code out
// differently.
func goTokens(t *testing.T, src string) string {
	t.Helper()
	fset := token.NewFileSet()
	file := fset.AddFile("x.go", -1, len(src))
	var s scanner.Scanner
	s.Init(file, []byte(src), func(pos token.Position, msg string) { t.Fatalf("%s: %s", pos, msg) }, 0)
	var toks []string
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON {
			continue
		}
		if (tok == token.RBRACE || tok == token.RPAREN || tok == token.RBRACK) && len(toks) > 0 && toks[len(toks)-1] == "," {
			toks = toks[:len(toks)-1]
		}
		if lit == "" {
			lit = tok.String()
		}
		toks = append(toks, lit)
	}
	return strings.Join(toks, "\n")
}

// diffTokens reports the first token where got and want differ.
func diffTokens(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(g) || i < len(w); i++ {
		var gi, wi string
		if i < len(g) {
			gi = g[i]
		}
		if i < len(w) {
			wi = w[i]
		}
		if gi != wi {
			lo := max(0, i-6)
			return fmt.Sprintf("token %d: got %q, want %q, after %q", i, gi, wi, strings.Join(w[lo:i], " "))
		}
	}
	return ""
}

func TestLocalsCorpus(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(localsCorpus, "*.txt"))
	if len(files) == 0 {
		t.Fatalf("no corpus in %s", localsCorpus)
	}
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			src, want := splitCase(t, path, string(data))
			out, err := PrefixFileLocals(src, LocalPrefix("x"))
			if err != nil {
				t.Fatal(err)
			}
			if d := diffTokens(goTokens(t, out), goTokens(t, want)); d != "" {
				t.Errorf("%s\n%s", d, out)
			}
		})
	}
}
