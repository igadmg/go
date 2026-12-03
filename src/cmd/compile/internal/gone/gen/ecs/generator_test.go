// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

type testSink struct {
	err string
}

func (s *testSink) Errorf(pos syntax.Pos, format string, args ...any) {
	if s.err == "" {
		s.err = fmt.Sprintf(format, args...)
	}
}

// parse parses src as a file in a fresh temporary directory. Tests run the
// generator with DumpOnly, so it writes no schema/meta files there: on
// Windows a just-written file (scanned by antivirus) could make the
// t.TempDir cleanup fail with "directory is not empty".
func parse(t *testing.T, src string) *syntax.File {
	t.Helper()
	var firstErr error
	f, err := syntax.Parse(
		syntax.NewFileBase(filepath.Join(t.TempDir(), "demo.gone")),
		strings.NewReader(src),
		func(err error) {
			if firstErr == nil {
				firstErr = err
			}
		},
		nil,
		syntax.SaveComments|syntax.Gone,
	)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if firstErr != nil {
		t.Fatalf("parse: %v", firstErr)
	}
	return f
}

func TestGenerateWorldQueries(t *testing.T) {
	f := parse(t, `package demo

import "ecs"

type Position struct {
	X int
}

type Demo entity {
	Pos *Position
}

type DemoQuery query {
	Pos *Position
}

type MainWorld world {
	Demo
}
`)

	plan := gone.NewPlan([]*syntax.File{f})
	plan.Lower(new(testSink))
	outs, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs, DumpOnly: true}, new(testSink))
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	var names []string
	for _, out := range outs {
		for _, d := range out.Decls {
			switch d := d.(type) {
			case *syntax.TypeDecl:
				names = append(names, "type "+d.Name.Value)
			case *syntax.FuncDecl:
				names = append(names, "func "+d.Name.Value)
			case *syntax.VarDecl:
				for _, n := range d.NameList {
					names = append(names, "var "+n.Value)
				}
			}
		}
	}
	joined := strings.Join(names, "\n")

	for _, want := range []string{
		"type DemoStorage",
		"func NewDemoStorage",
		"func New",
		"func Enum",
		"func EachDemoQuery",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("generated declarations do not contain %q:\n%s", want, joined)
		}
	}
}
