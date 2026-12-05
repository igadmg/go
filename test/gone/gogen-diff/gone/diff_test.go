package diff

import "testing"

func TestNationAccessors(t *testing.T) {
	s := NewNationEntityStorage()
	e := s.Make()
	e.SetNationId(3)
	e.SetName("rome")
	if e.NationId() != 3 || e.Name() != "rome" {
		t.Fatalf("accessors = %d, %q; want 3, rome", e.NationId(), e.Name())
	}
}
