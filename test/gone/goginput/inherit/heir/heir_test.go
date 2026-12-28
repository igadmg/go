package heir

import (
	"reflect"
	"testing"

	input "gone.test/goginput"
	rl "gone.test/goginput/rl"
)

func TestInheritedInput(t *testing.T) {
	h := HeirStorageInOrCreate(input.World()).Make()
	h.SelectInputScheme("desktop")
	scheme := h.Input.Scheme().(*HeirInputScheme_Desktop)
	if !scheme.Close.IsValid() {
		t.Fatal("the trigger of the inherited method was not made")
	}
	in := scheme.Close.Get().Input
	if len(in.Key) != 2 || in.Key[0] != rl.KeyEscape || in.Key[1] != rl.KeyRight || in.Delay != 0.25 {
		t.Errorf("trigger = %+v", in)
	}
	in.OnPress(0)
	if h.Input.Closed != 1 {
		t.Errorf("the handler ran %d times", h.Input.Closed)
	}
	if scheme.Pick.IsValid() {
		t.Error("the trigger of a group that is not loaded was made")
	}
	h.Input.SetGroups(HeirInputGroup_Picked)
	if !scheme.Pick.IsValid() {
		t.Error("the trigger of the loaded group was not made")
	}
	// The method is in a file that is not in this build.
	if _, ok := reflect.TypeFor[HeirInputScheme_Desktop]().FieldByName("Never"); ok {
		t.Error("a trigger of a file that build constraints leave out")
	}
}
