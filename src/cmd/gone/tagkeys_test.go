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

// D132, D133: a misspelled or misplaced key of an ecs tag is a compile error, also in a package
// that no generator takes, because the misspelled key is the one it looks for.
func TestUnknownTagKeys(t *testing.T) {
	setGoEnv(t)
	root := tempDir(t)
	for name, data := range map[string]string{
		"go.mod":       "module example.com/m\n\ngo 1.27\n",
		"comp/hp.gone": "package comp\n\nimport _ \"ecs\"\n\ntype HP struct {\n\tV int `ecs:\"dtoo\"`\n}\n",
		"unit/unit.gone": "package unit\n\nimport (\n\t\"ecs\"\n\n\t\"example.com/m/good\"\n)\n\n" +
			"type Unit entity {\n\tMP *good.MP `ecs:\"sav\"`\n}\n\n" +
			"type Pair entity {\n\tMP *good.MP `ecs: \"save\"`\n}\n\n" +
			"type Q query {\n\tMP *good.MP `ecs:\"save\"`\n}\n",
		"good/mp.gone": "package good\n\nimport \"ecs\"\n\ntype MP struct {\n\tecs.MetaTag `ecs:\"component: { transient }\"`\n\tV int `ecs:\"a_, dto_\"`\n}\n",
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	build := func(pkg string) (string, error) {
		cmd := exec.Command(testGoCmd(), "build", pkg)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		return filepath.ToSlash(string(out)), err
	}
	if out, err := build("./good"); err != nil {
		t.Errorf("known keys: %v\n%s", err, out)
	}
	for pkg, want := range map[string][]string{
		"./comp": {`comp/hp.gone:6:8: ecs: unknown key "dtoo"`},
		"./unit": {`unit/unit.gone:10:14: ecs: unknown key "sav"`, `unit/unit.gone:14:14: ecs: the struct tag is not a list`, `unit/unit.gone:18:14: ecs: key "save" in ecs:"save" belongs on a field of an entity`},
	} {
		out, err := build(pkg)
		if err == nil {
			t.Errorf("%s: built", pkg)
		}
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("%s: no %q in:\n%s", pkg, w, out)
			}
		}
	}
}
