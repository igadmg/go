// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gen

import (
	"go/token"
	"reflect"
	"testing"
)

func TestNewSpecOf(t *testing.T) {
	cases := []struct {
		tag        string
		present    bool
		positional []string
		keyed      map[string]string
	}{
		{`gog:"new"`, true, nil, nil},
		{`ecs:"a" gog:"new"`, true, nil, nil},
		{`gog:""`, false, nil, nil},
		{`ecs:"a"`, false, nil, nil},
		{`gog:"prepare: Foo"`, false, nil, nil},
		{`gog:"new: drawCall"`, true, []string{"drawCall"}, nil},
		{`gog:"new: '@'"`, true, []string{"@"}, nil},
		{`gog:"new: 'world, player, cursor'"`, true, []string{"world", "player", "cursor"}, nil},
		{`gog:"new: '#LayerGoods, @.Draw'"`, true, []string{"#LayerGoods", "@.Draw"}, nil},
		{`gog:"new: 'world, colony.Get().PlayerRef()'"`, true, []string{"world", "colony.Get().PlayerRef()"}, nil},
		{`gog:"new: 'f(a, b), c'"`, true, []string{"f(a, b)", "c"}, nil},
		// As in gogen-gog's flow parser, an unquoted list is one value and
		// the rest are sibling keys.
		{`gog:"new: citizen, profession"`, true, []string{"citizen"}, nil},
		{`gog:"new: [world, player]"`, true, []string{"world", "player"}, nil},
		{`gog:"new: '@.Draw', prepare: { Layer: 'Named(LayerUI)' }"`, true, []string{"@.Draw"}, nil},
		{"gog:\"new: {\n\t\tpanel: '@.Draw',\n\t}\"", true, nil, map[string]string{"panel": "@.Draw"}},
		{`gog:"new: { a, b: '#X' }"`, true, []string{"a"}, map[string]string{"b": "#X"}},
	}
	for _, c := range cases {
		spec, err := newSpecOf(c.tag, token.NoPos)
		if err != nil {
			t.Errorf("newSpecOf(%q): %v", c.tag, err)
			continue
		}
		keyed := spec.keyed
		if len(keyed) == 0 {
			keyed = nil
		}
		if spec.present != c.present || !reflect.DeepEqual(spec.positional, c.positional) || !reflect.DeepEqual(keyed, c.keyed) {
			t.Errorf("newSpecOf(%q) = %v %q %v; want %v %q %v", c.tag, spec.present, spec.positional, keyed, c.present, c.positional, c.keyed)
		}
	}
	if _, err := newSpecOf(`gog:"new: { a: 'x'"`, token.NoPos); err == nil {
		t.Error("unterminated map was accepted")
	}
}

func TestIsExprValue(t *testing.T) {
	for v, want := range map[string]bool{
		"@":                        true,
		"@.Draw":                   true,
		"#LayerGoods":              true,
		"#0":                       true,
		"gfx.LayerAuto":            true,
		"colony.Get().PlayerRef()": true,
		"0":                        true,
		"world":                    false,
		"background_drawCall":      false,
		"good":                     false,
	} {
		if got := isExprValue(v); got != want {
			t.Errorf("isExprValue(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestPrepareOverrides(t *testing.T) {
	got, err := prepareOverrides(`gog:"new: '@.Draw', prepare: { Layer: 'Named(LayerUI)', Other: Foo }"`, token.NoPos)
	want := []prepareOverride{{"Layer", "Named(LayerUI)"}, {"Other", "Foo"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("prepareOverrides = %v, %v, want %v", got, err, want)
	}
}
