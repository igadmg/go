// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// D149: gone fmt formats the .gone files of the packages with their Go files,
// and keeps the line ends.
func TestFmt(t *testing.T) {
	const bad, good = "package lib\r\n\r\ntype Unit entity { A   int }\r\n", "package lib\r\n\r\ntype Unit entity { A int }\r\n"
	const badGo, goodGo = "package lib\r\n\r\nvar  x = 1\r\n", "package lib\r\n\r\nvar x = 1\r\n"
	files := map[string]string{
		"lib/lib.gone":     bad,
		"lib/plain.go":     badGo,
		"only/only.gone":   strings.ReplaceAll(bad, "package lib", "package only"),
		"off/off_js.gone":  strings.ReplaceAll(bad, "package lib", "package off"),
		"off/off.go":       "package off\n",
		"fine/fine.gone":   strings.ReplaceAll(good, "package lib", "package fine"),
		"byname/some.gone": strings.ReplaceAll(bad, "package lib", "package byname"),
		"mix/pkg/a.gone":   strings.ReplaceAll(bad, "package lib", "package pkg"),
		"mix/pkg/a.go":     strings.ReplaceAll(badGo, "package lib", "package pkg"),
		"mix/one/b.gone":   strings.ReplaceAll(bad, "package lib", "package one"),
		"mix/one/b.go":     strings.ReplaceAll(badGo, "package lib", "package one"),
		"mix/one/c.gone":   strings.ReplaceAll(bad, "package lib", "package one"),
	}
	root, _ := stuckModule(t, files)
	exe := filepath.Join(t.TempDir(), "gone.exe")
	if out, err := exec.Command(testGoCmd(), "build", "-o", exe, "cmd/gone").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(exe, append([]string{"fmt"}, args...)...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("gone fmt %v: %v\n%s", args, err, out)
		}
		return filepath.ToSlash(string(out))
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	if got, want := run("byname/some.gone"), "byname/some.gone\n"; got != want {
		t.Errorf("gone fmt of a file printed %q, want %q", got, want)
	}

	// Packages, files and the flags of go fmt in one command.
	mixed := []string{"./mix/pkg", "mix/one/b.gone", "mix/one/b.go"}
	lines := func(out string) []string { return strings.Split(strings.TrimSuffix(out, "\n"), "\n") }
	got := lines(run(append([]string{"-n", "-mod", "mod"}, mixed...)...))
	if len(got) != 2 || !strings.HasSuffix(got[0], " -l -w mix/pkg/a.go mix/pkg/a.gone") || !strings.HasSuffix(got[1], " -l -w mix/one/b.gone mix/one/b.go") {
		t.Errorf("gone fmt -n printed %q", got)
	}
	if got := read("mix/one/b.gone"); got != files["mix/one/b.gone"] {
		t.Errorf("gone fmt -n changed b.gone to %q", got)
	}
	if got, want := lines(run(mixed...)), []string{"mix/pkg/a.go", "mix/pkg/a.gone", "mix/one/b.gone", "mix/one/b.go"}; !slices.Equal(got, want) {
		t.Errorf("gone fmt %q printed %q, want %q", mixed, got, want)
	}
	if got := read("mix/one/c.gone"); got != files["mix/one/c.gone"] {
		t.Errorf("gone fmt changed c.gone, which was not named, to %q", got)
	}
	if got := lines(run("-x", "mix/one/c.gone")); len(got) != 2 || !strings.HasSuffix(got[0], " -l -w mix/one/c.gone") || got[1] != "mix/one/c.gone" {
		t.Errorf("gone fmt -x printed %q", got)
	}
	for _, args := range [][]string{{"-bad", "mix/one/c.gone"}, {"./nowhere", "mix/one/c.gone"}, {"mix/one/none.gone"}} {
		cmd := exec.Command(exe, append([]string{"fmt"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err == nil {
			t.Errorf("gone fmt %v: no error\n%s", args, out)
		}
	}

	all := run("./...")
	for _, name := range []string{"lib/lib.gone", "lib/plain.go", "only/only.gone", "off/off_js.gone"} {
		if !strings.Contains(all, name+"\n") {
			t.Errorf("%s is not in the output:\n%s", name, all)
		}
	}
	for _, name := range []string{"fine/fine.gone", "byname/some.gone"} {
		if strings.Contains(all, name) {
			t.Errorf("%s is formatted already, but is in the output:\n%s", name, all)
		}
	}
	if got := read("lib/lib.gone"); got != good {
		t.Errorf("lib.gone is %q, want %q", got, good)
	}
	if got := read("lib/plain.go"); got != goodGo {
		t.Errorf("plain.go is %q, want %q", got, goodGo)
	}
	if got := run("./..."); got != "" {
		t.Errorf("the second run printed %q", got)
	}
}
