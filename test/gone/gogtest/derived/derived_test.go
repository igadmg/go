package derived

import (
	"testing"

	"ecs"
	"gamemath/rect2"
	gfx "gone.test/gogtest"
)

// The imported base's passes are in gfx's export data, so LabelSprite calls
// them (e.DrawEntity.InitPersistent(rs, e.Render)) instead of inlining them.
func TestImportedBase(t *testing.T) {
	w := NewDerivedWorld()
	defer w.Destroy()

	e := NewLabelSprite(&w.LabelSprite, "hi")
	if e.Text == nil || e.Text.Text != "hi" {
		t.Fatal("the derived component was not initialized")
	}
	if e.Draw == nil || e.Draw.DrawCall == nil {
		t.Fatal("the imported base was not initialized")
	}
	Rendered = 0
	e.Draw.DrawCall(rect2.Float32{})
	if Rendered != 1 {
		t.Fatal("the base's drawCall is not bound to LabelSprite.Render")
	}

	// Initialized again, as from a pool.
	e.Init(ecs.ReentrySet{}, "again")
	if e.Text.Text != "again" {
		t.Fatal("Init did not initialize the derived entity again")
	}
}

// A subclass of an imported abstract base calls the base's generated passes
// and initializes its override of the abstract field itself.
func TestImportedAbstractBase(t *testing.T) {
	w := NewDerivedWorld()
	defer w.Destroy()

	e := NewScreen(&w.Screen, 3, 7)
	if e.Layout.W != 3 || e.Model.Value != 7 {
		t.Fatalf("NewScreen: layout %d, model %d; want 3, 7", e.Layout.W, e.Model.Value)
	}
}

// A component declared in gfx and used only here was generated in gfx; an
// expression qualified by gfx makes the generated file import gfx.
func TestImportedComponentAndQualifiedExpr(t *testing.T) {
	w := NewDerivedWorld()
	defer w.Destroy()

	e := NewTitled(&w.Titled, "main")
	if e.Title.Title != "main" {
		t.Fatalf("title = %q: gfx.TitleComponent.InitPersistent was not generated or called", e.Title.Title)
	}
	if e.Subtitle.Text != gfx.DefaultTitle {
		t.Fatalf("subtitle = %q, want gfx.DefaultTitle", e.Subtitle.Text)
	}
}

// A component overridden in a subclass of an imported base is prepared and
// released once, though both the base's passes and the subclass's reach it.
func TestOverrideOfImportedBasePassesOnce(t *testing.T) {
	w := NewDerivedWorld()
	defer w.Destroy()

	e := NewSubScreen(&w.SubScreen)
	gfx.ViewPrepared, gfx.ViewDisposed, OwnPrepared, OwnDisposed = 0, 0, 0, 0
	e.Prepare()
	if gfx.ViewPrepared != 1 || OwnPrepared != 1 {
		t.Errorf("prepared: base part %d, own part %d times; want 1, 1", gfx.ViewPrepared, OwnPrepared)
	}
	e.Dispose()
	if gfx.ViewDisposed != 1 || OwnDisposed != 1 {
		t.Errorf("disposed: base part %d, own part %d times; want 1, 1", gfx.ViewDisposed, OwnDisposed)
	}
}
