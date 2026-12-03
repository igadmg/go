package gfx

import (
	"testing"

	"gamemath/rect2"
)

func call(source rect2.Float32) {}

func TestComponents(t *testing.T) {
	w := NewGfxWorld()
	defer w.Destroy()

	e := NewDrawEntity(&w.DrawEntity, call)
	if e.Draw == nil || e.Draw.DrawCall == nil {
		t.Fatal("DrawEntity components were not constructed")
	}

	d := NewDoubleDrawEntity(&w.DoubleDrawEntity, call)
	if d.Draw == nil || d.DrawAgain == nil || d.Draw.DrawCall == nil || d.DrawAgain.DrawCall == nil {
		t.Fatal("DoubleDrawEntity components were not constructed")
	}
	if d.Draw.DrawCall == nil || d.DrawAgain.DrawCall == nil {
		t.Fatal("draw calls were not wired")
	}

	a := NewAnimatedSprite(&w.AnimatedSprite, rect2.Float32{})
	if a.Draw == nil || a.Bound == nil {
		t.Fatal("AnimatedSprite components were not constructed")
	}
	a.Layer.Layer = &Layer{}
	preparedNamed = 0
	a.Prepare()
	if preparedNamed != LayerUI {
		t.Fatalf("prepare override was not called: %v", preparedNamed)
	}
}

func TestLayerLifecycle(t *testing.T) {
	w := NewGfxWorld()
	defer w.Destroy()

	e := NewDrawEntity(&w.DrawEntity, call)
	e.Layer.Layer = &Layer{}
	e.Prepare()
	if e.Layer.Layer != nil {
		t.Fatal("Prepare did not clear the layer")
	}

	e.Layer.Layer = &Layer{}
	e.Defer()
	if e.Layer.Layer != nil {
		t.Fatal("Defer did not reach DeferPersistent")
	}
}

func TestNestedComponent(t *testing.T) {
	w := NewGfxWorld()
	defer w.Destroy()

	e := NewNestedEntity(&w.NestedEntity, call)
	if e.Nested == nil || e.Nested.Child == nil || e.Nested.Child.DrawCall == nil {
		t.Fatal("nested component was not constructed")
	}

	e.Nested.Layer = &LayerComponent{}
	e.Nested.Layer.Layer = &Layer{}
	e.Prepare()
	if e.Nested.Layer.Layer != nil {
		t.Fatal("nested Prepare did not reach the layer")
	}
	e.Nested.Layer.Layer = &Layer{}
	e.Defer()
	if e.Nested.Layer.Layer != nil {
		t.Fatal("nested Defer did not reach the layer")
	}
}

func TestStrangeEntity(t *testing.T) {
	w := NewGfxWorld()
	defer w.Destroy()

	e := NewAnimatedSpriteStrange(&w.AnimatedSpriteStrange, call, rect2.Float32{})
	if e.Draw == nil || e.DrawCall == nil || e.Bound == nil {
		t.Fatal("AnimatedSpriteStrange components were not constructed")
	}
	if e.DrawCall.DrawCall == nil {
		t.Fatal("own DrawCall component was not initialized")
	}
}
