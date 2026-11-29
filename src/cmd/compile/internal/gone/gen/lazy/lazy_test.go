// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lazy

import (
	"fmt"
	"strings"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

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

type sink struct {
	err string
}

func (s *sink) Errorf(pos syntax.Pos, format string, args ...any) {
	if s.err == "" {
		s.err = fmt.Sprintf(format, args...)
	}
}

func declNames(decls []syntax.Decl) []string {
	var names []string
	for _, d := range decls {
		switch d := d.(type) {
		case *syntax.TypeDecl:
			names = append(names, "type "+d.Name.Value)
		case *syntax.FuncDecl:
			names = append(names, "func "+d.Name.Value)
		}
	}
	return names
}

func TestGenerate(t *testing.T) {
	f := parse(t, `package demo

import lazy "github.com/hymkor/go-lazy"

type Demo struct {
	Seed int
}

func (d *Demo) lazy_Name() string { return "demo" }

// lazy:"set, ref"
func (d *Demo) lazy_Count() int { return d.Seed }
`)

	g := New()
	if !g.Applicable([]*syntax.File{f}) {
		t.Fatal("Applicable() = false, want true")
	}

	outs, err := g.Generate(&gone.Context{Files: []*syntax.File{f}}, nil)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(outs) != 1 {
		t.Fatalf("got %d outputs, want 1", len(outs))
	}
	if outs[0].File != f {
		t.Error("output target is not the source file")
	}

	names := strings.Join(declNames(outs[0].Decls), "\n")
	for _, want := range []string{
		"type lazy_data_Demo",
		"func lazy_data_init",
		"func Name",
		"func Count",
		"func CountRef",
		"func SetCount",
		"func ResetCount",
	} {
		if !strings.Contains(names, want) {
			t.Errorf("generated declarations do not contain %q:\n%s", want, names)
		}
	}

	// The user type must embed the generated data struct automatically.
	td := f.DeclList[1].(*syntax.TypeDecl)
	st := td.Type.(*syntax.StructType)
	found := false
	for _, field := range st.FieldList {
		if field.Name == nil {
			if n, ok := field.Type.(*syntax.Name); ok && n.Value == "lazy_data_Demo" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("Demo does not embed lazy_data_Demo")
	}
}

func TestMissingRuntimeImport(t *testing.T) {
	f := parse(t, `package demo

type Demo struct{}

func (d *Demo) lazy_Name() string { return "demo" }
`)

	s := new(sink)
	outs, err := New().Generate(&gone.Context{Files: []*syntax.File{f}}, s)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(outs) != 0 {
		t.Fatalf("got %d outputs, want 0", len(outs))
	}
	if !strings.Contains(s.err, runtimePath) {
		t.Fatalf("diagnostic = %q, want a hint mentioning %q", s.err, runtimePath)
	}
}
