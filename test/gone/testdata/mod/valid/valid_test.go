package valid

import (
	"bytes"
	"testing"

	"ecs"
	"goex/gobex"
)

func reload[W interface {
	comparable
	ecs.SavableWorld
	Destroy()
}](t *testing.T, w W, open func() W) W {
	t.Helper()
	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), w); err != nil {
		t.Fatal(err)
	}
	w.Destroy()
	w = open()
	if err := ecs.Load(gobex.NewDecoder(&buf), w); err != nil {
		t.Fatal(err)
	}
	return w
}

func TestComponentsOnlyPackage(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	defer ecs.BetweenFrames()()
	w := NewMap()
	h := w.Heir.Make()
	h.Pos.X, h.Pos.Y, h.Flag.Debug = 1, 2, true
	w = reload(t, w, NewMap)
	n := 0
	for h := range w.Heir.Enum() {
		n++
		if h.Pos.X != 1 || h.Pos.Y != 2 || !h.Flag.Debug || h.Pos.Cache() != 0 {
			t.Errorf("loaded %+v, %+v", *h.Pos, *h.Flag)
		}
	}
	if n != 1 {
		t.Errorf("%d entities, want 1", n)
	}
}

func TestUserAccessorOfBase(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewMap()
	h, h2 := w.Heir.Make(), w.Heir2.Make()
	h.Pos.X, h.Pos.Y, h2.Own.N = 1, 2, 3
	if h.X() != 101 || h.Y() != 2 || h2.N() != 103 {
		t.Errorf("X, Y, N = %d, %d, %d, want 101, 2, 103", h.X(), h.Y(), h2.N())
	}
}

func TestClearSaveRefsOfHeir(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewRefMap()
	to := w.Heir2.Make().Ref()
	kept, loose, hand := w.Kept.Make(), w.Loose.Make(), w.Hand.Make()
	kept.Link.To, kept.Link.Too, loose.Link.To, hand.Link.To = to, to, to, to
	kept.ClearSaveRefs()
	w.Loose.ClearSaveRefs()
	w.Hand.ClearSaveRefs()
	if kept.Link.To != to || kept.Link.Too != to {
		t.Error("the saved refs of the heir are cleared")
	}
	if loose.Link.To == to || hand.Link.To == to {
		t.Error("the refs that are not saved are not cleared")
	}
}
