package gen

import (
	"strings"
	"testing"
)

func TestParseInput(t *testing.T) {
	raw := `{
	click: {
		desktop: {
			KeyInputEntity: {
				keyfn: 's.InputClickKey()',
			}
		},
		laptop: desktop,
		default: desktop
	}
}`
	spec, err := parseInput(raw)
	if err != nil {
		t.Fatalf("parseInput: %v", err)
	}
	if len(spec.Schemes) != 3 {
		t.Fatalf("schemes = %+v", spec.Schemes)
	}
	d := spec.Schemes["desktop"]
	if d == nil || len(d.Items) != 1 {
		t.Fatalf("desktop = %+v", d)
	}
	if d.Items[0].Name != "click" || d.Items[0].Kind != "KeyInputEntity" || d.Items[0].Props["keyfn"] != "s.InputClickKey()" {
		t.Fatalf("item = %+v", d.Items[0])
	}
	if spec.Schemes["laptop"] == nil || len(spec.Schemes["laptop"].Items) != 1 {
		t.Fatalf("laptop alias = %+v", spec.Schemes["laptop"])
	}
}

// An empty scheme exists as a type with no trigger fields and an empty Build:
// it is not dropped and does not fall back to default.
func TestParseInputEmptyScheme(t *testing.T) {
	raw := `{
	click: {
		desktop: {},
		laptop: {
			KeyInputEntity: {
				keyfn: 's.InputClickKey()',
			}
		},
		default: desktop
	}
}`
	spec, err := parseInput(raw)
	if err != nil {
		t.Fatalf("parseInput: %v", err)
	}
	d := spec.Schemes["desktop"]
	if d == nil || len(d.Items) != 0 {
		t.Fatalf("desktop = %+v, want an empty scheme", d)
	}
	if got := spec.Schemes["laptop"]; got == nil || len(got.Items) != 1 {
		t.Fatalf("laptop = %+v, want one item", got)
	}
}

// The condition belongs to the tag (and therefore to its items), not to the
// entity: several methods of one entity may have different .enabled values.
func TestParseInputCondition(t *testing.T) {
	raw := `{
	.enabled: 's.IsCursorActive()',
	move: {
		desktop: {
			KeyInputEntity: {
				key: [ rl.Keyboard_KeyRight ],
			}
		},
		laptop: desktop,
		default: desktop
	}
}`
	spec, err := parseInput(raw)
	if err != nil {
		t.Fatalf("parseInput: %v", err)
	}
	if spec.Condition != "s.IsCursorActive()" {
		t.Fatalf("condition = %q", spec.Condition)
	}
	if got := spec.Schemes["desktop"].Items[0].Props["key"]; got == nil {
		t.Fatal("key property was lost")
	}
}

// Arrays are Go composite literals with commas, not fmt.Sprint's [a b].
func TestRenderValue(t *testing.T) {
	for _, tc := range []struct {
		in   any
		want string
	}{
		{[]any{"rl.Keyboard_KeyRight", "rl.Keyboard_KeyLeft"}, "{rl.Keyboard_KeyRight, rl.Keyboard_KeyLeft}"},
		{[]any{[]any{"rl.Keyboard_KeyLeftControl"}}, "{{rl.Keyboard_KeyLeftControl}}"},
		{"s.InputClickKey()", "s.InputClickKey()"},
		{0.2, "0.2"},
		{true, "true"},
	} {
		if got := renderValue(tc.in); got != tc.want {
			t.Errorf("renderValue(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRenderTemplateAlternatives(t *testing.T) {
	props := map[string]any{"keyfn": "s.InputUnitActionKeys()"}
	if sexpr, ok := renderTemplate("input.KeySet${key}", props); ok {
		t.Fatalf("a missing placeholder must fail, got %q", sexpr)
	}
	expr, ok := renderTemplate("${keyfn}", props)
	if !ok || expr != "s.InputUnitActionKeys()" {
		t.Fatalf("expr = %q, ok = %v", expr, ok)
	}
}

// The func(...) keys of an item template carry parameter names; method
// signatures do not. Matching is by types only, as in gogen-gog.
func TestNormalizeSignature(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"func(phase input.DragPhase, xy vector2.Float32) bool", "func(input.DragPhase, vector2.Float32) bool"},
		{"func(mask input.KeyMask)", "func(input.KeyMask)"},
		{"func(xy vector2.Float32, wheel\tfloat32)", "func(vector2.Float32, float32)"},
		{"func()", "func()"},
	} {
		if got := normalizeSignature(tc.in); got != tc.want {
			t.Errorf("normalizeSignature(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// A gog input template is a multi-line struct tag; reflect.StructTag would
// reject it, so the generator has its own extractor.
func TestStructTagValue(t *testing.T) {
	tag := "ecs:\"transient\" gog:\"input: {\n\tInput: {\n\t\tKey: [ 'input.KeySet${key}' ],\n\t}\n}\""
	value, ok := structTagValue(tag, "gog")
	if !ok {
		t.Fatal("gog tag not found")
	}
	if !strings.Contains(value, "Input:") || !strings.Contains(value, "${key}") {
		t.Fatalf("value = %q", value)
	}
}
