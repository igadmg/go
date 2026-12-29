// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"cmd/internal/quoted"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLoadConfig(t *testing.T) {
	dir := tempDir(t)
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
	name := filepath.Join(tempDir(t), "0.gen_x.go")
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
	cache := tempDir(t)
	pkgDir := tempDir(t)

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
	blanked, err := d.blankGenerated([]*listPackage{mp.pkg})
	if err != nil {
		t.Fatal(err)
	}
	ov, err := d.buildOverlay([]*materializedPackage{mp}, blanked)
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

// The declarations generated for a type of a plain .go source are a virtual
// file of the package: the editor reads the .go source from disk, and would
// miss the methods its .gone files call (EcsCloneIds of a struct of a .go
// file). The .go source itself is not replaced and gets no Gone entry.
func TestBuildOverlayGeneratedPart(t *testing.T) {
	cache := tempDir(t)
	pkgDir := tempDir(t)
	matDir := filepath.Join(cache, "mat")
	if err := os.MkdirAll(filepath.Join(matDir, "_gen"), 0o777); err != nil {
		t.Fatal(err)
	}
	writeFile := func(name, data string) {
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(filepath.Join(matDir, "view.go"), "package p\n")
	writeFile(filepath.Join(matDir, "layout.go"), "package p\n")
	writeFile(filepath.Join(matDir, "_gen", "layout.go"), "package p\n\nfunc (c *L) EcsCloneIds() {}\n")
	writeFile(filepath.Join(pkgDir, "view.gone"), "package p\n")
	writeFile(filepath.Join(pkgDir, "layout.go"), "package p\n\ntype L struct{}\n")
	writeFile(filepath.Join(pkgDir, "plain.go"), "package p\n")

	d := &driver{cache: cache}
	mp := &materializedPackage{
		pkg: &listPackage{Dir: pkgDir, ImportPath: "example.com/p", Name: "p"},
		dir: matDir,
		manifest: materializedManifest{
			Format:  2,
			Package: "example.com/p",
			Files: []materializedFile{
				{Source: "view.gone", Output: "view.go"},
				{Source: "layout.go", Output: "layout.go", Generated: "_gen/layout.go"},
				{Source: "plain.go", Output: "plain.go"},
			},
		},
	}
	ov, err := d.buildOverlay([]*materializedPackage{mp}, nil)
	if err != nil {
		t.Fatal(err)
	}
	virtual := filepath.Join(pkgDir, generatedPartPrefix+"layout.go")
	if got, want := ov.Replace[virtual], filepath.Join(matDir, "_gen", "layout.go"); got != want {
		t.Errorf("Replace[%s] = %q, want %q", virtual, got, want)
	}
	for _, name := range []string{"layout.go", "plain.go"} {
		if real, ok := ov.Replace[filepath.Join(pkgDir, name)]; ok {
			t.Errorf("the source %s is replaced by %s", name, real)
		}
	}
	if len(ov.Replace) != 2 || len(ov.Gone) != 1 {
		t.Errorf("overlay = %+v, want the .gone file and the generated part", ov)
	}

	// A file of the package with the virtual name is an error, as for the
	// materialized .gone files.
	writeFile(virtual, "package p\n")
	if _, err := d.buildOverlay([]*materializedPackage{mp}, nil); err == nil {
		t.Errorf("buildOverlay accepted an existing %s", virtual)
	}
}

// A package's materialize key changes with its own sources and with the
// sources and export data of what it imports, but not with generated files
// or with a package of the round it does not import; an undone edit gives
// the old key back.
func TestPackageKeys(t *testing.T) {
	root := tempDir(t)
	write := func(name, data string) {
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("p/a.gone", "package p\n")
	write("q/q.go", "package q\n")
	write("r/r.gone", "package r\n")
	d := &driver{root: root}
	p := &listPackage{Dir: filepath.Join(root, "p"), ImportPath: "p", Name: "p", GoneFiles: []string{"a.gone"}, Imports: []string{"q", "example.com/dep"}}
	q := &listPackage{Dir: filepath.Join(root, "q"), ImportPath: "q", Name: "q", GoFiles: []string{"q.go"}}
	r := &listPackage{Dir: filepath.Join(root, "r"), ImportPath: "r", Name: "r", GoneFiles: []string{"r.gone"}}
	dep := &listPackage{ImportPath: "example.com/dep", DepOnly: true}
	pkgs := []*listPackage{dep, p, q, r}
	todo := []*listPackage{p, r}

	exports := []string{"example.com/dep aaaa", "fmt bbbb"}
	key := func(exports []string) string {
		t.Helper()
		keys, err := d.packageKeys(pkgs, todo, exports)
		if err != nil {
			t.Fatal(err)
		}
		if keys["p"] == "" || keys["p"] == keys["r"] {
			t.Fatalf("keys = %v, want distinct keys for p and r", keys)
		}
		return keys["p"]
	}
	k1 := key(exports)

	p.GoFiles = []string{"0.gen_x.go"}
	write("p/0.gen_x.go", generatedHeader+"x\n\npackage p\n")
	if key(exports) != k1 {
		t.Fatal("a generated file changed the materialize key")
	}
	// A dependency with new export data (an API change, a new generator
	// output) changes the key.
	if key([]string{"example.com/dep cccc", "fmt bbbb"}) == k1 {
		t.Fatal("a dependency export change did not change the materialize key")
	}
	// A package of the round that p does not import is not an input.
	write("r/r.gone", "package r\n\nvar R = 1\n")
	if key(exports) != k1 {
		t.Fatal("an edit to a package p does not import changed its key")
	}
	// A plain package of the round that p imports is.
	write("q/q.go", "package q\n\nvar Q = 1\n")
	if key(exports) == k1 {
		t.Fatal("an edit to an imported package of the round did not change the key")
	}
	write("q/q.go", "package q\n")
	write("p/a.gone", "package p\n\nvar A = 1\n")
	if key(exports) == k1 {
		t.Fatal("a .gone change did not change the materialize key")
	}
	write("p/a.gone", "package p\n")
	if key(exports) != k1 {
		t.Fatal("an undone edit did not give the old key back")
	}

	// A .gone dependency outside the round that builds is keyed by its
	// export data, not by its sources; one that does not build (no
	// content ID) by its sources.
	write("g/g.gone", "package g\n")
	g := &listPackage{Dir: filepath.Join(root, "g"), ImportPath: "g", Name: "g", GoneFiles: []string{"g.gone"}, DepOnly: true}
	pkgs = append(pkgs, g)
	p.Imports = append(p.Imports, "g")
	for _, id := range []string{"gggg", ""} {
		withG := append([]string{"g " + id}, exports...)
		k := key(withG)
		write("g/g.gone", "package g\n\n// A comment.\n")
		edited := key(withG)
		write("g/g.gone", "package g\n")
		if built := id != ""; (edited == k) != built {
			t.Errorf("content ID %q: a source edit to g changed the key = %v, want %v", id, edited != k, !built)
		}
	}
}

// depExports lists the content IDs of the dependencies of the round, not of
// its own packages. An edit to the export data of a dependency changes its
// ID; an edit that leaves the export data as it was does not.
func TestDepExports(t *testing.T) {
	root := tempDir(t)
	write := func(name, data string) {
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.27\n")
	write("dep/dep.go", "package dep\n\nconst A = 1\n")
	setGoEnv(t)
	t.Setenv("GOCACHE", tempDir(t))
	d := &driver{goCmd: testGoCmd(), cwd: root, root: root}
	own := []*listPackage{
		{ImportPath: "example.com/m/p", GoneFiles: []string{"p.gone"}, Imports: []string{"example.com/m/dep", "example.com/m/q"}},
		{ImportPath: "example.com/m/q", Imports: []string{"fmt"}},
	}
	lines, err := d.depExports(own)
	if err != nil {
		t.Fatal(err)
	}
	export := func(lines []string, pkg string) string {
		for _, l := range lines {
			if path, id, _ := strings.Cut(l, " "); path == pkg {
				return id
			}
		}
		return ""
	}
	e1 := export(lines, "example.com/m/dep")
	if e1 == "" || strings.Contains(e1, "/") {
		t.Fatalf("depExports = %q, want the content ID of example.com/m/dep", lines)
	}
	// The imports of a plain package of the round are listed too.
	if export(lines, "fmt") == "" {
		t.Fatalf("depExports = %q, want fmt, imported by example.com/m/q", lines)
	}
	for _, own := range []string{"example.com/m/p", "example.com/m/q"} {
		if export(lines, own) != "" {
			t.Fatalf("depExports = %q, lists %s of the round", lines, own)
		}
	}
	write("dep/dep.go", "package dep\n\nconst A = 1\n\n// A comment.\n")
	lines, err = d.depExports(own)
	if err != nil {
		t.Fatal(err)
	}
	if e2 := export(lines, "example.com/m/dep"); e2 != e1 {
		t.Fatalf("content ID after a comment = %q, before %q; want the same", e2, e1)
	}
	write("dep/dep.go", "package dep\n\nconst A = 2\n")
	lines, err = d.depExports(own)
	if err != nil {
		t.Fatal(err)
	}
	if e2 := export(lines, "example.com/m/dep"); e2 == "" || e2 == e1 {
		t.Fatalf("content ID after an edit = %q, before %q; want a new one", e2, e1)
	}

	// No .gone package: nothing to list, and no go command is run.
	if lines, err := (&driver{}).depExports(own[1:]); err != nil || lines != nil {
		t.Fatalf("depExports without .gone packages = %q, %v", lines, err)
	}
}

func TestContentID(t *testing.T) {
	for in, want := range map[string]string{
		"":                "",
		"aaa/bbb":         "bbb",
		"aaa/bbb/ccc/ddd": "ddd",
	} {
		if got := contentID(in); got != want {
			t.Errorf("contentID(%q) = %q, want %q", in, got, want)
		}
	}
}

// materialize builds the .gone packages of a round, an importer after what
// it imports, and reuses each package's entry while its key holds: an edit
// to one package rebuilds that package and its importers only, and an
// undone edit finds the old entry.
func TestMaterializeCache(t *testing.T) {
	root := tempDir(t)
	write := func(name, data string) {
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.27\n")
	write("a/a.gone", "package a\n\nfunc A() int { return 1 }\n")
	write("b/b.gone", "package b\n\nimport \"example.com/m/a\"\n\nfunc B() int { return a.A() }\n")
	write("c/c.gone", "package c\n\nfunc C() int { return 3 }\n")
	setGoEnv(t)
	t.Setenv("GOCACHE", tempDir(t))
	d := &driver{goCmd: testGoCmd(), cwd: root, root: root, cache: tempDir(t)}
	patterns := []string{"example.com/m/a", "example.com/m/b", "example.com/m/c"}

	// dirs materializes the round and returns each package's cache entry
	// and the mtime of its manifest, which a rebuild rewrites.
	type entry struct {
		dir   string
		mtime time.Time
	}
	dirs := func() map[string]entry {
		t.Helper()
		mat, overlayName, err := d.materialize(patterns)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(overlayName); err != nil {
			t.Fatal(err)
		}
		out := map[string]entry{}
		for _, mp := range mat {
			fi, err := os.Stat(filepath.Join(mp.dir, "materialize.json"))
			if err != nil {
				t.Fatal(err)
			}
			out[mp.pkg.ImportPath] = entry{mp.dir, fi.ModTime()}
		}
		if len(out) != 3 {
			t.Fatalf("materialized %v, want a, b and c", out)
		}
		return out
	}
	first := dirs()
	if again := dirs(); !reflect.DeepEqual(again, first) {
		t.Fatalf("second run = %v, want every entry reused: %v", again, first)
	}

	// A body edit in c: only c gets a new entry.
	write("c/c.gone", "package c\n\nfunc C() int { return 4 }\n")
	edited := dirs()
	if edited["example.com/m/c"].dir == first["example.com/m/c"].dir {
		t.Fatal("an edit to c kept its entry")
	}
	for _, p := range []string{"example.com/m/a", "example.com/m/b"} {
		if edited[p] != first[p] {
			t.Errorf("an edit to c rebuilt %s", p)
		}
	}
	// Undone: c's old entry comes back, not rebuilt.
	write("c/c.gone", "package c\n\nfunc C() int { return 3 }\n")
	if undone := dirs(); !reflect.DeepEqual(undone, first) {
		t.Fatalf("after the undo = %v, want the first entries %v", undone, first)
	}

	// An API change in a rebuilds b, which imports it.
	write("a/a.gone", "package a\n\nfunc A() int { return 1 }\n\nfunc A2() int { return 2 }\n")
	api := dirs()
	if api["example.com/m/a"].dir == first["example.com/m/a"].dir || api["example.com/m/b"].dir == first["example.com/m/b"].dir {
		t.Fatal("an API change in a did not rebuild a and b")
	}
	if api["example.com/m/c"] != first["example.com/m/c"] {
		t.Fatal("an API change in a rebuilt c")
	}
}

func testGoCmd() string {
	return filepath.Join(runtime.GOROOT(), "bin", "go"+exeSuffix())
}

// setGoEnv isolates the go commands of a test from the user's settings.
func setGoEnv(t *testing.T) {
	t.Setenv("GO111MODULE", "on")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOENV", "off") // no GOFLAGS from the user's go env -w
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOWORK", "off")
}

// A materialized cache directory may contain spaces: the go command splits
// the -gcflags value with cmd/internal/quoted.
func TestMaterializeGcflags(t *testing.T) {
	matRoot := filepath.Join("C:", "Users", "John Smith", "cache", "mat")
	v, err := materializeGcflags("example.com/m/p", matRoot)
	if err != nil {
		t.Fatal(err)
	}
	pattern, flags, ok := strings.Cut(v, "=")
	if !ok || pattern != "example.com/m/p" {
		t.Fatalf("gcflags = %q, want pattern example.com/m/p", v)
	}
	got, err := quoted.Split(flags)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-gone-materialize=" + matRoot, "-gone-pkgpath=example.com/m/p"}
	if !slices.Equal(got, want) {
		t.Fatalf("gcflags %q split to %q, want %q", v, got, want)
	}
}

func TestExtractTags(t *testing.T) {
	for _, c := range []struct {
		args []string
		tags string
	}{
		{[]string{"-tags", "headless", "-count=1", "./..."}, "headless"},
		{[]string{"-tags=headless,foo", "./pkg"}, "headless,foo"},
		{[]string{"--tags", "a", "./pkg"}, "a"},
		{[]string{"--tags=b", "./pkg"}, "b"},
		{[]string{"-tags=a", "-tags=b"}, "b"},
		{[]string{"-ldflags", "-tags=x", "./pkg"}, ""},
		{[]string{"./pkg", "-args", "-tags=x"}, ""},
		{[]string{"./..."}, ""},
	} {
		if tags := extractTags(c.args); tags != c.tags {
			t.Errorf("extractTags(%q) = %q; want %q", c.args, tags, c.tags)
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
		{[]string{"--args", "foo"}, nil},
		{[]string{"./pkg", "--", "-x"}, []string{"./pkg"}},
		{[]string{"-run=TestX", "./pkg"}, []string{"./pkg"}},
		// --flag is -flag.
		{[]string{"--run", "TestX", "./pkg"}, []string{"./pkg"}},
		{[]string{"--tags=x", "./pkg"}, []string{"./pkg"}},
		// -buildvcs is a boolean flag.
		{[]string{"-buildvcs", "./pkg"}, []string{"./pkg"}},
		{[]string{"-buildvcs=false", "./pkg"}, []string{"./pkg"}},
		// Value flags of build and test.
		{[]string{"-C", "dir", "./pkg"}, []string{"./pkg"}},
		{[]string{"-parallel", "4", "./pkg"}, []string{"./pkg"}},
		{[]string{"-mutexprofilefraction", "2", "./pkg"}, []string{"./pkg"}},
		{[]string{"-debug-actiongraph", "g.json", "./pkg"}, []string{"./pkg"}},
		{[]string{"-debug-runtime-trace", "t.out", "./pkg"}, []string{"./pkg"}},
		{[]string{"-debug-trace", "t.json", "./pkg"}, []string{"./pkg"}},
		{[]string{"-mod", "vendor", "-modfile", "alt.mod", "-overlay", "o.json", "./pkg"}, []string{"./pkg"}},
		{[]string{"-coverpkg", "./...", "-covermode", "atomic", "./pkg"}, []string{"./pkg"}},
		{[]string{"-exec", "wrapper", "-vet", "off", "./pkg"}, []string{"./pkg"}},
		// test. prefix.
		{[]string{"-test.run", "X", "./pkg"}, []string{"./pkg"}},
		{[]string{"-test.count=2", "-test.v", "./pkg"}, []string{"./pkg"}},
		// An unknown flag is a boolean.
		{[]string{"-unknown", "./pkg"}, []string{"./pkg"}},
		// A value flag at the end has no value.
		{[]string{"./pkg", "-run"}, []string{"./pkg"}},
		{[]string{"-", "./pkg"}, []string{"-", "./pkg"}},
	}
	for _, c := range cases {
		if got := packageArgs(c.args, testArgs); !slices.Equal(got, c.want) {
			t.Errorf("packageArgs(%q, testArgs) = %q, want %q", c.args, got, c.want)
		}
	}
}

// go build and gone generate read "--" with the flag package: the flags end
// there and the rest are packages, unlike go test.
func TestPackageArgsBuild(t *testing.T) {
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"-v", "--", "./foo"}, []string{"./foo"}},
		{[]string{"--", "-x.go", "./a"}, []string{"-x.go", "./a"}},
		{[]string{"-tags", "x", "--"}, nil},
		// After a package the flags have ended: "--" is an argument.
		{[]string{"./a", "--", "./b"}, []string{"./a", "--", "./b"}},
		{[]string{"-o", "bin/app", "./cmd/app"}, []string{"./cmd/app"}},
		{[]string{"-args", "./ignored"}, nil},
	}
	for _, c := range cases {
		if got := packageArgs(c.args, buildArgs); !slices.Equal(got, c.want) {
			t.Errorf("packageArgs(%q, buildArgs) = %q, want %q", c.args, got, c.want)
		}
	}
}

func TestRunTarget(t *testing.T) {
	cases := []struct {
		args   []string
		want   []string
		goArgs []string
	}{
		{[]string{"./cmd/app", "-flag"}, []string{"./cmd/app"}, []string{"./cmd/app"}},
		{[]string{"-tags", "x", "./cmd/app", "arg"}, []string{"./cmd/app"}, []string{"-tags", "x", "./cmd/app"}},
		{[]string{"-o", "bin/app", "./cmd/app"}, []string{"./cmd/app"}, []string{"-o", "bin/app", "./cmd/app"}},
		{[]string{"-tags=x", "main.go", "-tags=y"}, []string{"main.go"}, []string{"-tags=x", "main.go"}},
		{[]string{"--exec", "w", "-buildvcs", "."}, []string{"."}, []string{"--exec", "w", "-buildvcs", "."}},
		{[]string{"-race"}, nil, []string{"-race"}},
		// Every leading .go file is the target.
		{[]string{"a.go", "b.go", "arg.go2"}, []string{"a.go", "b.go"}, []string{"a.go", "b.go"}},
		{[]string{"-v", "a.go", "b.go", "-x", "c.go"}, []string{"a.go", "b.go"}, []string{"-v", "a.go", "b.go"}},
		{[]string{"a.go", "./pkg"}, []string{"a.go"}, []string{"a.go"}},
		// A package target is one argument, even if a .go file follows.
		{[]string{"./cmd/app", "x.go"}, []string{"./cmd/app"}, []string{"./cmd/app"}},
		// "--" ends the flags of go run; the target follows it.
		{[]string{"--", "main.go", "-x"}, []string{"main.go"}, []string{"--", "main.go"}},
		{[]string{"-race", "--", "./cmd/app", "arg"}, []string{"./cmd/app"}, []string{"-race", "--", "./cmd/app"}},
		// After the target, "--" and what follows belong to the program.
		{[]string{"a.go", "--", "b.go"}, []string{"a.go"}, []string{"a.go"}},
	}
	for _, c := range cases {
		got, goArgs := runTarget(c.args)
		if !slices.Equal(got, c.want) || !slices.Equal(goArgs, c.goArgs) {
			t.Errorf("runTarget(%q) = %q, %q; want %q, %q", c.args, got, goArgs, c.want, c.goArgs)
		}
	}
}

func TestForwardedFlags(t *testing.T) {
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"./..."}, nil},
		{[]string{"-mod", "vendor", "./..."}, []string{"-mod=vendor"}},
		{[]string{"--mod=mod", "-modfile", "alt dir/go.mod", "./..."}, []string{"-mod=mod", "-modfile=alt dir/go.mod"}},
		{[]string{"-overlay", "o.json", "-tags", "x", "./..."}, nil},
		{[]string{"./pkg", "-args", "-mod=vendor"}, nil},
	}
	for _, c := range cases {
		if got := forwardedFlags(c.args); !slices.Equal(got, c.want) {
			t.Errorf("forwardedFlags(%q) = %q, want %q", c.args, got, c.want)
		}
	}
}

