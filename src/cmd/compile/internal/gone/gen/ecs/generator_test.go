// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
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

func parse(t *testing.T, src string) *syntax.File {
	t.Helper()
	var firstErr error
	f, err := syntax.Parse(
		syntax.NewFileBase("demo.gone.go"),
		strings.NewReader(src),
		func(err error) {
			if firstErr == nil {
				firstErr = err
			}
		},
		nil,
		syntax.SaveComments,
	)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if firstErr != nil {
		t.Fatalf("parse: %v", firstErr)
	}
	return f
}

func TestGenerateEntitiesQueriesSystems(t *testing.T) {
	f := parse(t, `package demo

import ecs "github.com/Mishka-Squat/goecs"

type Position component {
	X int
}

type Demo entity {
	Pos *Position
}

type DemoQuery query {
	Pos *Position
}

type DemoSystem system {
	Store *DemoStorage
}

func (s *DemoSystem) Update(dt time.Duration) {}

func (s *DemoSystem) Defer() {}
`)

	plan := gone.NewPlan([]*syntax.File{f})
	plan.Lower(new(testSink))
	outs, err := New().Generate(&gone.Context{Files: plan.Files, Specs: plan.Specs}, new(testSink))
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
		"func CollectDemo",
		"type DemoQueryStorage",
		"var _",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("generated declarations do not contain %q:\n%s", want, joined)
		}
	}
}
