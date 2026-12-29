// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"cmd/compile/internal/syntax"
	"cmd/internal/gonetest"
)

func mustParse(t *testing.T, src string) *syntax.File {
	t.Helper()
	var firstErr error
	errh := func(err error) {
		if firstErr == nil {
			firstErr = err
		}
	}
	f, err := syntax.Parse(
		syntax.NewFileBase("gone_test.gone"),
		strings.NewReader(src),
		errh,
		nil,
		syntax.CheckBranches|syntax.SaveComments|syntax.Gone,
	)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if firstErr != nil {
		t.Fatalf("parse: %v", firstErr)
	}
	if f == nil {
		t.Fatal("parse: nil file")
	}
	return f
}

func TestNewPlanPlainGo(t *testing.T) {
	f := mustParse(t, `package p

type X struct {
	A int
}

func F() int { return 1 }
`)

	p := NewPlan([]*syntax.File{f})
	if !p.Empty() {
		t.Fatalf("plain Go produced a non-empty plan: %d specs, %d generators", len(p.Specs), len(p.generators))
	}
	if len(p.Generated()) != 0 {
		t.Fatal("empty plan generated declarations")
	}
}

func TestNewPlanCollectsSpec(t *testing.T) {
	f := mustParse(t, `package p

import "ecs"

type X struct {
	A int
}
`)

	td, ok := f.DeclList[1].(*syntax.TypeDecl)
	if !ok {
		t.Fatalf("first decl is %T, want *syntax.TypeDecl", f.DeclList[0])
	}
	td.Gone = syntax.GoneEntity

	p := NewPlan([]*syntax.File{f})
	if p.Empty() {
		t.Fatal("plan is empty")
	}
	if len(p.Specs) != 1 {
		t.Fatalf("got %d specs, want 1", len(p.Specs))
	}

	s := p.Specs[0]
	if got, want := s.Name(), "X"; got != want {
		t.Errorf("Name() = %q, want %q", got, want)
	}
	if got, want := s.Kind, syntax.GoneEntity; got != want {
		t.Errorf("Kind = %v, want %v", got, want)
	}
	if s.Struct == nil {
		t.Error("Struct is nil")
	}
	if !s.IsGone() {
		t.Error("IsGone() = false")
	}

	// M0: lowering and generation are no-ops and must be safe.
	p.Lower(nil)
	p.Generate(nil)
	if len(p.Generated()) != 0 {
		t.Fatal("M0 plan generated declarations")
	}
}

func TestSpecSortIsDeterministic(t *testing.T) {
	f := mustParse(t, `package p

type B struct{ B int }
type A struct{ A int }
type C struct{ C int }
`)

	for _, d := range f.DeclList {
		d.(*syntax.TypeDecl).Gone = syntax.GoneQuery
	}

	p := NewPlan([]*syntax.File{f})
	if len(p.Specs) != 3 {
		t.Fatalf("got %d specs, want 3", len(p.Specs))
	}

	want := []string{"A", "B", "C"}
	for i, s := range p.Specs {
		if s.Name() != want[i] {
			t.Fatalf("specs[%d] = %q, want %q", i, s.Name(), want[i])
		}
	}
}

func TestDocText(t *testing.T) {
	f := mustParse(t, "package p\n\n// lazy:\"set, ref\"\n// second line\nfunc (x X) lazy_Name() string { return \"\" }\n")

	var fd *syntax.FuncDecl
	for _, d := range f.DeclList {
		if fn, ok := d.(*syntax.FuncDecl); ok {
			fd = fn
		}
	}
	if fd == nil {
		t.Fatal("func declaration not found")
	}

	got := DocText(f, fd.Pos())
	want := "lazy:\"set, ref\"\nsecond line"
	if got != want {
		t.Fatalf("DocText = %q, want %q", got, want)
	}
}

func TestDumpGenerated(t *testing.T) {
	f := mustParse(t, `package p

type X struct {
	A int
}
`)

	var out strings.Builder
	if err := DumpGenerated(&out, f.DeclList); err != nil {
		t.Fatalf("DumpGenerated: %v", err)
	}
	if got := out.String(); !strings.Contains(got, "type X struct") {
		t.Fatalf("dump = %q, want a type declaration", got)
	}
}

func TestModeString(t *testing.T) {
	for _, tc := range []struct {
		mode Mode
		want string
	}{
		{0, "none"},
		{ModeAnnotation, "annotation"},
		{ModeSyntax, "syntax"},
		{ModeAnnotation | ModeSyntax, "annotation+syntax"},
	} {
		if got := tc.mode.String(); got != tc.want {
			t.Errorf("Mode(%d).String() = %q, want %q", tc.mode, got, tc.want)
		}
	}
}

type fakeGenerator struct {
	name    string
	modes   Mode
	applies bool
	decls   []Output
}

