package plain

import "testing"

func TestPlain(t *testing.T) {
	if got := (T{A: 3}).Sum(); got != 3 {
		t.Fatalf("Sum() = %d", got)
	}
}
