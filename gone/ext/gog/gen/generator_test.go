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
	return strings.ReplaceAll(out, sdk.OuterPrefix, "")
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
func (c *C) Dispose() {}

type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C ` + "`gog:\"new\"`" + `
}
type EStorage struct{}
`
	out := generate(t, src)
	for _, want := range []string{
		"func (e E) Prepare()",
		"func (e E) OnDispose()",
		// gogen-gog's protocol: the values go to Init, not to Construct.
		"func (e E) InitPersistent(rs ecs.ReentrySet, a int) {\n\te.C.Init(a)\n}",
		"func (e E) Init(rs ecs.ReentrySet, a int) {\n\te.InitPersistent(ecs.ReentrySet{}, a)\n}",
		"func NewE(s *EStorage, a int) E {\n\te := s.Make()\n\te.Init(ecs.ReentrySet{}, a)\n\treturn e\n}",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

func TestUserMethodWins(t *testing.T) {
	src := `package p
import "ecs"
type C struct{}
func (c *C) Init() {}
` + ecsEntity("E", "\tC *C `gog:\"new\"`") + `
func (e E) Init(rs ecs.ReentrySet) {}
`
	out := generate(t, src)
	if strings.Contains(out, "func (e E) Init(") {
		t.Errorf("generated Init overrides the user's method:\n%s", out)
	}
	if !strings.Contains(out, "func NewE(s *EStorage) E {\n\te := s.Make()\n\te.Init(ecs.ReentrySet{})\n") {
		t.Errorf("NewE does not call the user's Init:\n%s", out)
	}
}

// An abstract entity (no storage: an ecs:"abstract" field, 11.inheritance.md)
// gets its passes and Init, so a subclass in another package can call them,
// but nothing that makes one. Its abstract field is the override's.
func TestAbstractEntity(t *testing.T) {
	src := `package p
import "ecs"
type C struct{ N int ` + "`gog:\"new\"`" + ` }
type M struct{ V int ` + "`gog:\"new\"`" + ` }
type E struct {
	ecs.MetaTag ` + "`ecs:\"archetype\"`" + `
	ecs.Archetype
	C *C ` + "`gog:\"new\"`" + `
	Model *M ` + "`ecs:\"abstract\" gog:\"new\"`" + `
}
type EStorageI interface{ any }
var _EType = ecs.TypeId{}
`
	out := generate(t, src)
	wantAll(t, out,
		"func (e E) InitPersistent(rs ecs.ReentrySet, n int) {\n\te.C.InitPersistent(rs, n)\n}",
		"func (e E) Init(rs ecs.ReentrySet, n int) {\n\te.InitPersistent(ecs.ReentrySet{}, n)\n}",
	)
	for _, no := range []string{"func NewE", "func NewFromPoolE", "func NewEBlock", "GogAllocate", "e.Model"} {
		if strings.Contains(out, no) {
			t.Errorf("abstract entity output has %q:\n%s", no, out)
		}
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
}
type BaseStorageI interface{ any }

type Derived struct {
	Base
	C *C2 ` + "`gog:\"new\"`" + `
}
type DerivedStorage struct{}
`
	out := generate(t, src)
	if strings.Contains(out, "e.Base.") {
		t.Errorf("derived entity calls the generated base methods:\n%s", out)
	}
	wantAll(t, out,
		// The derived C (a *C2) is initialized, not the base's.
		"func (e Derived) InitPersistent(rs ecs.ReentrySet) {\n\te.C.Init()\n}",
		"func NewDerived(s *DerivedStorage) Derived {\n\te := s.Make()\n\te.Init(ecs.ReentrySet{})\n",
	)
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
}
type BaseStorageI interface{ any }
type Derived struct {
	Base
	C *C2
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
}
type EStorage struct{}
`
	out := generate(t, src)
	if !strings.Contains(out, `time "time"`) || !strings.Contains(out, "at time.Time") {
		t.Errorf("import was not added:\n%s", out)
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
}
type EStorage struct{}
func (e E) BeforeInit() {}
func (e E) AfterInit() {}
`
	out := generate(t, src)
	for _, want := range []string{
		"func (e E) Init(rs ecs.ReentrySet, e_ int, s_ string) {\n\te.BeforeInit()\n\te.InitPersistent(ecs.ReentrySet{}, e_, s_)\n\te.AfterInit()\n}",
		"func (e E) InitPersistent(rs ecs.ReentrySet, e_ int, s_ string) {\n\te.C.Init(e_, s_)\n}",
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
}
type EStorage struct{}
`
	out := generate(t, src)
	if !strings.Contains(out, "e.C.Init(xs...)") || !strings.Contains(out, "xs ...int") || !strings.Contains(out, "e.Init(ecs.ReentrySet{}, xs...)") {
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
}
type EStorage struct{}
`
	out := generate(t, src)
	if !strings.Contains(out, "func (e E) InitPersistent(rs ecs.ReentrySet) {\n\te.C.Init()\n}") {
		t.Errorf("InitPersistent does not initialize the gog:new component:\n%s", out)
	}
	if strings.Contains(out, "Construct") {
		t.Errorf("an empty Construct was generated:\n%s", out)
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

// A pass the base declares is called; its fields are not handled again.
func TestBaseLifecycleIsCalled(t *testing.T) {
	src := `package p
import "ecs"
type MetaTag struct{}
type Archetype struct{}
type B struct{}
func (b *B) Init() {}
type C struct{}
func (c *C) Init() {}
type Base struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	B *B ` + "`gog:\"new\"`" + `
}
type BaseStorageI interface{ any }
func (b Base) InitPersistent(rs ecs.ReentrySet) { b.B.Init() }

type Derived struct {
	Base
	C *C ` + "`gog:\"new\"`" + `
}
type DerivedStorage struct{}
`
	out := generate(t, src)
	if !strings.Contains(out, "func (e Derived) InitPersistent(rs ecs.ReentrySet) {\n\te.Base.InitPersistent(rs)\n\te.C.Init()\n}") {
		t.Fatalf("derived InitPersistent does not call the base and its own component:\n%s", out)
	}
	if strings.Contains(out, "e.B.Init()") {
		t.Errorf("derived InitPersistent initializes a base field directly:\n%s", out)
	}
}

func TestNoEmptyLifecycle(t *testing.T) {
	src := `package p
` + marker + `
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
}
type EStorage struct{}
`
	out := generate(t, src)
	for _, name := range []string{"Init", "Prepare", "OnDispose", "Dispose", "Free", "Store", "Restore"} {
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
}
type EStorage struct{}
`
	out := generate(t, src)
	for _, want := range []string{
		"func (e *C) InitPersistent(rs ecs.ReentrySet, n int) {\n\tif !rs.Once(e) {\n\t\treturn\n\t}\n\te.N = n\n}",
		"func (e E) InitPersistent(rs ecs.ReentrySet, n int) {\n\te.C.InitPersistent(rs, n)\n}",
		"func NewE(s *EStorage, n int) E",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

func TestComponentDisposeWrapper(t *testing.T) {
	src := `package p
` + marker + `
type C struct{}
func (c *C) DisposePersistent() {}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C
}
type EStorage struct{}
`
	out := generate(t, src)
	for _, want := range []string{
		"func (e *C) Dispose()",
		"e.DisposePersistent()",
		"func (e E) OnDispose()",
		"e.C.Dispose()",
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
}
type EStorage struct{}
`
	out := generate(t, src)
	if strings.Count(out, "n int") != 3 { // InitPersistent, Init and NewE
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
}
type EStorage struct{}
`
	out := generate(t, src)
	for _, want := range []string{
		"func (e *Child) InitPersistent(rs ecs.ReentrySet, n int)",
		"func (e *Parent) InitPersistent(rs ecs.ReentrySet, n int)",
		"if e.Child == nil {",
		"e.Child.InitPersistent(rs, n)",
		"e.Parent.InitPersistent(rs, n)",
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
}
type BaseStorageI interface{ any }
type Derived struct {
	Base ` + "`gog:\"prepare: { C: 'Named(7)' }\"`" + `
}
type DerivedStorage struct{}
`
	out := generate(t, src)
	if !strings.Contains(out, "e.C.PrepareNamed(7)") {
		t.Errorf("prepare override was not generated:\n%s", out)
	}
}

// ecs:"reference" on a component pointer: the component does not own the
// other one, so no pass goes through it. Two components that refer to each
// other had a Prepare that called itself without end (R101).
func TestReferenceComponentIsNotOwned(t *testing.T) {
	src := `package p
import "ecs"
type View struct {
	Panel *Panel ` + "`ecs:\"reference\"`" + `
	Mark  ecs.Ref[Mark]
}
type Panel struct {
	Owner *View ` + "`ecs:\"reference\"`" + `
	Mark  ecs.Ref[Mark]
}
func (*View) Init()  {}
func (*Panel) Init() {}
` + ecsEntity("Mark", "") + ecsEntity("E", "\tView *View\n\tPanel *Panel")
	out := generate(t, src)
	for _, bad := range []string{"e.Panel.Prepare()", "e.Owner.Prepare()", "e.Panel.Dispose()", "e.Owner.Dispose()"} {
		for _, c := range []string{"View", "Panel"} {
			for _, m := range []string{"GeneratedPrepare", "Dispose"} {
				if body := declOf(out, "func (e *"+c+") "+m+"()"); strings.Contains(body, bad) {
					t.Errorf("%s.%s goes through a reference:\n%s", c, m, body)
				}
			}
		}
	}
	// The entity owns both and prepares each once.
	wantAll(t, out, "e.View.Prepare()", "e.Panel.Prepare()")
}

// The plan of a component must not depend on the order of a map: components
// that own each other are planned from the first by name (R101).
func TestGenerateIsDeterministic(t *testing.T) {
	src := `package p
` + marker + `
type A struct{ B *B; N int ` + "`gog:\"new\"`" + ` }
type B struct{ C *C ` + "`gog:\"new\"`" + ` }
type C struct{ A *A ` + "`gog:\"new\"`" + ` }
func (*C) BeforePrepare() {}
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	A *A
	B *B
	C *C
}
type EStorage struct{}
`
	first := generate(t, src)
	for range 50 {
		if out := generate(t, src); out != first {
			t.Fatalf("two outputs for one source:\n%s\n-----\n%s", first, out)
		}
	}
}

// A user Prepare with parameters is called by a prepare override or by hand,
// never by the generated Prepare of what holds the component (R104).
func TestPrepareWithParams(t *testing.T) {
	src := `package p
` + marker + `
type C struct{ Child *Child }
func (*C) Prepare(layer int) {}
type Child struct{ N int }
func (*Child) Prepare() {}
type Outer struct{ C *C }
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
	C *C
	Outer *Outer
}
type EStorage struct{}
`
	out := generate(t, src)
	if strings.Contains(out, "e.C.Prepare()") {
		t.Errorf("Prepare(layer int) is called without arguments:\n%s", out)
	}
	// Its members are still prepared by the method it can call.
	wantAll(t, out, "func (e *C) GeneratedPrepare() {")
}