func (g fakeGenerator) Name() string                   { return g.name }
func (g fakeGenerator) Modes() Mode                    { return g.modes }
func (g fakeGenerator) Applicable([]*syntax.File) bool { return g.applies }
func (g fakeGenerator) Generate(*Context, Sink) ([]Output, error) {
	return g.decls, nil
}

func TestGenerateInsertsDecls(t *testing.T) {
	src := mustParse(t, `package p

type X struct{ A int }
`)
	gen := mustParse(t, `package p

type Generated struct{ B int }
`)
	generatedDecl := gen.DeclList[0]

	old := generators
	t.Cleanup(func() { generators = old })
	generators = nil
	Register(fakeGenerator{
		name:    "inserter",
		modes:   ModeAnnotation,
		applies: true,
		decls:   []Output{{File: src, Decls: []syntax.Decl{generatedDecl}}},
	})

	p := NewPlan([]*syntax.File{src})
	p.Generate(testSink{t: t})

	if len(p.Generated()) != 1 {
		t.Fatalf("Generated() = %d decls, want 1", len(p.Generated()))
	}
	found := false
	for _, d := range src.DeclList {
		if d == generatedDecl {
			found = true
		}
	}
	if !found {
		t.Fatal("generated declaration was not appended to File.DeclList")
	}
}

func TestRegisterAndPlanActivation(t *testing.T) {
	old := generators
	t.Cleanup(func() { generators = old })
	generators = nil

	Register(fakeGenerator{name: "annotated", modes: ModeAnnotation, applies: true})

	if got := Generators(); len(got) != 1 || got[0].Name() != "annotated" {
		t.Fatalf("Generators() = %v, want one fake generator", got)
	}

	p := NewPlan(nil)
	if p.Empty() {
		t.Fatal("annotation generator did not activate the plan")
	}
}

type testSink struct {
	t *testing.T
}

func (s testSink) Errorf(pos syntax.Pos, format string, args ...any) {
	s.t.Helper()
	s.t.Errorf("unexpected diagnostic at %v: %s", pos, fmt.Sprintf(format, args...))
}

func findImport(t *testing.T, f *syntax.File, path string) *syntax.ImportDecl {
	t.Helper()
	for _, d := range f.DeclList {
		imp, ok := d.(*syntax.ImportDecl)
		if !ok || imp.Path == nil {
			continue
		}
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if p == path {
			return imp
		}
	}
	return nil
}

func lowerOne(t *testing.T, src string) (*Plan, *syntax.File, *Spec) {
	t.Helper()
	f := mustParse(t, src)
	p := NewPlan([]*syntax.File{f})
	if len(p.Specs) != 1 {
		t.Fatalf("got %d specs, want 1", len(p.Specs))
	}
	p.Lower(testSink{t: t})
	return p, f, p.Specs[0]
}

func TestLowerEntity(t *testing.T) {
	_, f, s := lowerOne(t, `package p

import "ecs"

type X entity {
	A int
}
`)

	if s.Kind != syntax.GoneEntity {
		t.Errorf("Kind = %v, want entity", s.Kind)
	}
	if s.Decl.Gone != syntax.GoneNone {
		t.Errorf("Decl.Gone = %v, want GoneNone after lowering", s.Decl.Gone)
	}

	st := s.Struct
	want := []string{"", "", "A"}
	if len(st.FieldList) != len(want) {
		t.Fatalf("got %d fields, want %d", len(st.FieldList), len(want))
	}
	for i, name := range want {
		got := ""
		if st.FieldList[i].Name != nil {
			got = st.FieldList[i].Name.Value
		}
		if got != name {
			t.Errorf("field %d name = %q, want %q", i, got, name)
		}
	}

	sel0, ok := st.FieldList[0].Type.(*syntax.SelectorExpr)
	if !ok || sel0.Sel == nil || sel0.Sel.Value != "MetaTag" {
		t.Fatalf("field 0 type = %v, want ecs.MetaTag", st.FieldList[0].Type)
	}
	sel1, ok := st.FieldList[1].Type.(*syntax.SelectorExpr)
	if !ok || sel1.Sel == nil || sel1.Sel.Value != "Archetype" {
		t.Fatalf("field 1 type = %v, want ecs.Archetype", st.FieldList[1].Type)
	}
	if len(st.TagList) < 2 || st.TagList[0] == nil || st.TagList[0].Value != "`ecs:\"archetype\"`" {
		t.Errorf("TagList[0] = %v, want `ecs:\"archetype\"`", st.TagList)
	}
	if st.TagList[1] != nil {
		t.Errorf("TagList[1] = %v, want nil", st.TagList[1])
	}

	imp := findImport(t, f, RuntimePath)
	if imp == nil {
		t.Fatalf("runtime import %q was not added", RuntimePath)
	}
	if imp.LocalPkgName != nil && imp.LocalPkgName.Value != "ecs" {
		t.Errorf("import alias = %v, want default ecs", imp.LocalPkgName)
	}

	// Lowering twice must not produce GONE specs again.
	if p2 := NewPlan([]*syntax.File{f}); !p2.Empty() {
		t.Errorf("plan after lowering is not empty: %d specs", len(p2.Specs))
	}
}

