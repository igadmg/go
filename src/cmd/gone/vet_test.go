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

// D147: gone vet and the vet of gone test read .gone files, and say where in
// them a mistake is. They used to skip a package with such a file, its .go
// files and tests included.
func TestVet(t *testing.T) {
	const lib = `package lib

import (
	"ecs"
	"fmt"
)

type HP struct {
	V int
}

type Unit entity {
	HP *HP ` + "`gog:\"new: {\n\t\ta: 1,\n\t}\"`" + `
}

type Units query {
	HP *HP
}

type W world {
	Unit
}

func Broken(w *W) void {

	// a comment

	for e := range w.Unit.Enum() {

		if e.HP.V > 0 { fmt.Printf("%s", e.HP.V) }
	}
	return none
}

func Logf(format string, args ...any) { fmt.Printf(format, args...) }
`
	root, driver := stuckModule(t, map[string]string{
		"lib/lib.gone":    lib,
		"lib/plain.go":    "package lib\n\nfunc plain() {\n\t// a comment\n\n\tLogf(\"%d\", \"plain\")\n}\n",
		"lib/lib_test.go": "package lib\n\nimport \"testing\"\n\nfunc Test(t *testing.T) {\n\tw := NewW()\n\tdefer w.Destroy()\n\tfor range w.Units() {\n\t}\n\tLogf(\"%d\", \"test\")\n}\n",
		"use/use.go":      "package use\n\nimport \"example.com/m/lib\"\n\nfunc use() { lib.Logf(\"%d\", \"use\") }\n",
		// Nothing but .gone files, and only an external test.
		"only/only.gone":    "package only\n\nimport \"fmt\"\n\nfunc F() none_ { fmt.Printf(\"%d\", \"only\"); return none_{} }\n\ntype none_ struct{ v void }\n",
		"only/only_test.go": "package only_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/only\"\n)\n\nfunc Test(t *testing.T) { only.F() }\n",
		"good/good.gone":    "package good\n\nimport \"ecs\"\n\ntype P struct{ X, Y int }\n\ntype E entity {\n\tP *P\n}\n\ntype G world { E }\n\nfunc (e *E) Sum() int { return e.P.X + e.P.Y }\n",
	})
	run := func(cmd func([]string) error, args ...string) (string, error) {
		t.Helper()
		var err error
		out := captureStderr(t, func() { err = cmd(args) })
		return filepath.ToSlash(out), err
	}
	want := map[string]string{
		"lib/lib.gone:32:31: ":   "fmt.Printf format %s has arg e.HP.V of wrong type int",
		"lib/plain.go:6:8: ":     "Logf format %d has arg \"plain\" of wrong type string",
		"lib/lib_test.go:10:8: ": "Logf format %d has arg \"test\" of wrong type string",
		"use/use.go:5:24: ":      "Logf format %d has arg \"use\" of wrong type string",
		"only/only.gone:5:30: ":  "fmt.Printf format %d has arg \"only\" of wrong type string",
	}
	// The second time go vet takes the result from its cache.
	for range 2 {
		out, err := run(driver().vet, "./...")
		if err == nil {
			t.Error("gone vet found nothing")
		}
		for pos, msg := range want {
			if !strings.Contains(out, pos) || !strings.Contains(out, msg) {
				t.Errorf("gone vet: no %q %q", pos, msg)
			}
		}
		if n := strings.Count(out, "wrong type"); n != len(want) || strings.Contains(out, "gen.go") || strings.Contains(out, "struct field tag") {
			t.Errorf("gone vet: %d findings, want %d", n, len(want))
		}
		if t.Failed() {
			t.Fatal(out)
		}
	}
	if out, err := run(driver().vet, "./good"); err != nil {
		t.Errorf("gone vet of a package without mistakes: %v\n%s", err, out)
	}

	// go test fails for what vet is sure of.
	for _, pkg := range []string{"./lib", "./only"} {
		if err := driver().test([]string{pkg}); err == nil {
			t.Errorf("gone test %s does not report what vet found", pkg)
		}
		if err := driver().test([]string{"-vet=off", pkg}); err != nil {
			t.Errorf("gone test -vet=off %s: %v", pkg, err)
		}
	}

	// Fixes would go to the Go files made of the .gone ones: there are none.
	out, err := run(driver().vet, "-fix", "./lib")
	if err != nil || !strings.Contains(out, "no fixes for example.com/m/lib") {
		t.Errorf("gone vet -fix: %v\n%s", err, out)
	}
	if data, err := os.ReadFile(filepath.Join(root, "lib", "lib.gone")); err != nil || string(data) != lib {
		t.Errorf("gone vet -fix changed lib.gone: %v\n%s", err, data)
	}
}

// The row of a query that names a component and a part embedded in it has both
// from one field of the entity: go test runs vet, which did not like the check
// of that field for nil twice.
func TestVetQueryOfPart(t *testing.T) {
	testModule(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27\n",
		"game/game.gone": `package game

import "ecs"

type Pos struct{ X int }

type Body struct {
	Pos
	Mass int
}

type Rock entity { Body *Body }

type Ghost entity {
	Pos  *Pos
	Body *Body
}

type Bodies query {
	Pos  *Pos ` + "`ecs:\"read\"`" + `
	Body *Body
}

type W world {
	Rock
	Ghost
}

var _ ecs.Id
`,
		"game/game_test.go": `package game

import "testing"

func Test(t *testing.T) {
	w := NewW()
	defer w.Destroy()
	w.Rock.Make().Body.X = 1
	w.Ghost.Make().Pos.X = 2
	sum := 0
	for q := range w.Bodies() {
		sum += q.Pos.X
	}
	if sum != 3 {
		t.Error(sum)
	}
}
`,
	}, "./...")
}
