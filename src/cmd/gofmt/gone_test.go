// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const goneInput = `//go:build windows

package a

import ("fmt"; "ecs")

type (
	A entity { X int; Y *Pos 'ecs:"abstract"' }
	B struct { X int }
	C bits { a bool : 1; b uint8:0x3 /* tail */
	  _ uint8 : 0b10 // reserved
	  rest uint64 }
)

type Empty entity {}
type OneLine entity{*Pos}
type Gen[T any] struct { v T }

// Q has comments.
type Q query /* mid */ {
	// inside
	*Pos // pos
	A   , B int
	F func(x struct{ a int }) (r struct{ b int })
	Raw string 'json:"a : 1"'
}
type W world {
	u   A
	longname B
}

// Doc of Add.
//gone:operator +
func (a A) Add(b A) A { type L struct{x int}
	switch v := any(a).(type) { case struct{a int}: fmt.Println(v) }
	return 'raw
   entity { : 3 }' }
`

const goneOutput = `//go:build windows

package a

import (
	"ecs"
	"fmt"
)

type (
	A entity {
		X int
		Y *Pos 'ecs:"abstract"'
	}
	B struct{ X int }
	C bits {
		a    bool  : 1
		b    uint8 : 0x3  /* tail */
		_    uint8 : 0b10 // reserved
		rest uint64
	}
)

type Empty entity {}
type OneLine entity { *Pos }
type Gen[T any] struct{ v T }

// Q has comments.
type Q query /* mid */ {
	// inside
	*Pos // pos
	A, B int
	F    func(x struct{ a int }) (r struct{ b int })
	Raw  string 'json:"a : 1"'
}
type W world {
	u        A
	longname B
}

// Doc of Add.
//
//gone:operator +
func (a A) Add(b A) A {
	type L struct{ x int }
	switch v := any(a).(type) {
	case struct{ a int }:
		fmt.Println(v)
	}
	return 'raw
   entity { : 3 }'
}
`

// formatGone runs processFile on a file with the given name and text and
// returns what it prints.
func formatGone(t *testing.T, name, src string) (string, error) {
	t.Helper()
	for _, name := range []string{"d", "l", "w", "s", "r"} { // the other tests leave them set
		f := flag.Lookup(name)
		f.Value.Set(f.DefValue)
	}
	rewrite = nil
	initParserMode()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	s := newSequencer(1, &out, &errs)
	var ferr error
	s.Add(exclusive, func(r *reporter) error {
		ferr = processFile(path, info, nil, r)
		return nil
	})
	s.GetExitCode()
	return out.String(), ferr
}

// D149: gofmt rejected every file with GONE declarations.
func TestGone(t *testing.T) {
	in, want := strings.ReplaceAll(goneInput, "'", "`"), strings.ReplaceAll(goneOutput, "'", "`")
	for _, src := range []string{in, want} {
		got, err := formatGone(t, "a.gone", src)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("got:\n%s\nwant:\n%s", got, want)
		}
	}
	if _, err := formatGone(t, "a.go", in); err == nil {
		t.Error("GONE declarations are accepted in a .go file")
	}
}

// gofmt -l of a directory names its .gone files as it does the Go files, and
// says which cannot be read.
func TestGoneDirectory(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"bad.gone":     "package a\n\ntype  A entity { X int }\n",
		"good.gone":    "package a\n\ntype B entity { X int }\n",
		"bad.go":       "package a\n\nvar  x = 1\n",
		"good.go":      "package a\n\nvar y = 1\n",
		"sub/bad.gone": "package sub\n\ntype  B bits { a uint8 : 3 }\n",
		".hidden.gone": "package a\n\nvar  z = 1\n",
		"notes.txt":    "type  A entity",
	} {
		name = filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(src), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	oldArgs, oldList := os.Args, *list
	defer func() {
		os.Args, *list = oldArgs, oldList
		flag.CommandLine.Parse(oldArgs[1:])
	}()
	run := func() (names []string, errs string, code int) {
		os.Args = []string{"gofmt", "-l", dir}
		var out, errBuf bytes.Buffer
		s := newSequencer(2<<20, &out, &errBuf)
		gofmtMain(s)
		code = s.GetExitCode()
		for line := range strings.Lines(out.String()) {
			rel, err := filepath.Rel(dir, strings.TrimSpace(line))
			if err != nil {
				t.Fatal(err)
			}
			names = append(names, filepath.ToSlash(rel))
		}
		return names, errBuf.String(), code
	}
	want := []string{"bad.go", "bad.gone", "sub/bad.gone"}
	if got, errs, code := run(); !slices.Equal(got, want) || errs != "" || code != 0 {
		t.Errorf("gofmt -l: %q, errors %q, exit code %d, want %q", got, errs, code, want)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.gone"), []byte("package a\n\ntype B entity {\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	if got, errs, code := run(); !slices.Equal(got, want) || !strings.Contains(errs, "broken.gone:") || code != 2 {
		t.Errorf("gofmt -l with a broken file: %q, errors %q, exit code %d", got, errs, code)
	}
}

// The line ends of a .gone file stay; those of a Go file only for gone fmt.
func TestGoneEOL(t *testing.T) {
	const src, lf = "package a\r\n\r\nvar  x = 1\r\n", "package a\n\nvar x = 1\n"
	crlf := strings.ReplaceAll(lf, "\n", "\r\n")
	check := func(name, src, want string) {
		t.Helper()
		if got, err := formatGone(t, name, src); err != nil || got != want {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, want)
		}
	}
	t.Setenv(keepEOLEnv, "")
	check("a.gone", src, crlf)
	check("a.gone", lf, lf)
	check("a.go", src, lf)
	t.Setenv(keepEOLEnv, "1")
	check("a.go", src, crlf)
	check("a.go", lf, lf)
}

// What does not compile is not changed into something that does.
func TestGoneInvalid(t *testing.T) {
	const tag = "package a\n\ntype B bits {\n\tA uint8 `json:\"a\"`\n}\n"
	if got, err := formatGone(t, "a.gone", tag); err != nil || got != tag {
		t.Errorf("got %q, %v", got, err)
	}
	for _, src := range []string{
		"package a\n\ntype B bits {\n\tA uint8 : N\n}\n",
		"package a\n\ntype B bits {\n\tA uint8 : /* c */ 3\n}\n",
		"package a\n\ntype B entity {\n\tA uint8 : 3\n}\n",
		"package a\n\ntype B entity {\n",
	} {
		if got, err := formatGone(t, "a.gone", src); err == nil {
			t.Errorf("no error for %q, got %q", src, got)
		}
	}
}
