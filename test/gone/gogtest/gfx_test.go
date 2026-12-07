package gfx

import (
	"ecs"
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
	if a.Draw == nil || a.Bound == nil || a.Draw.DrawCall == nil {
		t.Fatal("AnimatedSprite components were not constructed")
	}
	rendered = 0
	a.Draw.DrawCall(rect2.Float32{})
	if rendered != 1 {
		t.Fatal("the base draw call is not bound to AnimatedSprite.Render")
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

func TestOwnedEntity(t *testing.T) {
	w := NewGfxWorld()
	defer w.Destroy()

	peer := NewDrawEntity(&w.DrawEntity, call)
	e := NewTrailEntity(&w.TrailEntity, call)
	e.Trail.Peer = peer.Ref()

	seg := e.Trail.Segment
	d, ok := seg.Load()
	if !ok {
		t.Fatal("the owned DrawEntity was not created")
	}
	if d.Draw == nil || d.Draw.DrawCall == nil {
		t.Fatal("the owned DrawEntity was not initialized")
	}

	e.Defer()
	if _, ok := seg.Load(); ok {
		t.Fatal("Defer did not release the owned DrawEntity")
	}
	if !e.Trail.Segment.Id.IsNull() {
		t.Fatal("Defer did not clear the owned ref")
	}
	if _, ok := peer.Ref().Load(); !ok {
		t.Fatal("Defer released a referenced entity")
	}
}

func TestTransientRestore(t *testing.T) {
	w := NewGfxWorld()
	defer w.Destroy()

	e := NewViewEntity(&w.ViewEntity, rect2.Float32{}.SetWidth(2))
	if e.View.Bound.Size.X != 2 || e.View.Draw == nil {
		t.Fatal("ViewComponent was not initialized")
	}
	shadow := e.View.Shadow
	if d, ok := shadow.Load(); !ok || d.Draw == nil || d.Draw.DrawCall == nil {
		t.Fatal("the transient owned entity was not created")
	}
	rendered = 0
	e.View.Draw(rect2.Float32{})
	if rendered != 1 {
		t.Fatal("the transient draw call is not bound to ViewEntity.Render")
	}

	r := ecs.MakeRef[ViewEntity](e.Id)
	r.Store()
	if _, ok := shadow.Load(); ok || !e.View.Shadow.Id.IsNull() {
		t.Fatal("Store did not release the transient owned entity")
	}

	if e.View.Draw != nil {
		t.Fatal("Store did not clear the transient draw call")
	}
	r.Restore()
	if e.View.Draw == nil {
		t.Fatal("Restore did not initialize the transient draw call")
	}
	if d, ok := e.View.Shadow.Load(); !ok || d.Draw == nil || d.Draw.DrawCall == nil {
		t.Fatal("Restore did not create the transient owned entity")
	}
	if e.View.Bound.Size.X != 2 {
		t.Fatal("Restore changed the persistent part")
	}

	// One reentry set runs a component's pass once.
	rs := ecs.ReentrySet{}
	e.InitTransient(rs)
	e.View.Draw = nil
	e.InitTransient(rs)
	if e.View.Draw != nil {
		t.Fatal("InitTransient ran twice for one reentry set")
	}
}

func TestInputSchemes(t *testing.T) {
	w := NewGfxWorld()
	defer w.Destroy()

	s := NewInputScreen(&w.InputScreen)
	scheme := s.CreateInputScheme("desktop")
	if _, ok := scheme.(*InputScreenInputScheme_Desktop); !ok {
		t.Fatalf("desktop scheme = %T", scheme)
	}
	if _, ok := s.CreateInputScheme("phone").(*InputScreenInputScheme_Default); !ok {
		t.Fatalf("fallback scheme = %T", s.CreateInputScheme("phone"))
	}
	if _, ok := s.CreateInputScheme("empty").(*InputScreenInputScheme_Empty); !ok {
		t.Fatalf("empty scheme = %T, want InputScreenInputScheme_Empty", s.CreateInputScheme("empty"))
	}

	s.SelectInputScheme("desktop")
	if s.Input.Scheme() == nil {
		t.Fatal("scheme was not selected")
	}
	s.EnableInputScheme()
	d := s.Input.Scheme().(*InputScreenInputScheme_Desktop)
	if d.Click.Name != "click" || d.Click.Kind != "KeyInputEntity" {
		t.Fatalf("click item = %+v", d.Click)
	}
	if d.Click.Props["keyfn"] != "s.InputClickKey()" {
		t.Fatalf("click props = %+v", d.Click.Props)
	}
	if d.Click.Fn == nil {
		t.Fatal("click callback is nil")
	}
	s.DisableInputScheme()
}

func TestBaseComponent(t *testing.T) {
	w := NewGfxWorld()
	defer w.Destroy()

	e := NewLabelEntity(&w.LabelEntity, rect2.Float32{}.SetWidth(3), "hi")
	if e.Label.Text != "hi" || e.Label.Bound.Size.X != 3 || e.Label.Draw == nil {
		t.Fatal("the base component was not initialized through LabelComponent.Init")
	}
	shadow := e.Label.Shadow
	if d, ok := shadow.Load(); !ok || d.Draw == nil || d.Draw.DrawCall == nil {
		t.Fatal("the base component's owned entity was not created")
	}

	r := ecs.MakeRef[LabelEntity](e.Id)
	r.Store()
	if _, ok := shadow.Load(); ok {
		t.Fatal("Store did not release the base component's transient entity")
	}
	e.Label.Draw = nil
	r.Restore()
	if e.Label.Draw == nil {
		t.Fatal("Restore did not initialize the base component")
	}
	if _, ok := e.Label.Shadow.Load(); !ok {
		t.Fatal("Restore did not create the base component's transient entity")
	}

	panelPrepared = 0
	e.Prepare()
	if panelPrepared != 1 {
		t.Fatalf("base Prepare ran %d times", panelPrepared)
	}
	shadow = e.Label.Shadow
	e.Defer()
	if _, ok := shadow.Load(); ok {
		t.Fatal("Defer did not release the base component's entity")
	}
}

// gogen-gog's protocol: construction and initialization are apart. A live
// entity can be initialized again (as NewFromPool does) without allocating
// its owned entities again, and made dormant (Store) without being released.
func TestConstructInitProtocol(t *testing.T) {
	w := NewGfxWorld()
	defer w.Destroy()

	e := w.ViewEntity.Make().Construct()
	shadow := e.View.Shadow
	if _, ok := shadow.Load(); !ok {
		t.Fatal("Construct did not create the transient owned entity")
	}
	if e.View.Draw != nil {
		t.Fatal("Construct initialized the entity")
	}

	e.Init(ecs.ReentrySet{}, rect2.Float32{}.SetWidth(1))
	if e.View.Bound.Size.X != 1 || e.View.Draw == nil {
		t.Fatal("Init did not initialize the entity")
	}
	e.Init(ecs.ReentrySet{}, rect2.Float32{}.SetWidth(5))
	if e.View.Bound.Size.X != 5 {
		t.Fatal("a second Init did not initialize the entity again")
	}
	if e.View.Shadow != shadow {
		t.Fatal("a second Init allocated the owned entity again")
	}

	r := ecs.MakeRef[ViewEntity](e.Id)
	r.Store()
	if _, ok := r.Load(); !ok {
		t.Fatal("Store released the entity")
	}
	r.Restore()
	if e.View.Bound.Size.X != 5 || e.View.Draw == nil {
		t.Fatal("the entity did not come back from the dormant state")
	}
}

// NewFromPoolX initializes a pooled entity again, keeping what Construct made;
// an empty pool makes a new one. NewXBlock allocates contiguous entities
// without initializing them.
func TestPoolAndBlock(t *testing.T) {
	w := NewGfxWorld()
	defer w.Destroy()

	e := NewViewEntity(&w.ViewEntity, rect2.Float32{}.SetWidth(1))
	shadow := e.View.Shadow
	pool := ecs.MakeRefPool().Store(e.Id)
	got := NewFromPoolViewEntity(&w.ViewEntity, &pool, rect2.Float32{}.SetWidth(3))
	if got.Id != e.Id || got.View.Bound.Size.X != 3 {
		t.Fatalf("NewFromPool = %v (width %v); want %v initialized again", got.Id, got.View.Bound.Size.X, e.Id)
	}
	if got.View.Shadow != shadow {
		t.Fatal("NewFromPool constructed the pooled entity again")
	}
	fresh := NewFromPoolViewEntity(&w.ViewEntity, &pool, rect2.Float32{}.SetWidth(4))
	if fresh.Id == e.Id || fresh.View.Bound.Size.X != 4 {
		t.Fatalf("NewFromPool with an empty pool = %v (width %v); want a new entity", fresh.Id, fresh.View.Bound.Size.X)
	}
	if _, ok := fresh.View.Shadow.Load(); !ok {
		t.Fatal("NewFromPool did not construct the new entity")
	}

	first := NewViewEntityBlock(&w.ViewEntity, 3)
	for i := range uint64(3) {
		id := first.Id.MakeId(first.Id.GetId() + i).Allocate()
		b, ok := ecs.MakeRef[ViewEntity](id).Load()
		if !ok {
			t.Fatalf("block entity %d is not alive", i)
		}
		if b.View.Draw != nil {
			t.Fatalf("block entity %d was initialized", i)
		}
	}
}

// A component owns the entities of a slice of refs: Prepare prepares each
// (MarkEntity's own Prepare, which calls GeneratedPrepare), Defer releases
// them all and clears the slice.
func TestRefSlice(t *testing.T) {
	w := NewGfxWorld()
	defer w.Destroy()

	a, b := NewMarkEntity(&w.MarkEntity), NewMarkEntity(&w.MarkEntity)
	e := NewMarksEntity(&w.MarksEntity)
	e.Marks.Marks = append(e.Marks.Marks, a.Ref(), b.Ref())

	markPrepared, markEntityPrepared = 0, 0
	e.Prepare()
	if markEntityPrepared != 2 || markPrepared != 2 {
		t.Fatalf("Prepare: %d entity Prepare, %d component Prepare; want 2 and 2", markEntityPrepared, markPrepared)
	}

	e.Defer()
	if e.Marks.Marks != nil {
		t.Fatal("Defer did not clear the slice")
	}
	if _, ok := a.Ref().Load(); ok {
		t.Fatal("Defer did not release the owned entities")
	}
}

// An abstract base has its passes and Init but no constructors; the
// subclass initializes the base's members through them and its override of
// the abstract field itself.
func TestAbstractBase(t *testing.T) {
	w := NewGfxWorld()
	defer w.Destroy()

	e := NewPlainScreen(&w.PlainScreen, 3, 7)
	if e.Layout.W != 3 || e.Model.Value != 7 {
		t.Fatalf("NewPlainScreen: layout %d, model %d; want 3, 7", e.Layout.W, e.Model.Value)
	}
	e.ScreenEntity.Init(ecs.ReentrySet{}, 5)
	if e.Layout.W != 5 || e.Model.Value != 7 {
		t.Fatalf("ScreenEntity.Init: layout %d, model %d; want 5, the model untouched", e.Layout.W, e.Model.Value)
	}
}

// Free through a base handle frees the derived entity in its own storage
// (R20): the storage is found by the type of the id, not of the handle.
func TestFreeThroughBase(t *testing.T) {
	w := NewGfxWorld()
	defer w.Destroy()

	d := NewDoubleDrawEntity(&w.DoubleDrawEntity, call)
	base := d.DrawEntity
	if base.Id != d.Id {
		t.Fatalf("base handle id %v, want the derived id %v", base.Id, d.Id)
	}
	var f ecs.IsFreeable = base
	f.Free()
	if _, ok := ecs.MakeRef[DoubleDrawEntity](d.Id).Load(); ok {
		t.Fatal("DoubleDrawEntity is still alive after Free through its DrawEntity handle")
	}

	// An abstract base: its handle has Free too.
	s := NewPlainScreen(&w.PlainScreen, 3, 7)
	any(s.ScreenEntity).(ecs.IsFreeable).Free()
	if _, ok := ecs.MakeRef[PlainScreen](s.Id).Load(); ok {
		t.Fatal("PlainScreen is still alive after Free through its abstract ScreenEntity handle")
	}
}
