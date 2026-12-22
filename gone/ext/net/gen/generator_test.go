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

const marker = `
type MetaTag struct{}
type Archetype struct{}
`

func generate(t *testing.T, src string) string {
	t.Helper()
	pkg := check(t, src)
	out, err := generatePackage(&packagesPackage{Name: pkg.Name(), Types: pkg})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	return plain(out)
}

// plain removes the marks of package-level names, as package sdk does.
func plain(src string) string { return strings.ReplaceAll(src, sdk.OuterPrefix, "") }

func TestRpcMethods(t *testing.T) {
	src := `package p
` + marker + `
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
}
type EStorage struct{}

func (e E) rpc_Ping() {}
func (e E) rpc_Add(a int, b int) int { return a + b }
func (e E) rpc_remote_Thing(x int) {}
`
	out := generate(t, src)
	for _, want := range []string{
		"var Rpc_TypeFuncsMap gonenet.RpcTypeFuncsMap",
		"func Rpc_Register(codec *gonenet.Codec) gonenet.RpcTypeFuncsMap",
		"_EType.Id: gonenet.RpcFuncsMap{",
		"Rpc_id_E_Ping:",
		"Rpc_id_E_Add:",
		"type rpc_E_Add_params struct",
		"A int",
		"B int",
		"return e.rpc_Add(params.A, params.B), true",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "type Remote_E struct") {
		t.Errorf("remote proxy type is missing:\n%s", out)
	}
	if !strings.Contains(out, "Rpc_id_E_remote_Thing") {
		t.Errorf("remote method id is missing:\n%s", out)
	}
	if !strings.Contains(out, "func (r Remote_E) Thing(x int) (any, error)") {
		t.Errorf("remote proxy method is missing:\n%s", out)
	}
}

func TestRpcNoParams(t *testing.T) {
	src := `package p
` + marker + `
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
}
type EStorage struct{}
func (e E) rpc_Ping() {}
`
	out := generate(t, src)
	if strings.Contains(out, "rpc_E_Ping_params") {
		t.Errorf("a method without parameters got a params struct:\n%s", out)
	}
	if !strings.Contains(out, "if data != nil") {
		t.Errorf("no-nil check is missing:\n%s", out)
	}
}

func TestRpcMultiResult(t *testing.T) {
	src := `package p
` + marker + `
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
}
type EStorage struct{}
func (e E) rpc_Two() (int, int) { return 1, 2 }
`
	pkg := check(t, src)
	_, err := generatePackage(&packagesPackage{Name: pkg.Name(), Types: pkg})
	if err == nil {
		t.Fatal("multi-result rpc method was accepted")
	}
	// A remote method is dispatched too (D90): the same limit.
	pkg = check(t, strings.Replace(src, "rpc_Two", "rpc_remote_Two", 1))
	if _, err := generatePackage(&packagesPackage{Name: pkg.Name(), Types: pkg}); err == nil {
		t.Fatal("multi-result rpc_remote_ method was accepted")
	}
}

// An abstract entity gets ids (a derived entity continues them), a proxy and
// a dispatch helper, but no dispatch entry: it cannot be resolved by id.
func TestRpcAbstractNoEntry(t *testing.T) {
	src := `package p
` + marker + `
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
}
type EStorageI interface{ any }
func (e E) rpc_Ping() {}
`
	out := generate(t, src)
	if strings.Contains(out, "_EType") {
		t.Errorf("abstract entity got a dispatch entry:\n%s", out)
	}
	for _, want := range []string{"Rpc_id_E_Ping = iota + 1", "Rpc_id_E_last = Rpc_id_E_Ping", "type Remote_E struct"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

func TestRpcImportedParam(t *testing.T) {
	src := `package p
import "time"
` + marker + `
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
}
type EStorage struct{}
func (e E) rpc_At(t time.Time) {}
`
	out := generate(t, src)
	if !strings.Contains(out, `time "time"`) || !strings.Contains(out, "T time.Time") {
		t.Errorf("imported parameter type was not imported:\n%s", out)
	}
}

func TestTwoEntities(t *testing.T) {
	src := `package p
` + marker + `
type A struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
}
type AStorage struct{}
func (a A) rpc_One() {}

type B struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
}
type BStorage struct{}
func (b B) rpc_Two(x string) {}
`
	out := generate(t, src)
	for _, want := range []string{
		"_AType.Id: gonenet.RpcFuncsMap{",
		"_BType.Id: gonenet.RpcFuncsMap{",
		"Rpc_id_A_One",
		"Rpc_id_B_Two",
		"type rpc_B_Two_params struct",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

func TestRpcVariadic(t *testing.T) {
	src := `package p
` + marker + `
type E struct {
	MetaTag ` + "`ecs:\"archetype\"`" + `
	Archetype
}
type EStorage struct{}
func (e E) rpc_Sum(xs ...int) int { return 0 }
`
	out := generate(t, src)
	if !strings.Contains(out, "params.Xs...") {
		t.Errorf("variadic argument is not spread:\n%s", out)
	}
	// The proxy is variadic too (R37).
	if !strings.Contains(out, "func (r Remote_E) Sum(xs ...int) (any, error)") {
		t.Errorf("the proxy is not variadic:\n%s", out)
	}
}
