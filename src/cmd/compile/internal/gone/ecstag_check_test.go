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

func TestECSTagKeys(t *testing.T) {
	for _, c := range []struct {
		tag  string
		want string // the keys, or the problem
	}{
		{"", ""},
		{"a: Pos, save", "a save"},
		{"a_, dto_,", "a_ dto_"},
		{"a_: { counter }, dto", "a_ dto"},
		{"a_: { x, y }, sav", "a_ sav"},
		{"optional: any, read", "optional read"},
		{"rare: 4", "rare"},
		{"component: { transient }", "component transient"},
		{"archetype: { transient, rare: 2 }, x", "archetype transient rare x"},
		{"dto save", `no comma in "dto save"`},
		{"optional: any read", `no comma in "any read"`},
	} {
		keys, got := ECSTag{Raw: c.tag}.keys()
		if got == "" {
			got = strings.Join(keys, " ")
		}
		if got != c.want {
			t.Errorf("%q: %s, want %s", c.tag, got, c.want)
		}
	}
}

func TestBrokenECSTag(t *testing.T) {
	for _, tag := range []string{
		``,
		`ecs:"save"`,
		`json:"x"  ecs:"save" gog:"new"`,
		"gog:\"new: {\n\ta: '@.B'\n}\" ecs:\"save\"", // reflect finds ecs after it
		`gog:"a: \"ecs: 1\"" ecs:"save"`,
		`no tag at all`,
		`specs: 1`,
		`gog: "new: ecs.Id"`, // not about ecs; gog reports it
	} {
		if got := brokenECSTag(tag); got != "" {
			t.Errorf("%q: %s", tag, got)
		}
		if strings.Contains(tag, `ecs:"save"`) && ParseECSTag(tag).Raw != "save" {
			t.Errorf("%q: ParseECSTag does not see the key", tag)
		}
	}
	for _, tag := range []string{
		`ecs: "save"`,
		`ecs :"save"`,
		`ecs="save"`,
		`ecs:save`,
		`ecs:"save`,
		`json: "x" ecs:"save"`,
		`json:"x", ecs:"save"`,
		"gog:\"new\"\n\tecs:\"save\"",
		"ecs:\"a,\n\tsave\"",
		`ecs:"a" ecs:"save"`,
	} {
		if brokenECSTag(tag) == "" {
			t.Errorf("%q: no problem found", tag)
		}
		if ParseECSTag(tag).Has("save") {
			t.Errorf("%q: ParseECSTag reads the key", tag)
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
		"type Good struct {\n\tecs.MetaTag `ecs:\"component\"`\n\tHP `ecs:\"a, dto\"`\n\tN int `json:\"sav\"`\n}\n\n" +
		"type Flags bits {\n\tA uint8 : 8\n}\n"
	got := tagErrors(t, "a.gone", src, syntax.Gone)
	want := []string{
		`6: ecs: unknown key "dtoo" in ecs:"dtoo"; a field of a component takes `,
		`10: ecs: unknown key "rar" in ecs:"rar"; the ecs.MetaTag of an entity takes `,
		`11: ecs: unknown key "sav" in ecs:"sav"; a field of an entity takes `,
		`15: ecs: unknown key "raed" in ecs:"raed"; a field of a query takes `,
		`19: ecs: unknown key "evnt" in ecs:"evnt"; the ecs.MetaTag of a struct takes `,
	}
	if !slices.EqualFunc(got, want, strings.HasPrefix) {
		t.Errorf("errors:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// The ecs key of a plain Go file may be somebody else's (D50).
	if got := tagErrors(t, "a.go", "package p\n\ntype T struct {\n\tX int `ecs:\"whatever\"`\n}\n", 0); got != nil {
		t.Errorf("a .go file: %q", got)
	}
}

// D133: a key that nothing reads where it stands.
func TestMisplacedECSKeys(t *testing.T) {
	const head = "package p\n\nimport \"ecs\"\n\n"
	for _, c := range []struct{ src, want string }{
		{"type U entity { HP *HP `ecs:\"dto\"` }", `key "dto" in ecs:"dto" belongs on a field of a component; a field of an entity takes `},
		{"type U entity { HP *HP `ecs:\"optional\"` }", `key "optional" in ecs:"optional" belongs on a field of a query; `},
		{"type U entity { HP *HP `ecs: \"save\"` }", `the struct tag is not a list of key:"value" pairs from `},
		{"type U entity { HP *HP `ecs:\"a_ save\"` }", `no comma in "a_ save" in ecs:"a_ save"`},
		{"type U entity {\n\tBase `ecs:\"virtual\"`\n}", `key "virtual" in ecs:"virtual" belongs on a field of an entity; the base of an entity takes transient`},
		{"type U entity {\n\tecs.MetaTag `ecs:\"abstract\"`\n}", `key "abstract" in ecs:"abstract" belongs on a field of an entity; the ecs.MetaTag of an entity takes `},
		{"type Q query { HP *HP `ecs:\"save\"` }", `key "save" in ecs:"save" belongs on a field of an entity; a field of a query takes `},
		{"type C struct { V int `ecs:\"save\"` }", `key "save" in ecs:"save" belongs on a field of an entity; a field of a component takes `},
		{"type C struct {\n\tecs.MetaTag `ecs:\"rare\"`\n}", `key "rare" in ecs:"rare" belongs on the ecs.MetaTag of an entity; `},
		{"type W world {\n\tU `ecs:\"save\"`\n}", `key "save" in ecs:"save" belongs on a field of an entity; an entity in a world takes no keys`},

		{"type U entity {\n\tBase `ecs:\"transient\"`\n\tHP *HP `ecs:\"dto_, a_, save\"`\n}", ""},
		{"type C struct {\n\tI `ecs:\"self\"`\n\tR ecs.Ref[U] `ecs:\"a: Pos, dto, reference\"`\n}", ""},
		// The ECS generator reports these, with the reason.
		{"type U entity { HP *HP `ecs:\"read\"` }", ""},
		{"type Q query { HP *HP `ecs:\"virtual\"` }", ""},
	} {
		got := tagErrors(t, "a.gone", head+c.src+"\n", syntax.Gone)
		if c.want == "" && got != nil || c.want != "" && (len(got) != 1 || !strings.Contains(got[0], ": ecs: "+c.want)) {
			t.Errorf("%s:\n%q\nwant %s", c.src, got, c.want)
		}
	}
}
