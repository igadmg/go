package demo

import (
	"bytes"
	"slices"
	"testing"

	"ecs"
	"goex/gobex"
	"gone.test/demo/other"
)

func newWidgets(t *testing.T) (*WidgetsWorld, Button, Knob) {
	t.Cleanup(ecs.DestroyAllWorlds)
	t.Helper()
	w := NewWidgetsWorld()
	b := w.Button.Make()
	b.Pos.X = 1
	b.Label.Text = "button"
	b.Label.Color = 2
	b.Clicks.N = 3
	k := w.Knob.Make()
	k.Pos.X = 4
	k.Label.Text = "knob"
	k.Label.Size = 5
	k.Power.Value = 6
	return w, b, k
}

// The base of another package points into the overriding component of the
// subclass, through every level of the chain (D35).
func TestInheritXpkgOverride(t *testing.T) {
	_, b, k := newWidgets(t)

	if b.Widget.Label != &b.Label.BigLabel.Label {
		t.Fatal("Button: Widget.Label does not point into FancyLabel")
	}
	if b.Widget.Label.Text != "button" || b.Widget.Pos.X != 1 {
		t.Fatalf("Button through the base: %+v %+v", *b.Widget.Label, *b.Widget.Pos)
	}
	if k.Gadget.Label != &k.Label.BigLabel || k.Gadget.Widget.Label != &k.Label.BigLabel.Label {
		t.Fatal("Knob: the bases do not point into FancyLabel")
	}
	if k.Gadget.Label.Size != 5 || k.Gadget.Widget.Label.Text != "knob" || k.Gadget.Power.Value != 6 {
		t.Fatalf("Knob through the bases: %+v %+v", *k.Gadget.Label, *k.Gadget.Power)
	}
}

// Refs of the base package resolve the subclasses: other.Widget has a
// storage interface (it has the local subclass Gadget), other.Gadget has a
// direct storage and falls back to GadgetStorageI in the registry.
func TestInheritXpkgBaseRef(t *testing.T) {
	w, b, k := newWidgets(t)

	if got, ok := ecs.MakeRef[other.Widget](b.Id).Load(); !ok || got.Label.Text != "button" || got.Pos.X != 1 {
		t.Fatalf("Ref[Widget] of a Button = %+v, %v", got, ok)
	}
	if got, ok := ecs.MakeRef[other.Widget](k.Id).Load(); !ok || got.Label.Text != "knob" {
		t.Fatalf("Ref[Widget] of a Knob = %+v, %v", got, ok)
	}
	if got, ok := ecs.MakeRef[other.Gadget](k.Id).Load(); !ok || got.Label.Size != 5 || got.Power.Value != 6 {
		t.Fatalf("Ref[Gadget] of a Knob = %+v, %v", got, ok)
	}
	// The embedded base has no store (it is unexported in its package):
	// its ref resolves through the registry.
	if got, ok := b.Widget.Ref().Load(); !ok || got.Label.Text != "button" {
		t.Fatalf("b.Widget.Ref().Get() = %+v, %v", got, ok)
	}
	if got, ok := ecs.MakeRef[other.Widget](b.Id).Load(); !ok || got.Pos.X != 1 {
		t.Fatalf("upcast Get() = %+v, %v", got, ok)
	}
	if got, ok := ecs.MakeRef[other.Gadget](k.Id).Load(); !ok || got.Power.Value != 6 {
		t.Fatalf("upcast to Gadget Get() = %+v, %v", got, ok)
	}

	if !(other.Gadget{}).EcsRelease(k.Id) {
		t.Fatal("Gadget.EcsRelease of a Knob returned false")
	}
	if !(other.Widget{}).EcsRelease(b.Id) {
		t.Fatal("Widget.EcsRelease of a Button returned false")
	}
	if w.Button.Len() != 0 || w.Knob.Len() != 0 {
		t.Fatalf("after Release: Len %d %d", w.Button.Len(), w.Knob.Len())
	}
}

func TestInheritXpkgQuery(t *testing.T) {
	w, _, _ := newWidgets(t)

	var texts []string
	for row := range w.LabelQuery() {
		texts = append(texts, row.Label.Text)
	}
	slices.Sort(texts)
	if !slices.Equal(texts, []string{"button", "knob"}) {
		t.Fatalf("LabelQuery texts = %v", texts)
	}
}

func TestInheritXpkgDescriptors(t *testing.T) {
	RegisterWorld()

	d, ok := EcsPackage.TypeDescByName("gone.test/demo.Button")
	if !ok {
		t.Fatal("Button descriptor missing")
	}
	if d.Base != "gone.test/demo/other.Widget" {
		t.Fatalf("Button Base = %q", d.Base)
	}
	var fields []string
	for _, f := range d.Fields {
		fields = append(fields, f.Name+" "+f.Type)
	}
	if want := []string{"Pos *other.Pos", "Label *FancyLabel", "Clicks *Clicks"}; !slices.Equal(fields, want) {
		t.Fatalf("Button fields = %v, want %v", fields, want)
	}
}

func TestInheritXpkgSaveLoad(t *testing.T) {
	w, _, _ := newWidgets(t)

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), w); err != nil {
		t.Fatalf("Save: %v", err)
	}
	w.Destroy()
	loaded := NewWidgetsWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), loaded); err != nil {
		t.Fatalf("Load: %v", err)
	}
	// A load reissues ids (D61): find the entities in the loaded world.
	if got, ok := ecs.MakeRef[Button](firstOf(loaded.Button.Enum()).Id).Load(); !ok || got.Clicks.N != 3 || got.Widget.Label.Text != "button" {
		t.Fatalf("loaded Button = %+v, %v", got, ok)
	}
	if got, ok := ecs.MakeRef[other.Gadget](firstOf(loaded.Knob.Enum()).Id).Load(); !ok || got.Label.Size != 5 {
		t.Fatalf("loaded Knob through Ref[Gadget] = %+v, %v", got, ok)
	}
}
