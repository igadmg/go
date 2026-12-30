// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package work

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cmd/go/internal/load"
	"cmd/go/internal/modinfo"
	"cmd/internal/buildid"
	"cmd/internal/gonetest"
)

// DF3: one go command compiles p and then p [p.test], and the first
// compile may rewrite the state files; the second action ID must hash
// what is on disk then, not a hash remembered from the first.
func TestGoneActionInputsRehash(t *testing.T) {
	dir := gonetest.TempDir(t)
	p := &load.Package{}
	p.Dir = dir
	b := new(Builder)
	inputs := func() string {
		var h bytes.Buffer
		b.goneActionInputs(&h, p)
		return h.String()
	}

	if got := inputs(); got != "" {
		t.Fatalf("no state files: inputs = %q, want none", got)
	}
	schema := filepath.Join(dir, "0.gone_schema.json")
	if err := os.WriteFile(schema, []byte(`{"types":{"p.X":{"version":1}}}`), 0o666); err != nil {
		t.Fatal(err)
	}
	first := inputs()
	if first == "" {
		t.Fatal("the manifest is not an input")
	}
	if err := os.WriteFile(schema, []byte(`{"types":{"p.X":{"version":2}}}`), 0o666); err != nil {
		t.Fatal(err)
	}
	if second := inputs(); second == first {
		t.Fatal("a rewritten manifest hashes as before")
	}
}

// D116: the output of a compile that rewrote the state files is not filed
// under the action ID that was computed from the old ones.
func TestGoneOutputID(t *testing.T) {
	dir := gonetest.TempDir(t)
	p := &load.Package{}
	p.Dir = dir
	meta := filepath.Join(dir, "0.gone_meta.json")
	write := func(s string) {
		if err := os.WriteFile(meta, []byte(s), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name    string
		compile func()
		moved   bool
	}{
		{"unchanged", func() {}, false},
		{"rewritten", func() { write("new") }, true},
		{"written for the first time", func() { os.Remove(meta); write("new") }, true},
	} {
		if tc.name == "written for the first time" {
			os.Remove(meta)
		} else {
			write("old")
		}
		check := &Action{Mode: "build check cache", Package: p}
		check.goneState = new(Builder).goneActionInputs(io.Discard, p)
		// An imported package is of no interest, whatever its state files are.
		dep := &Action{Mode: "build check cache", Package: &load.Package{}, goneState: "x"}
		a := &Action{Mode: "build", Package: p, Deps: []*Action{dep, check}}
		old := buildid.HashToString(a.actionID)
		tc.compile()
		id := goneOutputID(a, old+"/content")
		if contentID(id) != "content" || actionID(id) != buildid.HashToString(a.actionID) {
			t.Errorf("%s: build ID = %q, action ID = %s", tc.name, id, buildid.HashToString(a.actionID))
		}
		if moved := actionID(id) != old; moved != tc.moved {
			t.Errorf("%s: the action ID changed = %v, want %v", tc.name, moved, tc.moved)
		}
	}
}

// DF14: a build with a GONE dump flag must not be a cache hit.
func TestGoneDumps(t *testing.T) {
	for _, tc := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-N", "-l"}, false},
		{[]string{"-gone-dump-gen=/tmp/d"}, true},
		{[]string{"--gone-materialize", "/tmp/d"}, true},
		{[]string{"-gone-dump-schema=x"}, true},
		{[]string{"-gone-materialize=/tmp/m"}, true},
		{[]string{"-gone-pkgdir=x"}, false},
	} {
		if got := goneDumps(tc.flags); got != tc.want {
			t.Errorf("goneDumps(%q) = %v, want %v", tc.flags, got, tc.want)
		}
	}
}

// D153: generated code is written to files for a build without optimizations.
func TestGoneDebugged(t *testing.T) {
	for _, tc := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-l"}, false},
		{[]string{"-N", "-l"}, true},
		{[]string{"--N=true"}, true},
		{[]string{"-N", "-N=false"}, false},
		{[]string{"-gone-debug-src=N"}, false},
	} {
		p := &load.Package{}
		p.Internal.Gcflags = tc.flags
		if got := goneDebugged(p); got != tc.want {
			t.Errorf("goneDebugged(%q) = %v, want %v", tc.flags, got, tc.want)
		}
	}
}

// The directory of these files keeps its id while it is there; another one, or
// one that was too old, has another id, so what named its files is compiled
// again.
func TestGoneDebugStart(t *testing.T) {
	dir := filepath.Join(gonetest.TempDir(t), "gone-src")
	now := time.Now()
	start := func(now time.Time) string {
		t.Helper()
		got, id := goneDebugStart(dir, now)
		if got != dir || id == "" {
			t.Fatalf("goneDebugStart = %q, %q", got, id)
		}
		return id
	}
	first := start(now)
	file := filepath.Join(dir, "x.gen.go")
	if err := os.WriteFile(file, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	if id := start(now.Add(time.Hour)); id != first {
		t.Errorf("the id changed from %s to %s", first, id)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	second := start(now.Add(2 * time.Hour))
	if second == first {
		t.Error("a new directory has the id of the deleted one")
	}
	if err := os.WriteFile(file, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	if id := start(now.Add(goneDebugAge + 3*time.Hour)); id == second {
		t.Error("an old directory was not started anew")
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("a file of the old directory is still there")
	}
}

// The compiler may write the state files only for packages of the main
// modules: never into the module cache, vendor/ or GOROOT.
func TestGoneStateWritable(t *testing.T) {
	main := &modinfo.ModulePublic{Path: "example.com/app", Main: true}
	dep := &modinfo.ModulePublic{Path: "example.com/dep"}
	tests := []struct {
		name string
		p    func(*load.Package)
		want bool
	}{
		{"main module", func(p *load.Package) { p.Module = main }, true},
		{"dependency", func(p *load.Package) { p.Module = dep }, false},
		{"std", func(p *load.Package) { p.Standard, p.Goroot = true, true }, false},
		{"GOPATH", func(p *load.Package) {}, true},
		{"GOPATH vendor", func(p *load.Package) { p.Dir = filepath.Join(p.Dir, "vendor", "x") }, false},
	}
	for _, tc := range tests {
		p := &load.Package{}
		p.Dir = filepath.Join(gonetest.TempDir(t), "src", "app")
		tc.p(p)
		if got := goneStateWritable(p); got != tc.want {
			t.Errorf("%s: goneStateWritable = %v, want %v", tc.name, got, tc.want)
		}
		args := goneCompileArgs(p)
		ro := len(args) == 3 && args[2] == "-gone-state-readonly"
		if ro == tc.want {
			t.Errorf("%s: compile args %v", tc.name, args)
		}
	}
}
