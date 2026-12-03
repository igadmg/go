// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package build

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeGoneDir(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// .gone files are listed in GoneFiles, apart from GoFiles; their imports
// count as the package's imports.
func TestGoneFiles(t *testing.T) {
	dir := writeGoneDir(t, map[string]string{
		"a.go":           "package p\n",
		"b.gone":         "package p\n\nimport \"ecs\"\n\ntype E entity {\n\tA *int\n}\n",
		"c_windows.gone": "package p\n",
		"d.gone":         "//go:build ignore\n\npackage p\n",
	})
	ctxt := Default
	ctxt.GOOS = "linux"
	p, err := ctxt.ImportDir(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.GoFiles, []string{"a.go"}) {
		t.Errorf("GoFiles = %q, want [a.go]", p.GoFiles)
	}
	if !slices.Equal(p.GoneFiles, []string{"b.gone"}) {
		t.Errorf("GoneFiles = %q, want [b.gone]", p.GoneFiles)
	}
	if !slices.Contains(p.Imports, "ecs") {
		t.Errorf("Imports = %q, want ecs", p.Imports)
	}
	for _, name := range []string{"c_windows.gone", "d.gone"} {
		if !slices.Contains(p.IgnoredOtherFiles, name) {
			t.Errorf("IgnoredOtherFiles = %q, want %s", p.IgnoredOtherFiles, name)
		}
	}
}

// A package of .gone files only is a Go package.
func TestGoneFilesOnly(t *testing.T) {
	dir := writeGoneDir(t, map[string]string{"a.gone": "package p\n"})
	p, err := Default.ImportDir(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.GoneFiles, []string{"a.gone"}) {
		t.Errorf("GoneFiles = %q, want [a.gone]", p.GoneFiles)
	}
}

// Tests are written in _test.go files; a .gone file cannot use cgo.
func TestGoneFileErrors(t *testing.T) {
	for _, tc := range []struct {
		files map[string]string
		want  string
	}{
		{map[string]string{"a.go": "package p\n", "a_test.gone": "package p\n"}, "tests in .gone files are not supported"},
		{map[string]string{"a.gone": "package p\n\nimport \"C\"\n"}, `import "C" is not supported`},
	} {
		dir := writeGoneDir(t, tc.files)
		_, err := Default.ImportDir(dir, 0)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: err = %v, want %q", tc.files, err, tc.want)
		}
	}
}
