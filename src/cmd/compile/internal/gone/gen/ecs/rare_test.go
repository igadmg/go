// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"

	"cmd/compile/internal/gone"
	"cmd/compile/internal/syntax"
)

const rareSrc = `package demo

import "ecs"

type Position struct{ X, Y int }
type Health struct{ HP int }

type Overlay entity {
	ecs.MetaTag ` + "`ecs:\"%s\"`" + `
	Pos    *Position
	Health *Health
}

type Mover entity {
	Pos *Position
}
`

// D41: ecs:"rare" on the entity's MetaTag sizes the pages of every
// component column of its storage; other entities keep regular pages.
func TestGenerateRare(t *testing.T) {
	for _, c := range []struct{ tag, want string }{
		{"rare", "SetRare(1)"},
		{"rare: 3", "SetRare(3)"},
	} {
		out, errMsg := generate(t, strings.Replace(rareSrc, "%s", c.tag, 1))
		if errMsg != "" {
			t.Fatalf("%s: generator error: %s", c.tag, errMsg)
		}
		for _, field := range []string{"compPosition", "compHealth"} {
			if want := "s." + field + "." + c.want; !strings.Contains(out, want) {
				t.Errorf("%s: missing %s in:\n%s", c.tag, want, out)
			}
		}
		if n := strings.Count(out, "SetRare("); n != 2 {
			t.Errorf("%s: %d SetRare calls, want 2 (Mover is not rare)", c.tag, n)
		}
	}
}

func TestGenerateRareBadCount(t *testing.T) {
	for _, tag := range []string{"rare: 0", "rare: many"} {
		_, errMsg := generate(t, strings.Replace(rareSrc, "%s", tag, 1))
		if !strings.Contains(errMsg, "positive number of copies") {
			t.Errorf("%s: error = %q, want a positive-count error", tag, errMsg)
		}
	}
}

// Lowering keeps the entity kind first in the user's MetaTag tag, so an
// importing package still recognizes the struct as an entity.
func TestLowerMergesMetaTag(t *testing.T) {
	f := parse(t, strings.Replace(rareSrc, "%s", "rare: 3", 1))
	plan := gone.NewPlan([]*syntax.File{f})
	plan.Lower(new(testSink))
	for _, spec := range plan.Specs {
		if spec.Name() != "Overlay" {
			continue
		}
		st := spec.Struct
		i := -1
		for j, fl := range st.FieldList {
			if fl.Name == nil && isRuntimeMarker(fl.Type) && syntax.String(fl.Type) == "ecs.MetaTag" {
				i = j
			}
		}
		if i < 0 || i >= len(st.TagList) || st.TagList[i] == nil {
			t.Fatal("Overlay has no tagged MetaTag after lowering")
		}
		if got, want := st.TagList[i].Value, "`ecs:\"archetype, rare: 3\"`"; got != want {
			t.Fatalf("MetaTag tag = %s, want %s", got, want)
		}
		return
	}
	t.Fatal("no Overlay spec")
}
