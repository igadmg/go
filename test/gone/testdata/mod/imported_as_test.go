package demo

import (
	"testing"

	"gone.test/demo/other"
)

// ecs:"a" fields of a component declared in another package get accessors
// on the entity of this package (D38).
func TestImportedComponentAccessors(t *testing.T) {
	s := NewImportedDataStorage()
	e := s.Make()
	e.SetValue(7)
	if got := e.Value(); got != 7 {
		t.Fatalf("Value() = %d, want 7", got)
	}
	e.SetKind(other.Kind("rock"))
	if got := e.Kind(); got != other.Kind("rock") {
		t.Fatalf("Kind() = %q, want rock", got)
	}
	if e.Data.Kind != other.Kind("rock") {
		t.Fatalf("SetKind did not reach the component: %q", e.Data.Kind)
	}
}
