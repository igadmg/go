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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gone.ext/sdk"
)

// runInherited generates package heir, whose Heir embeds the Screen of package
// p with the methods in src. inRun says that p is generated in the same run;
// else gog reads its source.
func runInherited(t *testing.T, src string, inRun bool) (string, error) {
	t.Helper()
	fset := token.NewFileSet()
	imp := pkgs{std: importer.Default(), by: map[string]*types.Package{}}
	check := func(path, src string) *sdk.Package {
		t.Helper()
		f, err := parser.ParseFile(fset, path+".go", src, parser.ParseComments)
		if err != nil {
			t.Fatalf("%v\n%s", err, src)
		}
		info := &types.Info{Defs: map[*ast.Ident]types.Object{}}
		conf := types.Config{Importer: imp}
		pkg, err := conf.Check(path, fset, []*ast.File{f}, info)
		if err != nil {
			t.Fatalf("%v\n%s", err, src)
		}
		imp.by[path] = pkg
		return &sdk.Package{PkgPath: path, Name: path, Types: pkg, TypesInfo: info, Syntax: []*ast.File{f}, Fset: fset}
	}
	check("rect2", rectSrc)
	check("raylib", rlSrc)
	check("input", inputSrc)
	base := check("p", src)
	const heirSrc = `package heir
import (
	"ecs"
	"p"
)
const Mine = "not the one of p"
type Heir struct {
	ecs.MetaTag ` + "`ecs:\"archetype\"`" + `
	ecs.Archetype
	p.Screen
}
type HeirStorage struct{ ecs.BaseStorage }
func (s *HeirStorage) Make(size ...int) Heir { return Heir{} }
`
	heir := check("heir", heirSrc)

	ctx := &sdk.Context{Packages: []*sdk.Package{heir}, Fset: fset, Importer: imp}
	if inRun {
		ctx.Packages = []*sdk.Package{base, heir}
	} else {
		name := filepath.Join(t.TempDir(), "p.go")
		if err := os.WriteFile(name, []byte(src), 0o666); err != nil {
			t.Fatal(err)
		}
		ctx.Files = map[string][]string{"p": {name}}
	}
	out, err := New().Generate(ctx)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(out[len(out)-1].Content, sdk.OuterPrefix, ""), nil
}

// The names in the tag of an inherited method are those of its file (D126).
func TestInheritedInput(t *testing.T) {
	good := screenSrc(handler("InputA", "", "{ a: { default: { KeyInputEntity: { key: [ rl.A, Mine ] } } } }") + "const Mine = rl.B\n")
	for _, tt := range []struct{ name, src, want, err string }{
		{"names", good, "input.KeySet{raylib.A, p.Mine}", ""},
		{"no such type", strings.Replace(good, "{ KeyInputEntity:", "{ KeyInputEntty:", 1), "", "Heir.InputA: gog input: a: no input item type KeyInputEntty"},
		{"method not exported", strings.ReplaceAll(good, "InputA", "inputA"), "", "Heir inherits the gog input of inputA from package p and cannot use inputA, which is not exported"},
		{"name not exported", strings.ReplaceAll(good, "Mine", "mine"), "", "the tag is inherited from package p and uses its mine, which is not exported"},
	} {
		for _, inRun := range []bool{true, false} {
			out, err := runInherited(t, tt.src, inRun)
			switch {
			case tt.err == "" && err != nil:
				t.Errorf("%s, in the run %v: %v", tt.name, inRun, err)
			case tt.err != "" && (err == nil || !strings.Contains(err.Error(), "p.go:")):
				t.Errorf("%s, in the run %v: error %v; want one with a position", tt.name, inRun, err)
			case !strings.Contains(out, tt.want):
				t.Errorf("%s, in the run %v: no %q in\n%s", tt.name, inRun, tt.want, out)
			}
			if tt.name == "no such type" && inRun {
				continue // the error of Screen itself comes first
			}
			if err != nil && !strings.Contains(err.Error(), tt.err) {
				t.Errorf("%s, in the run %v: error %q\nwant %q", tt.name, inRun, err, tt.err)
			}
		}
	}
}
