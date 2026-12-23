// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The version of a saved type changes when the data that a save writes for
// it does, and only then (D102). The types are read from the whole program,
// so this is a test of the built compiler.

type schemaModule struct {
	t    *testing.T
	root string
	src  map[string]string
}

type schemaVersion struct {
	Version int
	Hash    string
	Old     string
}

func newSchemaModule(t *testing.T) *schemaModule {
	t.Helper()
	if testing.Short() {
		t.Skip("builds a module many times")
	}
	setGoEnv(t)
	m := &schemaModule{t: t, root: tempDir(t), src: map[string]string{}}
	for name, data := range map[string]string{
		"go.mod":     "module example.com/m\n\ngo 1.27\n",
		"far/far.go": "package far\n\nconst Len = 3\n\ntype Kind int\n\ntype Point struct{ X, Y int }\n\ntype Box[T any] struct{ V T }\n\ntype Other = Point\n",
		"w.gone": `package m

import (
	"ecs"
	"time"

	"example.com/m/far"
)

const base = 2
const n = base * 2

type Kind int

type Inner struct {
	A      int
	hidden int
	Next   []Inner
}

type Cache struct{ N int }

type Pos struct {
	K     Kind             ` + "`ecs:\"dto\"`" + `
	In    Inner            ` + "`ecs:\"dto\"`" + `
	Arr   [n]int           ` + "`ecs:\"dto\"`" + `
	FarK  far.Kind         ` + "`ecs:\"dto\"`" + `
	FarP  []far.Point      ` + "`ecs:\"dto\"`" + `
	FarA  [far.Len]int     ` + "`ecs:\"dto\"`" + `
	FarB  far.Box[Inner]   ` + "`ecs:\"dto\"`" + `
	At    time.Time        ` + "`ecs:\"dto\"`" + `
	Cache Cache
}

type E entity {
	Pos *Pos ` + "`ecs:\"save\"`" + `
}
`,
	} {
		m.write(name, data)
	}
	return m
}

func (m *schemaModule) write(name, data string) {
	m.t.Helper()
	m.src[name] = data
	name = filepath.Join(m.root, name)
	if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
		m.t.Fatal(err)
	}
}

// edit replaces old, which is in the file once.
func (m *schemaModule) edit(name, old, new string) {
	m.t.Helper()
	if strings.Count(m.src[name], old) != 1 {
		m.t.Fatalf("%s: %q is there %d times", name, old, strings.Count(m.src[name], old))
	}
	m.write(name, strings.Replace(m.src[name], old, new, 1))
}

