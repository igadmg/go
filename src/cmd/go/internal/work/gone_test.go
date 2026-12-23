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
