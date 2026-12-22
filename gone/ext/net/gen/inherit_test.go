// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Minimal runtime packages: the generated code is type-checked against them.
const fakeEcs = `package ecs
type Id struct{ N int }
type TypeT int
type TypeId struct{ Id TypeT }
type MetaTag struct{}
type Archetype struct{ Id Id }
type Ref[T any] struct{ id Id }
func MakeRef[T any](id Id) Ref[T] { return Ref[T]{id} }
func (r Ref[T]) Load() (T, bool) { var t T; return t, true }
`

const fakeNet = `package net
import "ecs"
type RpcFunc func(id ecs.Id, data any) (any, bool)
type RpcFuncsMap map[int]RpcFunc
type RpcTypeFuncsMap map[ecs.TypeT]RpcFuncsMap
type Codec struct{}
func (c *Codec) AddSchema(pkg string, hash uint64) {}
func AddType[T any](c *Codec) {}
type RemoteCaller interface{ Call(id ecs.Id, epoch uint64, method int, params any) (any, error) }
type Remote struct {
	Id     ecs.Id
	Epoch  uint64
	Caller RemoteCaller
}
func (r Remote) Call(method int, params any) (any, error) { return nil, nil }
`

// universe type-checks packages from source, generates their net code and
// checks the generated code with them.
type universe struct {
	t    *testing.T
	fset *token.FileSet
	pkgs map[string]*types.Package
}

func newUniverse(t *testing.T) *universe {
	u := &universe{t: t, fset: token.NewFileSet(), pkgs: map[string]*types.Package{}}
	u.add("ecs", fakeEcs)
	u.add("gone.ext/net", fakeNet)
	return u
}

func (u *universe) Import(path string) (*types.Package, error) {
	if p, ok := u.pkgs[path]; ok {
		return p, nil
	}
	return importer.Default().Import(path)
}

func (u *universe) check(path string, srcs ...string) (*types.Package, error) {
	var files []*ast.File
	for i, src := range srcs {
		f, err := parser.ParseFile(u.fset, path+"/"+strconv.Itoa(i)+".go", src, 0)
		if err != nil {
			u.t.Fatalf("parse %s: %v\n%s", path, err, src)
		}
		files = append(files, f)
	}
	conf := types.Config{Importer: u}
	return conf.Check(path, u.fset, files, nil)
}

func (u *universe) add(path, src string) {
	pkg, err := u.check(path, src)
	if err != nil {
		u.t.Fatalf("type check %s: %v", path, err)
	}
	u.pkgs[path] = pkg
}

// generate generates the package path from src without registering it.
func (u *universe) generate(path, src string) (string, error) {
	pkg, err := u.check(path, src)
	if err != nil {
		u.t.Fatalf("type check %s: %v\n%s", path, err, src)
	}
	out, err := generatePackage(&packagesPackage{Name: pkg.Name(), Types: pkg})
	return plain(out), err
}

// gen generates the package path from src, type-checks the result with the
// source and registers the package for importers.
func (u *universe) gen(path, src string) string {
	u.t.Helper()
	out, err := u.generate(path, src)
	if err != nil {
		u.t.Fatalf("generate %s: %v", path, err)
	}
	pkg, err := u.check(path, src, out)
	if err != nil {
		u.t.Fatalf("generated code of %s does not compile: %v\n%s", path, err, out)
	}
	u.pkgs[path] = pkg
	return out
}

func (u *universe) constant(path, name string) int64 {
	u.t.Helper()
	c, ok := u.pkgs[path].Scope().Lookup(name).(*types.Const)
	if !ok {
		u.t.Fatalf("%s.%s is not a constant", path, name)
	}
	v, _ := constant.Int64Val(c.Val())
	return v
}

// ent declares an entity x with fields; a concrete one has a storage.
func ent(x, fields string, concrete bool) string {
	s := `
type ` + x + ` struct {
	ecs.MetaTag ` + "`ecs:\"archetype\"`" + `
	ecs.Archetype
` + fields + `
}
`
	if concrete {
		s += "var _" + x + "Type = ecs.TypeId{}\ntype " + x + "Storage struct{}\n"
	}
	return s
}

