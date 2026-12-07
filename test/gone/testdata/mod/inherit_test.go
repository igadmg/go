package demo

import (
	"bytes"
	"slices"
	"testing"

	"ecs"
	"goex/gobex"
)

func newScreens(t *testing.T) (*ScreenWorld, PlainScreen, SubScreen, DeepScreen) {
	t.Cleanup(ecs.DestroyAllWorlds)
	t.Helper()
	w := NewScreenWorld()
	p := w.PlainScreen.Make()
	p.View.Title = "plain"
	p.Model.Value = 1
	s := w.SubScreen.Make()
	s.View.Title = "sub"
	s.View.Foreground = 2
	s.Model.Value = 3
	s.Model.Extra = 4
	d := w.DeepScreen.Make()
	d.View.Title = "deep"
	d.View.Depth = 5
	d.Model.Value = 6
	d.Layout.W = 7
	return w, p, s, d
}

// The fields of a base point into the overriding component of the subclass:
// a write through either one is seen through the other (D35).
func TestInheritOverride(t *testing.T) {
	_, p, s, d := newScreens(t)

	if p.Screen.Model != p.Model {
		t.Fatal("PlainScreen: Screen.Model is not the PlainScreen Model column")
	}
	if s.Screen.View != &s.View.ScreenView || s.Screen.Model != &s.Model.ScreenModel {
		t.Fatal("SubScreen: base fields do not point into the overriding components")
	}
	if s.Screen.View.Title != "sub" || s.Screen.Model.Value != 3 {
		t.Fatalf("SubScreen through the base: %+v %+v", *s.Screen.View, *s.Screen.Model)
	}
	if d.SubScreen.View != &d.View.SubScreenView || d.SubScreen.Screen.View != &d.View.SubScreenView.ScreenView {
		t.Fatal("DeepScreen: base fields do not point into DeepView")
	}
	if d.SubScreen.Screen.Model != &d.Model.ScreenModel {
		t.Fatal("DeepScreen: Screen.Model does not point into the inherited SubScreenModel")
	}
	d.SubScreen.Screen.View.Title = "changed"
	if d.View.Title != "changed" {
		t.Fatal("a write through the base is not seen in the subclass")
	}
	if d.Layout.W != 7 || d.SubScreen.Screen.Layout.W != 7 {
		t.Fatal("inherited Layout column")
	}
}

// A base ref resolves the id of any subclass; Release frees it in the
// storage of the subclass.
func TestInheritBaseRef(t *testing.T) {
	w, p, s, d := newScreens(t)

	for _, c := range []struct {
		id    ecs.Id
		title string
		value int
	}{{p.Id, "plain", 1}, {s.Id, "sub", 3}, {d.Id, "deep", 6}} {
		got, ok := ecs.MakeRef[Screen](c.id).Load()
		if !ok || got.Id != c.id || got.View.Title != c.title || got.Model.Value != c.value {
			t.Fatalf("ScreenRef{%v}.Get() = %+v, %v", c.id, got, ok)
		}
	}
	// The base value carries the storage of the subclass.
	if got, ok := s.Screen.Ref().Load(); !ok || got.View.Title != "sub" {
		t.Fatalf("s.Screen.Ref().Get() = %+v, %v", got, ok)
	}
	if got, ok := ecs.MakeRef[SubScreen](d.Id).Load(); !ok || got.View.Title != "deep" || got.Model.Extra != 0 {
		t.Fatalf("SubScreenRef of a DeepScreen = %+v, %v", got, ok)
	}

	if !(Screen{}).EcsRelease(s.Id) {
		t.Fatal("ScreenRef.Release of a SubScreen returned false")
	}
	if w.SubScreen.Len() != 0 || w.PlainScreen.Len() != 1 || w.DeepScreen.Len() != 1 {
		t.Fatalf("after Release: Len %d %d %d", w.PlainScreen.Len(), w.SubScreen.Len(), w.DeepScreen.Len())
	}
	if _, ok := ecs.MakeRef[Screen](s.Id).Load(); ok {
		t.Fatal("released id still resolves")
	}
}

