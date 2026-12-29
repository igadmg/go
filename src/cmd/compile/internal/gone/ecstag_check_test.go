// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gone

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"cmd/compile/internal/syntax"
)

func TestUnknownECSKeys(t *testing.T) {
	for _, c := range []struct {
		tag  string
		keys []string // the known ones
		want []string
	}{
		{"", ecsFieldKeys, nil},
		{"a: Pos, save", ecsFieldKeys, nil},
		{"a_, dto_", ecsFieldKeys, nil},
		{"a_: { counter }, dto", ecsFieldKeys, nil},
		{"a_: { x, y }, sav", ecsFieldKeys, []string{"sav"}},
		{"optional: any, read", ecsFieldKeys, nil},
		{"sav, virtal, dto", ecsFieldKeys, []string{"sav", "virtal"}},
		{"Save", ecsFieldKeys, []string{"Save"}},
		{"optinal: any", ecsFieldKeys, []string{"optinal"}},
		{"rare", ecsFieldKeys, []string{"rare"}},
		{"rare: 4", ecsTypeKeys, nil},
		{"event", ecsTypeKeys, nil},
		{"component, transient", ecsTypeKeys, nil},
		{"component: { transient }", ecsTypeKeys, nil},
		{"component: { transint, rare: 2 }, rar", ecsTypeKeys, []string{"transint", "rar"}},
		{"archetype: { transint }", ecsTypeKeys, []string{"transint"}},
		{"save", ecsTypeKeys, []string{"save"}},
	} {
		got := ECSTag{Raw: c.tag}.unknownKeys(c.keys)
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: unknown keys %q, want %q", c.tag, got, c.want)
		}
	}
}

// tagErrors parses src as the file name and returns what CheckECSTags reports,
// with the line of each error.
func tagErrors(t *testing.T, name, src string, mode syntax.Mode) []string {
	t.Helper()
	f, err := syntax.Parse(syntax.NewFileBase(name), strings.NewReader(src), nil, nil, mode)
	if err != nil {
		t.Fatal(err)
	}
	var sink lineSink
	CheckECSTags([]*syntax.File{f}, &sink)
	return sink
}

type lineSink []string

func (s *lineSink) Errorf(pos syntax.Pos, format string, args ...any) {
	*s = append(*s, fmt.Sprintf("%d: %s", pos.Line(), fmt.Sprintf(format, args...)))
}

func TestCheckECSTags(t *testing.T) {
	src := "package p\n\nimport \"ecs\"\n\n" +
		"type HP struct {\n\tV, W int `ecs:\"dtoo\"`\n}\n\n" + // 6
		"type Unit entity {\n\tecs.MetaTag `ecs:\"rar\"`\n\tHP *HP `ecs:\"sav\"`\n}\n\n" + // 10, 11
		"type Q query {\n\tHP *HP `json:\"x\" ecs:\"raed\"`\n}\n\n" + // 15
		"type Ping struct {\n\tecs.MetaTag `ecs:\"evnt\"`\n}\n\n" + // 19
		"type Good struct {\n\tecs.MetaTag `ecs:\"component\"`\n\tHP `ecs:\"a, dto\"`\n\tN int `json:\"sav\"`\n}\n"
	got := tagErrors(t, "a.gone", src, syntax.Gone)
	want := []string{
		`6: ecs: unknown key "dtoo" in ecs:"dtoo"; a field takes `,
		`10: ecs: unknown key "rar" in ecs:"rar"; ecs.MetaTag takes `,
		`11: ecs: unknown key "sav" in ecs:"sav"; a field takes `,
		`15: ecs: unknown key "raed" in ecs:"raed"; a field takes `,
		`19: ecs: unknown key "evnt" in ecs:"evnt"; ecs.MetaTag takes `,
	}
	if !slices.EqualFunc(got, want, strings.HasPrefix) {
		t.Errorf("errors:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// The ecs key of a plain Go file may be somebody else's (D50).
	if got := tagErrors(t, "a.go", "package p\n\ntype T struct {\n\tX int `ecs:\"whatever\"`\n}\n", 0); got != nil {
		t.Errorf("a .go file: %q", got)
	}
}
