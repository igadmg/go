// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	write := func(s string) {
		if err := os.WriteFile(filepath.Join(dir, configFile), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	write(`{"generators":[{"name":"gog","tool":"gone.ext/cmd/gog-gen"}]}`)
	cfg, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Generators) != 1 || cfg.Generators[0].Name != "gog" {
		t.Fatalf("config = %+v", cfg)
	}

	for _, bad := range []string{
		`{"generators":[{"name":"","tool":"x"}]}`,
		`{"generators":[{"name":"a","tool":""}]}`,
		`{"generators":[{"name":"a","tool":"x"},{"name":"a","tool":"y"}]}`,
		`{"generators":[{"name":"a","tool":"x","unknown":1}]}`,
		`{`,
	} {
		write(bad)
		if _, err := loadConfig(dir); err == nil {
			t.Errorf("loadConfig accepted %s", bad)
		}
	}

	os.Remove(filepath.Join(dir, configFile))
	cfg, err = loadConfig(dir)
	if err != nil || len(cfg.Generators) != 0 {
		t.Fatalf("missing config = %+v, %v", cfg, err)
	}
}

func TestCheckWritable(t *testing.T) {
	name := filepath.Join(t.TempDir(), "0.gen_x.go")
	if err := checkWritable(name, nil, os.ErrNotExist); err != nil {
		t.Fatalf("missing file rejected: %v", err)
	}
	if err := checkWritable(name, []byte(generatedHeader+"x\n"), nil); err != nil {
		t.Fatalf("generated file rejected: %v", err)
	}
	if err := checkWritable(name, []byte("package p\n"), nil); err == nil {
		t.Fatal("hand-written file was accepted")
	}
}

func TestValidateGenerated(t *testing.T) {
	p := &listPackage{ImportPath: "example.com/p"}
	good := outputFile{
		Package: "example.com/p",
		Name:    "0.gen_x.go",
		Content: generatedHeader + "x; DO NOT EDIT.\n\npackage p\n",
	}
	if err := validateGenerated("x", p, good); err != nil {
		t.Fatalf("good file rejected: %v", err)
	}
	cases := []outputFile{
		{Package: "example.com/p", Name: "../x.go", Content: good.Content},
		{Package: "example.com/p", Name: "x.go", Content: "package p\n"},
		{Package: "example.com/p", Name: "x.go", Content: generatedHeader + "x\n\npackage p\n\nfunc {"},
		{Package: "example.com/p", Name: ".x.go", Content: good.Content},
		{Package: "example.com/p", Name: "x.txt", Content: good.Content},
	}
	for _, c := range cases {
		if err := validateGenerated("x", p, c); err == nil {
			t.Errorf("validateGenerated accepted %+v", c)
		}
	}
}

func TestBuildOverlay(t *testing.T) {
	cache := t.TempDir()
	pkgDir := t.TempDir()

	// A materialized package with one .gone source and one generated .go
	// file that must be hidden from the analysis view.
	matDir := filepath.Join(cache, "mat")
	if err := os.MkdirAll(matDir, 0o777); err != nil {
		t.Fatal(err)
	}
	writeFile := func(name, data string) {
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(filepath.Join(matDir, "p.go"), "package p\n\nvar A = 1\n")
	writeFile(filepath.Join(pkgDir, "doc.gone"), "package p\n")
	writeFile(filepath.Join(pkgDir, "0.gen_tool.go"), generatedHeader+"tool\n\npackage p\n")

	d := &driver{cache: cache}
	mp := &materializedPackage{
		pkg: &listPackage{Dir: pkgDir, ImportPath: "example.com/p", Name: "p", GoFiles: []string{"0.gen_tool.go"}},
		dir: matDir,
		manifest: materializedManifest{
			Format:  1,
			Package: "example.com/p",
			Files:   []materializedFile{{Source: "doc.gone", Output: "p.go"}},
		},
	}
	ov, err := d.buildOverlay([]*materializedPackage{mp}, []*listPackage{mp.pkg})
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Replace) != 2 {
		t.Fatalf("overlay has %d entries, want 2: %+v", len(ov.Replace), ov.Replace)
	}
	var gone, generated bool
	for virtual, real := range ov.Replace {
		switch {
		case strings.Contains(virtual, "zz_gone_materialized_") && strings.HasSuffix(virtual, ".go"):
			gone = strings.HasSuffix(real, "p.go")
		case strings.HasSuffix(virtual, "0.gen_tool.go"):
			data, err := os.ReadFile(real)
			if err != nil {
				t.Fatal(err)
			}
			generated = strings.TrimSpace(string(data)) == "package p"
		}
	}
	if !gone || !generated {
		t.Fatalf("overlay = %+v, gone=%v generated-empty=%v", ov.Replace, gone, generated)
	}
	if len(ov.Gone) != 1 {
		t.Fatalf("Gone map = %+v, want one entry", ov.Gone)
	}
	for source, virtual := range ov.Gone {
		if !strings.HasSuffix(source, "doc.gone") || ov.Replace[virtual] == "" {
			t.Fatalf("Gone entry = %q -> %q, Replace=%q", source, virtual, ov.Replace[virtual])
		}
	}

	data, err := json.Marshal(ov)
	if err != nil {
		t.Fatal(err)
	}
	var back overlay
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
}