func TestLowerQueryAndWorld(t *testing.T) {
	_, _, q := lowerOne(t, `package p

import "ecs"

type X query {
	A int
}
`)

	if q.Kind != syntax.GoneQuery {
		t.Fatalf("Kind = %v, want query", q.Kind)
	}
	st := q.Struct
	if len(st.FieldList) != 3 {
		t.Fatalf("got %d fields, want 3", len(st.FieldList))
	}
	if sel, ok := st.FieldList[1].Type.(*syntax.SelectorExpr); !ok || sel.Sel == nil || sel.Sel.Value != "Query" {
		t.Fatalf("field 1 type = %v, want ecs.Query", st.FieldList[1].Type)
	}
	if len(st.TagList) < 1 || st.TagList[0] == nil || st.TagList[0].Value != "`ecs:\"query\"`" {
		t.Errorf("TagList[0] = %v, want `ecs:\"query\"`", st.TagList)
	}

	f := mustParse(t, `package p

import (
	"ecs"
	other "example.com/other"
)

type C struct{ A int }

type E entity {
	C *C
}

type W world {
	E
	other.T
	Soldier other.U
	Local E
}
`)
	p := NewPlan([]*syntax.File{f})
	p.Lower(testSink{t: t})

	var world *Spec
	for _, spec := range p.Specs {
		if spec.Kind == syntax.GoneWorld {
			world = spec
		}
	}
	if world == nil {
		t.Fatal("world spec not found")
	}
	wantEntities := []WorldEntity{
		{Field: "E", Type: "E", Name: "E"},
		{Field: "T", Type: "other.T", Pkg: "other", Name: "T"},
		{Field: "Soldier", Type: "other.U", Pkg: "other", Name: "U"},
		{Field: "Local", Type: "E", Name: "E"},
	}
	if len(world.WorldEntities) != len(wantEntities) {
		t.Fatalf("WorldEntities = %#v, want %#v", world.WorldEntities, wantEntities)
	}
	for i, want := range wantEntities {
		got := world.WorldEntities[i]
		if !got.Pos.IsKnown() {
			t.Errorf("WorldEntities[%d] has no position", i)
		}
		got.Pos = syntax.Pos{}
		if got != want {
			t.Fatalf("WorldEntities[%d] = %#v, want %#v", i, got, want)
		}
	}
	if world.Decl.Gone != syntax.GoneNone {
		t.Fatalf("world Gone = %v, want none after lowering", world.Decl.Gone)
	}
	st, ok := world.Decl.Type.(*syntax.StructType)
	if !ok || len(st.FieldList) != 4 {
		t.Fatalf("lowered world type = %#v, want four storage fields", world.Decl.Type)
	}
	wf := st.FieldList[0]
	if wf.Name == nil || wf.Name.Value != "E" {
		t.Fatalf("world field name = %v, want E", wf.Name)
	}
	if n, ok := wf.Type.(*syntax.Name); !ok || n.Value != "EStorage" {
		t.Fatalf("world field type = %v, want EStorage", wf.Type)
	}
	// Imported entity: field name is the local type name; type is a selector
	// pkg.TStorage, not a single identifier containing a dot.
	wf = st.FieldList[1]
	if wf.Name == nil || wf.Name.Value != "T" {
		t.Fatalf("world field name = %v, want T", wf.Name)
	}
	sel, ok := wf.Type.(*syntax.SelectorExpr)
	if !ok || sel.X == nil || sel.X.(*syntax.Name).Value != "other" || sel.Sel == nil || sel.Sel.Value != "TStorage" {
		t.Fatalf("world field type = %v, want other.TStorage", wf.Type)
	}

	wf = st.FieldList[2]
	if wf.Name == nil || wf.Name.Value != "Soldier" {
		t.Fatalf("world field name = %v, want Soldier", wf.Name)
	}
	sel, ok = wf.Type.(*syntax.SelectorExpr)
	if !ok || sel.Sel == nil || sel.Sel.Value != "UStorage" {
		t.Fatalf("world field type = %v, want other.UStorage", wf.Type)
	}

	wf = st.FieldList[3]
	if wf.Name == nil || wf.Name.Value != "Local" {
		t.Fatalf("world field name = %v, want Local", wf.Name)
	}
	if n, ok := wf.Type.(*syntax.Name); !ok || n.Value != "EStorage" {
		t.Fatalf("world field type = %v, want EStorage", wf.Type)
	}
}

