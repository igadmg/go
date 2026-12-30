// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// D153: in a build for a debugger the positions of generated code, and of a
// file that is in the overlay only, are in files on disk; in any other build
// they are at the source.
func TestDebugSources(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go build")
	}
	setGoEnv(t)
	root := tempDir(t)
	virtual := filepath.Join(tempDir(t), "cached.go")
	overlay := filepath.Join(tempDir(t), "overlay.json")
	data, err := json.Marshal(map[string]any{"Replace": map[string]string{filepath.Join(root, "0.gen_x.go"): virtual}})
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		filepath.Join(root, "go.mod"): "module example.com/m\n\ngo 1.27\n",
		filepath.Join(root, "m.gone"): `package main

import (
	"fmt"
	"reflect"
	"runtime"

	"ecs"
)

type V struct{ N int }

type E entity {
	V *V
}

type W world {
	E
}

func main() {
	for _, f := range []any{NewW, Virtual} {
		pc := reflect.ValueOf(f).Pointer()
		file, line := runtime.FuncForPC(pc).FileLine(pc)
		fmt.Printf("%s|%d\n", file, line)
	}
	_ = ecs.InvalidId
}
`,
		virtual: "package main\n\nfunc Virtual() {}\n",
		overlay: string(data),
	} {
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// run builds the program and returns the text of the lines the two
	// functions are at, or the name of a file that is not there.
	run := func(flags ...string) []string {
		t.Helper()
		cmd := exec.Command(testGoCmd(), append(append([]string{"run", "-overlay=" + overlay}, flags...), ".")...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go run %q: %v\n%s", flags, err, out)
		}
		var got []string
		for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			file, num, _ := strings.Cut(strings.TrimSpace(l), "|")
			n, _ := strconv.Atoi(num)
			data, err := os.ReadFile(file)
			if err != nil {
				got = append(got, filepath.Base(file))
				continue
			}
			lines := strings.Split(string(data), "\n")
			if n < 1 || n > len(lines) {
				t.Fatalf("%s has no line %d", file, n)
			}
			got = append(got, strings.TrimSpace(lines[n-1]))
		}
		return got
	}
	for _, tc := range []struct {
		flags []string
		want  string
	}{
		{nil, "type W world {|0.gen_x.go"},
		{[]string{"-gcflags=-N -l"}, "func NewW() *W {|func Virtual() {}"},
		{[]string{"-gcflags=-N -l", "-trimpath"}, "m.gone|0.gen_x.go"},
	} {
		if got := strings.Join(run(tc.flags...), "|"); got != tc.want {
			t.Errorf("go run %q: %q, want %q", tc.flags, got, tc.want)
		}
	}

	// An error in generated code is still one of the source.
	bad := "package main\n\ntype Wrong entity {\n\tV *Missing\n}\n"
	if err := os.WriteFile(filepath.Join(root, "bad.gone"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(testGoCmd(), "build", "-overlay="+overlay, "-gcflags=-N -l", ".")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "bad.gone:") || strings.Contains(string(out), ".gen.go") {
		t.Errorf("build with an error: %v\n%s", err, out)
	}
}
