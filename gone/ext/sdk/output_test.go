// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sdk_test

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"
	"testing"

	gog "gone.ext/gog/gen"
	net "gone.ext/net/gen"
	"gone.ext/sdk"
)

// world is a set of packages that import each other, gone.ext/net and the
// standard library.
type world struct {
	t    *testing.T
	fset *token.FileSet
	std  types.Importer
	pkgs map[string]*types.Package
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, fset: token.NewFileSet(), std: importer.Default(), pkgs: map[string]*types.Package{}}
	names, err := filepath.Glob("../net/*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, name := range names {
		if !strings.HasSuffix(name, "_test.go") {
			files = append(files, w.parse(name, nil))
		}
	}
	w.pkgs["gone.ext/net"], _ = w.check("gone.ext/net", files, true)
	return w
}

func (w *world) Import(path string) (*types.Package, error) {
	if p := w.pkgs[path]; p != nil {
		return p, nil
	}
	return w.std.Import(path)
}

func (w *world) parse(name string, src any) *ast.File {
	w.t.Helper()
	f, err := parser.ParseFile(w.fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		w.t.Fatalf("%v\n%v", err, src)
	}
	return f
}

func (w *world) check(path string, files []*ast.File, bodies bool) (*types.Package, *types.Info) {
	w.t.Helper()
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: w, IgnoreFuncBodies: !bodies}
	pkg, err := conf.Check(path, w.fset, files, info)
	if err != nil {
		w.t.Fatal(err)
	}
	return pkg, info
}

// add adds the package path of the source src with what gog and net generate
// for it, which must compile. It returns the generated files.
func (w *world) add(path, src string) string {
	w.t.Helper()
	f := w.parse(path+".go", src)
	pkg, info := w.check(path, []*ast.File{f}, false)
	out, err := sdk.Run(&sdk.Context{Packages: []*sdk.Package{{
		PkgPath: path, Name: pkg.Name(), Types: pkg, TypesInfo: info, Syntax: []*ast.File{f},
	}}}, []sdk.Generator{gog.New(), net.New()})
	if err != nil {
		w.t.Fatal(err)
	}
	files := []*ast.File{f}
	text := ""
	for _, o := range out {
		text += o.Content
		files = append(files, w.parse(path+"/"+o.Name, o.Content))
	}
	if strings.Contains(text, sdk.OuterPrefix) {
		w.t.Errorf("marks are left:\n%s", text)
	}
	defer func() {
		if w.t.Failed() {
			w.t.Log(text)
		}
	}()
	w.pkgs[path], _ = w.check(path, files, true)
	return text
}

// ent declares entity x as the compiler lowers it.
func ent(x, fields string) string {
	return strings.ReplaceAll(`
type @ struct {
	ecs.MetaTag `+"`ecs:\"archetype\"`"+`
	ecs.Archetype
`+fields+`
}
var _@Type = ecs.TypeId{}
type @Storage struct{}
func (s *@Storage) Make(size ...int) @ { return @{} }
func (@) EcsLoad(id ecs.Id) (@, bool) { return @{}, false }
func (@) EcsRelease(id ecs.Id) bool { return false }
func (@) EcsHeldBy(s any) bool { return false }
`, "@", x)
}

// The parameters and locals of generated code hide no name it uses, whatever
// the user calls the packages, types and parameters.
func TestOutputNames(t *testing.T) {
	const newTag = " `gog:\"new\"`\n"
	unit := ent("Unit", "\tC *C"+newTag)
	for _, tt := range []struct{ name, src string }{
		{"parameter named like a package", `
type C struct{ N int }
func (c *C) Init(ecs, C int) {}
` + unit},
		{"parameter named like the entity", `
type C struct{}
func (c *C) Init(unit int) {}
` + ent("unit", "\tC *C"+newTag)},
		{"keyword", `
type C struct {
	Type int` + newTag + `
	Func string` + newTag + `
}
` + unit},
		{"predeclared", `
type D struct{ N int` + newTag + ` }
type C struct {
	New int` + newTag + `
	Nil int` + newTag + `
	D   *D` + newTag + `
}
` + unit},
		{"parameters that give way", `
type C struct{}
func (c *C) Init(e, e_ int, s_ string, s int, _ bool, arg4 int) {}
` + unit},
		{"locals", `
type C struct{}
func (c *C) Init(pool, _pool, _r, _ok int) {}
` + unit},
		{"locals of an owned entity", `
type C struct{ N int }
func (c *C) Init(n int) {}
type Owner struct {
	R ecs.Ref[Unit] ` + "`gog:\"new: '_x'\"`" + `
	Q ecs.Ref[Unit] ` + "`gog:\"new: '_ok'\"`" + `
}
` + unit + ent("Top", "\tO *Owner"+newTag)},
		{"global with the name of a parameter", `
const layer = 3
type C struct{}
func (c *C) Init(z int, layer string) {}
` + ent("Unit", "\tC *C `gog:\"new: '#layer, layer'\"`")},
		{"an import named like a generated function", `
type C struct{}
func (c *C) Init(d clock.Duration) {}
type time struct{}
` + unit},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			w.add("x/p", "package p\n\nimport \"ecs\"\nimport clock \"time\"\n\nvar _ clock.Duration\n"+tt.src)
		})
	}
}

// The same for what is imported.
func TestOutputPackageNames(t *testing.T) {
	for _, name := range []string{"world", "rs", "e", "s", "id", "data", "ok", "method", "r", "codec", "params"} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.add("x/a", "package "+name+"\n\nimport \"ecs\"\n\ntype T struct{ N int }\n"+ent("Base", "\tT *T")+`
func (Base) rpc_Ping(n int) int { return n }
func (Base) rpc_remote_Pong(n int) T { return T{} }
`)
			w.add("x/b", "package b\n\nimport (\n\t\"ecs\"\n\tq \"x/a\"\n)\n"+`
type C struct {
	R ecs.Ref[q.Base] `+"`gog:\"new\"`"+`
	T *q.T            `+"`gog:\"new\"`"+`
}
func (c *C) Init(t q.T) {}
`+ent("Unit", "\tq.Base\n\tC *C `gog:\"new\"`\n")+`
func (Unit) rpc_Own(t q.T) q.T { return t }
`)
		})
	}
}