func (m *schemaModule) build() map[string]schemaVersion {
	m.t.Helper()
	cmd := exec.Command(testGoCmd(), "build", "./...")
	cmd.Dir = m.root
	if out, err := cmd.CombinedOutput(); err != nil {
		m.t.Fatalf("go build: %v\n%s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(m.root, "0.gone_schema.json"))
	if err != nil {
		m.t.Fatal(err)
	}
	var s struct{ Types map[string]schemaVersion }
	if err := json.Unmarshal(data, &s); err != nil {
		m.t.Fatal(err)
	}
	return s.Types
}

func TestSchemaVersionFollowsData(t *testing.T) {
	m := newSchemaModule(t)
	version := m.build()["example.com/m.Pos"].Version
	for _, c := range []struct {
		what, file, old, new string
		bump                 bool
	}{
		{"a field of a nested struct", "w.gone", "	A      int\n", "	A      int\n	B      string\n", true},
		{"an unexported field of a nested struct", "w.gone", "	hidden int\n", "	hidden string\n", false},
		{"the underlying type of a local type", "w.gone", "type Kind int", "type Kind string", true},
		{"a constant in an array length", "w.gone", "const base = 2", "const base = 3", true},
		{"the same length spelled another way", "w.gone", "const n = base * 2", "const n = 6", false},
		{"a type that is not saved", "w.gone", "type Cache struct{ N int }", "type Cache struct{ N, M int }", false},
		{"an imported named type", "far/far.go", "type Kind int", "type Kind uint8", true},
		{"an imported struct", "far/far.go", "struct{ X, Y int }", "struct{ X, Y, Z int }", true},
		{"an imported constant", "far/far.go", "const Len = 3", "const Len = 4", true},
		{"an imported generic", "far/far.go", "struct{ V T }", "struct{ V []T }", true},
		{"an alias in the field", "w.gone", "[]far.Point ", "[]far.Other ", false},
		{"the name of the import", "w.gone", "	\"example.com/m/far\"", "	f \"example.com/m/far\"", false},
	} {
		if c.what == "the name of the import" {
			m.write("w.gone", strings.ReplaceAll(m.src["w.gone"], "far.", "f."))
		}
		m.edit(c.file, c.old, c.new)
		got := m.build()["example.com/m.Pos"].Version
		if want := version + map[bool]int{true: 1}[c.bump]; got != want {
			t.Errorf("%s: version %d, want %d", c.what, got, want)
		}
		version = got
	}
}

// A manifest from before D102 goes over to the new hashes without new
// versions: the saves made with it still load.
func TestSchemaOldManifest(t *testing.T) {
	m := newSchemaModule(t)
	const old = `{"types": {
		"example.com/m.Pos": {"version": 7, "hash": "%POS%"},
		"example.com/m.E": {"version": 5, "hash": "%E%"}
	}}`
	// The hashes as the compiler of D101 wrote them for this module.
	m.write("0.gone_schema.json", strings.NewReplacer("%POS%", "737c38949643d4d6495bad9604767e87", "%E%", "62f78ebce5d7704b7b095ae27360ad52").Replace(old))
	first := m.build()
	for name, version := range map[string]int{"example.com/m.Pos": 7, "example.com/m.E": 5} {
		got := first[name]
		if got.Version != version || !strings.HasPrefix(got.Hash, "2:") || got.Old == "" {
			t.Errorf("%s: %+v, want version %d with a new hash and the old one", name, got, version)
		}
	}
	// A rename changes the old hash, so it must be kept as it was.
	m.write("w.gone", strings.ReplaceAll(strings.Replace(m.src["w.gone"], "	\"example.com/m/far\"", "	f \"example.com/m/far\"", 1), "far.", "f."))
	second := m.build()
	if second["example.com/m.Pos"] != first["example.com/m.Pos"] {
		t.Errorf("after a rename: %+v, was %+v", second["example.com/m.Pos"], first["example.com/m.Pos"])
	}
	// A change gives a new version, which no old save has.
	m.edit("w.gone", "type Kind int", "type Kind string")
	if got := m.build()["example.com/m.Pos"]; got.Version != 8 || got.Old != "" {
		t.Errorf("after a change: %+v, want version 8 without an old hash", got)
	}
}

// A package that does not type-check leaves its versions alone (D113). The
// type of a field may be what is missing: one written by a generator (the
// Remote_<Entity> of net) is not there in the first build of a clean
// checkout, and every such build raised the version twice.
func TestSchemaNotWrittenOnErrors(t *testing.T) {
	m := newSchemaModule(t)
	m.edit("w.gone", "	Cache Cache\n", "	Cache Cache\n	Peer  Remote_E\n")
	m.write("gen.go", "package m\n\ntype Remote_E struct{}\n")
	first := m.build()
	name := filepath.Join(m.root, "gen.go")
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(testGoCmd(), "build", "./...")
	cmd.Dir = m.root
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "undefined: Remote_E") {
		t.Fatalf("go build without the generated type: %v\n%s", err, out)
	}
	m.write("gen.go", m.src["gen.go"])
	second := m.build()
	for _, name := range []string{"example.com/m.Pos", "example.com/m.E"} {
		if first[name] != second[name] {
			t.Errorf("%s: %+v, was %+v", name, second[name], first[name])
		}
	}
}

// D108: the version of a component with a DTO written by hand follows the
// DTO, not the component.
func TestSchemaHandDto(t *testing.T) {
	m := newSchemaModule(t)
	m.write("hand.go", `package m

type Hand struct{ x, cache int }

type HandDto struct{ X Coord }

type Coord int

func (h *Hand) Dto() HandDto      { return HandDto{Coord(h.x)} }
func (h *Hand) FromDto(d HandDto) { h.x = int(d.X) }
`)
	const name = "example.com/m.Hand"
	version := m.build()[name].Version
	if version != 1 {
		t.Fatalf("version %d, want 1", version)
	}
	for _, c := range []struct {
		what, old, new string
		bump           bool
	}{
		{"a field of the component", "x, cache int", "x, cache, more int", false},
		{"the type of a DTO field", "type Coord int", "type Coord float64", true},
		{"a field of the DTO", "struct{ X Coord }", "struct{ X, Y Coord }", true},
	} {
		if c.old == "struct{ X Coord }" {
			m.edit("hand.go", "HandDto{Coord(h.x)}", "HandDto{X: Coord(h.x)}")
		}
		m.edit("hand.go", c.old, c.new)
		got := m.build()[name].Version
		if want := version + map[bool]int{true: 1}[c.bump]; got != want {
			t.Errorf("%s: version %d, want %d", c.what, got, want)
		}
		version = got
	}
}
