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
		t.Fatal("b was not disposed of after its .enabled turned false")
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

	child.Dispose()
	panel.SelectInputScheme("desktop")
	panel.EnableInputScheme()
}

// The cascade goes from a panel to its child and not back over the child's
// reference to the panel: that was an endless recursion.
func TestInputCascadeSkipsReference(t *testing.T) {
	testWorld = ecs.RegisterWorld("gone.test/goginput")
	panel := PanelStorageInOrCreate(testWorld).Make()
	child := ChildStorageInOrCreate(testWorld).Make()
	child.Owner.Panel = panel.Ref()

	child.SelectInputScheme("desktop")
	if s := panel.Input.Scheme(); s != nil {
		t.Errorf("the child selected the scheme %T of the panel it refers to", s)
	}

	panel.Children.Owned = append(panel.Children.Owned, child.Ref())
	panel.SelectInputScheme("desktop")
	panel.DisableInputScheme()
	if child.Input.Scheme().(*ChildInputScheme_Desktop).D.IsValid() {
		t.Error("DisableInputScheme did not reach the child")
	}
	panel.EnableInputScheme()
	if !child.Input.Scheme().(*ChildInputScheme_Desktop).D.IsValid() {
		t.Error("EnableInputScheme did not reach the child")
	}
}

// A child that a panel knows by its base gets its own scheme, not that of the
// base: a single ref, a list and the hook (D144).
func TestInputCascadeThroughBaseRef(t *testing.T) {
	testWorld = ecs.RegisterWorld("gone.test/goginput")
	panel := PanelStorageInOrCreate(testWorld).Make()
	children := map[string]SpecialChild{}
	for _, name := range []string{"single", "list", "hook"} {
		children[name] = SpecialChildStorageInOrCreate(testWorld).Make()
	}
	panel.Children.Spare = children["single"].Child.Ref()
	panel.Children.Owned = []ecs.Ref[Child]{children["list"].Child.Ref()}
	panel.Children.list = []ecs.Ref[Child]{children["hook"].Child.Ref()}

	panel.SelectInputScheme("desktop")
	for name, c := range children {
		scheme, ok := c.Input.Scheme().(*SpecialChildInputScheme_Desktop)
		if !ok {
			t.Errorf("%s: scheme = %T, want that of SpecialChild", name, c.Input.Scheme())
			continue
		}
		if !scheme.D.IsValid() || !scheme.Special.IsValid() {
			t.Errorf("%s: triggers: of the base %v, own %v; want both", name, scheme.D.IsValid(), scheme.Special.IsValid())
		}
		panel.DisableInputScheme()
		if scheme.Special.IsValid() {
			t.Errorf("%s: DisableInputScheme did not reach the child", name)
		}
		panel.EnableInputScheme()
		if !scheme.Special.IsValid() {
			t.Errorf("%s: EnableInputScheme did not reach the child", name)
		}
	}

	// The id of an entity that is not a Child makes an invalid ref.
	other := PanelStorageInOrCreate(testWorld).Make()
	panel.Children.Spare = ecs.MakeRef[Child](other.Id)
	panel.SelectInputScheme("desktop")
	if s := other.Input.Scheme(); s != nil {
		t.Errorf("an invalid ref selected the scheme %T of an entity of another type", s)
	}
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

// A trigger with a .group is made on the entity that has loaded the group,
// not on every child that the cascade reaches; .enabled still holds.
func TestInputGroups(t *testing.T) {
	testWorld = ecs.RegisterWorld("gone.test/goginput")
	panel := PanelStorageInOrCreate(testWorld).Make()
	a, b := ChildStorageInOrCreate(testWorld).Make(), ChildStorageInOrCreate(testWorld).Make()
	panel.Children.Owned = append(panel.Children.Owned, ecs.Ref[Child]{}, a.Ref(), b.Ref())
	panel.SelectInputScheme("desktop")

	scheme := func(c Child) *ChildInputScheme_Desktop { return c.Input.Scheme().(*ChildInputScheme_Desktop) }
	check := func(when string, dropA, dropB bool) {
		t.Helper()
		if !scheme(a).D.IsValid() || !scheme(b).D.IsValid() {
			t.Errorf("%s: a trigger without a group was not made", when)
		}
		if gotA, gotB := scheme(a).Drop.IsValid(), scheme(b).Drop.IsValid(); gotA != dropA || gotB != dropB {
			t.Errorf("%s: the triggers of the group: %v and %v, want %v and %v", when, gotA, gotB, dropA, dropB)
		}
	}
	check("selected", false, false)
	a.Input.SetGroups(ChildInputGroup_Picked)
	check("loaded in a", true, false)
	canDrop = false
	a.Input.SetGroups(ChildInputGroup_Picked)
	check("not enabled", false, false)
	canDrop = true
	panel.SelectInputScheme("laptop")
	panel.SelectInputScheme("desktop")
	check("another scheme and back", true, false)
	a.Input.SetGroups()
	b.Input.SetGroups(ChildInputGroup_Picked)
	check("moved to b", false, true)
}
