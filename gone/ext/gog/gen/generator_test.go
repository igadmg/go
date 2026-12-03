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
)

// check parses and type-checks a materialized-like package. The test source
// uses local MetaTag/Archetype markers, so it does not need the ecs package.
func check(t *testing.T, src string) *types.Package {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, src)
	}
	conf := types.Config{Importer: importer.Default()}
	pkg, err := conf.Check("p", fset, []*ast.File{f}, nil)
	if err != nil {
		t.Fatalf("type check: %v\n%s", err, src)
	}
	return pkg
}

func generate(t *testing.T, src string) string {
	t.Helper()
	pkg := check(t, src)
	entities := collectEntities(pkg)
	out, err := generatePackage(&toolsPackage{Name: pkg.Name(), Types: pkg}, entities)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	return out
}

const marker = `
type MetaTag struct{}
type Archetype struct{}
`

func TestGenerateLifecycle(t *testing.T) {
	src := `package p
` + marker + `
type C struct{ A int }
func (c *C) Init(a int) { c.A = a }
func (c *C) Prepare() {}
func (c *C) Defer() {}

type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C ` + "`gog:\"new\"`" + `
	_store *EStorage
}
type EStorage struct{}
`
	out := generate(t, src)
	for _, want := range []string{
		"func (e E) Prepare()",
		"func (e E) Defer()",
		"func (e E) Construct(a int) E",
		"e.C.Init(a)",
		"func NewE(s *EStorage, a int) E",
		"s.Make()",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

func TestUserMethodWins(t *testing.T) {
	src := `package p
` + marker + `
type C struct{}
func (c *C) Init() {}

type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C ` + "`gog:\"new\"`" + `
	_store *EStorage
}
type EStorage struct{}
func (e E) Init() {}
`
	out := generate(t, src)
	if strings.Contains(out, "func (e E) Init()") {
		t.Errorf("generated Init overrides the user's method:\n%s", out)
	}
	if !strings.Contains(out, "func NewE") {
		t.Errorf("NewE was not generated:\n%s", out)
	}
}

func TestAbstractEntity(t *testing.T) {
	src := `package p
` + marker + `
type C struct{}
func (c *C) Init() {}

type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C ` + "`gog:\"new\"`" + `
	_store EStorageI
}
type EStorageI interface{ any }
`
	out := generate(t, src)
	if strings.Contains(out, "func NewE") || strings.Contains(out, "func (e E) Construct") {
		t.Errorf("abstract entity got a constructor:\n%s", out)
	}
	if strings.Contains(out, "func (e E) Init()") {
		t.Errorf("abstract entity got an empty Init:\n%s", out)
	}
}

func TestInheritanceOverride(t *testing.T) {
	src := `package p
` + marker + `
type C struct{}
func (c *C) Init() {}
type C2 struct{}
func (c *C2) Init() {}

type Base struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C
	_store BaseStorageI
}
type BaseStorageI interface{ any }

type Derived struct {
	Base
	C *C2 ` + "`gog:\"new\"`" + `
	_store *DerivedStorage
}
type DerivedStorage struct{}
`
	out := generate(t, src)
	if strings.Contains(out, "e.Base.Init()") {
		t.Errorf("derived entity calls the generated base Init:\n%s", out)
	}
	if !strings.Contains(out, "func (e Derived) Construct() Derived") {
		t.Errorf("derived Construct was not generated:\n%s", out)
	}
	if !strings.Contains(out, "func NewDerived(s *DerivedStorage) Derived") ||
		!strings.Contains(out, "e = e.Construct()") {
		t.Errorf("NewDerived does not call Construct:\n%s", out)
	}
}

// The effective field list must keep the most derived declaration, not the
// base one with the same name.
func TestFlattenOverride(t *testing.T) {
	src := `package p
` + marker + `
type C struct{}
type C2 struct{}
type Base struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C
	_store BaseStorageI
}
type BaseStorageI interface{ any }
type Derived struct {
	Base
	C *C2
	_store *DerivedStorage
}
type DerivedStorage struct{}
`
	pkg := check(t, src)
	entities := collectEntities(pkg)
	var d *entity
	for _, e := range entities {
		if e.name == "Derived" {
			d = e
		}
	}
	if d == nil {
		t.Fatal("Derived was not collected")
	}
	for _, f := range d.fields {
		if f.name == "C" {
			if got := types.TypeString(f.typ, nil); !strings.Contains(got, "C2") {
				t.Fatalf("field C has type %s, want *C2", got)
			}
			return
		}
	}
	t.Fatal("field C not found")
}

func TestImportInSignature(t *testing.T) {
	src := `package p
import "time"
` + marker + `
type C struct{}
func (c *C) Init(at time.Time) {}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C ` + "`gog:\"new\"`" + `
	_store *EStorage
}
type EStorage struct{}
`
	out := generate(t, src)
	if !strings.Contains(out, `time "time"`) || !strings.Contains(out, "at time.Time") {
		t.Errorf("import was not added:\n%s", out)
	}
}

func TestTagParsing(t *testing.T) {
	cases := []struct {
		tag   string
		value string
		isNew bool
	}{
		{`gog:"new"`, "new", true},
		{`gog:"new: 'x'"`, "new: 'x'", true},
		{`gog:"new, prepare: Foo"`, "new, prepare: Foo", true},
		{`gog:"new: 'x', prepare: Foo"`, "new: 'x', prepare: Foo", true},
		{`gog:"prepare: Foo"`, "prepare: Foo", false},
		{`gog:""`, "", false},
		{`ecs:"a"`, "", false},
	}
	for _, c := range cases {
		value, isNew := gogTag(c.tag)
		if value != c.value || isNew != c.isNew {
			t.Errorf("gogTag(%q) = %q, %v; want %q, %v", c.tag, value, isNew, c.value, c.isNew)
		}
	}
	for _, c := range []struct{ value, want string }{
		{"new: '@.Draw'", "@.Draw"},
		{"new: 'x', prepare: Foo", "x"},
		{"new: \"x\"", "x"},
		{"new", ""},
		{"new, prepare: Foo", ""},
	} {
		if got := newExpr(c.value); got != c.want {
			t.Errorf("newExpr(%q) = %q, want %q", c.value, got, c.want)
		}
	}
}

func TestHooksAndShadowedParams(t *testing.T) {
	src := `package p
` + marker + `
type C struct{}
func (c *C) Init(e int, s string) {}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C ` + "`gog:\"new\"`" + `
	_store *EStorage
}
type EStorage struct{}
func (e E) BeforeInit() {}
func (e E) AfterInit() {}
`
	out := generate(t, src)
	for _, want := range []string{
		"func (e E) Init()",
		"e.BeforeInit()",
		"e.AfterInit()",
		"func (e E) Construct(e_ int, s_ string) E",
		"e.C.Init(e_, s_)",
		"func NewE(s *EStorage, e_ int, s_ string) E",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

func TestResolveExpr(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"@", "e"},
		{"@.C", "e.C"},
		{"#LayerGoods", "LayerGoods"},
		{"foo.Bar", "foo.Bar"},
	} {
		if got := resolveExpr(c.in); got != c.want {
			t.Errorf("resolveExpr(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSelfExpressionInComponent(t *testing.T) {
	src := `package p
` + marker + `
type C struct{}
func (c *C) Init(other *C) {}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C ` + "`gog:\"new: '@.C'\"`" + `
	_store *EStorage
}
type EStorage struct{}
`
	out := generate(t, src)
	if !strings.Contains(out, "e.C.Init(e.C)") {
		t.Errorf("@.C was not resolved:\n%s", out)
	}
	if strings.Contains(out, "Construct(") {
		// A self expression needs no parameter.
		if strings.Contains(out, "Construct(other") {
			t.Errorf("self expression became a parameter:\n%s", out)
		}
	}
}

func TestUserInitWithParamsSkipsNew(t *testing.T) {
	src := `package p
` + marker + `
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	_store *EStorage
}
type EStorage struct{}
func (e E) Init(n int) {}
`
	out := generate(t, src)
	if strings.Contains(out, "func NewE(") {
		t.Errorf("NewE was generated for a user Init with parameters:\n%s", out)
	}
	if strings.Contains(out, "func (e E) Init()") {
		t.Errorf("user Init was replaced:\n%s", out)
	}
}

func TestVariadicInit(t *testing.T) {
	src := `package p
` + marker + `
type C struct{}
func (c *C) Init(xs ...int) {}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C ` + "`gog:\"new\"`" + `
	_store *EStorage
}
type EStorage struct{}
`
	out := generate(t, src)
	if !strings.Contains(out, "e.C.Init(xs...)") || !strings.Contains(out, "xs []int") {
		t.Errorf("variadic Init was not spread:\n%s", out)
	}
}

func TestNewZeroParamInitNotCalledTwice(t *testing.T) {
	src := `package p
` + marker + `
type C struct{}
func (c *C) Init() {}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C ` + "`gog:\"new\"`" + `
	_store *EStorage
}
type EStorage struct{}
`
	out := generate(t, src)
	if !strings.Contains(out, "func (e E) Construct() E {") || !strings.Contains(out, "e.C.Init()") {
		t.Errorf("Construct does not initialize the gog:new component:\n%s", out)
	}
	if strings.Contains(out, "func (e E) Init()") {
		t.Errorf("an empty Init was generated:\n%s", out)
	}
	if strings.Count(out, "e.C.Init()") != 1 {
		t.Errorf("component Init called %d times:\n%s", strings.Count(out, "e.C.Init()"), out)
	}
}

func TestNewWithoutInitIsNoop(t *testing.T) {
	src := `package p
` + marker + `
type C struct{ A int }
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C ` + "`gog:\"new\"`" + `
	_store *EStorage
}
type EStorage struct{}
`
	out := generate(t, src)
	if !strings.Contains(out, "func NewE(s *EStorage) E") {
		t.Errorf("NewE was not generated:\n%s", out)
	}
	if strings.Contains(out, "Construct()") {
		t.Errorf("a no-Init component produced a Construct call:\n%s", out)
	}
}

func TestBaseLifecycleIsCalled(t *testing.T) {
	src := `package p
` + marker + `
type B struct{}
func (b *B) Init() {}
type C struct{}
func (c *C) Init() {}
type Base struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	B *B
	_store BaseStorageI
}
type BaseStorageI interface{ any }
func (b Base) Init() { b.B.Init() }

type Derived struct {
	Base
	C *C
	_store *DerivedStorage
}
type DerivedStorage struct{}
`
	out := generate(t, src)
	if !strings.Contains(out, "func (e Derived) Init()") ||
		!strings.Contains(out, "e.Base.Init()") ||
		!strings.Contains(out, "e.C.Init()") {
		t.Fatalf("derived Init does not call the base and its own component:\n%s", out)
	}
	if strings.Contains(out, "e.B.Init()") {
		t.Errorf("derived Init initializes a base field directly:\n%s", out)
	}
}

func TestNoEmptyLifecycle(t *testing.T) {
	src := `package p
` + marker + `
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	_store *EStorage
}
type EStorage struct{}
`
	out := generate(t, src)
	for _, name := range []string{"Init", "Prepare", "Defer"} {
		if strings.Contains(out, "func (e E) "+name+"()") {
			t.Errorf("empty %s was generated:\n%s", name, out)
		}
	}
	if !strings.Contains(out, "func NewE(s *EStorage) E") || strings.Contains(out, "e.Init()") {
		t.Errorf("NewE calls a missing Init:\n%s", out)
	}
}

func TestComponentConstruct(t *testing.T) {
	src := `package p
` + marker + `
type C struct {
	N int ` + "`gog:\"new\"`" + `
}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C ` + "`gog:\"new: n\"`" + `
	_store *EStorage
}
type EStorage struct{}
`
	out := generate(t, src)
	for _, want := range []string{
		"func (e *C) Init(n int)",
		"e.N = n",
		"func (e E) Construct(n int) E",
		"e.C.Init(n)",
		"func NewE(s *EStorage, n int) E",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

func TestComponentDeferWrapper(t *testing.T) {
	src := `package p
` + marker + `
type C struct{}
func (c *C) DeferPersistent() {}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C
	_store *EStorage
}
type EStorage struct{}
`
	out := generate(t, src)
	for _, want := range []string{
		"func (e *C) Defer()",
		"e.DeferPersistent()",
		"func (e E) Defer()",
		"e.C.Defer()",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

func TestComponentParamDedup(t *testing.T) {
	src := `package p
` + marker + `
type C struct{}
func (c *C) Init(n int) {}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	A *C ` + "`gog:\"new\"`" + `
	B *C ` + "`gog:\"new\"`" + `
	_store *EStorage
}
type EStorage struct{}
`
	out := generate(t, src)
	if strings.Count(out, "n int") != 2 { // Construct and NewE
		t.Errorf("unexpected parameter declaration count:\n%s", out)
	}
	if strings.Count(out, "e.A.Init(n)") != 1 || strings.Count(out, "e.B.Init(n)") != 1 {
		t.Errorf("components are not both initialized:\n%s", out)
	}
}

func TestCyclicComponents(t *testing.T) {
	src := `package p
` + marker + `
type A struct{ B *B }
type B struct{ A *A }
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	A *A
	_store *EStorage
}
type EStorage struct{}
`
	out := generate(t, src)
	if !strings.Contains(out, "func NewE(s *EStorage) E") {
		t.Fatalf("cyclic components broke generation:\n%s", out)
	}
}

func TestNestedComponentInit(t *testing.T) {
	src := `package p
` + marker + `
type Child struct {
	N int ` + "`gog:\"new\"`" + `
}
type Parent struct {
	Child *Child ` + "`gog:\"new: n\"`" + `
}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	Parent *Parent ` + "`gog:\"new: n\"`" + `
	_store *EStorage
}
type EStorage struct{}
`
	out := generate(t, src)
	for _, want := range []string{
		"func (e *Child) Init(n int)",
		"func (e *Parent) Init(n int)",
		"if e.Child == nil {",
		"e.Child.Init(n)",
		"e.Parent.Init(n)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

func TestPrepareOverride(t *testing.T) {
	src := `package p
` + marker + `
type C struct{}
func (c *C) Prepare() {}
func (c *C) PrepareNamed(id int) {}
type Base struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C
	_store BaseStorageI
}
type BaseStorageI interface{ any }
type Derived struct {
	Base ` + "`gog:\"new: '@.C', prepare: { C: 'Named(7)' }\"`" + `
	_store *DerivedStorage
}
type DerivedStorage struct{}
`
	out := generate(t, src)
	if !strings.Contains(out, "e.C.PrepareNamed(7)") {
		t.Errorf("prepare override was not generated:\n%s", out)
	}
}