func TestLowerReusesExistingImport(t *testing.T) {
	_, f, s := lowerOne(t, `package p

import e "ecs"

type X entity {
	A int
}
`)

	count := 0
	for _, d := range f.DeclList {
		if imp, ok := d.(*syntax.ImportDecl); ok && imp.Path != nil {
			if p, err := strconv.Unquote(imp.Path.Value); err == nil && p == RuntimePath {
				count++
			}
		}
	}
	if count != 1 {
		t.Fatalf("runtime import appears %d times, want 1", count)
	}

	sel, ok := s.Struct.FieldList[0].Type.(*syntax.SelectorExpr)
	if !ok {
		t.Fatalf("field 0 type = %T", s.Struct.FieldList[0].Type)
	}
	x, ok := sel.X.(*syntax.Name)
	if !ok || x.Value != "e" {
		t.Fatalf("marker uses %v, want alias e", sel.X)
	}
}

type recordingSink struct {
	err string
}

func (s *recordingSink) Errorf(pos syntax.Pos, format string, args ...any) {
	if s.err == "" {
		s.err = fmt.Sprintf(format, args...)
	}
}

func TestLowerRequiresRuntimeImport(t *testing.T) {
	f := mustParse(t, `package p

type X entity {
	A int
}
`)
	p := NewPlan([]*syntax.File{f})
	sink := new(recordingSink)
	p.Lower(sink)

	if !strings.Contains(sink.err, RuntimePath) {
		t.Fatalf("diagnostic = %q, want a hint mentioning %q", sink.err, RuntimePath)
	}
	if p.Specs[0].Decl.Gone == syntax.GoneNone {
		t.Error("declaration was lowered without the runtime import")
	}
}

func TestLowerKeepsExistingMarkers(t *testing.T) {
	_, _, s := lowerOne(t, "package p\n\nimport \"ecs\"\n\ntype X entity {\n\tecs.MetaTag `ecs:\"custom\"`\n\tecs.Archetype\n\tA int\n}\n")

	st := s.Struct
	if len(st.FieldList) != 3 {
		t.Fatalf("got %d fields, want the original 3", len(st.FieldList))
	}
	// The user's options stay, after the entity kind (D41).
	if len(st.TagList) < 1 || st.TagList[0] == nil || st.TagList[0].Value != "`ecs:\"archetype, custom\"`" {
		t.Errorf("existing tag was not merged: %v", st.TagList)
	}
}

// The tag keeps its other keys, and only the markers of package ecs count:
// a component that is named Query in another package is not one (R100).
func TestLowerMarkers(t *testing.T) {
	_, _, s := lowerOne(t, "package p\n\nimport (\n\t\"ecs\"\n\t\"q\"\n)\n\ntype X query {\n\tecs.MetaTag `json:\"-\" ecs:\"custom\" gog:\"a:\\\"b\\\"\"`\n\tq.Query\n}\n")
	st := s.Struct
	if want := "`ecs:\"query, custom\" json:\"-\" gog:\"a:\\\"b\\\"\"`"; !slices.ContainsFunc(st.TagList, func(l *syntax.BasicLit) bool { return l != nil && l.Value == want }) {
		t.Errorf("tags are %v, want %s", st.TagList, want)
	}
	var types []string
	for _, f := range st.FieldList {
		types = append(types, syntax.String(f.Type))
	}
	if want := []string{"ecs.Query", "ecs.MetaTag", "q.Query"}; !slices.Equal(types, want) {
		t.Errorf("fields are %v, want %v", types, want)
	}
}

func TestDumpSchema(t *testing.T) {
	f := mustParse(t, "package p\n\ntype X entity {\n\tA int\n\tB *Y `tag`\n}\n")
	p := NewPlan([]*syntax.File{f})

	var buf strings.Builder
	if err := DumpSchema(&buf, p); err != nil {
		t.Fatalf("DumpSchema: %v", err)
	}

	got := buf.String()
	for _, want := range []string{
		"# package p\n",
		"entity X\n",
		"  field A int\n",
		"  field B *Y `tag`\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("schema %q does not contain %q", got, want)
		}
	}
}

func TestWritePackageIsPlainGo(t *testing.T) {
	f := mustParse(t, `package p

import "ecs"

type C struct {
	Gold int
}

type X entity {
	Data *C
}
`)
	p := NewPlan([]*syntax.File{f})
	p.Lower(testSink{t: t})

	dir := gonetest.TempDir(t)
	if err := WritePackage(p.Files, dir, "example.com/p"); err != nil {
		t.Fatalf("WritePackage: %v", err)
	}

	pkgDir := filepath.Join(dir, "example.com_p")
	entries, err := os.ReadDir(pkgDir)
	if err != nil {
		t.Fatalf("reading dump dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d dumped files, want 1", len(entries))
	}

	name := filepath.Join(pkgDir, entries[0].Name())
	src, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), " entity ") {
		t.Errorf("dumped file still contains GONE syntax:\n%s", src)
	}

	if _, err := parser.ParseFile(token.NewFileSet(), name, src, 0); err != nil {
		t.Fatalf("dumped file is not valid Go: %v\n%s", err, src)
	}
}

