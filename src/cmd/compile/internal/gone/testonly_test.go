// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"strings"
	"testing"

	"cmd/compile/internal/syntax"
)

func parseNamed(t *testing.T, name, src string) *syntax.File {
	t.Helper()
	mode := syntax.CheckBranches
	if IsGoneFile(name) {
		mode |= syntax.Gone
	}
	f, err := syntax.Parse(syntax.NewFileBase(name), strings.NewReader(src), nil, nil, mode)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return f
}

// DF2: a build whose GONE declarations go build does not see must not
// write the state files of the package; one that sees the same ones may.
func TestPlanTestOnly(t *testing.T) {
	const entity = "package p\n\nimport \"ecs\"\n\ntype X entity {\n\tA *int\n}\n"
	const plain = "package p\n\nfunc TestY() {}\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"go build", map[string]string{"p.gone": entity}, false},
		{"test variant, plain tests", map[string]string{"p.gone": entity, "p_test.go": plain}, false},
		{"test variant, entity in a test", map[string]string{"p_test.gone": entity}, true},
		{"external p_test", map[string]string{"x_test.gone": strings.Replace(entity, "package p", "package p_test", 1)}, true},
	} {
		var files []*syntax.File
		for name, src := range c.files {
			files = append(files, parseNamed(t, name, src))
		}
		if got := NewPlan(files).Test; got != c.want {
			t.Errorf("%s: Plan.Test = %v, want %v", c.name, got, c.want)
		}
	}
}
