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
		syntax.NewFileBase("demo.gone"),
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

import "lazy"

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
	gone.ResolveOutputs(outs)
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
	gone.ResolveOutputs(outs)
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

func parseNamed(t *testing.T, name, src string) *syntax.File {
	t.Helper()
	f, err := syntax.Parse(syntax.NewFileBase(name), strings.NewReader(src), nil, nil, syntax.SaveComments|syntax.Gone)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	return f
}

type allSink struct {
	errs []string
}

func (s *allSink) Errorf(pos syntax.Pos, format string, args ...any) {
	s.errs = append(s.errs, fmt.Sprintf("%d: %s", pos.Line(), fmt.Sprintf(format, args...)))
}

func embeds(f *syntax.File, typ, field string) bool {
	for _, d := range f.DeclList {
		td, ok := d.(*syntax.TypeDecl)
		if !ok || td.Name.Value != typ {
			continue
		}
		for _, fld := range td.Type.(*syntax.StructType).FieldList {
			if n, ok := fld.Type.(*syntax.Name); ok && fld.Name == nil && n.Value == field {
				return true
			}
		}
	}
	return false
}

// The generated code for a type goes into one file, but result types are
// copied from each method's own file. Methods in files with different imports
// would produce references to packages the target file does not import.
func TestMethodsInFilesWithDifferentImports(t *testing.T) {
	a := parseNamed(t, "a.gone", `package demo

import "lazy"

type Demo struct{}

func (d *Demo) lazy_A() int { return 1 }
`)
	b := parseNamed(t, "b.gone", `package demo

import (
	"lazy"
	"strings"
)

func (d *Demo) lazy_B() *strings.Builder { return nil }
`)

	s := new(allSink)
	outs, err := New().Generate(&gone.Context{Files: []*syntax.File{a, b}}, s)
	gone.ResolveOutputs(outs)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(outs) != 0 {
		t.Fatalf("got %d outputs, want 0", len(outs))
	}
	if len(s.errs) != 1 || !strings.Contains(s.errs[0], "different imports") || !strings.HasPrefix(s.errs[0], "8: ") {
		t.Fatalf("diagnostics = %q, want one different-imports error at b.gone:8", s.errs)
	}
	if embeds(a, "Demo", "lazy_data_Demo") {
		t.Error("Demo embeds lazy_data_Demo although nothing was generated")
	}
}

func TestMethodsInFilesWithSameImports(t *testing.T) {
	a := parseNamed(t, "a.gone", `package demo

import "lazy"

type Demo struct{}

func (d *Demo) lazy_A() int { return 1 }
`)
	b := parseNamed(t, "b.gone", `package demo

import "lazy"

func (d *Demo) lazy_B() string { return "" }
`)

	s := new(allSink)
	outs, err := New().Generate(&gone.Context{Files: []*syntax.File{a, b}}, s)
	gone.ResolveOutputs(outs)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(s.errs) != 0 {
		t.Fatalf("unexpected diagnostics: %q", s.errs)
	}
	if len(outs) != 1 || outs[0].File != a {
		t.Fatalf("got %d outputs, want 1 for a.gone", len(outs))
	}
	names := strings.Join(declNames(outs[0].Decls), "\n")
	for _, want := range []string{"func A", "func B"} {
		if !strings.Contains(names, want) {
			t.Errorf("generated declarations do not contain %q:\n%s", want, names)
		}
	}
}

// lazy_Name and lazy_name both map to the field _name.
func TestDuplicateField(t *testing.T) {
	f := parse(t, `package demo

import "lazy"

type Demo struct{}

func (d *Demo) lazy_Name() string { return "" }

func (d *Demo) lazy_name() string { return "" }
`)

	s := new(allSink)
	outs, err := New().Generate(&gone.Context{Files: []*syntax.File{f}}, s)
	gone.ResolveOutputs(outs)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(outs) != 0 {
		t.Fatalf("got %d outputs, want 0", len(outs))
	}
	if len(s.errs) != 1 || !strings.Contains(s.errs[0], "field _name") || !strings.HasPrefix(s.errs[0], "9: ") {
		t.Fatalf("diagnostics = %q, want one duplicate-field error at line 9", s.errs)
	}
	if embeds(f, "Demo", "lazy_data_Demo") {
		t.Error("Demo embeds lazy_data_Demo although nothing was generated")
	}
}

func TestEmptyGetterName(t *testing.T) {
	f := parse(t, `package demo

import "lazy"

type Demo struct{}

func (d *Demo) lazy_() string { return "" }
`)

	s := new(allSink)
	outs, err := New().Generate(&gone.Context{Files: []*syntax.File{f}}, s)
	gone.ResolveOutputs(outs)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(outs) != 0 || len(s.errs) != 1 || !strings.Contains(s.errs[0], "needs a name") {
		t.Fatalf("outputs = %d, diagnostics = %q, want no output and one error", len(outs), s.errs)
	}
}
