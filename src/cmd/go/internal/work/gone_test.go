// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package work

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"cmd/go/internal/load"
	"cmd/go/internal/modinfo"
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
