package only

import "testing"

func TestOnlyGone(t *testing.T) {
	// The package has no .go files before generation; NewNode is produced by
	// gone.ext/gog from the .gone declaration alone.
	s := NewNodeStorage()
	e := NewNode(s, 7)
	if e.Value == nil || e.Value.N != 7 {
		t.Fatalf("Value.N = %+v, want 7", e.Value)
	}
}
