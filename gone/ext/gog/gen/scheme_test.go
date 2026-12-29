// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"

	"gone.ext/sdk"
)

const rectSrc = "package rect2\n\ntype Float32 struct{ X float32 }\n"

const rlSrc = `package raylib

type UnifiedKeyType int

const (
	A UnifiedKeyType = iota
	B
)

func Key(a, b int) UnifiedKeyType { return A }
`

// inputSrc is package input with two item types.
var inputSrc = `package input

import (
	"ecs"
	rl "raylib"
	"rect2"
)

type KeyMask uint
type KeySet []rl.UnifiedKeyType

func World() (w ecs.WorldT) { return }

type KeyInputComponent struct {
	Key     KeySet
	OnPress func(KeyMask)
}

type Bound struct{ r rect2.Float32 }

func (b *Bound) SetBound(r rect2.Float32) { b.r = r }

type InputScheme interface {
	BaseScheme() InputScheme
	Keys() map[rl.UnifiedKeyType]struct{}
	Init()
	Prepare()
	Layout(rect rect2.Float32)
	Rebuild()
	Dispose()
}

type BaseInputScheme[T ecs.Entity[T]] struct{ screen ecs.Ref[T] }

func MakeBaseInputScheme[T ecs.Entity[T]](name string, screen ecs.Ref[T]) BaseInputScheme[T] {
	return BaseInputScheme[T]{screen}
}
func (s BaseInputScheme[T]) BaseScheme() InputScheme { return nil }
func (s BaseInputScheme[T]) Screen() T               { return s.screen.Get() }

type Group string

type InputSchemeComponent struct{ s InputScheme }

func (c *InputSchemeComponent) HasGroup(g Group) bool { return false }

func (c *InputSchemeComponent) SelectInputScheme(s InputScheme) { c.s = s }
func (c *InputSchemeComponent) EnableInputScheme()              {}
func (c *InputSchemeComponent) DisableInputScheme()             {}
` + ecsEntity("KeyInputEntity", "\tInput *KeyInputComponent `gog:\"input: "+keyTemplate+"}\"`") + itemMake("KeyInputEntity") +
	ecsEntity("BoundKeyInputEntity", "\tBound *Bound\n\tInput *KeyInputComponent `gog:\"input: "+keyTemplate+", Bound: {'.SetBound': '${bound}'} }\"`") + itemMake("BoundKeyInputEntity") +
	ecsEntity("BadInputEntity", "\tInput *KeyInputComponent `gog:\"input: { Inptu: { Key: '${keyfn}' } }\"`") + itemMake("BadInputEntity")

const keyTemplate = `{
	Input: {
		Key: ['input.KeySet${key}', '${keyfn}'],
		'func(mask input.KeyMask)': { OnPress: 'func(mask input.KeyMask) { i_func(mask) }' },
		'func()': { OnPress: 'func(_ input.KeyMask) { i_func() }' }
	}`

func itemMake(x string) string {
	return "func New" + x + "(s *" + x + "Storage) " + x + " { return s.Make() }\n" +
		"func " + x + "StorageInOrCreate(w ecs.WorldT) *" + x + "Storage { return nil }\n"
}

// screenSrc is a package with entity Screen and the methods in src.
func screenSrc(src string) string {
	return `package p
import (
	"ecs"
	"input"
	rl "raylib"
)
var _ = rl.A
type ScreenInput struct{ input.InputSchemeComponent }
` + ecsEntity("Screen", "\tInput *ScreenInput") + `
func (s Screen) On() bool { return true }
` + src
}

// runInput generates package p of the source src, which imports input, and
// checks that the result compiles.
func runInput(t *testing.T, src string) (string, error) {
	t.Helper()
	fset := token.NewFileSet()
	imp := pkgs{std: importer.Default(), by: map[string]*types.Package{}}
	check := func(path string, info *types.Info, srcs ...string) (*types.Package, []*ast.File) {
		t.Helper()
		var files []*ast.File
		for i, src := range srcs {
			f, err := parser.ParseFile(fset, path+strings.Repeat("_gen", i)+".go", src, parser.ParseComments)
			if err != nil {
				t.Fatalf("%v\n%s", err, src)
			}
			files = append(files, f)
		}
		conf := types.Config{Importer: imp}
		pkg, err := conf.Check(path, fset, files, info)
		if err != nil {
			t.Fatalf("%v\n%s", err, srcs[len(srcs)-1])
		}
		imp.by[path] = pkg
		return pkg, files
	}
	check("rect2", nil, rectSrc)
	check("raylib", nil, rlSrc)
	check("input", nil, inputSrc)
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}}
	pkg, files := check("p", info, src)
	out, err := New().Generate(&sdk.Context{Packages: []*sdk.Package{
		{PkgPath: "p", Name: "p", Types: pkg, TypesInfo: info, Syntax: files, Fset: fset},
	}})
	if err != nil {
		return "", err
	}
	text := strings.ReplaceAll(out[0].Content, sdk.OuterPrefix, "")
	check("p", nil, src, text)
	return text, nil
}

