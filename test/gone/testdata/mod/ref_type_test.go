package demo

import (
	"testing"

	"ecs"
	"gone.test/demo/other"
)

// Ref[T].IsValid agrees with Load: an id of an entity that is not a T (nor
// derived from T) is invalid, however live that entity is. IsValid used to
// check only the generation in the id's storage, so a Ref[DemoEntity]
// holding a Linker's id was valid while Get returned the zero value.
func TestRefIsValidChecksType(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	demo := d.DemoEntity.Make()
	l := NewLinkWorld()
	link := l.Linker.Make()
	w := NewWidgetsWorld()
	button := w.Button.Make()

	for _, tc := range []struct {
		name string
		ok   bool
		ref  interface {
			IsValid() bool
		}
		load func() bool
	}{
		{"DemoEntity id as Ref[DemoEntity]", true, ecs.MakeRef[DemoEntity](demo.Id),
			func() bool { _, ok := ecs.MakeRef[DemoEntity](demo.Id).Load(); return ok }},
		{"Linker id as Ref[DemoEntity]", false, ecs.MakeRef[DemoEntity](link.Id),
			func() bool { _, ok := ecs.MakeRef[DemoEntity](link.Id).Load(); return ok }},
		{"DemoEntity id as Ref[Linker]", false, ecs.MakeRef[Linker](demo.Id),
			func() bool { _, ok := ecs.MakeRef[Linker](demo.Id).Load(); return ok }},
		{"Button id as Ref[other.Widget]", true, ecs.MakeRef[other.Widget](button.Id),
			func() bool { _, ok := ecs.MakeRef[other.Widget](button.Id).Load(); return ok }},
		{"Button id as Ref[Knob]", false, ecs.MakeRef[Knob](button.Id),
			func() bool { _, ok := ecs.MakeRef[Knob](button.Id).Load(); return ok }},
	} {
		if got := tc.ref.IsValid(); got != tc.ok {
			t.Errorf("%s: IsValid = %v, want %v", tc.name, got, tc.ok)
		}
		if got := tc.load(); got != tc.ok {
			t.Errorf("%s: Load ok = %v, want %v", tc.name, got, tc.ok)
		}
	}

	// Enum skips what it cannot load instead of yielding zero values.
	n := 0
	for range ecs.Enum([]ecs.Ref[DemoEntity]{ecs.MakeRef[DemoEntity](link.Id), ecs.MakeRef[DemoEntity](demo.Id)}) {
		n++
	}
	if n != 1 {
		t.Errorf("Enum yielded %d entities, want 1", n)
	}
}