func TestSourceHashIgnoresGenerated(t *testing.T) {
	root := t.TempDir()
	pkgDir := filepath.Join(root, "p")
	if err := os.MkdirAll(pkgDir, 0o777); err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) {
		if err := os.WriteFile(filepath.Join(pkgDir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.gone", "package p\n")
	d := &driver{root: root}
	p := &listPackage{Dir: pkgDir, ImportPath: "p", Name: "p", GoneFiles: []string{"a.gone"}}

	h1, err := d.sourceHash([]*listPackage{p})
	if err != nil {
		t.Fatal(err)
	}
	write("0.gen_x.go", generatedHeader+"x\n\npackage p\n")
	h2, err := d.sourceHash([]*listPackage{p})
	if err != nil {
		t.Fatal(err)
	}
	if h1 != h2 {
		t.Fatal("a generated file changed the materialize hash")
	}
	write("a.gone", "package p\n\nvar A = 1\n")
	h3, err := d.sourceHash([]*listPackage{p})
	if err != nil {
		t.Fatal(err)
	}
	if h3 == h1 {
		t.Fatal("a .gone change did not change the materialize hash")
	}
}

func TestExtractTags(t *testing.T) {
	for _, c := range []struct {
		args []string
		tags string
		rest []string
	}{
		{[]string{"-tags", "headless", "-count=1", "./..."}, "headless", []string{"-count=1", "./..."}},
		{[]string{"-tags=headless,foo", "./pkg"}, "headless,foo", []string{"./pkg"}},
		{[]string{"./..."}, "", []string{"./..."}},
	} {
		tags, rest := extractTags(c.args)
		if tags != c.tags || !slices.Equal(rest, c.rest) {
			t.Errorf("extractTags(%q) = %q, %q; want %q, %q", c.args, tags, rest, c.tags, c.rest)
		}
	}
}

func TestPackageArgs(t *testing.T) {
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"./..."}, []string{"./..."}},
		{[]string{"-tags", "headless", "-count=1", "./pkg"}, []string{"./pkg"}},
		{[]string{"-run", "TestX", "./pkg"}, []string{"./pkg"}},
		{[]string{"-o", "bin/app", "./cmd/app"}, []string{"./cmd/app"}},
		{[]string{"-ldflags", "-s -w", "./cmd/app"}, []string{"./cmd/app"}},
		{[]string{"-v", "-race", "./..."}, []string{"./..."}},
		{[]string{"-args", "foo", "./ignored"}, nil},
		{[]string{"-run=TestX", "./pkg"}, []string{"./pkg"}},
	}
	for _, c := range cases {
		if got := packageArgs(c.args); !slices.Equal(got, c.want) {
			t.Errorf("packageArgs(%q) = %q, want %q", c.args, got, c.want)
		}
	}
}

func TestRunTarget(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"./cmd/app", "-flag"}, "./cmd/app"},
		{[]string{"-tags", "x", "./cmd/app", "arg"}, "./cmd/app"},
		{[]string{"-o", "bin/app", "./cmd/app"}, "./cmd/app"},
		{[]string{"-tags=x", "main.go", "arg"}, "main.go"},
	}
	for _, c := range cases {
		if got := runTarget(c.args); got != c.want {
			t.Errorf("runTarget(%q) = %q, want %q", c.args, got, c.want)
		}
	}
}

func TestPackagesOrCurrent(t *testing.T) {
	if got := packagesOrCurrent(nil); !slices.Equal(got, []string{"."}) {
		t.Fatalf("packagesOrCurrent(nil) = %q", got)
	}
	if got := packagesOrCurrent([]string{"./pkg"}); !slices.Equal(got, []string{"./pkg"}) {
		t.Fatalf("packagesOrCurrent = %q", got)
	}
}

func TestToolNameExe(t *testing.T) {
	g := GeneratorConfig{Name: "gog", Tool: "gone.ext/cmd/gog-gen"}
	want := "gog" + exeSuffix()
	if got := g.toolName(); got != want {
		t.Fatalf("toolName = %q, want %q", got, want)
	}
}