type pkgs struct {
	std types.Importer
	by  map[string]*types.Package
}

func (p pkgs) Import(path string) (*types.Package, error) {
	if pkg := p.by[path]; pkg != nil {
		return pkg, nil
	}
	return p.std.Import(path)
}

// handler is a method with an input tag.
func handler(name, params, tag string) string {
	return "/*\n\tgog:\"input: " + tag + "\"\n*/\nfunc (s Screen) " + name + "(" + params + ") {}\n"
}

// What a tag of an input handler says and gog does not do is an error at the
// method (R109).
func TestInputErrors(t *testing.T) {
	const key = "{ KeyInputEntity: { key: [ rl.A ] } }"
	for _, tt := range []struct{ name, src, want string }{
		{"no closing brace", handler("InputA", "", "{ a: { default: "+key+" }"), "p: p.go:"},
		{"no closing brace", handler("InputA", "", "{ a: { default: "+key+" }"), "Screen.InputA: gog input: unterminated {"},
		{"no closing quote", "// gog:\"input: { a: { default: " + key + " } }\nfunc (s Screen) InputA() {}\n", "Screen.InputA: the gog tag has no closing quote"},
		{"text after the map", handler("InputA", "", "{ a: { default: "+key+" } } }"), "Screen.InputA: gog input: unexpected"},
		{"misspelled input", strings.Replace(handler("InputA", "", "{ a: { default: "+key+" } }"), "input:", "inptu:", 1), `Screen.InputA: unknown key "inptu"`},
		{"no map", handler("InputA", "", "a"), "expected a map of triggers"},
		{"trigger is no map", handler("InputA", "", "{ a: desktop }"), "a: expected a map of schemes"},
		{"misspelled .enabled", handler("InputA", "", "{ .enabeld: 's.On()', a: { default: "+key+" } }"), ".enabeld: expected a map of schemes"},
		{"misspelled .group", handler("InputA", "", "{ .gruop: picked, a: { default: "+key+" } }"), ".gruop: expected a map of schemes"},
		{"group is no name", handler("InputA", "", "{ .group: [ a, b ], a: { default: "+key+" } }"), "Screen.InputA: gog input: .group: expected the name of a group"},
		{"group name", handler("InputA", "", "{ .group: my-group, a: { default: "+key+" } }"), `.group: "my-group" is not an identifier`},
		{"group names clash", handler("InputA", "", "{ .group: pick, a: { default: "+key+" } }") + handler("InputB", "", "{ .group: Pick, b: { default: "+key+" } }"),
			"ScreenInputGroup_Pick clashes with"},
		{"scheme twice", handler("InputA", "", "{ a: { default: "+key+", default: {} } }"), "default: duplicate key"},
		{"no such scheme", handler("InputA", "", "{ a: { desktop: "+key+", default: dekstop } }"), "a.default: the trigger has no scheme dekstop"},
		{"schemes name each other", handler("InputA", "", "{ a: { desktop: default, default: desktop } }"), "the schemes name each other"},
		{"two item types", handler("InputA", "", "{ a: { default: { KeyInputEntity: {}, BoundKeyInputEntity: {} } } }"), "a.default has two item types, BoundKeyInputEntity and KeyInputEntity"},
		{"item without properties", handler("InputA", "", "{ a: { default: { KeyInputEntity: x } } }"), "a.default.KeyInputEntity: expected a map"},
		{"key without a value", handler("InputA", "", "{ a: { default: { KeyInputEntity: { key } } } }"), "key: no value"},
		{"handler signature", handler("InputA", "x string", "{ a: { default: "+key+" } }"),
			"Screen.InputA: gog input: a: the method is func(string), but KeyInputEntity takes func() or func(input.KeyMask)"},
		{"trigger name", handler("InputA", "", "{ 2x: { default: "+key+" } }"), "the trigger name is not an identifier"},
		{"scheme name", handler("InputA", "", "{ a: { my-pad: "+key+" } }"), `the scheme name "my-pad" is not an identifier`},
		{"scheme names clash", handler("InputA", "", "{ a: { pad: "+key+", Pad: "+key+" } }"), "ScreenInputScheme_Pad clashes with"},
		{"scheme type declared", handler("InputA", "", "{ a: { default: "+key+" } }") + "type ScreenInputScheme_Default struct{}\n",
			"ScreenInputScheme_Default clashes with a declaration of the package"},
		{"item type without the component", handler("InputA", "", "{ a: { default: { BadInputEntity: {} } } }"), "BadInputEntity has no component Inptu"},
		{"unknown item type", handler("InputA", "", "{ a: { default: { KeyInputEntty: { key: [ rl.A ] } } } }"),
			"Screen.InputA: gog input: a: no input item type KeyInputEntty in the package or its imports; to switch the item off, write _KeyInputEntty"},
		{"unknown item type has a position", handler("InputA", "", "{ a: { default: { KeyInputEntty: {} } } }"), "p: p.go:"},
		{"not an item type", handler("InputA", "", "{ a: { default: { Screen: {} } } }"), "Screen.InputA: gog input: a: Screen is not an input item type"},
		{"bound of the second branch", handler("InputA", "", "{ .enabled: 's.On()', a: { default: { BoundKeyInputEntity: { bound: rect } } } }") +
			handler("InputB", "", "{ .enabled: '!s.On()', a: { default: { BoundKeyInputEntity: { bound: 's.Other()' } } } }"),
			"Screen.InputB: gog input: a: bound: InputA has the trigger with bound rect, not s.Other()"},
		{"bound of the second branch only", handler("InputA", "", "{ a: { default: { BoundKeyInputEntity: {} } } }") +
			handler("InputB", "", "{ a: { default: { BoundKeyInputEntity: { bound: rect } } } }"),
			"Screen.InputB: gog input: a: bound: InputA has the trigger without a bound"},
		{"types of the branches", handler("InputA", "", "{ a: { default: { BoundKeyInputEntity: {} } } }") + handler("InputB", "", "{ a: { default: "+key+" } }"),
			"Screen.InputB: gog input: a: InputA has the trigger with type BoundKeyInputEntity, not KeyInputEntity"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runInput(t, screenSrc(tt.src))
			if err == nil {
				t.Fatalf("no error; want %q\n%s", tt.want, out)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q\nwant %q", err, tt.want)
			}
		})
	}
}

