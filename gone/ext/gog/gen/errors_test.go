// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"gone.ext/sdk"
)

// runGog runs the generator on package p of the source src.
func runGog(t *testing.T, src string) (string, error) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
	if err != nil {
		t.Fatalf("%v\n%s", err, src)
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: importer.Default()}
	pkg, err := conf.Check("p", fset, []*ast.File{f}, info)
	if err != nil {
		t.Fatalf("%v\n%s", err, src)
	}
	files, err := New().Generate(&sdk.Context{Packages: []*sdk.Package{
		{PkgPath: "p", Name: "p", Types: pkg, TypesInfo: info, Syntax: []*ast.File{f}, Fset: fset},
	}})
	if err != nil || len(files) == 0 {
		return "", err
	}
	return strings.ReplaceAll(files[0].Content, sdk.OuterPrefix, ""), nil
}

// runGogOver is runGog for a package p that imports base, a package with the
// source baseSrc.
func runGogOver(t *testing.T, baseSrc, src string) (string, error) {
	t.Helper()
	fset := token.NewFileSet()
	imp := pkgs{std: importer.Default(), by: map[string]*types.Package{}}
	var pkg *types.Package
	for _, p := range []struct{ path, src string }{{"base", baseSrc}, {"p", src}} {
		f, err := parser.ParseFile(fset, p.path+".go", p.src, parser.ParseComments)
		if err != nil {
			t.Fatalf("%v\n%s", err, p.src)
		}
		conf := types.Config{Importer: imp}
		if pkg, err = conf.Check(p.path, fset, []*ast.File{f}, nil); err != nil {
			t.Fatalf("%v\n%s", err, p.src)
		}
		imp.by[p.path] = pkg
	}
	files, err := New().Generate(&sdk.Context{Packages: []*sdk.Package{{PkgPath: "p", Name: "p", Types: pkg, Fset: fset}}})
	if err != nil || len(files) == 0 {
		return "", err
	}
	return strings.ReplaceAll(files[0].Content, sdk.OuterPrefix, ""), nil
}

// wantError checks that gog fails on src with an error that says want.
func wantError(t *testing.T, src, want string) {
	t.Helper()
	out, err := runGog(t, src)
	if err == nil {
		t.Errorf("no error; want %q\n%s", want, out)
	} else if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q\nwant %q", err, want)
	}
}