func TestChdirFlag(t *testing.T) {
	cases := []struct {
		args []string
		dir  string
		rest []string
	}{
		{[]string{"-C", "sub", "./..."}, "sub", []string{"./..."}},
		{[]string{"--C", "sub", "-v"}, "sub", []string{"-v"}},
		{[]string{"-C=sub dir", "./..."}, "sub dir", []string{"./..."}},
		{[]string{"--C=sub"}, "sub", []string{}},
		// Only as the first flag; the go command reports a later -C.
		{[]string{"-v", "-C", "sub"}, "", []string{"-v", "-C", "sub"}},
		{[]string{"-C"}, "", []string{"-C"}},
		{nil, "", nil},
	}
	for _, c := range cases {
		dir, rest := chdirFlag(c.args)
		if dir != c.dir || !slices.Equal(rest, c.rest) {
			t.Errorf("chdirFlag(%q) = %q, %q; want %q, %q", c.args, dir, rest, c.dir, c.rest)
		}
	}
}

// The driver's go commands get -tags and the module flags through GOFLAGS,
// quoted as the go command splits it.
func TestDriverEnvFlags(t *testing.T) {
	t.Setenv("GOFLAGS", "-trimpath")
	cwd := tempDir(t)
	abs := filepath.Join(cwd, "abs.mod")
	d := &driver{cwd: cwd}
	d.setFlags([]string{"-tags", "a b", "--modfile", "my dir/go.mod", "-mod=mod", "./..."})
	want := []string{"-trimpath", "-tags=a b", "-modfile=" + filepath.Join(cwd, "my dir", "go.mod"), "-mod=mod"}
	if got := envGOFLAGS(t, d.env()); !slices.Equal(got, want) {
		t.Fatalf("GOFLAGS split %q; want %q", got, want)
	}

	// An absolute -modfile is kept as it is.
	d = &driver{cwd: cwd}
	d.setFlags([]string{"-modfile=" + abs})
	if got := envGOFLAGS(t, d.env()); !slices.Equal(got, []string{"-trimpath", "-modfile=" + abs}) {
		t.Fatalf("GOFLAGS split %q", got)
	}
}

