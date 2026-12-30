// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// D148: gone test -cover did not build a package with query files, which are
// in the overlay only, and counted nothing of a .gone file.
func TestCover(t *testing.T) {
	root, driver := stuckModule(t, map[string]string{
		"lib/lib.gone": `package lib

import "ecs"

type HP struct{ V int }

type Unit entity {
	HP *HP
}

type Units query {
	HP *HP
}

type W world { Unit }

// Hit is called by the test with a small number only.
func (u Unit) Hit(n int) int {
	if n > 100 {
		return 0
	}

	u.HP.V -= n
	return u.HP.V
}

var _ ecs.Id
`,
		"lib/plain.go":    "package lib\n\nfunc plain() int {\n\treturn 1\n}\n",
		"lib/lib_test.go": "package lib\n\nimport \"testing\"\n\nfunc Test(t *testing.T) {\n\tw := NewW()\n\tdefer w.Destroy()\n\tw.Unit.Make().Hit(1)\n\tn := 0\n\tfor range w.Units() {\n\t\tn++\n\t}\n\tif n != 1 {\n\t\tt.Error(n)\n\t}\n}\n",
		"only/only.gone":  "package only\n\nfunc F() void { return none }\n",
		"only/f_test.go":  "package only_test\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/only\"\n)\n\nfunc Test(t *testing.T) { only.F() }\n",
		"notest/no.gone":  "package notest\n\nfunc F() int { return 1 }\n",
		"main/app.gone":   "package main\n\nimport \"example.com/m/lib\"\n\nfunc main() {\n\tw := lib.NewW()\n\tdefer w.Destroy()\n\tw.Unit.Make().Hit(1)\n}\n",
	})
	if err := driver().build([]string{"./..."}); err != nil {
		t.Fatal(err)
	}
	state := func() string {
		var all strings.Builder
		for _, name := range []string{"0.gone_meta.json", "0.gone_schema.json"} {
			data, err := os.ReadFile(filepath.Join(root, "lib", name))
			if err != nil {
				t.Fatal(err)
			}
			all.Write(data)
		}
		return all.String()
	}
	before := state()

	profile := filepath.Join(root, "c.out")
	for _, mode := range []string{"set", "atomic"} {
		if err := driver().test([]string{"-covermode=" + mode, "-coverprofile=" + profile, "./..."}); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		data, err := os.ReadFile(profile)
		if err != nil {
			t.Fatal(err)
		}
		want := `mode: ` + mode + `
example.com/m/lib/lib.gone:19.2,19.13 1 1
example.com/m/lib/lib.gone:20.3,21.1 1 0
example.com/m/lib/lib.gone:23.2,24.15 2 1
example.com/m/lib/plain.go:4.2,5.1 1 0
example.com/m/main/app.gone:6.2,9.1 3 0
example.com/m/notest/no.gone:3.16,3.26 1 0
example.com/m/only/only.gone:3.17,3.30 1 1
`
		var lines []string // the packages come in any order
		for line := range strings.Lines(string(data)) {
			if !strings.Contains(line, "/internal/gen/") {
				lines = append(lines, line)
			}
		}
		slices.Sort(lines[1:])
		if got := strings.Join(lines, ""); got != want {
			t.Errorf("profile:\n%swant:\n%s", got, want)
		}
	}
	if state() != before {
		t.Error("gone test -cover changed the state files")
	}

	cmd := exec.Command(testGoCmd(), "tool", "cover", "-func="+profile)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "lib.gone:18:") || !strings.Contains(string(out), "75.0%") {
		t.Errorf("go tool cover -func: %v\n%s", err, out)
	}

	// A program built with -cover writes the same when it runs.
	app, covdir := filepath.Join(root, "app"+exeSuffix()), tempDir(t)
	if err := driver().build([]string{"-cover", "-coverpkg=./...", "-o", app, "./main"}); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command(app)
	cmd.Env = append(os.Environ(), "GOCOVERDIR="+covdir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	cmd = exec.Command(testGoCmd(), "tool", "covdata", "textfmt", "-i="+covdir, "-o="+profile)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if data, _ := os.ReadFile(profile); !strings.Contains(string(data), "lib/lib.gone:23.2,24.15 2 1\n") {
		t.Errorf("profile of the program:\n%s", data)
	}
}

// A .gone file that is only in the overlay of the user is compiled and not
// covered, as a .go one: cover reads the disk (D148).
func TestCoverOverlayOnly(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	setGoEnv(t)
	root, over := tempDir(t), tempDir(t)
	const test = "import \"testing\"\n\nfunc Test(t *testing.T) {\n\tif V() != 2 {\n\t\tt.Error()\n\t}\n}\n"
	for name, data := range map[string]string{
		filepath.Join(root, "go.mod"):          "module example.com/m\n\ngo 1.27\n",
		filepath.Join(root, "both/p.go"):       "package both\n\nfunc A() int { return V() }\n",
		filepath.Join(root, "both/q.gone"):     "package both\n\nfunc B() int { return V() }\n",
		filepath.Join(root, "both/p_test.go"):  "package both\n\n" + test,
		filepath.Join(root, "alone/p_test.go"): "package alone\n\n" + test,
		filepath.Join(over, "both.gone"):       "package both\n\nfunc V() int { return 2 }\n",
		filepath.Join(over, "alone.gone"):      "package alone\n\nfunc V() int { return 2 }\n",
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {
		filepath.Join(root, "both", "virt.gone"):  filepath.Join(over, "both.gone"),
		filepath.Join(root, "alone", "virt.gone"): filepath.Join(over, "alone.gone"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	file, profile := filepath.Join(over, "overlay.json"), filepath.Join(over, "c.out")
	if err := os.WriteFile(file, overlay, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(testGoCmd(), "test", "-overlay="+file, "-coverprofile="+profile, "./...")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	data, err := os.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); !strings.Contains(got, "both/p.go:") || !strings.Contains(got, "both/q.gone:") || strings.Contains(got, "virt.gone") {
		t.Errorf("profile:\n%s", got)
	}
}
