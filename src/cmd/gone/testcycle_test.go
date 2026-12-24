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

// D119: a query of a finds the entities of b, so the query file of b imports
// a, and an in-package test of a cannot import b. The driver says so, and
// what it advises works.
func TestQueryCycleThroughTest(t *testing.T) {
	const pos = "import (\n\t\"ecs\"\n\n\t\"example.com/m/comp\"\n)\n\nvar _ ecs.Id\n\n"
	test := func(pkg, imp, body string) string {
		return "package " + pkg + "\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/" + imp + "\"\n)\n\nfunc Test(t *testing.T) { " + body + " }\n"
	}
	root, driver := stuckModule(t, map[string]string{
		"comp/comp.go":      "package comp\n\ntype Pos struct{ X int }\n",
		"a/a.gone":          "package a\n\n" + pos + "type PosQuery query {\n\tPos *comp.Pos\n}\n",
		"b/b.gone":          "package b\n\n" + pos + "type E entity {\n\tPos *comp.Pos\n}\n\ntype W world { E }\n",
		"mid/mid.go":        "package mid\n\nimport \"example.com/m/b\"\n\nvar New = b.NewW\n",
		"fail/fail_test.go": "package fail\n\nimport \"testing\"\n\nfunc Test(t *testing.T) { t.Fail() }\n",
		"main/main.go": `package main

import (
	"ecs"

	"example.com/m/a"
	"example.com/m/b"
)

func main() {
	w := b.NewW()
	w.E.Make()
	ecs.RunQueryRegistrations()
	for range ecs.QuerySeq[a.PosQuery](w.EcsWorldId()) {
		return
	}
	panic("the query does not find the entity of b")
}
`,
	})
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) (string, error) {
		var err error
		out := captureStderr(t, func() { err = driver().test(args) })
		return out, err
	}

	const cause = "example.com/m/b has entities that a query of example.com/m/a finds, for which gone makes it import example.com/m/a. " +
		"Move the test to example.com/m/b, or change its package clause to a_test."
	for _, c := range []struct{ imp, body, want string }{
		{"b", "b.NewW().Destroy()", "a_test.go imports example.com/m/b, and " + cause},
		{"mid", "mid.New().Destroy()", "a_test.go imports example.com/m/mid, and through it example.com/m/b, and " + cause},
	} {
		write("a/a_test.go", test("a", c.imp, c.body))
		for range 2 { // the second run has nothing to generate
			out, err := run("./a")
			if err == nil || strings.Count(out, c.want) != 1 {
				t.Errorf("importing %s: %v\n%s\nwant once: %s", c.imp, err, out, c.want)
			}
		}
	}
	// The program is not worse for the test.
	if err := driver().run([]string{"./main"}); err != nil {
		t.Errorf("gone run with such a test in the module: %v", err)
	}
	// Only a test that was asked for is explained.
	if out, err := run("./fail"); err == nil || strings.Contains(out, "cycle") {
		t.Errorf("a failing test of another package: %v\n%s", err, out)
	}

	// The advice.
	write("a/a_test.go", test("a_test", "b", "b.NewW().Destroy()"))
	if out, err := run("./a"); err != nil {
		t.Errorf("the test in package a_test: %v\n%s", err, out)
	}
	if err := os.Remove(filepath.Join(root, "a", "a_test.go")); err != nil {
		t.Fatal(err)
	}
	write("b/b_test.go", test("b", "a", "NewW().Destroy(); _ = a.PosQuery{}"))
	if out, err := run("./a", "./b"); err != nil {
		t.Errorf("the test in b: %v\n%s", err, out)
	}
}

// A cycle that the user's own imports make is left to the go command.
func TestOwnTestCycleIsNotExplained(t *testing.T) {
	_, driver := stuckModule(t, map[string]string{
		"a/a.gone":    "package a\n\nimport \"ecs\"\n\nvar _ ecs.Id\n\ntype Pos struct{ X int }\n\ntype PosQuery query {\n\tPos *Pos\n}\n",
		"a/a_test.go": "package a\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/b\"\n)\n\nfunc Test(t *testing.T) { b.NewW().Destroy() }\n",
		"b/b.gone":    "package b\n\nimport (\n\t\"ecs\"\n\n\t\"example.com/m/a\"\n)\n\nvar _ ecs.Id\n\ntype E entity {\n\tPos *a.Pos\n}\n\ntype W world { E }\n",
	})
	var err error
	out := captureStderr(t, func() { err = driver().test([]string{"./a"}) })
	if err == nil || !strings.Contains(out, "import cycle not allowed in test") || strings.Contains(out, "gone makes it import") {
		t.Errorf("%v\n%s", err, out)
	}
}