// What only looks like a mistake, or is switched off, is none.
func TestInputAccepted(t *testing.T) {
	const key = "{ KeyInputEntity: { key: [ rl.A ] } }"
	good := handler("InputA", "", "{ a: { default: "+key+" } }")
	for _, tt := range []struct{ name, src, want string }{
		{"prose", good + "// InputB has no gog:\"input: {\" tag, unlike gog:\"input: { a }\".\nfunc (s Screen) InputB() {}\n", ""},
		{"prose before the tag", "// InputA is like gog:\"input: ...\".\n//\n// gog:\"input: { a: { default: " + key + " } }\"\nfunc (s Screen) InputA() {}\n",
			"i_func := s.InputA"},
		{"switched off", good + strings.Replace(handler("InputB", "x string", "{ a: b }"), "input:", "no_input:", 1), ""},
		{"item switched off", handler("InputA", "x string", "{ a: { phone: { _KeyInputEntity: {} }, default: {} } }"), ""},
		{"another item switched off", handler("InputA", "", "{ a: { default: { _BoundKeyInputEntity: {}, KeyInputEntity: { key: [ rl.A ] } } } }"), "A ecs.Ref[input.KeyInputEntity]"},
		{"unused property", handler("InputA", "", "{ a: { default: { KeyInputEntity: { key: [ rl.A ], gesture: rl.B } } } }"), "input.KeySet{raylib.A}"},
		{"never", handler("InputA", "", "{ .enabled: false, a: { default: "+key+" } }"), "if false {"},
		{"always", handler("InputA", "", "{ .enabled: true, a: { default: "+key+" } }"), "_ = used\n\t{\n"},
		{"group", handler("InputA", "", "{ .group: picked, a: { default: "+key+" } }"), "if s.Input.HasGroup(ScreenInputGroup_Picked) {"},
		{"group constant", handler("InputA", "", "{ .group: picked, a: { default: "+key+", phone: "+key+" } }"), "ScreenInputGroup_Picked input.Group = \"picked\""},
		{"group and .enabled", handler("InputA", "", "{ .group: picked, .enabled: 's.On() || s.On()', a: { default: "+key+" } }"),
			"if s.Input.HasGroup(ScreenInputGroup_Picked) && (s.On() || s.On()) {"},
		{"group auto", handler("InputA", "", "{ .group: auto, a: { default: "+key+" } }"), "_ = used\n\t{\n"},
		{"call", handler("InputA", "", "{ a: { default: { KeyInputEntity: { key: [ rl.Key(1, 2), rl.B ] } } } }"), "input.KeySet{raylib.Key(1, 2), raylib.B}"},
		{"value on the next line", handler("InputA", "", "{ a: { default: { KeyInputEntity: { keyfn:\n\t\ts.Keys() } } } }") + "func (s Screen) Keys() input.KeySet { return nil }\n",
			"i.Key = s.Keys()"},
		{"names of the triggers", handler("InputA", "", "{ click: { default: "+key+" }, Click: { default: "+key+" }, build: { default: "+key+" } }"), "\tClick_ "},
		{"same bound", handler("InputA", "", "{ .enabled: 's.On()', a: { default: { BoundKeyInputEntity: { bound: rect } } } }") +
			handler("InputB", "", "{ a: { default: { BoundKeyInputEntity: { bound: rect } } } }"), "SetBound(rect)"},
		{"bound of the first branch", handler("InputA", "", "{ a: { default: { BoundKeyInputEntity: { bound: rect } } } }") +
			handler("InputB", "", "{ a: { default: { BoundKeyInputEntity: {} } } }"), "SetBound(rect)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runInput(t, screenSrc(tt.src))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, tt.want) {
				t.Errorf("no %q in\n%s", tt.want, out)
			}
		})
	}
}

