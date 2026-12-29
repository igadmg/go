// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestForwarded(t *testing.T) {
	for _, test := range []struct{ args, want string }{
		{"version", "version"},
		{"env GOROOT", "env GOROOT"},
		{"mod tidy -v", "mod tidy -v"},
		{"doc ./p Unit", "doc ./p Unit"},
		{"tool -n vet", "tool -n vet"},
		// The driver's own without arguments.
		{"list", ""},
		{"list -m all", "list -m all"},
		{"clean", ""},
		{"clean -testcache", "clean -testcache"},
		{"help", ""},
		{"help doc", "help doc"},
		{"help generate", ""},
		// These generate first, or are not known.
		{"build ./...", ""},
		{"install ./...", ""},
		{"fix ./...", ""},
		{"generate", ""},
		{"nosuch", ""},
	} {
		args := strings.Fields(test.args)
		if got := forwarded(args[0], args[1:]); !slices.Equal(got, strings.Fields(test.want)) {
			t.Errorf("forwarded(%s) = %q, want %q", test.args, got, test.want)
		}
	}
}

// D151: gone passes on the exit code of the go command and adds nothing to what
// it says. The commands work outside a module and with a broken gone.ext.
func TestRunForwarded(t *testing.T) {
	setGoEnv(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, configFile), []byte("{bad"), 0o666); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var code int
	msg := captureStderr(t, func() { code = runForwarded([]string{"tool", "nosuch"}) })
	if code != 2 || !strings.Contains(msg, `no such tool "nosuch"`) || strings.Contains(msg, "gone") || strings.Contains(msg, "exit status") {
		t.Errorf("gone tool nosuch: exit code %d, %q", code, msg)
	}
	msg = captureStderr(t, func() { code = runForwarded([]string{"mod", "init", "example.com/m"}) })
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); code != 0 || err != nil {
		t.Errorf("gone mod init: exit code %d, %v, %q", code, err, msg)
	}
}

// D151: gone install and gone fix generate the queries first, as gone build
// does. Without them, app does not compile.
func TestInstallAndFix(t *testing.T) {
	app := func(value string) string {
		return "package main\n\nimport \"example.com/m/lib\"\n\nfunc main() {\n\tw := lib.NewW()\n\tdefer w.Destroy()\n\tfor range w.Units() {\n\t}\n\tshow(1)\n}\n\nfunc show(v " + value + ") { println(v) }\n"
	}
	const lib = "package lib\n\nimport \"ecs\"\n\ntype HP struct{ V interface{} }\n\ntype Unit entity { HP *HP }\n\ntype Units query { HP *HP }\n\ntype W world { Unit }\n"
	root, driver := stuckModule(t, map[string]string{"lib/lib.gone": lib, "app/main.go": app("interface{}")})
	// The generator of stuckModule names a package after its directory.
	if err := os.Remove(filepath.Join(root, configFile)); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	t.Setenv("GOBIN", bin)
	var err error
	msg := captureStderr(t, func() { err = driver().install([]string{"./app"}) })
	if err != nil {
		t.Fatalf("gone install: %v\n%s", err, msg)
	}
	if files, _ := filepath.Glob(filepath.Join(bin, "app*")); len(files) != 1 {
		t.Errorf("gone install made %q in GOBIN", files)
	}

	msg = captureStderr(t, func() { err = driver().fix([]string{"./..."}) })
	if err != nil {
		t.Fatalf("gone fix: %v\n%s", err, msg)
	}
	for name, want := range map[string]string{"app/main.go": app("any"), "lib/lib.gone": lib} {
		if got, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(got) != want {
			t.Errorf("after gone fix, %s, %v:\n%s\nwant:\n%s", name, err, got, want)
		}
	}

	// A command of another module: nothing is generated, and the go command
	// reports what it cannot find.
	t.Setenv("GOPROXY", "off")
	msg = captureStderr(t, func() { err = driver().install([]string{"example.com/none@v1.0.0"}) })
	if err == nil || strings.Contains(msg, "overlay") {
		t.Errorf("gone install example.com/none@v1.0.0: %v\n%s", err, msg)
	}
}
