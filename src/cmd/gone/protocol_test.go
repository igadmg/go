// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"internal/testenv"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// protocolFile is a parsed source file of one side of the protocol.
type protocolFile struct {
	t    *testing.T
	name string
	file *ast.File
}

func parseProtocol(t *testing.T, name string) protocolFile {
	t.Helper()
	name = filepath.Join(testenv.GOROOT(t), filepath.FromSlash(name))
	if _, err := os.Stat(name); os.IsNotExist(err) {
		t.Skipf("no %s in this toolchain", name)
	}
	f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	return protocolFile{t, name, f}
}

// constant returns the value of the top-level constant name.
func (p protocolFile) constant(name string) string {
	p.t.Helper()
	for _, d := range p.file.Decls {
		if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.CONST {
			for _, s := range gd.Specs {
				s := s.(*ast.ValueSpec)
				if s.Names[0].Name != name || len(s.Values) != 1 {
					continue
				}
				if lit, ok := s.Values[0].(*ast.BasicLit); ok {
					if v, err := strconv.Unquote(lit.Value); err == nil {
						return v
					}
					return lit.Value
				}
			}
		}
	}
	p.t.Fatalf("%s: no constant %s", p.name, name)
	return ""
}

// fields returns the JSON names of the fields of the struct type name.
func (p protocolFile) fields(name string) []string {
	p.t.Helper()
	var names []string
	ast.Inspect(p.file, func(n ast.Node) bool {
		ts, ok := n.(*ast.TypeSpec)
		if !ok || ts.Name.Name != name {
			return true
		}
		for _, f := range ts.Type.(*ast.StructType).Fields.List {
			tag := ""
			if f.Tag != nil {
				tag, _ = strconv.Unquote(f.Tag.Value)
			}
			names = append(names, jsonName(reflect.StructTag(tag), f.Names[0].Name))
		}
		return false
	})
	if names == nil {
		p.t.Fatalf("%s: no struct %s", p.name, name)
	}
	slices.Sort(names)
	return names
}

func jsonName(tag reflect.StructTag, field string) string {
	if name, _, _ := strings.Cut(tag.Get("json"), ","); name != "" {
		return name
	}
	return field
}

// jsonFields returns the JSON names of the fields of the struct v.
func jsonFields(v any) []string {
	var names []string
	for f := range reflect.TypeOf(v).Fields() {
		names = append(names, jsonName(f.Tag, f.Name))
	}
	slices.Sort(names)
	return names
}

func (p protocolFile) check(name string, want []string) {
	p.t.Helper()
	if got := p.fields(name); !slices.Equal(got, want) {
		p.t.Errorf("%s: %s has the JSON fields %v, the driver %v", p.name, name, got, want)
	}
}

// The driver, the compiler and the SDK keep copies of the names and structs
// of their protocol (gone/doc/14.external-generators.md §5): they are in
// different modules.
func TestProtocolCompiler(t *testing.T) {
	p := parseProtocol(t, "src/cmd/compile/internal/gone/dump.go")
	if got, want := p.constant("materializedFormat"), strconv.Itoa(materializedFormat); got != want {
		t.Errorf("the compiler writes format %s of materialize.json, the driver reads %s", got, want)
	}
	p.check("MaterializedManifest", jsonFields(materializedManifest{}))
	p.check("MaterializedFile", jsonFields(materializedFile{}))
}

func TestProtocolSDK(t *testing.T) {
	p := parseProtocol(t, "gone/ext/sdk/sdk.go")
	if got := p.constant("Header"); got != generatedHeader {
		t.Errorf("sdk.Header = %q, the driver looks for %q", got, generatedHeader)
	}
	if got := p.constant("ListEnv"); got != listEnv {
		t.Errorf("sdk.ListEnv = %q, the driver sets %q", got, listEnv)
	}
	p.check("overlayFile", jsonFields(overlay{}))
	p.check("File", jsonFields(outputFile{}))

	// The flags sdk.Main declares are the ones the driver passes, and the
	// SDK reads the variables the driver sets.
	flags, env := map[string]bool{}, map[string]bool{}
	ast.Inspect(p.file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if lit, ok := call.Args[0].(*ast.BasicLit); ok {
			if s, err := strconv.Unquote(lit.Value); err == nil {
				switch sel.Sel.Name {
				case "String", "Bool":
					flags["-"+s] = true
				case "Getenv":
					env[s] = true
				}
			}
		}
		return true
	})
	passed := map[string]bool{}
	for _, a := range generatorArgs("root", "overlay", []string{"p"}) {
		if strings.HasPrefix(a, "-") {
			passed[a] = true
		}
	}
	if !maps.Equal(flags, passed) {
		t.Errorf("sdk.Main has the flags %v, the driver passes %v", flags, passed)
	}
	for _, name := range []string{"GONE_GO", "GONE_OVERLAY"} {
		if !env[name] {
			t.Errorf("the SDK does not read %s", name)
		}
	}
}

// gonepls reads .gone/overlay.json, a part of the overlay.
func TestProtocolGonepls(t *testing.T) {
	p := parseProtocol(t, "tools/gopls/internal/cache/gone.go")
	have := jsonFields(overlay{})
	src, err := os.ReadFile(p.name)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Replace", "Gone"} {
		if !slices.Contains(have, name) || !strings.Contains(string(src), "`json:\""+name+"\"`") {
			t.Errorf("gonepls and the driver do not both have the overlay field %s", name)
		}
	}
}
