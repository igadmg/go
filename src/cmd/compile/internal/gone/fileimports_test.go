// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import "testing"

func TestFileImports(t *testing.T) {
	f := mustParse(t, `package p

import (
	"ecs"
	j "encoding/json"
	. "math"
	_ "embed"
	"gopkg.in/yaml.v3"
)
`)
	fi := ImportsOf(f)
	if len(fi) != 5 {
		t.Fatalf("%d imports, want 5", len(fi))
	}
	for _, c := range []struct {
		path, def, want string
		ok              bool
	}{
		{"ecs", "", "ecs", true},
		{"ecs", "rt", "rt", true},
		{"encoding/json", "", "j", true},
		{"math", "", "", false},
		{"embed", "", "", false},
		{"fmt", "", "", false},
		{"gopkg.in/yaml.v3", "", "yaml", true},
	} {
		if got, ok := fi.Alias(c.path, c.def); got != c.want || ok != c.ok {
			t.Errorf("Alias(%q, %q) = %q, %v; want %q, %v", c.path, c.def, got, ok, c.want, c.ok)
		}
	}
	for name, want := range map[string]string{"j": "encoding/json", "ecs": "ecs", "yaml": "gopkg.in/yaml.v3", "json": ""} {
		if got, _ := fi.PathOf(name); got != want {
			t.Errorf("PathOf(%q) = %q, want %q", name, got, want)
		}
	}
	names := fi.ExplicitNames()
	if len(names) != 3 || !names["j"] || !names["."] || !names["_"] {
		t.Errorf("ExplicitNames() = %v", names)
	}
}

// An import a file cannot name does not hide the one it can (R98).
func TestFileImportsPreferNamed(t *testing.T) {
	fi := ImportsOf(mustParse(t, "package p\n\nimport (\n\t_ \"lazy\"\n\t. \"lazy\"\n\tlz \"lazy\"\n)\n"))
	if got, ok := fi.Alias("lazy", "lazy"); got != "lz" || !ok {
		t.Errorf("Alias = %q, %v; want lz, true", got, ok)
	}
	if !fi.Has("lazy") || fi.Has("ecs") {
		t.Error("Has is wrong")
	}
}