func TestInheritCasts(t *testing.T) {
	_, p, s, d := newScreens(t)

	// ecs.Ref[T] has no typed casts: a ref of a base type takes the id of
	// any subclass, and a subclass ref rejects ids of other branches.
	up := ecs.MakeRef[Screen](d.Id)
	if got, ok := up.Load(); !ok || got.View.Title != "deep" {
		t.Fatalf("upcast Load() = %+v, %v", got, ok)
	}
	if !ecs.MakeRef[SubScreen](s.Id).IsValid() {
		t.Fatal("Ref[SubScreen] of a SubScreen id is invalid")
	}
	if !ecs.MakeRef[SubScreen](d.Id).IsValid() {
		t.Fatal("Ref[SubScreen] of a DeepScreen id is invalid; DeepScreen derives from SubScreen")
	}
	if ecs.MakeRef[SubScreen](p.Id).IsValid() {
		t.Fatal("Ref[SubScreen] of a PlainScreen id is valid")
	}
	if got, ok := ecs.MakeRef[DeepScreen](d.Id).Load(); !ok || got.View.Depth != 5 {
		t.Fatalf("downcast Load() = %+v, %v", got, ok)
	}
}

// A query over base components finds every subclass.
func TestInheritQuery(t *testing.T) {
	w, _, _, _ := newScreens(t)

	var titles []string
	for row := range w.ScreenQuery() {
		titles = append(titles, row.View.Title)
		row.Model.Value += 10
	}
	slices.Sort(titles)
	if !slices.Equal(titles, []string{"deep", "plain", "sub"}) {
		t.Fatalf("ScreenQuery titles = %v", titles)
	}
	for e := range w.SubScreen.Enum() {
		if e.Model.Value != 13 {
			t.Fatalf("write through the query row: Value = %d, want 13", e.Model.Value)
		}
	}
}

// The descriptor of a subclass lists the inherited fields with the types of
// the overrides and names its base; an abstract entity has none.
func TestInheritDescriptors(t *testing.T) {
	RegisterWorld()

	d, ok := EcsPackage.TypeDescByName("gone.test/demo.DeepScreen")
	if !ok {
		t.Fatal("DeepScreen descriptor missing")
	}
	if d.Base != "gone.test/demo.SubScreen" {
		t.Fatalf("DeepScreen Base = %q", d.Base)
	}
	var fields []string
	for _, f := range d.Fields {
		fields = append(fields, f.Name+" "+f.Type)
	}
	if want := []string{"Layout *ScreenLayout", "View *DeepView", "Model *SubScreenModel"}; !slices.Equal(fields, want) {
		t.Fatalf("DeepScreen fields = %v, want %v", fields, want)
	}
	if s, _ := EcsPackage.TypeDescByName("gone.test/demo.SubScreen"); s == nil || s.Base != "gone.test/demo.Screen" {
		t.Fatalf("SubScreen descriptor = %+v", s)
	}
	if _, ok := EcsPackage.TypeDescByName("gone.test/demo.Screen"); ok {
		t.Fatal("abstract Screen has a descriptor")
	}
}

func TestInheritSaveLoad(t *testing.T) {
	w, _, _, _ := newScreens(t)

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), w); err != nil {
		t.Fatalf("Save: %v", err)
	}
	w.Destroy()
	loaded := NewScreenWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), loaded); err != nil {
		t.Fatalf("Load: %v", err)
	}
	// A load reissues ids (D61): find the entities in the loaded world.
	got, ok := ecs.MakeRef[SubScreen](firstOf(loaded.SubScreen.Enum()).Id).Load()
	if !ok || got.View.Foreground != 2 || got.Model.Extra != 4 || got.Screen.View.Title != "sub" {
		t.Fatalf("loaded SubScreen = %+v, %v", got, ok)
	}
	base, ok := ecs.MakeRef[Screen](firstOf(loaded.DeepScreen.Enum()).Id).Load()
	if !ok || base.View.Title != "deep" || base.Layout.W != 7 {
		t.Fatalf("loaded DeepScreen through ScreenRef = %+v, %v", base, ok)
	}
}