// A trailing comment on the line above a declaration belongs to that line,
// not to the declaration.
func TestDocTextIgnoresTrailingComment(t *testing.T) {
	f := mustParse(t, `package p

var x = 1 // lazy:"set"
func (x X) lazy_A() string { return "" }

// own line
var y = 2 // trailing
func (x X) lazy_B() string { return "" }

/* block */
func (x X) lazy_C() string { return "" }
`)

	want := map[string]string{
		"lazy_A": "",
		"lazy_B": "",
		"lazy_C": "block",
	}
	for _, d := range f.DeclList {
		fd, ok := d.(*syntax.FuncDecl)
		if !ok {
			continue
		}
		if got := DocText(f, fd.Pos()); got != want[fd.Name.Value] {
			t.Errorf("DocText(%s) = %q, want %q", fd.Name.Value, got, want[fd.Name.Value])
		}
	}
}

// allSink records every diagnostic as "line: message".
type allSink struct {
	errs []string
}

func (s *allSink) Errorf(pos syntax.Pos, format string, args ...any) {
	s.errs = append(s.errs, fmt.Sprintf("%d: %s", pos.Line(), fmt.Sprintf(format, args...)))
}

// World entries that lowering cannot turn into storage fields, and repeated
// entries, must be reported instead of silently dropped.
func TestLowerWorldRejectsInvalidEntries(t *testing.T) {
	f := mustParse(t, `package p

import (
	"ecs"
	other "example.com/other"
)

type W world {
	Mover
	*Mover
	List []Mover
	Mover[int]
	Mover
	Alias Mover
	Alias other.Mover
	other.Mover
	Tagged Mover `+"`tag`"+`
}
`)
	p := NewPlan([]*syntax.File{f})
	s := new(allSink)
	p.Lower(s)

	want := []string{
		"10: GONE world W: invalid entry *Mover",
		"11: GONE world W: invalid entry []Mover",
		"12: GONE world W: invalid entry Mover[int]",
		"13: GONE world W: duplicate entry Mover (previous entry at line 9)",
		"15: GONE world W: duplicate entry Alias (previous entry at line 14)",
		"16: GONE world W: duplicate entry Mover (previous entry at line 9)",
		"17: GONE world W: entry Tagged: struct tags are not allowed",
	}
	if len(s.errs) != len(want) {
		t.Fatalf("diagnostics:\n%s\nwant %d", strings.Join(s.errs, "\n"), len(want))
	}
	for i, w := range want {
		if !strings.HasPrefix(s.errs[i], w) {
			t.Errorf("diagnostic %d = %q, want prefix %q", i, s.errs[i], w)
		}
	}
}

