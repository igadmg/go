package linedir

import "testing"

func TestLineDirectiveBeforePackage(t *testing.T) {
	if got := KindB.String(); got != "B" {
		t.Errorf("KindB = %q, want B", got)
	}
	if f := (Flags{}).SetA(3).SetB(true); f.Value != 7 || !f.GetB() {
		t.Errorf("Flags = %+v, want the word 7", f)
	}
	Discard(KindA)
}