// What gog does not read in a tag is an error at the field, not a tag without
// effect (R109).
func TestTagErrors(t *testing.T) {
	const comps = `package p
import "ecs"; var _ ecs.Id
type Layer struct{ N int }
func (l *Layer) Init(z int) {}
func (l *Layer) Prepare() {}
func (l *Layer) PrepareNamed(n int) {}
type Plain struct{ N int }
`
	entity := func(tag string) string { return comps + ecsEntity("Unit", "\tLayer *Layer `"+tag+"`") }
	for _, tt := range []struct{ name, src, want string }{
		{"no closing quote", entity(`gog:"new: z`), "p: p.go:12:2: Unit.Layer: struct tag"},
		{"space after the key", entity(`gog: "new"`), "Unit.Layer: struct tag"},
		{"no closing brace", entity(`gog:"new: { z: '#1'"`), "p.go:12:2: Unit.Layer: gog tag"},
		{"no closing quote in the value", entity(`gog:"new: '#1"`), "Unit.Layer: gog tag"},
		{"trailing brace", entity(`gog:"new: a }"`), "Unit.Layer: gog tag"},
		{"key twice", entity(`gog:"new: a, new: b"`), "new: duplicate key"},
		{"unknown key", entity(`gog:"nwe: '#1'"`), `Unit.Layer: unknown key "nwe"`},
		{"misspelled prepare", entity(`gog:"new, prepar: { Layer: 'Named(1)' }"`), `unknown key "prepar"`},
		{"component tag", comps + "type C struct {\n\tN int `gog:\"new: { a: }\"`\n\tM int `gog:\"nwe: x\"`\n}\n", `C.M: unknown key "nwe"`},
		{"prepare is no map", entity(`gog:"new, prepare: 'Named(1)'"`), "Unit.Layer: prepare must be a map"},
		{"prepare without a value", entity(`gog:"new, prepare: { Layer }"`), "prepare: Layer: the value must be"},
		{"prepare of no field", entity(`gog:"new, prepare: { Lyaer: 'Named(1)' }"`), "p.go:12:2: Unit: gog prepare: the entity has no field Lyaer"},
		{"prepare without a method", entity(`gog:"new, prepare: { Layer: 'Nmaed(1)' }"`), "Unit: gog prepare: Layer has no method PrepareNmaed"},
		{"prepare in a component", comps + "type C struct {\n\tLayer *Layer `gog:\"new, prepare: { Layer: 'Named(1)' }\"`\n}\n", "C.Layer: gog prepare is for the fields of an entity"},
		{"extra value", entity(`gog:"new: '#1, #2'"`), "p.go:12:2: Unit.Layer: gog new: no parameter for #2 (it has z)"},
		{"extra key", entity(`gog:"new: { z: '#1', y: 'time.Second' }"`), "Unit.Layer: gog new: no parameter for y: time.Second (it has z)"},
		{"value for a plain field", comps + "type C struct {\n\tN int `gog:\"new: 'a, b'\"`\n}\n", "C.N: gog new: no parameter for b (it has n)"},
		{"no Init", comps + ecsEntity("Unit", "\tP *Plain `gog:\"new: '#1'\"`"), "Unit.P: gog new values need Plain.InitPersistent"},
		{"extra value of a base", entity(`gog:"new"`) + ecsEntity("Sub", "\tUnit `gog:\"new: 'a, b'\"`"), "Sub.Unit: gog new: no parameter for b (it has z)"},
	} {
		t.Run(tt.name, func(t *testing.T) { wantError(t, tt.src, tt.want) })
	}
	for _, tag := range []string{
		``, `gog:""`, `gog:"input_scheme"`, `gog:"new"`, `gog:"new: z, profession"`, `gog:"_new: 'a, b'"`, `gog:"no_input: { a: b }"`,
		"gog:\"new:\n\t\t'#1'\"", "gog:\"new:\n\t\t{ z: '#1' }\"", `json:"gog" gog:"new"`, `not a tag`,
	} {
		if _, err := runGog(t, entity(tag)); err != nil {
			t.Errorf("%s: %v", tag, err)
		}
	}
}

// The prepare overrides of a base's own tags hold in a subclass whose base has
// no Prepare of its own to call.
func TestPrepareOfBaseTag(t *testing.T) {
	const src = `package p
import "ecs"
type Layer struct{ N int }
func (l *Layer) PrepareNamed(n int) {}
func (l *Layer) PrepareOther() {}
`
	mid := ecsEntity("A", "\tLayer *Layer") + ecsEntity("B", "\tA `gog:\"prepare: { Layer: 'Named(1)' }\"`")
	out, err := runGog(t, src+mid+ecsEntity("C", "\tB"))
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, "func (e C) GeneratedPrepare() {\n\tif e.Layer != nil {\n\t\te.Layer.PrepareNamed(1)\n\t}\n}")
	out, err = runGog(t, src+mid+ecsEntity("C", "\tB `gog:\"prepare: { Layer: Other() }\"`"))
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, "e.Layer.PrepareOther()")

	wantError(t, src+mid+"func (B) Prepare() {}\n"+ecsEntity("C", "\tB `gog:\"prepare: { Layer: Other() }\"`"),
		"C: gog prepare: Layer: B.Prepare already prepares it")

	// It ran in the base's Prepare: an override of the field is prepared
	// without the part of the base.
	out, err = runGog(t, src+"type Top struct{}\nfunc (t *Top) Prepare() {}\ntype Sub struct {\n\tLayer\n\tTop *Top\n}\n"+
		mid+"func (B) Prepare() {}\n"+ecsEntity("C", "\tB\n\tLayer *Sub"))
	if err != nil {
		t.Fatal(err)
	}
	_, out, _ = strings.Cut(out, "func (e C) GeneratedPrepare() {")
	wantAll(t, out, "e.B.Prepare()", "e.Layer.Top.Prepare()")
	if strings.Contains(out, "e.Layer.PrepareNamed") {
		t.Errorf("the override of the base's tag runs again:\n%s", out)
	}
}