func TestGenerationScope(t *testing.T) {
	mainMod := &listModule{Path: "example.com/m", Main: true}
	other := &listModule{Path: "example.com/other"}
	pkgs := []*listPackage{
		{ImportPath: "example.com/m/cmd/app", Module: mainMod},
		{ImportPath: "example.com/m/lib", Module: mainMod, DepOnly: true},
		{ImportPath: "example.com/other/x", Module: other, DepOnly: true},
		{ImportPath: "fmt", Standard: true, Goroot: true, DepOnly: true},
		{ImportPath: "ecs", Standard: true, Goroot: true, DepOnly: true},
	}
	known, pats := generationScope(pkgs, []string{"./cmd/app"})
	var got []string
	for k := range known {
		got = append(got, k)
	}
	slices.Sort(got)
	if want := []string{"example.com/m/cmd/app", "example.com/m/lib"}; !slices.Equal(got, want) {
		t.Fatalf("scope = %q, want %q", got, want)
	}
	if want := []string{"./cmd/app", "example.com/m/lib"}; !slices.Equal(pats, want) {
		t.Fatalf("patterns = %q, want %q", pats, want)
	}

	// File mode: go list cannot mix files and import paths.
	known, pats = generationScope(pkgs, []string{"main.go"})
	if _, ok := known["example.com/m/lib"]; ok || !slices.Equal(pats, []string{"main.go"}) {
		t.Fatalf("file mode: scope=%v patterns=%q", known, pats)
	}
}

func TestRemoveStaleKeepsOtherPackages(t *testing.T) {
	root := t.TempDir()
	write := func(name, data string) {
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "go.mod"), "module example.com/m\n\ngo 1.27\n")
	write(filepath.Join(root, "a", "a.go"), "package a\n")
	write(filepath.Join(root, "b", "b.go"), "package b\n")
	genA := filepath.Join(root, "a", "0.gen_x.go")
	genB := filepath.Join(root, "b", "0.gen_x.go")
	write(genA, generatedHeader+"x\n\npackage a\n")
	write(genB, generatedHeader+"x\n\npackage b\n")

	goCmd := filepath.Join(runtime.GOROOT(), "bin", "go"+exeSuffix())
	d := &driver{goCmd: goCmd, cwd: root, root: root}
	t.Setenv("GO111MODULE", "on")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOPROXY", "off")
	prev := &generatorState{Files: map[string]map[string]string{
		"example.com/m/a": {"0.gen_x.go": "x"},
		"example.com/m/b": {"0.gen_x.go": "x"},
	}}
	next := &generatorState{Files: map[string]map[string]string{}}
	scope := map[string]*listPackage{"example.com/m/a": {ImportPath: "example.com/m/a"}}
	if err := d.removeStale(prev, next, scope); err != nil {
		t.Fatal(err)
	}
	if fileExists(genA) {
		t.Error("stale file of a package in scope was kept")
	}
	if !fileExists(genB) {
		t.Error("generated file of a package outside the scope was removed")
	}
}

// The materialization fallback overlay blanks generated files only, and is
// not written when there are none.
func TestBlankOverlay(t *testing.T) {
	cache := t.TempDir()
	pkgDir := t.TempDir()
	for name, data := range map[string]string{
		"0.gen_tool.go": generatedHeader + "tool\n\npackage p\n\nbroken(\n",
		"p.go":          "package p\n",
	} {
		if err := os.WriteFile(filepath.Join(pkgDir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	d := &driver{cache: cache}
	p := &listPackage{Dir: pkgDir, ImportPath: "example.com/p", Name: "p", GoFiles: []string{"0.gen_tool.go", "p.go"}}

	name, err := d.blankOverlay([]*listPackage{p})
	if err != nil || name == "" {
		t.Fatalf("blankOverlay = %q, %v", name, err)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var ov overlay
	if err := json.Unmarshal(data, &ov); err != nil {
		t.Fatal(err)
	}
	if len(ov.Replace) != 1 {
		t.Fatalf("Replace = %v, want the generated file only", ov.Replace)
	}
	empty := ov.Replace[filepath.Join(pkgDir, "0.gen_tool.go")]
	if data, err := os.ReadFile(empty); err != nil || string(data) != "package p\n" {
		t.Fatalf("blanked file = %q, %v", data, err)
	}

	p.GoFiles = []string{"p.go"}
	if name, err := d.blankOverlay([]*listPackage{p}); name != "" || err != nil {
		t.Fatalf("blankOverlay without generated files = %q, %v; want none", name, err)
	}
}

// Packages are generated after the packages of the run they import; imports
// outside the run do not order anything, and file mode is one round.
func TestGenerationRounds(t *testing.T) {
	known := map[string]*listPackage{
		"m/a": {ImportPath: "m/a", Imports: []string{"fmt", "ecs"}},
		"m/b": {ImportPath: "m/b", Imports: []string{"m/a"}},
		"m/c": {ImportPath: "m/c", Imports: []string{"m/a", "m/b"}},
		"m/d": {ImportPath: "m/d"},
	}
	var got [][]string
	for _, r := range generationRounds(known, []string{"./..."}) {
		if len(r.pkgs) != len(r.patterns) {
			t.Fatalf("round %v has packages %v", r.patterns, r.pkgs)
		}
		got = append(got, r.patterns)
	}
	want := [][]string{{"m/a", "m/d"}, {"m/b"}, {"m/c"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rounds = %v, want %v", got, want)
	}

	files := []string{"main.go"}
	if r := generationRounds(known, files); len(r) != 1 || !reflect.DeepEqual(r[0].patterns, files) {
		t.Fatalf("file mode rounds = %+v, want one round of %v", r, files)
	}
}
