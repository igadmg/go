// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command gonefmt formats Go source with the compiler's syntax printer and, in
// later milestones, will format GONE source and lower it to plain Go for
// tooling.
//
// It is built from the compiler's own syntax package on purpose: it must
// understand exactly the same grammar as the compiler. The command lives under
// cmd/compile so that it may import cmd/compile/internal/syntax; it is not
// part of the default toolchain install.
//
// Current limitations: the syntax printer does not preserve comments,
// including //go:build lines and other directives. Files with GONE
// declarations are therefore refused, and so is writing (-w, -o) any file
// that contains comments, since that would destroy them. Printing to stdout
// and -l work for any plain Go file.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"cmd/compile/internal/syntax"
)

var (
	list  = flag.Bool("l", false, "list files whose formatting differs from gonefmt's")
	write = flag.Bool("w", false, "write result to (source) file instead of stdout")
	out   = flag.String("o", "", "write result to named file (single input only)")
)

func usage() {
	fmt.Fprintf(os.Stderr, "usage: gonefmt [flags] [path ...]\n")
	fmt.Fprintf(os.Stderr, "Flags:\n")
	flag.PrintDefaults()
}

func main() {
	flag.Usage = usage
	flag.Parse()

	args := flag.Args()
	if len(args) == 0 {
		usage()
		os.Exit(2)
	}
	if *out != "" && len(args) != 1 {
		fmt.Fprintln(os.Stderr, "gonefmt: -o requires exactly one input file")
		os.Exit(2)
	}

	exit := 0
	for _, name := range args {
		if err := formatFile(name); err != nil {
			fmt.Fprintf(os.Stderr, "gonefmt: %v\n", err)
			exit = 2
		}
	}
	os.Exit(exit)
}

// hasGoneDecl reports whether the file contains GONE declarations whose
// formatting/round-trip is not safe yet.
func hasGoneDecl(f *syntax.File) bool {
	for _, d := range f.DeclList {
		if td, ok := d.(*syntax.TypeDecl); ok && td.Gone != 0 {
			return true
		}
	}
	return false
}

func formatFile(name string) error {
	var firstErr error
	errh := func(err error) {
		if firstErr == nil {
			firstErr = err
		}
	}

	// SaveComments only records comments in f.Comments, so we can tell
	// whether printing would lose any of them.
	f, err := syntax.ParseFile(name, errh, nil, syntax.CheckBranches|syntax.SaveComments)
	if err != nil {
		return err
	}
	if firstErr != nil {
		return firstErr
	}
	if hasGoneDecl(f) {
		return fmt.Errorf("%s: formatting GONE files is not supported yet: the syntax printer does not preserve comments or //go:build directives", name)
	}

	var buf strings.Builder
	if _, err := syntax.Fprint(&buf, f, 0); err != nil {
		return err
	}
	src := buf.String()
	if !strings.HasSuffix(src, "\n") {
		src += "\n"
	}

	orig, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	if src == string(orig) {
		return nil
	}

	switch {
	case *list:
		fmt.Println(name)
		return nil
	case *write || *out != "":
		if len(f.Comments) > 0 {
			return fmt.Errorf("%s: refusing to write: the file contains comments or directives (such as //go:build), which the syntax printer does not preserve", name)
		}
		if *write {
			return os.WriteFile(name, []byte(src), 0644)
		}
		return os.WriteFile(*out, []byte(src), 0644)
	default:
		_, err := os.Stdout.WriteString(src)
		return err
	}
}