// The values for an abstract member of a base bind nothing: a subclass that
// declares the member initializes it.
func TestNewValuesOfAbstractBase(t *testing.T) {
	src := `package p
import "ecs"
type Model struct{ N int }
func (m *Model) Init(n int) {}
type Base struct {
	ecs.MetaTag ` + "`ecs:\"archetype\"`" + `
	ecs.Archetype
	Model *Model ` + "`ecs:\"abstract\" gog:\"new\"`" + `
}
` + ecsEntity("Unit", "\tBase `gog:\"new: 'a, b'\"`\n\tModel *Model `gog:\"new\"`")
	if _, err := runGog(t, src); err != nil {
		t.Fatal(err)
	}
}

// A name that gog needs and the user has as a field is an error with its
// position.
func TestFieldWithMethodName(t *testing.T) {
	const layer = `package p
import "ecs"; var _ ecs.Id
type Layer struct{ N int }
func (l *Layer) Prepare() {}
func (l *Layer) Dispose() {}
`
	wantError(t, layer+"type C struct {\n\tLayer *Layer `gog:\"new\"`\n\tPrepare func()\n}\n",
		"p.go:8:2: C: generated name Prepare clashes with a field")
	wantError(t, layer+ecsEntity("Unit", "\tLayer *Layer\n\tIsValid *Layer"),
		"p.go:11:2: Unit: generated name IsValid clashes with a field")
}

// gog calls no method under the name it had before D139: one left is an error,
// also in a component of a package without entities.
func TestRenamedMethods(t *testing.T) {
	const comp = "package p\nimport \"ecs\"; var _ ecs.Id\ntype C struct {\n\tecs.MetaTag `ecs:\"component\"`\n\tN int\n}\n"
	wantError(t, comp+"func (c *C) Defer() {}\n", "p.go:7:13: method Defer of C is called Dispose now, and nothing calls Defer: rename it (D139)")
	wantError(t, comp+"func (c *C) Dispose() {}\nfunc (c *C) BeforeDefer() C { return *c }\n", "method BeforeDefer of C is called BeforeDispose now")
	wantError(t, comp+"func (c *C) OnDispose() {}\n", "p.go:7:13: OnDispose is a hook of entities, and nothing calls that of the component C: name it Dispose (D152)")

	// One of another package, which need not be GONE, is reported at the field.
	base := func(method string) string { return "package base\ntype C struct{ N int }\n" + method + "\n" }
	const user = "package p\nimport (\"base\"; \"ecs\")\nvar _ ecs.Id\n"
	inEntity := user + ecsEntity("Unit", "\tC *base.C")
	const inComponent = user + "type D struct {\n\tecs.MetaTag `ecs:\"component\"`\n\tC base.C `gog:\"new\"`\n}\n"
	for _, tc := range []struct{ src, method, want string }{
		{inEntity, "func (c *C) Defer() {}", "p.go:8:2: method Defer of C is called Dispose now, and nothing calls Defer: rename it (D139)"},
		{inEntity, "func (c *C) AfterDefer() {}", "p.go:8:2: method AfterDefer of C is called AfterDispose now"},
		{inEntity, "func (c *C) OnDispose() {}", "p.go:8:2: OnDispose is a hook of entities"},
		{inEntity, "func (c *C) Defer(n int) {}", ""},
		{inEntity, "func (c *C) Dispose() {}", ""},
		{inComponent, "func (c *C) Defer() {}", "p.go:6:2: method Defer of C is called Dispose now"},
	} {
		_, err := runGogOver(t, base(tc.method), tc.src)
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s in base: %v, want %q", tc.method, err, tc.want)
		}
	}
	if _, err := runGog(t, comp+"func (c *C) Defer(n int) {}\nfunc (c *C) Dispose() {}\n"); err != nil {
		t.Errorf("a method that never was one of them: %v", err)
	}
}
