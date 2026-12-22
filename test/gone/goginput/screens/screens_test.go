package screens

import (
	"testing"

	ecs "ecs"
	input "gone.test/goginput"
	rl "gone.test/goginput/rl"
)

func TestSchemeOfAnotherPackage(t *testing.T) {
	screen := ScreenStorageInOrCreate(input.World()).Make()
	screen.SelectInputScheme("desktop")
	scheme := screen.Input.Scheme().(*ScreenInputScheme_Desktop)
	if !scheme.Mine.IsValid() || !scheme.Build_.IsValid() {
		t.Fatal("trigger entities were not made")
	}
	in := scheme.Mine.Get().Input
	if len(in.Key) != 1 || in.Key[0] != rl.KeyRight || in.Delay != 0.5 || in.OnA == nil || in.OnB == nil || in.Handler != Handler(in) {
		t.Fatalf("the first branch: %+v", in)
	}

	first = false
	defer func() { first = true }()
	scheme.Rebuild()
	in = scheme.Mine.Get().Input
	if len(in.Key) != 1 || in.Key[0] != rl.KeyEscape || in.Delay != 0 || in.OnA != nil || in.OnB == nil || in.Handler != Handler(in) {
		t.Fatalf("the second branch: %+v", in)
	}
	if scheme.Build_.IsValid() {
		t.Fatal("the trigger build is not released")
	}
}

func TestOwnInputMethod(t *testing.T) {
	own := OwnStorageInOrCreate(input.World()).Make()
	own.SelectInputScheme("desktop")
	own.DisableInputScheme()
	own.EnableInputScheme()
	if enabled != 1 || !own.Input.Scheme().(*OwnInputScheme_Desktop).Own.IsValid() {
		t.Errorf("EnableInputScheme of the user ran %d times", enabled)
	}
}

var _ ecs.WorldT