var blanks = regexp.MustCompile(`[ \t]+`)

// contains checks out for wants, ignoring gofmt alignment.
func contains(t *testing.T, out string, wants ...string) {
	t.Helper()
	norm := blanks.ReplaceAllString(out, " ")
	for _, want := range wants {
		if !strings.Contains(norm, blanks.ReplaceAllString(want, " ")) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

// Root (abstract, rpc) <- Mid (abstract, no rpc) <- Leaf (concrete).
func TestInheritChain(t *testing.T) {
	u := newUniverse(t)
	out := u.gen("p", `package p
import "ecs"
`+ent("Root", "", false)+`
func (Root) rpc_B(x int) int { return x }
func (Root) rpc_A() {}
`+ent("Mid", "\tRoot", false)+ent("Leaf", "\tMid", true)+`
func (Leaf) rpc_C() {}
`+ent("NoRpc", "", false)+ent("Child", "\tNoRpc", true)+`
func (Child) rpc_X() {}
`)
	contains(t, out,
		"Rpc_id_Root_A = iota + 1\n",
		"Rpc_id_Root_last = Rpc_id_Root_B",
		"const Rpc_id_Mid_last = Rpc_id_Root_last",
		"Rpc_id_Leaf_C = iota + 1 + Rpc_id_Mid_last",
		"Rpc_id_Child_X = iota + 1\n",
		"type Remote_Mid struct{ Remote_Root }",
		"type Remote_Leaf struct{ Remote_Mid }",
		"type Remote_Child struct{ gonenet.Remote }",
		"return e.rpc_B(params.X), true",
	)
	if strings.Contains(out, "Rpc_id_NoRpc") || strings.Contains(out, "Remote_NoRpc") {
		t.Errorf("a base without rpc methods got declarations:\n%s", out)
	}
	if strings.Contains(out, "_RootType") || strings.Contains(out, "_MidType") {
		t.Errorf("an abstract entity got a dispatch entry:\n%s", out)
	}
	// The table of Leaf has the inherited methods under Root's ids.
	leaf := out[strings.Index(out, "_LeafType.Id"):]
	leaf = leaf[:strings.Index(leaf, "\n\t\t},")]
	contains(t, leaf, "Rpc_id_Root_A:", "Rpc_id_Root_B:", "Rpc_id_Leaf_C:")
	for name, want := range map[string]int64{
		"Rpc_id_Root_A": 1, "Rpc_id_Root_B": 2, "Rpc_id_Root_last": 2,
		"Rpc_id_Mid_last": 2, "Rpc_id_Leaf_C": 3, "Rpc_id_Leaf_last": 3,
		"Rpc_id_Child_X": 1,
	} {
		if got := u.constant("p", name); got != want {
			t.Errorf("%s = %d, want %d", name, got, want)
		}
	}
}

// A derived entity that redeclares a base method dispatches the base id to
// the base's method and its own id to its own.
func TestInheritShadowed(t *testing.T) {
	u := newUniverse(t)
	out := u.gen("p", `package p
import "ecs"
`+ent("Base", "", true)+`
func (Base) rpc_Ping() {}
`+ent("Derived", "\tBase", true)+`
func (Derived) rpc_Ping(x int) {}
`)
	contains(t, out,
		"e.Base.rpc_Ping()",
		"e.rpc_Ping(params.X)",
		"Rpc_id_Derived_Ping = iota + 1 + Rpc_id_Base_last",
	)
}

// A base in another package: its ids are continued through the package's
// constants and its methods are dispatched through its helper.
func TestInheritOtherPackage(t *testing.T) {
	u := newUniverse(t)
	base := `package a
import "ecs"
` + ent("Base", "", false) + `
func (Base) rpc_Ping(n int) int { return n }
func (Base) rpc_remote_Hello() {}
`
	u.gen("x/a", base)
	src := `package b
import (
	"ecs"
	"x/a"
)
` + ent("Derived", "\ta.Base", true) + `
func (Derived) rpc_Own() {}
`
	out := u.gen("x/b", src)
	contains(t, out,
		`a "x/a"`,
		"Rpc_id_Derived_Own = iota + 1 + a.Rpc_id_Base_last",
		"a.Rpc_id_Base_Ping: func(",
		"return a.Rpc_Dispatch_Base(e.Base, a.Rpc_id_Base_Ping, data)",
		"type Remote_Derived struct{ a.Remote_Base }",
		"const Rpc_id_Derived_remote_last = a.Rpc_id_Base_remote_last",
	)
	if got := u.constant("x/b", "Rpc_id_Derived_Own"); got != 2 {
		t.Errorf("Rpc_id_Derived_Own = %d, want 2", got)
	}

	// The schema hash of the derived package changes with its base.
	h1 := schemaHashOf(t, out)
	u2 := newUniverse(t)
	u2.gen("x/a", base+"func (Base) rpc_Aaa() {}\n")
	out2 := u2.gen("x/b", src)
	if h2 := schemaHashOf(t, out2); h1 == h2 {
		t.Errorf("schema hash did not change with a method added to the base")
	}
}

// A base of another package with rpc methods must have net code: without
// it the derived code would not compile. A base generated in the same run
// is accepted (R37).
func TestInheritBaseWithoutNetCode(t *testing.T) {
	u := newUniverse(t)
	u.add("x/a", `package a
import "ecs"
`+ent("Base", "", false)+`
func (Base) rpc_Ping(n int) int { return n }
`)
	src := `package b
import (
	"ecs"
	"x/a"
)
` + ent("Derived", "	a.Base", true)
	_, err := u.generate("x/b", src)
	if err == nil || !strings.Contains(err.Error(), "the base a.Base has rpc methods, but x/a has no code of gone.ext/net") {
		t.Fatalf("err = %v, want one for the base without net code", err)
	}
	pkg, err := u.check("x/b", src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := generatePackage(&packagesPackage{Name: "b", Types: pkg, Generating: map[string]bool{"x/a": true}}); err != nil {
		t.Errorf("with x/a generated in the same run: %v", err)
	}
}

func TestInheritTwoBases(t *testing.T) {
	u := newUniverse(t)
	_, err := u.generate("p", `package p
import "ecs"
`+ent("A", "", false)+ent("B", "", false)+`
func (A) rpc_X() {}
`+ent("C", "\tA\n\tB", true))
	if err == nil || !strings.Contains(err.Error(), "at most one base entity") {
		t.Fatalf("two bases: err = %v", err)
	}
}

var hashRE = regexp.MustCompile(`Rpc_SchemaHash uint64 = (0x[0-9a-f]+)`)

func schemaHashOf(t *testing.T, out string) uint64 {
	t.Helper()
	m := hashRE.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no Rpc_SchemaHash:\n%s", out)
	}
	h, err := strconv.ParseUint(m[1], 0, 64)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestSchemaHash(t *testing.T) {
	hash := func(methods string) uint64 {
		u := newUniverse(t)
		return schemaHashOf(t, u.gen("p", "package p\nimport \"ecs\"\n"+ent("E", "", true)+methods))
	}
	base := "func (E) rpc_Ping(n int) {}\nfunc (E) rpc_remote_Hi() {}\n"
	h := hash(base)
	if h2 := hash(base); h2 != h {
		t.Errorf("hash is not stable: %#x != %#x", h, h2)
	}
	for _, changed := range []string{
		base + "func (E) rpc_Add() {}\n",                                           // a method added
		base + "func (E) rpc_remote_Bye() {}\n",                                    // a remote method added
		"func (E) rpc_Ping(n int64) {}\nfunc (E) rpc_remote_Hi() {}\n",             // a parameter type
		"func (E) rpc_Ping(n int) int { return 0 }\nfunc (E) rpc_remote_Hi() {}\n", // a result
	} {
		if hash(changed) == h {
			t.Errorf("hash did not change for:\n%s", changed)
		}
	}
}

func TestNameClashes(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
	}{
		{"scope id", ent("E", "", true) + "func (E) rpc_Ping() {}\nconst Rpc_id_E_Ping = 1\n",
			"E.rpc_Ping: generated name Rpc_id_E_Ping clashes with a declaration of the package"},
		{"scope params", ent("E", "", true) + "func (E) rpc_Ping(x int) {}\ntype rpc_E_Ping_params int\n",
			"E.rpc_Ping: generated name rpc_E_Ping_params clashes with a declaration of the package"},
		{"scope remote proxy", ent("E", "", true) + "func (E) rpc_remote_Ping() {}\ntype Remote_E int\n",
			"E: generated name Remote_E clashes with a declaration of the package"},
		{"scope hash", ent("E", "", true) + "func (E) rpc_Ping() {}\nvar Rpc_SchemaHash = 1\n",
			"generated name Rpc_SchemaHash clashes with a declaration of the package"},
		{"scope register", ent("E", "", true) + "func (E) rpc_Ping() {}\nfunc Rpc_Register() {}\n",
			"generated name Rpc_Register clashes"},
		{"rpc_last", ent("E", "", true) + "func (E) rpc_last() {}\n",
			"E.rpc_last: generated name Rpc_id_E_last clashes with the name generated for E"},
		{"rpc_remote_last", ent("E", "", true) + "func (E) rpc_remote_last() {}\n",
			"E.rpc_remote_last: generated name Rpc_id_E_remote_last clashes with the name generated for E"},
		{"generated vs generated", ent("E", "", true) + ent("E_remote", "", true) +
			"func (E) rpc_remote_X() {}\nfunc (E_remote) rpc_X() {}\n",
			"clashes with the name generated for E"},
		{"server and remote", ent("E", "", true) + "func (E) rpc_X() {}\nfunc (E) rpc_remote_X() {}\n",
			"E.rpc_remote_X: proxy method Remote_E.X clashes with E.rpc_X"},
		{"server and remote inherited", ent("B", "", false) + ent("E", "\tB", true) +
			"func (B) rpc_X() {}\nfunc (E) rpc_remote_X() {}\n",
			"E.rpc_remote_X: proxy method Remote_E.X clashes with B.rpc_X"},
		{"proxy reserved", ent("E", "", true) + "func (E) rpc_Call() {}\n",
			"E.rpc_Call: proxy method Remote_E.Call clashes with net.Remote.Call"},
		{"digit", ent("E", "", true) + "func (E) rpc_2x() {}\n", `E.rpc_2x: the proxy method cannot be named "2x"`},
		{"remote digit", ent("E", "", true) + "func (E) rpc_remote_2x() {}\n", `E.rpc_remote_2x: the proxy method cannot be named "2x"`},
		{"keyword", ent("E", "", true) + "func (E) rpc_type() {}\n", `E.rpc_type: the proxy method cannot be named "type"`},
		{"no name", ent("E", "", true) + "func (E) rpc_() {}\n", `E.rpc_: the proxy method cannot be named ""`},
		{"no remote name", ent("E", "", true) + "func (E) rpc_remote_() {}\n", `E.rpc_remote_: the proxy method cannot be named ""`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := newUniverse(t)
			_, err := u.generate("p", "package p\nimport \"ecs\"\n"+tc.src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// Generated parameter fields and proxy arguments are unique.
func TestParamNames(t *testing.T) {
	u := newUniverse(t)
	out := u.gen("p", "package p\nimport \"ecs\"\n"+ent("E", "", true)+
		"func (E) rpc_F(Arg1 int, _ int, r string, _x bool, a, A int) {}\n")
	contains(t, out,
		"Arg1  int", "Arg1_ int", "R     string", "P_x   bool", "A     int", "Arg5  int",
		"e.rpc_F(params.Arg1, params.Arg1_, params.R, params.P_x, params.A, params.Arg5)",
		"func (r Remote_E) F(Arg1 int, arg1 int, r_ string, _x bool, a int, A int)",
	)
}

// A user package named ecs (or gonenet) does not take the runtime's alias,
// and no alias shadows a declaration of the package.
func TestUserPackageNamedEcs(t *testing.T) {
	u := newUniverse(t)
	u.add("game/ecs", "package ecs\ntype Vec struct{ X int }\n")
	u.add("game/gonenet", "package gonenet\ntype Addr string\n")
	out := u.gen("p", `package p
import (
	"ecs"
	gecs "game/ecs"
	gnet "game/gonenet"
	stdtime "time"
)
var time = 1
`+ent("E", "", true)+`
func (E) rpc_Move(v gecs.Vec, a gnet.Addr, at stdtime.Time) {}
`)
	contains(t, out,
		`ecs "ecs"`, `ecsx "game/ecs"`,
		`gonenet "gone.ext/net"`, `gonenetx "game/gonenet"`,
		`timex "time"`,
		"V  ecsx.Vec", "A  gonenetx.Addr", "At timex.Time",
		"e, ok := ecs.MakeRef[E](id).Load()",
	)
}

// rpc_remote_ methods are dispatched on the peer that receives them (D90):
// their ids count down from -1, so they never meet the server ids, and a
// derived entity continues its base's remote ids.
func TestRemoteDispatch(t *testing.T) {
	u := newUniverse(t)
	out := u.gen("p", `package p
import "ecs"
`+ent("Root", "", false)+`
func (Root) rpc_Ping() {}
func (Root) rpc_remote_Hello(n int) int { return n }
func (Root) rpc_remote_Bye() {}
`+ent("Leaf", "\tRoot", true)+`
func (Leaf) rpc_remote_Own() {}
`)
	contains(t, out,
		"Rpc_id_Root_remote_Bye = -(iota + 1)\n",
		"Rpc_id_Leaf_remote_Own = -(iota + 1) + Rpc_id_Root_remote_last",
		"Rpc_id_Root_remote_Hello: func(",
		"params, ok := data.(rpc_Root_remote_Hello_params)",
		"return e.rpc_remote_Hello(params.N), true",
		"Rpc_id_Leaf_remote_Own: func(",
		"func Rpc_Dispatch_Root(e Root, method int, data any) (any, bool) {",
		"case Rpc_id_Root_remote_Hello:",
	)
	for name, want := range map[string]int64{
		"Rpc_id_Root_Ping": 1, "Rpc_id_Root_remote_Bye": -1, "Rpc_id_Root_remote_Hello": -2,
		"Rpc_id_Root_remote_last": -2, "Rpc_id_Leaf_remote_Own": -3, "Rpc_id_Leaf_remote_last": -3,
	} {
		if got := u.constant("p", name); got != want {
			t.Errorf("%s = %d, want %d", name, got, want)
		}
	}
}

// An entity with only rpc_remote_ methods in its chain still gets a table
// entry, and a derived entity of another package reaches them through the
// base's dispatch helper.
func TestRemoteOnlyOtherPackage(t *testing.T) {
	u := newUniverse(t)
	u.gen("x/a", `package a
import "ecs"
`+ent("Link", "", true)+`
func (Link) rpc_remote_Upload(types []string) {}
`)
	out := u.gen("x/b", `package b
import (
	"ecs"
	"x/a"
)
`+ent("ProjectLink", "\ta.Link", true)+`
func (ProjectLink) rpc_Info() int { return 0 }
`)
	contains(t, out,
		"a.Rpc_id_Link_remote_Upload: func(",
		"return a.Rpc_Dispatch_Link(e.Link, a.Rpc_id_Link_remote_Upload, data)",
	)
	if got := u.constant("x/a", "Rpc_id_Link_remote_Upload"); got != -1 {
		t.Errorf("Rpc_id_Link_remote_Upload = %d, want -1", got)
	}
}

// Rpc_Register records the parameter structs and the results of the
// package's methods in the codec, once each; interface results are left to
// the engine.
func TestCodecTypes(t *testing.T) {
	u := newUniverse(t)
	out := u.gen("p", `package p
import (
	"ecs"
	"time"
)
`+ent("E", "", true)+`
func (E) rpc_At(at time.Time) time.Time { return at }
func (E) rpc_Again() time.Time { return time.Time{} }
func (E) rpc_Any() any { return nil }
func (E) rpc_remote_Up(n int) {}
`)
	contains(t, out,
		"gonenet.AddType[rpc_E_At_params](codec)",
		"gonenet.AddType[time.Time](codec)",
		"gonenet.AddType[rpc_E_remote_Up_params](codec)",
	)
	if strings.Count(out, "AddType[time.Time]") != 1 || strings.Contains(out, "AddType[any]") {
		t.Errorf("result types registered wrongly:\n%s", out)
	}
}