// a.gone and a.go would both be dumped as a.go.
func TestWritePackageUniqueNames(t *testing.T) {
	parseAs := func(name, src string) *syntax.File {
		f, err := syntax.Parse(syntax.NewFileBase(name), strings.NewReader(src), nil, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		return f
	}
	files := []*syntax.File{
		parseAs("a.gone", "package p\n\nvar FromGone = 1\n"),
		parseAs("a.go", "package p\n\nvar FromPlain = 1\n"),
		parseAs("A_1.go", "package p\n\nvar FromUpper = 1\n"),
		parseAs("b.gone", "package p\n\nvar FromB = 1\n"),
	}

	got := dumpFileNames(files)
	want := []string{"a_2.go", "a.go", "A_1.go", "b.go"}
	if !slices.Equal(got, want) {
		t.Fatalf("dumpFileNames = %q, want %q", got, want)
	}

	dir := gonetest.TempDir(t)
	if err := WritePackage(files, dir, "p"); err != nil {
		t.Fatalf("WritePackage: %v", err)
	}
	for i, name := range want {
		src, err := os.ReadFile(filepath.Join(dir, "p", name))
		if err != nil {
			t.Fatal(err)
		}
		decl := files[i].DeclList[0].(*syntax.VarDecl).NameList[0].Value
		if !strings.Contains(string(src), decl) {
			t.Errorf("%s does not contain %s:\n%s", name, decl, src)
		}
	}
}

// WriteMaterialized is the supported input of external generators: plain Go
// plus a manifest that maps every source file (including .gone) to its
// materialized output. The manifest must survive the name collision rules of
// dumpFileNames.
func TestWriteMaterialized(t *testing.T) {
	parseAs := func(name, src string) *syntax.File {
		f, err := syntax.Parse(syntax.NewFileBase(name), strings.NewReader(src), nil, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		return f
	}
	files := []*syntax.File{
		parseAs("a.gone", "package p\n\nvar FromGone = 1\n"),
		parseAs("a.go", "package p\n\nvar FromPlain = 1\n"),
	}

	dir := gonetest.TempDir(t)
	if err := WriteMaterialized(files, nil, dir, "example.com/p", false); err != nil {
		t.Fatalf("WriteMaterialized: %v", err)
	}

	pkgDir := filepath.Join(dir, "example.com_p")
	data, err := os.ReadFile(filepath.Join(pkgDir, "materialize.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m MaterializedManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("materialize.json: %v\n%s", err, data)
	}
	if m.Format != materializedFormat || m.Package != "example.com/p" {
		t.Errorf("manifest = %+v, want format %d, package example.com/p", m, materializedFormat)
	}
	want := []MaterializedFile{
		{Source: "a.gone", Output: "a_1.go"},
		{Source: "a.go", Output: "a.go"},
	}
	if !slices.Equal(m.Files, want) {
		t.Fatalf("manifest files = %+v, want %+v", m.Files, want)
	}

	for _, f := range want {
		src, err := os.ReadFile(filepath.Join(pkgDir, f.Output))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parser.ParseFile(token.NewFileSet(), f.Output, src, 0); err != nil {
			t.Errorf("%s is not valid Go: %v\n%s", f.Output, err, src)
		}
	}
	if _, err := os.Stat(filepath.Join(pkgDir, "materialize.json")); err != nil {
		t.Errorf("materialize.json was not written: %v", err)
	}
}

// A generated method that uses a field the compiler embedded in a struct of a
// .go source has no body in the view of the .gone file: the editor reads the
// struct from its source, which has no such field (R96).
func TestWriteMaterializedEmbedded(t *testing.T) {
	parseAs := func(name, src string) *syntax.File {
		f, err := syntax.Parse(syntax.NewFileBase(name), strings.NewReader(src), nil, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		return f
	}
	plain := parseAs("t.go", "package p\n\ntype T struct{ seed int }\n")
	view := parseAs("v.gone", "package p\n\ntype V struct{ n int }\n\nfunc (t *T) lazy_Name() int { return t.seed }\n")
	gen, err := ParseGenerated(`package p

type lazy_data_T struct{ _name int }
type lazy_data_V struct{ _name int }

func (t *T) Name() int { return t._name }
func (t T) Seed() int  { return t.seed }
func (v *V) Name() int { return v._name }
`)
	if err != nil {
		t.Fatal(err)
	}
	files := []*syntax.File{plain, view}
	ctx := &Context{Files: files}
	if !ctx.Embed("T", "lazy_data_T") || !ctx.Embed("V", "lazy_data_V") {
		t.Fatal("Embed failed")
	}
	view.DeclList = append(view.DeclList, gen...)
	dir := gonetest.TempDir(t)
	if err := WriteMaterialized(files, gen, dir, "example.com/p", false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "example.com_p", "v.go"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{"func (t *T) Name() int {\n\tpanic(", "return t.seed", "return v._name", "type lazy_data_T struct"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "t._name") {
		t.Errorf("a body uses the field the source of T does not have:\n%s", got)
	}

	// What the editor sees: the .go source and the view.
	fset := token.NewFileSet()
	var parsed []*ast.File
	for name, src := range map[string]string{"t.go": "package p\n\ntype T struct{ seed int }\n", "v.go": got} {
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		parsed = append(parsed, f)
	}
	if _, err := new(types.Config).Check("p", fset, parsed, nil); err != nil {
		t.Errorf("the editor's view: %v", err)
	}
	// The trees the compiler goes on with keep the bodies.
	if d := view.DeclList[len(view.DeclList)-3].(*syntax.FuncDecl); !strings.Contains(syntax.String(d.Body.List[0].(*syntax.ReturnStmt).Results), "_name") {
		t.Error("the compiled declaration changed")
	}
}

// TestWriteMaterializedGeneratedPart guards the declarations generated for a
// type of a plain .go source: the editor reads that source from disk, so they
// are also written as a file of their own (Generated, below _gen, which the
// go command skips), with the imports they name and no others. A .gone
// source has none: its materialized copy is what the editor reads.
func TestWriteMaterializedGeneratedPart(t *testing.T) {
	parseAs := func(name, src string) *syntax.File {
		f, err := syntax.Parse(syntax.NewFileBase(name), strings.NewReader(src), nil, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		return f
	}
	plain := parseAs("layout.go", "package p\n\nimport (\n\tc \"ecs\"\n\t\"fmt\"\n\t_ \"embed\"\n)\n\ntype L struct{ r c.Ref[int] }\n\nfunc (l L) S() string { return fmt.Sprint(l.r) }\n")
	view := parseAs("view.gone", "package p\n\ntype V struct{ L L }\n")
	genL, err := ParseGenerated("package p\n\nfunc (x *L) EcsCloneIds() {}\n\nfunc (x *L) EcsRemapIds(fn func(c.Id) c.Id) { x.r.Id = fn(x.r.Id) }\n")
	if err != nil {
		t.Fatal(err)
	}
	genV, err := ParseGenerated("package p\n\nfunc (x *V) EcsCloneIds() { x.L.EcsCloneIds() }\n")
	if err != nil {
		t.Fatal(err)
	}
	plain.DeclList = append(plain.DeclList, genL...)
	view.DeclList = append(view.DeclList, genV...)

	dir := gonetest.TempDir(t)
	if err := WriteMaterialized([]*syntax.File{plain, view}, append(genL, genV...), dir, "example.com/p", false); err != nil {
		t.Fatalf("WriteMaterialized: %v", err)
	}
	pkgDir := filepath.Join(dir, "example.com_p")
	data, err := os.ReadFile(filepath.Join(pkgDir, "materialize.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m MaterializedManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("materialize.json: %v\n%s", err, data)
	}
	want := []MaterializedFile{
		{Source: "layout.go", Output: "layout.go", Generated: "_gen/layout.go"},
		{Source: "view.gone", Output: "view.go"},
	}
	if !slices.Equal(m.Files, want) {
		t.Fatalf("manifest files = %+v, want %+v", m.Files, want)
	}

	src, err := os.ReadFile(filepath.Join(pkgDir, "_gen", "layout.go"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(src)
	for _, want := range []string{"package p\n", "import c \"ecs\"\n", "func (x *L) EcsCloneIds()", "func (x *L) EcsRemapIds("} {
		if !strings.Contains(got, want) {
			t.Errorf("generated part lacks %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"fmt", "embed", "func (l L) S()", "type L"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("generated part has %q:\n%s", unwanted, got)
		}
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "layout.go", src, 0); err != nil {
		t.Errorf("generated part is not valid Go: %v\n%s", err, src)
	}
	// The package directory keeps the whole package.
	full, err := os.ReadFile(filepath.Join(pkgDir, "layout.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(full), "func (x *L) EcsCloneIds()") {
		t.Errorf("materialized layout.go lost its generated methods:\n%s", full)
	}
}

// A grouped declaration keeps its group when materialized: a const group's
// iota and implicit repetition depend on it.
func TestWriteMaterializedGroups(t *testing.T) {
	src := `package p

import (
	"fmt"
	"strings"
)

type Opt int8

// Options.
const (
	// None is no option.
	None Opt = iota
	Some
)

var (
	A = fmt.Sprint(Some)
	B = strings.ToUpper(A)
)

type (
	T1 int
	T2 = T1
)

const Single = 3
`
	f, err := syntax.Parse(syntax.NewFileBase("g.go"), strings.NewReader(src), nil, nil, syntax.CheckBranches|syntax.SaveComments)
	if err != nil {
		t.Fatal(err)
	}
	out, err := materializedFile(f, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "g.go", out, 0); err != nil {
		t.Fatalf("materialized file is not valid Go: %v\n%s", err, out)
	}
	for _, want := range []string{
		"const (\n// None is no option.\n//line g.go:13\nNone Opt = iota\n//line g.go:14\nSome\n)\n",
		"var (\n//line g.go:18\nA = fmt.Sprint(Some)\n//line g.go:19\nB = strings.ToUpper(A)\n)\n",
		"type (\n//line g.go:23\nT1 int\n//line g.go:24\nT2 = T1\n)\n",
		"\nconst Single = 3\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("materialized file lacks %q:\n%s", want, out)
		}
	}
}

// TestWriteMaterializedGeneratedLine guards the //line directive of a
// generated declaration: it names <file>.gen.go, out of the source line
// map, at the line and column of the entity it was generated for, so that
// gopls can lead from generated code to that entity.
func TestWriteMaterializedGeneratedLine(t *testing.T) {
	f, err := syntax.Parse(syntax.NewFileBase("g.gone"), strings.NewReader("package p\n\ntype (\n\tA int\n)\n\n  type X struct{}\n"), nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	gen, err := syntax.Parse(syntax.NewFileBase("gen.gone"), strings.NewReader("package p\n\nfunc (X) Get() int { return 0 }\n"), nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	entity := f.DeclList[len(f.DeclList)-1]
	d := gen.DeclList[0]
	d.SetPos(entity.Pos())
	f.DeclList = append(f.DeclList, d)

	out, err := materializedFile(f, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("//line g.gone.gen.go:%d:%d\nfunc (X) Get() int", entity.Pos().RelLine(), entity.Pos().RelCol())
	if !strings.Contains(out, want) {
		t.Errorf("materialized file lacks %q:\n%s", want, out)
	}
	if !strings.Contains(out, "//line g.gone:7\ntype X struct") {
		t.Errorf("the entity's own directive changed:\n%s", out)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "g.gone", out, 0); err != nil {
		t.Fatalf("materialized file is not valid Go: %v\n%s", err, out)
	}
}

// TestWriteMaterializedFieldLine guards the directive of a generated
// declaration placed at a field (the ecs:"a" accessors, gone.LineCol): it is
// generated code although the field starts no declaration, at the column of
// the field name, and takes no doc comment of the user's file.
func TestWriteMaterializedFieldLine(t *testing.T) {
	f, err := syntax.Parse(syntax.NewFileBase("g.gone"), strings.NewReader("package p\n\n// X is the component.\ntype X struct {\n\t// Player is a field.\n\tPlayer int\n}\n"), nil, nil, syntax.SaveComments)
	if err != nil {
		t.Fatal(err)
	}
	field := f.DeclList[0].(*syntax.TypeDecl).Type.(*syntax.StructType).FieldList[0]
	var b strings.Builder
	b.WriteString("package p\n\n")
	LineCol(&b, field.Pos())
	b.WriteString("func (x X) Player() int {\n\treturn x.Player\n}\n")
	decls, err := ParseGenerated(b.String())
	if err != nil {
		t.Fatal(err)
	}
	f.DeclList = append(f.DeclList, decls...)

	got, err := materializedFile(f, map[syntax.Decl]bool{decls[0]: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := "\n//line g.gone.gen.go:6:2\nfunc (x X) Player() int"; !strings.Contains(got, want) {
		t.Errorf("materialized file lacks %q:\n%s", want, got)
	}
	if want := "//line g.gone:4\ntype X struct"; !strings.Contains(got, want) {
		t.Errorf("the component's own directive changed:\n%s", got)
	}
	if strings.Count(got, "// X is the component.") != 1 || strings.Contains(got, "Player is a field") {
		t.Errorf("doc comments copied onto the generated declaration:\n%s", got)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "g.gone", got, 0); err != nil {
		t.Fatalf("materialized file is not valid Go: %v\n%s", err, got)
	}
}

func TestGenerateUserMethodWins(t *testing.T) {
	src := mustParse(t, `package p

type X struct{ A int }

func (x *X) Get() int { return x.A }

type G[T any] struct{}

func (g G[T]) Name() string { return "user" }
`)
	gen := mustParse(t, `package p

func (x X) Get() int { return 0 }

func (x X) Set(v int) X { return x }

func (g *G[T]) Name() string { return "generated" }
`)

	old := generators
	t.Cleanup(func() { generators = old })
	generators = nil
	Register(fakeGenerator{
		name:    "methods",
		modes:   ModeAnnotation,
		applies: true,
		decls:   []Output{{File: src, Decls: gen.DeclList}},
	})
	Register(fakeGenerator{
		name:    "again",
		modes:   ModeAnnotation,
		applies: true,
		decls:   []Output{{File: src, Decls: gen.DeclList[1:2]}},
	})

	p := NewPlan([]*syntax.File{src})
	sink := &allErrorsSink{}
	p.Generate(sink)

	// X.Get and G.Name are user methods: skipped silently. X.Set is new.
	if len(p.Generated()) != 1 || p.Generated()[0] != gen.DeclList[1] {
		t.Fatalf("Generated() = %d decls, want only X.Set", len(p.Generated()))
	}
	// The second generator emits X.Set again: that is an error.
	if len(sink.errs) != 1 || !strings.Contains(sink.errs[0], "method X.Set is already generated") {
		t.Fatalf("errors = %q, want one duplicate-method error", sink.errs)
	}
}

// A .gone file may not declare names with the prefix of generated code; a
// plain .go file may: external generators write such names (R36).
func TestReservedNames(t *testing.T) {
	src := mustParse(t, `package p

import _gone_json "encoding/json"

type _gone_T struct{}

func (x X) _gone_op_Add() {}

var _gone_v, ok = 1, true

type X struct{}
`)
	old := generators
	t.Cleanup(func() { generators = old })
	generators = nil
	Register(fakeGenerator{name: "fake", modes: ModeAnnotation, applies: true})

	p := NewPlan([]*syntax.File{src})
	sink := &allErrorsSink{}
	p.Generate(sink)
	if len(sink.errs) != 4 {
		t.Fatalf("errors = %q, want four", sink.errs)
	}
	for i, name := range []string{"_gone_json", "_gone_T", "_gone_op_Add", "_gone_v"} {
		if !strings.Contains(sink.errs[i], name+": names starting with _gone_ are reserved") {
			t.Errorf("error %d = %q, want one for %s", i, sink.errs[i], name)
		}
	}

	plain, err := syntax.Parse(syntax.NewFileBase("plain.go"), strings.NewReader("package p\n\nvar _gone_v = 1\n"), nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	p = NewPlan([]*syntax.File{plain})
	sink = &allErrorsSink{}
	p.Generate(sink)
	if len(sink.errs) != 0 {
		t.Errorf("errors in a .go file = %q, want none", sink.errs)
	}

	defer func() {
		if recover() == nil {
			t.Error("Register(outer) did not panic")
		}
	}()
	Register(fakeGenerator{name: "outer"})
}
