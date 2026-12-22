// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// gone generate refuses a package of another module; a build of one works
// and writes nothing there (R61).
func TestForeignPackage(t *testing.T) {
	root, driver := stuckModule(t, map[string]string{
		"go.mod":         "module example.com/m\n\ngo 1.27\n\nrequire example.com/dep v0.0.0\n\nreplace example.com/dep => ./dep\n",
		"a/a.go":         "package a\n\nimport _ \"example.com/dep/user\"\n",
		"dep/go.mod":     "module example.com/dep\n\ngo 1.27\n",
		"dep/lib/lib.go": "package lib\n",
		"dep/user/u.go":  "package user\n",
	})
	written := func() bool {
		return fileExists(filepath.Join(root, "dep", "lib", "0.gen_x.go"))
	}

	for _, args := range [][]string{{"example.com/dep/lib"}, {"./a", "example.com/dep/lib"}, {"example.com/dep/..."}} {
		err := driver().generateCmd(args)
		if err == nil || !strings.Contains(err.Error(), "is a package of module example.com/dep") {
			t.Errorf("gone generate %q: %v", args, err)
		}
	}
	if err := driver().generateCmd([]string{"all"}); err != nil {
		t.Errorf("gone generate all: %v", err)
	}
	if !fileExists(filepath.Join(root, "a", "0.gen_x.go")) {
		t.Error("gone generate all did not generate a")
	}
	if err := driver().build([]string{"example.com/dep/lib"}); err != nil {
		t.Errorf("gone build of a package of another module: %v", err)
	}
	if err := driver().build([]string{"./a", "example.com/dep/lib"}); err != nil {
		t.Errorf("gone build of packages of two modules: %v", err)
	}
	if written() {
		t.Error("a file was generated in another module")
	}
}

// A .gone file as an argument has an error of its own, in gone and in go
// (R63).
func TestGoneFileArgument(t *testing.T) {
	root := tempDir(t)
	if err := os.MkdirAll(filepath.Join(root, "cmd", "x.gone"), 0o777); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.27\n",
		"main.gone":     "package main\n\nfunc main() {}\n",
		"cmd/main.gone": "package main\n\nfunc main() {}\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	setGoEnv(t)
	d := newFreshDriver(t, root, tempDir(t))
	for _, tt := range []struct {
		arg, want string // want "": another error or none
	}{
		{"main.gone", "name its package (.)"},
		{"cmd/main.gone", "name its package (./cmd)"},
		{"./cmd/x.gone", ""},
		{"none.gone", ""},
	} {
		for verb, f := range map[string]func([]string) error{"build": d.build, "run": d.run, "test": d.test, "generate": d.generateCmd} {
			if tt.want == "" {
				if err := d.checkGoneFiles([]string{tt.arg}); err != nil {
					t.Errorf("%s: %v", tt.arg, err)
				}
				break
			}
			if err := f([]string{tt.arg}); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("gone %s %s: %v, want an error with %q", verb, tt.arg, err, tt.want)
			}
		}
		_, err := d.goOutput("list", tt.arg)
		if err == nil && tt.want != "" || err != nil && strings.Contains(err.Error(), "cannot be named") != (tt.want != "") {
			t.Errorf("go list %s: %v, want %q", tt.arg, err, tt.want)
		}
	}
}
