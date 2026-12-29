// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gonemeta

import (
	"strings"
	"testing"
)

func TestMatch(t *testing.T) {
	field := func(name string) Field { return Field{Name: name, Key: "m." + name, Type: "*" + name} }
	optional := func(name, group string) Field {
		f := field(name)
		f.Optional, f.Group = true, group
		return f
	}
	absent := func(name string) Field {
		f := field(name)
		f.Absent = true
		return f
	}
	column := func(name string, supers ...Super) Component {
		return Component{Field: name, Key: "m." + name, Type: "*" + name, Supers: supers}
	}
	pos, vel, acc := field("Pos"), optional("Vel", ""), optional("Acc", "move")
	velMove := optional("Vel", "move")
	embedsPos := Super{Key: "m.Pos", Path: ".Pos"}
	twice := Super{Key: "m.Pos", Path: ".B.Pos", Several: true}
	deep := column("A", Super{Key: "m.base", Path: ".base"}, Super{Key: "m.Pos", Path: ".base.Pos"})
	lower := Component{Field: "pos", Key: "m.Pos", Type: "*Pos"}

	value := func(name string) Field { return Field{Name: name, Key: "m." + name, Type: name, Value: true} }
	computed := func(name string, supers ...Super) Component {
		return Component{Field: name, Key: "m." + name, Type: name, Value: true, Supers: supers}
	}

	const several = "several fields embed the component of Pos: A, B"
	for _, tt := range []struct {
		name    string
		pkg     string // "" is the package of the entity
		columns []Component
		fields  []Field
		exprs   string // "no" for no match
		problem string
	}{
		{"required", "", []Component{column("Vel")}, []Field{pos}, "no", ""},
		{"optional missing", "", []Component{column("Pos")}, []Field{pos, vel}, "e.Pos,", ""},
		{"optional there", "", []Component{column("Pos"), column("Vel")}, []Field{pos, vel}, "e.Pos,e.Vel", ""},
		{"group missing", "", []Component{column("Pos")}, []Field{pos, velMove, acc}, "no", ""},
		{"group there", "", []Component{column("Pos"), column("Acc")}, []Field{pos, velMove, acc}, "e.Pos,,e.Acc", ""},
		{"embedded", "", []Component{column("A", embedsPos)}, []Field{pos}, "&e.A.Pos", ""},
		{"exact first", "", []Component{column("A", embedsPos), column("B", embedsPos), column("Pos")}, []Field{pos}, "e.Pos", ""},
		{"several", "", []Component{column("A", embedsPos), column("B", embedsPos)}, []Field{pos}, "no", several},
		{"several, and one missing", "", []Component{column("A", embedsPos), column("B", embedsPos)}, []Field{pos, field("HP")}, "no", ""},
		{"several, optional", "", []Component{column("A", embedsPos), column("B", embedsPos)}, []Field{optional("Pos", "")}, "no", several},

		{"twice in one", "", []Component{column("A", twice)}, []Field{pos}, "no", "A embeds the component of Pos in several places"},
		{"absent, twice in one", "", []Component{column("A", twice)}, []Field{absent("Pos")}, "no", ""},

		{"absent", "", []Component{column("Pos")}, []Field{pos, absent("HP")}, "e.Pos,", ""},
		{"absent there", "", []Component{column("Pos"), column("HP")}, []Field{pos, absent("HP")}, "no", ""},
		{"absent embedded", "", []Component{column("Vel"), column("A", embedsPos)}, []Field{field("Vel"), absent("Pos")}, "no", ""},
		{"absent embedded in several", "", []Component{column("A", embedsPos), column("B", embedsPos)}, []Field{absent("Pos")}, "no", ""},
		{"absent, and several", "", []Component{column("A", embedsPos), column("B", embedsPos), column("HP")}, []Field{pos, absent("HP")}, "no", ""},
		{"absent only", "", []Component{column("Pos")}, []Field{absent("HP")}, "", ""},

		{"unexported field", "", []Component{lower}, []Field{pos}, "e.pos", ""},
		{"unexported field of another package", "x", []Component{lower}, []Field{pos}, "no", ""},
		{"absent, unexported field of another package", "x", []Component{lower}, []Field{absent("Pos")}, "no", ""},
		{"unexported embedding", "", []Component{deep}, []Field{pos}, "&e.A.base.Pos", ""},
		{"unexported embedding of another package", "x", []Component{deep}, []Field{pos}, "no", "the component of Pos is embedded in A through the unexported base"},
		{"absent, unexported embedding", "x", []Component{deep}, []Field{absent("Pos")}, "no", ""},
		// D131: only a copy can be taken of a computed field.
		{"computed", "", []Component{computed("Pos")}, []Field{value("Pos")}, "&e.Pos", ""},
		{"computed, by pointer", "", []Component{computed("Pos")}, []Field{pos}, "no", ""},
		{"computed, optional by pointer", "", []Component{computed("Pos"), column("Vel")}, []Field{field("Vel"), optional("Pos", "")}, "e.Vel,", ""},
		{"computed, absent", "", []Component{computed("Pos"), column("Vel")}, []Field{field("Vel"), absent("Pos")}, "no", ""},
		{"embedded in computed", "", []Component{computed("A", embedsPos)}, []Field{value("Pos")}, "&e.A.Pos", ""},
		{"embedded in computed, by pointer", "", []Component{computed("A", embedsPos), column("B", embedsPos)}, []Field{pos}, "&e.B.Pos", ""},
		{"unexported computed of another package", "x", []Component{{Field: "pos", Key: "m.Pos", Type: "Pos", Value: true}}, []Field{value("Pos")}, "no", ""},

		{"one can be named", "x", []Component{deep, column("B", embedsPos)}, []Field{pos}, "&e.B.Pos", ""},
	} {
		pkg := tt.pkg
		if pkg == "" {
			pkg = "m"
		}
		row, ok, problem := Match(Entity{Name: "m.E", Components: tt.columns}, Query{Fields: tt.fields}, pkg)
		text := ""
		if problem != nil {
			text = problem.Error()
		}
		got := strings.Join(row.Exprs, ",")
		if !ok {
			got = "no"
		}
		if got != tt.exprs || text != tt.problem {
			t.Errorf("%s: %q, problem %q; want %q, %q", tt.name, got, text, tt.exprs, tt.problem)
		}
	}
}

func TestRowWrite(t *testing.T) {
	q := Query{Fields: []Field{{Name: "Pos"}, {Name: "Vel", Optional: true}, {Name: "_", Absent: true}, {Name: "HP", Value: true}, {Name: "Spot", Value: true}, {Name: "XY", Value: true}}}
	var b strings.Builder
	Row{Fields: []string{"P", "", "", "H", "G", "xy"}, Exprs: []string{"e.P", "", "", "e.H", "&e.G.Spot", "&e.xy"}, Computed: []bool{5: true}}.Write(&b, "", q, "x.Q", "ecs")
	const want = `if !(e.P == nil || e.H == nil || e.G == nil) {
	if !yield(x.Q{
		Query: ecs.Query{Id: e.Id},
		Pos: e.P,
		Vel: nil,
		HP: *e.H,
		Spot: e.G.Spot,
		XY: e.xy,
	}) {
		return
	}
}
`
	if b.String() != want {
		t.Errorf("row:\n%s\nwant:\n%s", b.String(), want)
	}
}
