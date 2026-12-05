package demo

import (
	"testing"

	"ecs"
)

// ClearSaveRefs clears refs of components that are not saved; it is called
// after Load, when the refs still name the previous session's ids.
func TestClearSaveRefs(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	demo := NewDemoWorld().DemoEntity.Make()
	s := NewTempEntityStorage()
	e := s.Make()
	e.Link.To = ecs.MakeRef[DemoEntity](demo.Id)
	if e.Link.To.Id != demo.Id {
		t.Fatalf("ref = %v, want %v", e.Link.To.Id, demo.Id)
	}
	s.ClearSaveRefs()
	if e.Link.To.Id != ecs.InvalidId {
		t.Fatalf("ref after ClearSaveRefs = %v, want InvalidId", e.Link.To.Id)
	}
}