// envGOFLAGS returns the GOFLAGS of env, split as the go command splits it.
func envGOFLAGS(t *testing.T, env []string) []string {
	t.Helper()
	var goflags []string
	n := 0
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "GOFLAGS="); ok {
			n++
			var err error
			if goflags, err = quoted.Split(v); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n > 1 {
		t.Fatalf("GOFLAGS set %d times", n)
	}
	return goflags
}

// A relative -modfile given in a subdirectory must name the same file for the
// go commands the driver runs in the module root (removeStale, clean).
func TestRelativeModfileInRoot(t *testing.T) {
	setGoEnv(t)
	root := tempDir(t)
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o777); err != nil {
		t.Fatal(err)
	}
	// go.mod (needed to find the root) names another module than alt.mod,
	// so the import paths tell which file the go command read; a missed
	// -modfile resolved against root names no file at all.
	for name, data := range map[string]string{
		filepath.Join(root, "go.mod"):    "module example.com/wrong\n\ngo 1.27\n",
		filepath.Join(root, "alt.mod"):   "module example.com/m\n\ngo 1.27\n",
		filepath.Join(root, "a", "a.go"): "package a\n",
		filepath.Join(sub, "s.go"):       "package sub\n",
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	d := &driver{goCmd: testGoCmd(), cwd: sub, root: root}
	d.setFlags([]string{"-modfile", filepath.Join("..", "alt.mod"), "."})
	pkgs, err := d.listPackagesIn(root, []string{"./..."}, false)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, p := range pkgs {
		if p.Error != nil {
			t.Fatalf("%s: %s", p.ImportPath, p.Error.Err)
		}
		paths = append(paths, p.ImportPath)
	}
	if want := []string{"example.com/m/a", "example.com/m/sub"}; !slices.Equal(paths, want) {
		t.Fatalf("go list in root = %q, want %q", paths, want)
	}
}