// The cascade goes into the lists of children too, but not into references,
// alone or in a list: their input is switched by the entity that owns them.
func TestInputCascadeLists(t *testing.T) {
	src := screenSrc(handler("InputA", "", "{ a: { default: { KeyInputEntity: { key: [ rl.A ] } } } }")) + `
type Lists struct {
	Refs     []ecs.Ref[Screen] ` + "`ecs:\"a\"`" + `
	Pointers [2]*Screen
	Foreign  []ecs.Ref[Screen] ` + "`ecs:\"a, reference\"`" + `
	Child    ecs.Ref[Screen]
	Owner    ecs.Ref[Screen] ` + "`ecs:\"a, reference\"`" + `
	Shared   *Screen ` + "`ecs:\"reference\"`" + `
	Other    []int
}
` + ecsEntity("Panel", "\tInput *ScreenInput\n\tLists *Lists") + strings.Replace(handler("InputB", "", "{ b: { default: { KeyInputEntity: { key: [ rl.B ] } } } }"), "(s Screen)", "(s Panel)", 1)
	out, err := runInput(t, src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"for _, c := range s.Lists.Refs {\n\t\tif e, ok := ecs.Interface[interface{ SelectInputScheme(name string) }](c.Id); ok && c.IsValid() {\n\t\t\te.SelectInputScheme(name)\n",
		"for _, c := range s.Lists.Refs {\n\t\tif e, ok := ecs.Interface[interface{ DisableInputScheme() }](c.Id); ok && c.IsValid() {\n\t\t\te.DisableInputScheme()\n",
		"for _, c := range s.Lists.Pointers {\n\t\tif c != nil {\n\t\t\tc.EnableInputScheme()\n",
		"if e, ok := ecs.Interface[interface{ SelectInputScheme(name string) }](s.Lists.Child.Id); ok && s.Lists.Child.IsValid() {\n\t\te.SelectInputScheme(name)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	for _, ref := range []string{"Foreign", "Owner", "Shared"} {
		if strings.Contains(out, "s.Lists."+ref) {
			t.Errorf("the cascade goes into the reference %s:\n%s", ref, out)
		}
	}
}

// The method that the user wrote for a child may return something: the
// interface that finds it has the same results, else it would not be called.
func TestInputCascadeUserMethod(t *testing.T) {
	item := "{ default: { KeyInputEntity: { key: [ rl.A ] } } }"
	on := func(entity, src string) string { return strings.Replace(src, "(s Screen)", "(s "+entity+")", 1) }
	src := screenSrc(handler("InputA", "", "{ a: "+item+" }")) +
		ecsEntity("Kid", "\tInput *ScreenInput") + on("Kid", handler("InputB", "", "{ b: "+item+" }")) + `
func (k Kid) SelectInputScheme(name string) (bool, error) { return true, nil }
type Kids struct { One ecs.Ref[Kid] }
` + ecsEntity("Panel", "\tInput *ScreenInput\n\tKids *Kids") + on("Panel", handler("InputC", "", "{ c: "+item+" }"))
	out, err := runInput(t, src)
	if err != nil {
		t.Fatal(err)
	}
	if want := "ecs.Interface[interface {\n\t\tSelectInputScheme(name string) (bool, error)\n\t}](s.Kids.One.Id)"; !strings.Contains(out, want) {
		t.Errorf("no %q in\n%s", want, out)
	}
}
