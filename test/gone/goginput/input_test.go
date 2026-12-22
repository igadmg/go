package goginput

import (
	"testing"

	ecs "ecs"
	"gone.test/goginput/rect2"
	rl "gone.test/goginput/rl"
)

func TestGeneratedInputScheme(t *testing.T) {
	testWorld = ecs.RegisterWorld("gone.test/goginput")
	screen := ScreenStorageInOrCreate(testWorld).Make()
	screen.SelectInputScheme("desktop")

	scheme, ok := screen.Input.Scheme().(*ScreenInputScheme_Desktop)
	if !ok {
		t.Fatalf("scheme = %T", screen.Input.Scheme())
	}
	if !scheme.A.IsValid() || !scheme.B.IsValid() {
		t.Fatal("trigger entities were not made")
	}

	a := scheme.A.Get().Input
	want := KeySet{rl.KeyEscape, rl.KeyRight}
	if len(a.Key) != len(want) || a.Key[0] != want[0] || a.Key[1] != want[1] {
		t.Fatalf("a.Key = %v, want %v", a.Key, want)
	}
	if a.Delay != 0.2 {
		t.Fatalf("a.Delay = %v", a.Delay)
	}
	if a.OnPress == nil {
		t.Fatal("a.OnPress is nil")
	}

	b := scheme.B.Get().Input
	if len(b.Key) != 1 || b.Key[0] != rl.KeyRight {
		t.Fatalf("b.Key = %v, want the keyfn result", b.Key)
	}
	if b.OnPress == nil {
		t.Fatal("b.OnPress is nil")
	}

	if _, ok := scheme.Keys()[rl.KeyEscape]; !ok {
		t.Fatalf("Keys = %v, want KeyEscape", scheme.Keys())
	}
	if !scheme.C.IsValid() {
		t.Fatal("the bound trigger was not made")
	}
	scheme.Layout(rect2.Float32(42))
	if got := scheme.C.Get().Bound.Bound(); got != rect2.Float32(42) {
		t.Fatalf("bound = %v, want 42", got)
	}
}

// The second method's .enabled applies to its item only; A has no condition.
func TestGeneratedEnabledIsPerItem(t *testing.T) {
	testWorld = ecs.RegisterWorld("gone.test/goginput")
	screen := ScreenStorageInOrCreate(testWorld).Make()
	screen.SelectInputScheme("desktop")
	scheme := screen.Input.Scheme().(*ScreenInputScheme_Desktop)

	if !scheme.A.IsValid() {
		t.Fatal("a was dropped by b's .enabled")
	}

	inputEnabled = false
	scheme.Rebuild()
	if !scheme.A.IsValid() {
		t.Fatal("a must stay: it has no .enabled")
	}
	if scheme.B.IsValid() {
		t.Fatal("b was not deferred after its .enabled turned false")
	}
}

// AdditionalInputEntites: a scheme selected, enabled or disabled on the
// parent reaches the children the hook yields; invalid refs are skipped.
func TestAdditionalInputEntites(t *testing.T) {
	testWorld = ecs.RegisterWorld("gone.test/goginput")
	child := ChildStorageInOrCreate(testWorld).Make()
	panel := PanelStorageInOrCreate(testWorld).Make()
	panel.Children.list = append(panel.Children.list, ecs.Ref[Child]{}, ecs.MakeRef[Child](child.Id))

	panel.SelectInputScheme("desktop")
	scheme, ok := child.Input.Scheme().(*ChildInputScheme_Desktop)
	if !ok {
		t.Fatalf("child scheme = %T, want the parent's scheme name", child.Input.Scheme())
	}
	if !scheme.D.IsValid() {
		t.Fatal("the child's trigger was not made")
	}
	panel.DisableInputScheme()
	if scheme.D.IsValid() {
		t.Fatal("DisableInputScheme did not reach the child")
	}
	panel.EnableInputScheme()
	if !scheme.D.IsValid() {
		t.Fatal("EnableInputScheme did not reach the child")
	}
}

type countSwitch struct{ enabled, disabled int }

func (s *countSwitch) EnableInputScheme()  { s.enabled++ }
func (s *countSwitch) DisableInputScheme() { s.disabled++ }

// The cascade to a child ref skips a child that is not there: the panel's
// Spare is null, then live, then released (R105: it was a nil dereference).
func TestInputCascadeSkipsMissingChild(t *testing.T) {
	panel := PanelStorageInOrCreate(testWorld).Make()
	panel.SelectInputScheme("desktop")
	panel.EnableInputScheme()
	panel.DisableInputScheme()

	child := ChildStorageInOrCreate(testWorld).Make()
	panel.Children.Spare = child.Ref()
	panel.SelectInputScheme("desktop")
	if child.Input.Scheme() == nil {
		t.Error("the cascade did not select the scheme of a live child")
	}

	child.Free()
	panel.SelectInputScheme("desktop")
	panel.EnableInputScheme()
}

// A hook value with only some of the input methods gets only those.
func TestAdditionalInputEntitesController(t *testing.T) {
	testWorld = ecs.RegisterWorld("gone.test/goginput")
	sw := &countSwitch{}
	hubSwitches = []Switch{sw}
	defer func() { hubSwitches = nil }()
	hub := HubStorageInOrCreate(testWorld).Make()

	hub.SelectInputScheme("desktop")
	hub.EnableInputScheme()
	hub.DisableInputScheme()
	if sw.enabled != 1 || sw.disabled != 1 {
		t.Fatalf("enabled = %d, disabled = %d, want 1 and 1", sw.enabled, sw.disabled)
	}
}
