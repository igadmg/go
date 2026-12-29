// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"os/exec"
	"path/filepath"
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
	got := run("./...")
	for _, name := range []string{"lib/lib.gone", "lib/plain.go", "only/only.gone", "off/off_js.gone"} {
		if !strings.Contains(got, name+"\n") {
			t.Errorf("%s is not in the output:\n%s", name, got)
		}
	}
	for _, name := range []string{"fine/fine.gone", "byname/some.gone"} {
		if strings.Contains(got, name) {
			t.Errorf("%s is formatted already, but is in the output:\n%s", name, got)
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
