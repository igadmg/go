// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

// An imported field type names only its own packages, by the names the
// file imports them by; a path that ends another one is not rewritten
// inside it, and a missing package gets an import of its own (O2).
func TestImportedFieldTypeQualifiers(t *testing.T) {
	f := parse(t, `package demo

import (
	t "time"
	"example.com/x/realtime"
)

var _ = t.Now
var _ realtime.Clock
`)
	typ := "map[example.com/x/realtime.Clock][]*time.Duration"
	pkgs := []gone.ImportedPackage{
		{Path: "example.com/x/realtime", Name: "realtime"},
		{Path: "time", Name: "time"},
	}
	got, err := importedFieldType(f, typ, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	d := &syntax.FuncDecl{Name: syntax.NewName(syntax.Pos{}, "f"), Type: &syntax.FuncType{}}
	expr, err := parseTypeExpr(got)
	if err != nil {
		t.Fatalf("parse %q: %v", got, err)
	}
	d.Type.ResultList = []*syntax.Field{{Type: expr}}
	gone.ResolveCodeAliases(d, f)
	if s := syntax.String(d.Type.ResultList[0].Type); s != "map[realtime.Clock][]*t.Duration" {
		t.Errorf("type = %s, want map[realtime.Clock][]*t.Duration", s)
	}

	// A package the file does not import is imported as _gone_<name>.
	got, err = importedFieldType(f, "example.com/m/v2.T", []gone.ImportedPackage{{Path: "example.com/m/v2", Name: "m"}})
	if err != nil {
		t.Fatal(err)
	}
	expr, _ = parseTypeExpr(got)
	d.Type.ResultList[0].Type = expr
	gone.ResolveCodeAliases(d, f)
	if s := syntax.String(expr); s != "_gone__m.T" {
		t.Errorf("type = %s, want _gone__m.T", s)
	}
}

// An added import is named _gone_<package name>: no import of the file and
// no name of the package (var json, an unaliased go-json import) can clash
// with it (O9).
func TestAddImportName(t *testing.T) {
	f := parse(t, `package demo

import "github.com/goccy/go-json"

var _ = json.Marshal
`)
	if a := addImport(f, "encoding/json", ""); a != "_gone__json" {
		t.Errorf("alias = %q, want _gone__json", a)
	}
	if a := addImport(f, "example.com/other/json", ""); a != "_gone__json_2" {
		t.Errorf("alias = %q, want _gone__json_2", a)
	}
	if a, ok := gone.ImportAlias(f, "github.com/goccy/go-json", ""); !ok || a != "json" {
		t.Errorf("unaliased go-json import = %q, %v; want json", a, ok)
	}
}

func TestPackageName(t *testing.T) {
	for path, want := range map[string]string{
		"ecs":                      "ecs",
		"encoding/json":            "json",
		"example.com/m/v2":         "m",
		"gopkg.in/yaml.v3":         "yaml",
		"github.com/goccy/go-json": "json",
		"github.com/x/go-sqlite3":  "sqlite3",
		"github.com/a/b-c":         "b",
	} {
		if got := gone.PackageName(path); got != want {
			t.Errorf("PackageName(%q) = %q, want %q", path, got, want)
		}
	}
}
