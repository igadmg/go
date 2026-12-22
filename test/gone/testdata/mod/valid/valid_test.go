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

func TestAbsent(t *testing.T) {
	w := NewField()
	defer w.Destroy()
	w.Stone.Make().Spot.X = 1
	w.Soldier.Make().Spot.X = 2
	w.Tank.Make().Spot.X = 4
	w.Stone.Make().Spot.X = 8

	sum := 0
	for q := range EachLifelessIn(w.EcsWorldId()) {
		sum += q.Spot.X
	}
	if sum != 9 {
		t.Errorf("Lifeless found %b, want the stones", sum)
	}
	n := 0
	for q := range EachBareIn(w.EcsWorldId()) {
		n++
		if q.Health != nil || q.Armor != nil {
			t.Error("a row has a component the entity does not")
		}
	}
	if n != 2 {
		t.Errorf("Bare found %d entities, want 2", n)
	}
}

// D107: a second value of a component is another component that embeds it.
func TestTwoPlaces(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	defer ecs.BetweenFrames()()
	w := NewRoad()
	e := w.Walker.Make()
	e.Place.X, e.Goal.X = 1, 100
	w = reload(t, w, NewRoad)
	n := 0
	for q := range EachPlacesIn(w.EcsWorldId()) {
		n++
		if q.Place.X != 1 {
			t.Errorf("Place = %d, want 1", q.Place.X)
		}
	}
	for q := range EachGoalsIn(w.EcsWorldId()) {
		n++
		if q.Goal.X != 100 {
			t.Errorf("Goal = %d, want 100", q.Goal.X)
		}
	}
	if n != 2 {
		t.Errorf("%d rows, want one of each query", n)
	}
}

// D108: components with DTOs written by hand, of this package and of another
// one, load again, and the refs in them name the loaded entities.
func TestHandDto(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	defer ecs.BetweenFrames()()
	w := NewFort()
	w.Turret.Free(w.Turret.Make()) // the numbers of the save are others
	a, b := w.Turret.Make(), w.Turret.Make()
	a.Angle.Set(125)
	a.Line.to = b.Ref()
	a.Aim.Angle.Set(75)
	a.Aim.Line.to = a.Ref()
	a.Aim.Power = 3
	b.Angle.Set(900)
	b.Line.to = a.Ref()
	w = reload(t, w, NewFort)
	n := 0
	for e := range w.Turret.Enum() {
		n++
		other, ok := e.Line.to.Load()
		if !ok || other.Id == e.Id || other.Angle.Tenths()+e.Angle.Tenths() != 1025 {
			t.Errorf("%d: the ref names %v, %v", e.Angle.Tenths(), other.Id, ok)
		}
		if e.Angle.Tenths() != 125 {
			continue
		}
		self, ok := e.Aim.Line.to.Load()
		if !ok || self.Id != e.Id || e.Aim.Angle.Tenths() != 75 || e.Aim.Power != 3 {
			t.Errorf("Aim = %+v", *e.Aim)
		}
	}
	if n != 2 {
		t.Errorf("%d entities, want 2", n)
	}
}
