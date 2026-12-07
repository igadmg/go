package demo

import (
	"bytes"
	"iter"
	"strings"
	"testing"

	"ecs"
	"goex/gobex"
)

// The generated DTO is also the debug/json view of the saved data (D58).
func TestDtoDebugJSON(t *testing.T) {
	var c DemoComponent
	c.Gold = 7
	d := c.Dto()
	if !strings.Contains(d.Debug(), "Gold:7") {
		t.Fatalf("Debug() = %q", d.Debug())
	}
	b, err := d.JSON()
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if !strings.Contains(string(b), `"Gold":7`) {
		t.Fatalf("JSON = %s", b)
	}
}

// D39: a save writes the ecs:"dto" fields of the ecs:"save" components only.
// DemoComponent.Note has no dto tag; Beta.Pos has no save tag (Alpha.Pos,
// the same component type, has one).
func TestSaveDtoOnly(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	e := d.DemoEntity.Make()
	e.Data.Gold = 5
	e.Data.Note = "not saved"

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), d); err != nil {
		t.Fatalf("Save: %v", err)
	}
	note := e.Data.Note
	d.Destroy()
	ld := NewDemoWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), ld); err != nil {
		t.Fatalf("Load: %v", err)
	}
	got, ok := ecs.MakeRef[DemoEntity](firstOf(ld.DemoEntity.Enum()).Id).Load() // a load reissues ids (D61)
	if !ok || got.Data.Gold != 5 || got.Data.Note != "" {
		t.Fatalf("loaded Data = %+v, %v; want Gold 5 and no Note", got.Data, ok)
	}
	if note != "not saved" {
		t.Fatal("Save changed the live component")
	}

	m := NewMultiWorld()
	a := m.Alpha.Make()
	a.Pos.X = 1
	b := m.Beta.Make()
	b.Pos.X = 2
	buf.Reset()
	if err := ecs.Save(gobex.NewEncoder(&buf), m); err != nil {
		t.Fatalf("Save: %v", err)
	}
	m.Destroy()
	lm := NewMultiWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), lm); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if la, ok := ecs.MakeRef[Alpha](firstOf(lm.Alpha.Enum()).Id).Load(); !ok || la.Pos.X != 1 {
		t.Fatalf("loaded Alpha.Pos = %+v, %v; want X 1", la.Pos, ok)
	}
	lb, ok := ecs.MakeRef[Beta](firstOf(lm.Beta.Enum()).Id).Load()
	if !ok || lb.Pos == nil || lb.Pos.X != 0 {
		t.Fatalf("loaded Beta = %+v, %v; want a live entity with a zero Pos", lb.Pos, ok)
	}
}

// firstOf returns the first value of seq, or the zero value.
func firstOf[T any](seq iter.Seq[T]) T {
	for v := range seq {
		return v
	}
	var zero T
	return zero
}
