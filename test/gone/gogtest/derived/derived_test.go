package derived

import (
	"testing"

	"ecs"
	"gamemath/rect2"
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
