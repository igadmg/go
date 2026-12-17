package gen

import (
	"go/token"
	"go/types"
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

// hookGen returns an input generator for an entity Box whose
// AdditionalInputEntites returns result.
func hookGen(result types.Type) *inputGen {
	p := types.NewPackage("p", "p")
	named := types.NewNamed(types.NewTypeName(token.NoPos, p, "Box", nil), types.NewStruct(nil, nil), nil)
	sig := types.NewSignatureType(types.NewVar(token.NoPos, p, "s", named), nil, nil, nil,
		types.NewTuple(types.NewVar(token.NoPos, p, "", result)), false)
	named.AddMethod(types.NewFunc(token.NoPos, p, additionalInputHook, sig))
	return &inputGen{e: &entity{pkg: p, name: "Box", typ: named}}
}

// seqOf is func(yield func(elem) bool), the underlying type of iter.Seq.
func seqOf(elem types.Type) types.Type {
	yield := types.NewSignatureType(nil, nil, nil,
		types.NewTuple(types.NewVar(token.NoPos, nil, "", elem)),
		types.NewTuple(types.NewVar(token.NoPos, nil, "", types.Typ[types.Bool])), false)
	return types.NewSignatureType(nil, nil, nil, types.NewTuple(types.NewVar(token.NoPos, nil, "yield", yield)), nil, false)
}

// The hook of gogen-gog yielded ecs.Id; GONE cannot look an id up (D29), so
// that form is an error, not a silently dropped cascade.
func TestAdditionalInputRejects(t *testing.T) {
	ecsPkg := types.NewPackage("ecs", "ecs")
	id := types.NewNamed(types.NewTypeName(token.NoPos, ecsPkg, "Id", nil), types.Typ[types.Uint64], nil)
	for _, c := range []struct {
		name   string
		result types.Type
		want   string
	}{
		{"ecs.Id", seqOf(id), "D29"},
		{"not a seq", types.Typ[types.Int], "must return iter.Seq"},
		{"no input methods", seqOf(types.Typ[types.Int]), "has none of"},
	} {
		_, err := hookGen(c.result).additionalInput()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}

// A yielded interface with only Enable/Disable gets only those calls.
func TestAdditionalInputController(t *testing.T) {
	noArgs := types.NewSignatureType(nil, nil, nil, nil, nil, false)
	iface := types.NewInterfaceType([]*types.Func{
		types.NewFunc(token.NoPos, nil, "EnableInputScheme", noArgs),
		types.NewFunc(token.NoPos, nil, "DisableInputScheme", noArgs),
	}, nil).Complete()
	h, err := hookGen(seqOf(iface)).additionalInput()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	h.write(&b, "SelectInputScheme")
	if b.Len() != 0 {
		t.Fatalf("Select on a controller:\n%s", b.String())
	}
	h.write(&b, "EnableInputScheme")
	if want := "\tfor c := range s.AdditionalInputEntites() {\n\t\tc.EnableInputScheme()\n\t}\n"; b.String() != want {
		t.Fatalf("Enable =\n%s\nwant\n%s", b.String(), want)
	}
}

// No hook, no loop.
func TestAdditionalInputAbsent(t *testing.T) {
	p := types.NewPackage("p", "p")
	named := types.NewNamed(types.NewTypeName(token.NoPos, p, "Box", nil), types.NewStruct(nil, nil), nil)
	h, err := (&inputGen{e: &entity{pkg: p, name: "Box", typ: named}}).additionalInput()
	if err != nil || h != nil {
		t.Fatalf("h = %v, err = %v", h, err)
	}
	var b strings.Builder
	h.write(&b, "EnableInputScheme")
	if b.Len() != 0 {
		t.Fatal("a nil hook wrote code")
	}
}
