// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package doc

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// D151: go doc reads .gone files and prints their declarations as they are
// written. It said that a package of them has no source.
func TestGone(t *testing.T) {
	maybeSkip(t)
	const pkg = "cmd/go/internal/doc/testdata/gonedecl"
	const clause = "package gonedecl // import \"" + pkg + "\"\n\n"
	for _, test := range []struct {
		args string
		want string
	}{
		{pkg, clause + `Package gonedecl has only a .gone file, and a test after it.

type HP struct{ ... }
type Packed bits{ ... }
type Unit entity{ ... }
type Units query{ ... }
type World world{ ... }
`},
		{"-short " + pkg + " Unit", "type Unit entity{ ... }\n"},
		{pkg + " Unit", clause + `type Unit entity {
	// Health of the unit.
	HP *HP // points
	// Has unexported fields.
}
    Unit is an entity, not a struct.

func (u Unit) Hit(Unit struct{ ... })
`},
		{pkg + " Units", clause + `type Units query {
	Unit
	HP *HP
}

`},
		{pkg + " World", clause + "type World world { Unit }\n\n"},
		{pkg + " HP", clause + "type HP struct{ V int }\n    HP is health.\n\n"},
		{pkg + " Packed", clause + `type Packed bits {
	Kind uint16 : 15 // the kind
	Gen  uint8  : 4
	// Has unexported fields.
}
    Packed is in one word.

`},
		{pkg + " Packed.Kind", clause + `type Packed bits {
    Kind uint16 : 15  // the kind

    // ... other fields elided ...
}
`},
		{pkg + " Unit.HP", clause + `type Unit entity {
    // Health of the unit.
    HP *HP  // points

    // ... other fields elided ...
}
`},
		{"-src " + pkg + " Packed", clause + `// Packed is in one word.
type Packed bits {
	Kind uint16 : 15 // the kind
	Gen  uint8  : 4
	low  uint8  : 2
}

`},
		// The comments stay in their places, and a struct with the name of a
		// GONE declaration stays a struct.
		{"-src " + pkg + " Unit.Hit", clause + `// Hit takes a struct{ X int }.
func (u Unit) Hit(Unit struct{ X int }) {
	// a comment inside
	type Packed struct{ X int }
	_ = ecs.Id{}
}
`},
	} {
		var b bytes.Buffer
		var flagSet flag.FlagSet
		if err := do(t.Context(), &b, &flagSet, strings.Fields(test.args)); err != nil {
			t.Errorf("%s: %v", test.args, err)
			continue
		}
		if got := b.String(); got != test.want {
			t.Errorf("%s: got:\n%s\nwant:\n%s", test.args, got, test.want)
		}
	}

	// A part of the path is enough to find a package without a .go file, as for
	// any other.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.gone"), []byte("package x\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	d := Dirs{scan: make(chan Dir)}
	go d.walk([]Dir{{importPath: "example.com/x", dir: dir}})
	if got, ok := d.Next(); !ok || got.importPath != "example.com/x" {
		t.Errorf("the directory with a .gone file only is not among the packages: %v", got)
	}
}
