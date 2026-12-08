// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every name a generated function declares gets the generator's prefix;
// package-level names, imports, fields, selectors and labels do not (D70).
func TestPrefixLocals(t *testing.T) {
	src := `package p

func (c *Box[T]) M(fn func(ecs.Id) ecs.Id, n int) (out []T, err error) {
	c := c
	x := T{}
	m := map[string]int{c: 1}
	s := S{c: n, field: x}
	for i, v := range c.items {
		i, w := i, v
		_ = w
	}
	switch y := any(x).(type) {
	case int:
		_ = y
	default:
		_ = y.F
	}
	var ok bool
	if v, ok := m["a"]; ok {
		_ = v
	}
	f := func(a int) int { return a + n }
	Outer:
	for {
		break Outer
	}
	_ = ecs.Ref[T]{Id: fn(c.Id)}
	_ = ok
	_ = f
	_ = s
	return pkgLevel(c), nil
}

func Plain() int { return 1 }
`
	decls, err := ParseGenerated(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range decls {
		PrefixLocals(d, LocalPrefix("ecs"))
	}
	var b strings.Builder
	if err := DumpGenerated(&b, decls); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	p := "_gone_ecs_"
	for _, want := range []string{
		"func (" + p + "c *Box[" + p + "T]) M(" + p + "fn func(ecs.Id) ecs.Id, " + p + "n int) (" + p + "out []" + p + "T, " + p + "err error)",
		p + "c := " + p + "c",
		p + "x := " + p + "T{}",
		p + "m := map[string]int{ " + p + "c: 1, }",
		p + "s := S{ c: " + p + "n, field: " + p + "x, }",
		"for " + p + "i, " + p + "v := range " + p + "c.items",
		p + "i, " + p + "w := " + p + "i, " + p + "v",
		"switch " + p + "y := any(" + p + "x).(type)",
		"_ = " + p + "y.F",
		"var " + p + "ok bool",
		"if " + p + "v, " + p + "ok := " + p + "m[\"a\"]; " + p + "ok",
		p + "f := func(" + p + "a int) int { return " + p + "a + " + p + "n }",
		"Outer:",
		"break Outer",
		"ecs.Ref[" + p + "T]{ Id: " + p + "fn(" + p + "c.Id), }",
		"return pkgLevel(" + p + "c), nil",
		"func Plain() int { return 1 }",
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
const localsCorpus = "testdata/locals"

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
			decls, err := ParseGenerated(src)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range decls {
				PrefixLocals(d, LocalPrefix("x"))
			}
			var b strings.Builder
			b.WriteString("package p\n")
			if err := DumpGenerated(&b, decls); err != nil {
				t.Fatal(err)
			}
			if d := diffTokens(goTokens(t, b.String()), goTokens(t, want)); d != "" {
				t.Errorf("%s\n%s", d, b.String())
			}
		})
	}
}