// GOFLAGS from the go env config file (go env -w) must survive the flags the
// driver adds: a non-empty GOFLAGS variable replaces the file's GOFLAGS.
func TestDriverEnvConfigGOFLAGS(t *testing.T) {
	dir := tempDir(t)
	cfg := filepath.Join(dir, "go.env")
	if err := os.WriteFile(cfg, []byte("GOFLAGS=-trimpath -mod=mod\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOENV", cfg)
	t.Setenv("GOFLAGS", "")
	d := &driver{goCmd: testGoCmd(), cwd: dir}

	// No flags of its own: the driver leaves GOFLAGS to the go command.
	if got := envGOFLAGS(t, d.env()); got != nil {
		t.Fatalf("GOFLAGS without command-line flags = %q, want unset", got)
	}

	d.setFlags([]string{"-tags", "x", "./..."})
	want := []string{"-trimpath", "-mod=mod", "-tags=x"}
	if got := envGOFLAGS(t, d.env()); !slices.Equal(got, want) {
		t.Fatalf("GOFLAGS split %q; want %q", got, want)
	}

	// The variable wins over the file, as for the go command.
	t.Setenv("GOFLAGS", "-v")
	d = &driver{goCmd: testGoCmd(), cwd: dir}
	d.setFlags([]string{"-tags", "x"})
	if got := envGOFLAGS(t, d.env()); !slices.Equal(got, []string{"-v", "-tags=x"}) {
		t.Fatalf("GOFLAGS split %q", got)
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

// R56: generators x/gen and y/gen are different programs.
func TestToolNameUnique(t *testing.T) {
	seen := map[string]string{}
	for _, name := range []string{"gen", "x/gen", "y/gen", `y\gen`, "x_gen"} {
		file := GeneratorConfig{Name: name}.toolName()
		if other, ok := seen[file]; ok {
			t.Errorf("generators %q and %q are both built as %s", other, name, file)
		}
		if strings.ContainsAny(file, `/\`) {
			t.Errorf("generator %q is built as %s, not a file name", name, file)
		}
		seen[file] = name
	}
}

// The blank files of two generated files must not be one file: a/b_c.go and
// a_b/c.go have different package clauses.
func TestBlankGeneratedUnique(t *testing.T) {
	root := tempDir(t)
	d := &driver{cache: tempDir(t)}
	var pkgs []*listPackage
	for _, p := range []struct{ path, name, file string }{{"m/a", "a", "b_c.go"}, {"m/a_b", "b", "c.go"}, {"m/a/b", "b2", "c.go"}} {
		dir := filepath.Join(root, filepath.FromSlash(p.path))
		if err := os.MkdirAll(dir, 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p.file), []byte(generatedHeader+"x; DO NOT EDIT.\n\npackage "+p.name+"\n"), 0o666); err != nil {
			t.Fatal(err)
		}
		pkgs = append(pkgs, &listPackage{Dir: dir, ImportPath: p.path, Name: p.name, GoFiles: []string{p.file}})
	}
	replace, err := d.blankGenerated(pkgs)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pkgs {
		data, err := os.ReadFile(replace[filepath.Join(p.Dir, p.GoFiles[0])])
		if err != nil || string(data) != "package "+p.Name+"\n" {
			t.Errorf("the blank file of %s = %q, %v", p.ImportPath, data, err)
		}
	}
}

// The go command wants a tool directory relative to the directory it runs in:
// an absolute path fails when the module root is reached through a symlink
// (tempDir(t) on darwin is /var/... while getcwd() says /private/var/...).
func TestBuildArg(t *testing.T) {
	root := tempDir(t)
	sub := filepath.Join(root, "sub")
	tool := filepath.Join(root, "internal", "gen")
	for _, c := range []struct {
		name string
		tool string
		run  string
	}{
		{"relative in root", "./internal/gen", root},
		{"relative below root", "./internal/gen", sub},
		{"absolute in root", tool, root},
		{"absolute below root", tool, sub},
	} {
		g := GeneratorConfig{Name: "x", Tool: c.tool}
		arg := g.buildArg(root, c.run)
		if filepath.IsAbs(arg) {
			t.Errorf("%s: buildArg = %q, want a path relative to the run directory", c.name, arg)
			continue
		}
		if !strings.HasPrefix(arg, ".") {
			t.Errorf("%s: buildArg = %q, want an explicit relative path (./x or ../x)", c.name, arg)
			continue
		}
		if got := filepath.Clean(filepath.Join(c.run, arg)); got != filepath.Clean(tool) {
			t.Errorf("%s: buildArg = %q resolves to %s, want %s", c.name, arg, got, tool)
		}
	}

	// An import path is not a directory and reaches the go command untouched.
	g := GeneratorConfig{Name: "x", Tool: "example.com/tool"}
	if got := g.buildArg(root, sub); got != "example.com/tool" {
		t.Errorf("import path: buildArg = %q, want example.com/tool", got)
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
	root := tempDir(t)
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
	scope := map[string]*listPackage{"example.com/m/a": {ImportPath: "example.com/m/a", Dir: filepath.Join(root, "a")}}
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

// The materialization fallback overlay blanks the generated files of the package
// only, not those of its imports (D140), and is not written when there are none.
func TestBlankOverlay(t *testing.T) {
	root := tempDir(t)
	pkg := func(name string, files ...string) *listPackage {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o777); err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			data := "package " + name + "\n"
			if strings.HasPrefix(file, "0.gen_") {
				data = generatedHeader + "tool\n\n" + data + "\nbroken(\n"
			}
			if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return &listPackage{Dir: dir, ImportPath: "example.com/" + name, Name: name, GoFiles: files}
	}
	d := &driver{cache: tempDir(t)}
	p, imported, plain := pkg("p", "0.gen_tool.go", "p.go"), pkg("imported", "0.gen_tool.go"), pkg("plain", "plain.go")
	blanked, err := d.blankGenerated([]*listPackage{p, imported, plain})
	if err != nil || len(blanked) != 2 {
		t.Fatalf("blankGenerated = %v, %v; want two files", blanked, err)
	}

	name, err := d.blankOverlay(p, blanked)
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
		t.Fatalf("Replace = %v, want the generated file of p only", ov.Replace)
	}
	empty := ov.Replace[filepath.Join(p.Dir, "0.gen_tool.go")]
	if data, err := os.ReadFile(empty); err != nil || string(data) != "package p\n" {
		t.Fatalf("blanked file = %q, %v", data, err)
	}

	if name, err := d.blankOverlay(plain, blanked); name != "" || err != nil {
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

func TestUnionState(t *testing.T) {
	a := &generatorState{Files: map[string]map[string]string{
		"m/a": {"x.go": "1", "y.go": "2"},
		"m/b": {"x.go": "3"},
	}}
	b := &generatorState{Files: map[string]map[string]string{
		"m/a": {"x.go": "9", "z.go": "4"},
		"m/c": {"x.go": "5"},
	}}
	got := unionState(a, b).Files
	want := map[string]map[string]string{
		"m/a": {"x.go": "9", "y.go": "2", "z.go": "4"},
		"m/b": {"x.go": "3"},
		"m/c": {"x.go": "5"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unionState = %v, want %v", got, want)
	}
	if len(a.Files["m/a"]) != 2 {
		t.Fatalf("unionState modified its argument: %v", a.Files)
	}
}

// genFailSource is a generator that writes 0.gen_x.go for package a and
// fails for package b.
const genFailSource = `package main

import (
	"encoding/json"
	"flag"
	"os"
	"path"
	"strings"
)

func main() {
	flag.String("root", "", "")
	flag.String("overlay", "", "")
	patterns := flag.String("patterns", "", "")
	flag.Parse()
	files := []map[string]string{}
	for _, p := range strings.Split(*patterns, ",") {
		switch path.Base(p) {
		case "a":
			files = append(files, map[string]string{
				"package": p,
				"name":    "0.gen_x.go",
				"content": "// Code generated by gone.ext/x; DO NOT EDIT.\n\npackage a\n",
			})
		case "b":
			os.Stderr.WriteString("b fails\n")
			os.Exit(1)
		}
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{"files": files})
}
`

// A generate run that fails in a later round still records the files of
// the earlier rounds, so gone clean (and the next run) can remove them.
func TestGenerateFailureKeepsState(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a generator")
	}
	root := tempDir(t)
	write := func(name, data string) {
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.27\n")
	write(configFile, `{"generators":[{"name":"x","tool":"./internal/gen"}]}`)
	write("internal/gen/main.go", genFailSource)
	write("a/a.go", "package a\n")
	// b imports a: a is generated in the first round, b in the second.
	write("b/b.go", "package b\n\nimport _ \"example.com/m/a\"\n")
	setGoEnv(t)

	cfg, err := loadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	d := &driver{goCmd: testGoCmd(), cwd: root, root: root, cache: tempDir(t), cfg: cfg}
	if err := d.generate([]string{"./..."}); err == nil || !strings.Contains(err.Error(), "b fails") {
		t.Fatalf("generate = %v, want the failure of package b", err)
	}
	genA := filepath.Join(root, "a", "0.gen_x.go")
	if !fileExists(genA) {
		t.Fatal("the first round did not write a/0.gen_x.go")
	}
	st, err := d.loadState()
	if err != nil {
		t.Fatal(err)
	}
	if st.Files["example.com/m/a"]["0.gen_x.go"] == "" {
		t.Fatalf("state after the failure = %v, want example.com/m/a/0.gen_x.go", st.Files)
	}
	if err := d.clean(); err != nil {
		t.Fatal(err)
	}
	if fileExists(genA) {
		t.Fatal("gone clean left the file written before the failure")
	}
}

// D11: a state of another version is refused, and gone clean still removes
// the cache (the files it lists are not known).
func TestStateVersion(t *testing.T) {
	root := tempDir(t)
	cache := filepath.Join(root, "cache")
	if err := os.MkdirAll(cache, 0o777); err != nil {
		t.Fatal(err)
	}
	d := &driver{cache: cache, root: root}
	if err := os.WriteFile(d.stateName(), []byte(`{"version": 99, "files": {}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var verr *stateVersionError
	if _, err := d.loadState(); !errors.As(err, &verr) || verr.version != 99 {
		t.Fatalf("loadState = %v, want a state version error", err)
	}
	if err := d.clean(); err != nil {
		t.Fatalf("clean = %v", err)
	}
	if fileExists(cache) {
		t.Fatal("clean kept the cache of an unknown state version")
	}
}

// A flag with both quote characters cannot be passed in GOFLAGS: setFlags
// refuses it rather than hand the go command a flag it splits (R41).
func TestSetFlagsBothQuotes(t *testing.T) {
	d := &driver{}
	err := d.setFlags([]string{"-tags", `a'b"c`, "./..."})
	if err == nil || !strings.Contains(err.Error(), "both quote characters") {
		t.Fatalf("err = %v, want one for the -tags flag", err)
	}
	if err := d.setFlags([]string{"-tags", "a b", "-modfile=it's.mod"}); err != nil {
		t.Fatalf("err = %v, want none", err)
	}
}

// The rounds take their export data and generator list from the run's list
// (D92): what they take must be what their own go list would print.
func TestRunListStandsIn(t *testing.T) {
	root := tempDir(t)
	write := func(name, data string) {
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.27\n")
	write("a/a.gone", "package a\n\nimport \"fmt\"\n\nfunc A() string { return fmt.Sprint(1) }\n")
	write("b/b.gone", "package b\n\nimport \"example.com/m/a\"\n\nfunc B() string { return a.A() }\n")
	setGoEnv(t)
	t.Setenv("GOCACHE", tempDir(t))
	d := &driver{goCmd: testGoCmd(), cwd: root, root: root, cache: tempDir(t)}
	listed, err := d.listRunPackages([]string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	round := []string{"example.com/m/b"}
	own, ok := d.runListFor(round)
	if ok {
		t.Fatal("runListFor stood in without a run list")
	}
	d.runList, d.runPatterns = listed, []string{"./..."}
	if own, ok = d.runListFor(round); !ok {
		t.Fatal("runListFor did not stand in for an import path of the run")
	}
	var ownPkgs []*listPackage
	for _, p := range own {
		if !p.DepOnly {
			ownPkgs = append(ownPkgs, p)
		}
	}

	fromRun, err := d.depExports(ownPkgs)
	if err != nil {
		t.Fatal(err)
	}
	d.runList = nil
	listedExports, err := d.depExports(ownPkgs)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(fromRun, listedExports) || len(fromRun) == 0 {
		t.Fatalf("depExports from the run list = %q, from go list %q", fromRun, listedExports)
	}

	type entry struct {
		ImportPath string
		DepOnly    bool
		Export     string
		Match      []string
	}
	decode := func(data []byte) []entry {
		t.Helper()
		var out []entry
		dec := json.NewDecoder(strings.NewReader(string(data)))
		for dec.More() {
			var e entry
			if err := dec.Decode(&e); err != nil {
				t.Fatal(err)
			}
			out = append(out, e)
		}
		return out
	}
	d.runList = listed
	data, ok := d.generatorListFromRun(round)
	if !ok {
		t.Fatal("generatorListFromRun did not stand in")
	}
	d.runList = nil
	name, err := d.generatorList(round)
	if err != nil {
		t.Fatal(err)
	}
	listedData, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := decode(data), decode(listedData); !reflect.DeepEqual(got, want) {
		t.Fatalf("generator list from the run list:\n%v\nfrom go list:\n%v", got, want)
	}

	// A generated file written in this run: the rounds list for themselves.
	d.runList, d.runListStale = listed, true
	if _, ok := d.generatorListFromRun(round); ok {
		t.Fatal("generatorListFromRun stood in after a generated file changed")
	}
}

// A build makes the query overlay before its go list (D94): generate
// compiles the packages with their query files, and the final build finds
// them in the go build cache.
func TestEarlyQueries(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go build")
	}
	root := tempDir(t)
	write := func(name, data string) {
		name = filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.27\n")
	// The query is declared in lib, the world in app: querygen gives app a
	// query file.
	write("lib/lib.gone", "package lib\n\nimport \"ecs\"\n\ntype H struct{ HP int }\n\ntype LibQuery query {\n\tH *H\n}\n")
	write("app/app.gone", "package app\n\nimport (\n\t\"ecs\"\n\n\t\"example.com/m/lib\"\n)\n\ntype E entity {\n\tH *lib.H\n}\n\ntype W world {\n\tE\n}\n")
	setGoEnv(t)
	t.Setenv("GOCACHE", tempDir(t))
	cfg, err := loadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	d := &driver{goCmd: testGoCmd(), cwd: root, root: root, cache: tempDir(t), cfg: cfg, earlyQueries: true}

	// No meta file is on disk yet: the go list writes them, and the run
	// makes the overlay again and lists with it.
	if err := d.generate([]string{"./..."}); err != nil {
		t.Fatal(err)
	}
	if !d.genQueries || d.genOverlay == "" {
		t.Fatal("generate ran without the query overlay")
	}
	if d.queryOverlay != d.genOverlay {
		t.Fatalf("query overlay of the final build = %q, want generate's %q", d.queryOverlay, d.genOverlay)
	}
	queries := filepath.Join(root, "app", "zz_gone_queries.go")
	if real := d.genFile(queries); real == queries {
		t.Fatalf("no query file for app in %v", d.genFiles)
	}

	// The final build compiles nothing: generate compiled every package
	// with its query file.
	cmd := d.command("build", "-x", "-overlay="+d.queryOverlay, "./...")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	for line := range strings.Lines(string(out)) {
		if strings.Contains(line, "compile") && strings.Contains(line, "example.com/m/") {
			t.Fatalf("the final build compiled again:\n%s", out)
		}
	}

	// A second build: the meta files are as they were, querygen is not
	// run at the end.
	d.queryOverlay = ""
	if err := d.generate([]string{"./..."}); err != nil {
		t.Fatal(err)
	}
	if d.queryOverlay == "" || d.queryOverlay != d.genOverlay {
		t.Fatalf("second run: query overlay %q, generate's %q", d.queryOverlay, d.genOverlay)
	}

	// gone generate (no final build) does not make the overlay first.
	d.earlyQueries = false
	if err := d.generate([]string{"./..."}); err != nil {
		t.Fatal(err)
	}
	if d.genQueries {
		t.Fatal("gone generate made the query overlay before its go list")
	}
}

// A package with a query file that does not compile makes generate go on
// without the query overlay (D94).
func TestQueryFileErrors(t *testing.T) {
	dir := filepath.Join("C:", "m", "app")
	replace := map[string]string{normPath(filepath.Join(dir, "zz_gone_queries.go")): "q.go"}
	bad := &listPackage{Dir: dir, GoFiles: []string{"app.go", "zz_gone_queries.go"}, Error: &struct {
		Err string `json:"Err"`
	}{"compile error"}}
	good := &listPackage{Dir: dir, GoFiles: []string{"app.go", "zz_gone_queries.go"}}
	other := &listPackage{Dir: filepath.Join("C:", "m", "lib"), GoFiles: []string{"lib.go"}, Error: bad.Error}
	if !queryFileErrors([]*listPackage{good, bad}, replace) {
		t.Error("a package with a query file and an error was not reported")
	}
	if queryFileErrors([]*listPackage{good, other}, replace) {
		t.Error("an error in a package without a query file was reported")
	}
}

// genMultiSource runs two generators, x and y, in one process (D96); with
// $GONE_TEST_BAD it also claims a file for generator z.
const genMultiSource = `package main

import (
	"encoding/json"
	"flag"
	"os"
	"path"
	"strings"
)

func main() {
	flag.String("root", "", "")
	flag.String("overlay", "", "")
	patterns := flag.String("patterns", "", "")
	flag.Parse()
	files := []map[string]string{}
	gens := []string{"x", "y"}
	if os.Getenv("GONE_TEST_BAD") != "" {
		gens = append(gens, "z")
	}
	for _, p := range strings.Split(*patterns, ",") {
		if path.Base(p) == "gen" {
			continue
		}
		for _, g := range gens {
			files = append(files, map[string]string{
				"package":   p,
				"name":      "0.gen_" + g + ".go",
				"content":   "// Code generated by gone.ext/" + g + "; DO NOT EDIT.\n\npackage " + path.Base(p) + "\n",
				"generator": g,
			})
		}
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{"files": files})
}
`

// A tool that runs several generators lists them in gone.ext, and each
// file of its output names its generator (D96).
func TestMultiGenerator(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a generator")
	}
	root, write, _ := freshModule(t)
	write(configFile, `{"generators":[{"name":"both","tool":"./internal/gen","generators":["x","y"]}]}`)
	write("internal/gen/main.go", genMultiSource)
	cache := tempDir(t)
	if err := newFreshDriver(t, root, cache).generate([]string{"./..."}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a/0.gen_x.go", "a/0.gen_y.go", "b/0.gen_x.go", "b/0.gen_y.go"} {
		if !fileExists(filepath.Join(root, name)) {
			t.Errorf("%s was not written", name)
		}
	}

	// A file of a generator the tool does not list is refused.
	t.Setenv("GONE_TEST_BAD", "1")
	err := newFreshDriver(t, root, cache).generate([]string{"./..."})
	if err == nil || !strings.Contains(err.Error(), `generator "z"`) {
		t.Fatalf("generate with a file of generator z = %v, want an error", err)
	}
}

func TestLoadConfigGenerators(t *testing.T) {
	dir := tempDir(t)
	write := func(s string) {
		if err := os.WriteFile(filepath.Join(dir, configFile), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"generators":[{"name":"gen","tool":"gone.ext/cmd/gen","generators":["gog","net"]}]}`)
	cfg, err := loadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Generators[0].produces(); !slices.Equal(got, []string{"gog", "net"}) {
		t.Fatalf("produces = %v", got)
	}
	write(`{"generators":[{"name":"gen","tool":"gone.ext/cmd/gen","generators":["gog","net"]},{"name":"net","tool":"gone.ext/cmd/net-gen"}]}`)
	if _, err := loadConfig(dir); err == nil {
		t.Fatal("a generator run by two tools was accepted")
	}
	write(`{"generators":[{"name":"gen","tool":"gone.ext/cmd/gen","generators":["gog",""]}]}`)
	if _, err := loadConfig(dir); err == nil {
		t.Fatal("an empty generator name was accepted")
	}
}
