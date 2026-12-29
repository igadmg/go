package computed

import (
	"bytes"
	"strings"
	"testing"

	"ecs"
	"gamemath/vector2"
	"gamemath/vector3"
	"goex/gobex"
)

func newWorld(t *testing.T) *MapWorld {
	t.Cleanup(ecs.DestroyAllWorlds)
	return NewMapWorld()
}

// checkTiles checks the cells of a w by h block by every way to read a tile.
func checkTiles(t *testing.T, s *TileStorage, first ecs.Id, w, h int) {
	t.Helper()
	seen := map[ecs.Id]vector2.Int{}
	for e := range s.Enum() {
		seen[e.Id] = e.xy.XY
	}
	items := map[ecs.Id]vector2.Int{}
	for id, e := range s.EcsItems() {
		items[id] = e.(Tile).xy.XY
	}
	id := first
	for i := range w * h {
		want := vector2.Int{X: i % w, Y: i / w}
		e, ok := ecs.MakeRef[Tile](id).Load()
		if !ok || e.xy.XY != want || e.XY() != want {
			t.Fatalf("%d of %dx%d: Load = %v, %v", i, w, h, e.xy.XY, ok)
		}
		if e.Model == nil || e.Big == nil {
			t.Fatalf("%d of %dx%d: no components", i, w, h)
		}
		as, _ := s.AsTile(id)
		item, _ := s.EcsItem(id)
		if as.xy.XY != want || item.(Tile).xy.XY != want {
			t.Fatalf("%d of %dx%d: AsTile %v, EcsItem %v", i, w, h, as.xy.XY, item.(Tile).xy.XY)
		}
		if seen[id] != want || items[id] != want {
			t.Fatalf("%d of %dx%d: Enum %v, EcsItems %v, want %v", i, w, h, seen[id], items[id], want)
		}
		id = id.Next()
	}
}

func TestTiles(t *testing.T) {
	w := newWorld(t)
	w.Tile.SetFreeDelay(0)
	a, b, c := w.Tile.Make(58, 72), w.Tile.Make(3, 1), w.Tile.Make(1, 7)
	check := func() {
		t.Helper()
		checkTiles(t, &w.Tile, b.Id, 3, 1)
		checkTiles(t, &w.Tile, c.Id, 1, 7)
	}
	checkTiles(t, &w.Tile, a.Id, 58, 72)
	check()
	if a.xy.XY != (vector2.Int{}) {
		t.Errorf("the first tile is at %v", a.xy.XY)
	}

	// The window of a goes to blocks of other sizes.
	w.Tile.Free(a)
	d, e := w.Tile.Make(7, 11), w.Tile.Make(100, 10)
	if d.Id.GetId() != a.Id.GetId() {
		t.Fatalf("the freed window was not reused: %v, %v", a.Id, d.Id)
	}
	checkTiles(t, &w.Tile, d.Id, 7, 11)
	checkTiles(t, &w.Tile, e.Id, 100, 10)
	check()

	n := 0
	for range w.Tile.Enum() {
		if n++; n == 5 {
			break
		}
	}
	if n != 5 {
		t.Errorf("break after %d tiles", n)
	}
}

func TestOtherDimensions(t *testing.T) {
	w := newWorld(t)
	i := 0
	w.Voxel.Make(3, 4, 5)
	for e := range w.Voxel.Enum() {
		want := vector3.Int{X: i % 3, Y: i / 3 % 4, Z: i / 12}
		got, _ := ecs.MakeRef[Voxel](e.Id).Load()
		if e.Depth.XYZ != want || got.Depth.XYZ != want {
			t.Fatalf("voxel %d: %v, Load %v, want %v", i, e.Depth.XYZ, got.Depth.XYZ, want)
		}
		i++
	}
	if i != 60 {
		t.Errorf("%d voxels", i)
	}

	i = 0
	w.Slot.Make(40)
	for e := range w.Slot.Enum() {
		got, _ := ecs.MakeRef[Slot](e.Id).Load()
		if e.N.I != i || e.Cell.V != -i || got.N != e.N || got.Cell != e.Cell || e.Label == nil {
			t.Fatalf("slot %d: %v, Load %v", i, e, got)
		}
		i++
	}
	if i != 40 {
		t.Errorf("%d slots", i)
	}

	i = 0
	w.Hyper.Make(2, 3, 2, 3)
	for e := range w.Hyper.Enum() {
		want := [4]int{i % 2, i / 2 % 3, i / 6 % 2, i / 12}
		got, _ := ecs.MakeRef[Hyper](e.Id).Load()
		if e.Cell.C != want || got.Cell.C != want {
			t.Fatalf("hyper %d: %v, Load %v, want %v", i, e.Cell.C, got.Cell.C, want)
		}
		i++
	}
	if i != 36 {
		t.Errorf("%d hypers", i)
	}
}

// An heir computes the field of its base, and so does its view as the base.
func TestInherited(t *testing.T) {
	w := newWorld(t)
	w.Door.Make(5, 4)
	i := 0
	for e := range w.Door.Enum() {
		want := vector2.Int{X: i % 5, Y: i / 5}
		base, ok := w.Door.AsTile(e.Id)
		if e.xy.XY != want || e.Tile.xy.XY != want || !ok || base.xy.XY != want || base.Model != e.Model {
			t.Fatalf("door %d: %v, %v, AsTile %v", i, e.xy.XY, e.Tile.xy.XY, base.xy.XY)
		}
		i++
	}
	if i != 20 {
		t.Errorf("%d doors", i)
	}
}

// A field by value finds the positions that are stored and those that are
// computed, a pointer only the stored ones, and absent knows both.
func TestQueries(t *testing.T) {
	w := newWorld(t)
	w.Tile.Make(3, 2)
	w.Door.Make(2, 2)
	w.Unit.Make().Pos.XY = vector2.Int{X: 7, Y: 9}
	w.Rock.Make()

	sum, n := vector2.Int{}, 0
	for q := range EachPositionQueryIn(w.EcsWorldId()) {
		sum.X, sum.Y = sum.X+q.Position.XY.X, sum.Y+q.Position.XY.Y
		if q.XY() != q.Position.XY {
			t.Errorf("XY() = %v, want %v", q.XY(), q.Position.XY)
		}
		n++
	}
	if want := (vector2.Int{X: 6 + 2 + 7, Y: 3 + 2 + 9}); n != 11 || sum != want {
		t.Errorf("by value: %d rows, sum %v, want 11 and %v", n, sum, want)
	}
	n = 0
	for q := range EachPositionPointerQueryIn(w.EcsWorldId()) {
		q.Pos.XY.X++
		n++
	}
	if n != 1 {
		t.Errorf("by pointer: %d rows, want 1", n)
	}
	n = 0
	for range EachNoPositionQueryIn(w.EcsWorldId()) {
		n++
	}
	if n != 1 {
		t.Errorf("without a position: %d rows, want 1", n)
	}
}

// The sizes are saved, and a pack leaves them alone.
func TestSaveLoadPack(t *testing.T) {
	defer ecs.BetweenFrames()()
	w := newWorld(t)
	w.Tile.SetFreeDelay(0)
	gone := w.Tile.Make(4, 4)
	a := w.Tile.Make(6, 5)
	b := w.Tile.Make(5, 6)
	w.Voxel.Make(2, 2, 3)
	w.Slot.Make(4)
	w.Tile.Free(gone)
	id := a.Id
	for range 8 {
		id = id.Next()
	}
	eighth, _ := ecs.MakeRef[Tile](id).Load()
	eighth.Model.V = 88
	w.Marker.Make().Link.To = eighth.Ref()

	check := func(w *MapWorld, a, b ecs.Id) {
		t.Helper()
		checkTiles(t, &w.Tile, a, 6, 5)
		checkTiles(t, &w.Tile, b, 5, 6)
		for m := range w.Marker.Enum() {
			e, ok := m.Link.To.Load()
			if !ok || e.Model.V != 88 || e.xy.XY != (vector2.Int{X: 2, Y: 1}) {
				t.Errorf("the marked tile = %v at %v, %v", e.Model, e.xy.XY, ok)
			}
		}
	}
	ids := func(w *MapWorld) (out []ecs.Id) {
		for e := range w.Tile.Enum() {
			if e.xy.XY == (vector2.Int{}) {
				out = append(out, e.Id)
			}
		}
		return out
	}
	check(w, a.Id, b.Id)
	ecs.PackWorlds()
	first := ids(w)
	if len(first) != 2 {
		t.Fatalf("%d blocks after a pack", len(first))
	}
	check(w, first[0], first[1])

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), w); err != nil {
		t.Fatal(err)
	}
	w.Destroy()
	l := NewMapWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), l); err != nil {
		t.Fatal(err)
	}
	first = ids(l)
	if len(first) != 2 {
		t.Fatalf("%d blocks after Load", len(first))
	}
	check(l, first[0], first[1])
	i := 0
	for e := range l.Voxel.Enum() {
		if want := (vector3.Int{X: i % 2, Y: i / 2 % 2, Z: i / 4}); e.Depth.XYZ != want {
			t.Errorf("voxel %d: %v, want %v", i, e.Depth.XYZ, want)
		}
		i++
	}
	if i != 12 || l.Slot.Len() != 4 {
		t.Errorf("%d voxels, %d slots", i, l.Slot.Len())
	}
}

func TestGridOf(t *testing.T) {
	w := newWorld(t)
	first := w.Tile.Make(4, 3)
	g := ecs.GridOf(w.Tile.BaseStorage, first.Ref())
	if g.Size != (vector2.Int{X: 4, Y: 3}) {
		t.Fatalf("size %v", g.Size)
	}
	for y := range 3 {
		for x := range 4 {
			if xy := (vector2.Int{X: x, Y: y}); g.Cell(xy).xy.XY != xy {
				t.Errorf("the cell %v is at %v", xy, g.Cell(xy).xy.XY)
			}
		}
	}
	other := w.Tile.Make(2, 2)
	w.Tile.Free(first)
	for _, ref := range []ecs.Ref[Tile]{first.Ref(), ecs.MakeRef[Tile](other.Id.Next())} {
		func() {
			defer func() {
				if s, _ := recover().(string); !strings.Contains(s, "is not the first entity of a live block") {
					t.Errorf("panic %q", s)
				}
			}()
			ecs.GridOf(w.Tile.BaseStorage, ref)
		}()
	}
}

// A block without a shape comes from a save written before the entity had a
// computed field. Its cells are not known, and reading one says what to do.
func TestBlockWithoutShape(t *testing.T) {
	w := newWorld(t)
	id := w.Tile.Make(3, 2).Id
	w.Tile.SetBlockShape(id, 6)
	mustPanic := func(what string, f func()) {
		t.Helper()
		defer func() {
			t.Helper()
			if s, _ := recover().(string); !strings.Contains(s, "call SetBlockShape after Load") {
				t.Errorf("%s: panic %q", what, s)
			}
		}()
		f()
	}
	mustPanic("Load", func() { ecs.MakeRef[Tile](id).Load() })
	mustPanic("Enum", func() {
		for range w.Tile.Enum() {
		}
	})
	w.Tile.SetBlockShape(id, 2, 3)
	i := 0
	for e := range w.Tile.Enum() {
		if want := (vector2.Int{X: i % 2, Y: i / 2}); e.xy.XY != want {
			t.Errorf("tile %d: %v, want %v", i, e.xy.XY, want)
		}
		i++
	}
}

// A save written before Tile had a computed field is one of blocks without
// sizes. It loads, for a computed field is not in the schema, and SetBlockShape
// gives the blocks their sizes.
func TestOldSave(t *testing.T) {
	defer ecs.BetweenFrames()()
	w := newWorld(t)
	id := w.Tile.Make(6, 5).Id
	w.Tile.SetBlockShape(id, 30)
	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), w); err != nil {
		t.Fatal(err)
	}
	w.Destroy()
	l := NewMapWorld()
	if err := ecs.Load(gobex.NewDecoder(&buf), l); err != nil {
		t.Fatal(err)
	}
	for first := range l.Tile.EntityIds() {
		l.Tile.SetBlockShape(first, 6, 5)
		checkTiles(t, &l.Tile, first, 6, 5)
		return
	}
	t.Error("no tiles after Load")
}

func TestDescriptor(t *testing.T) {
	f := NewTileStorage().EcsDesc().Fields[0]
	if f.Name != "xy" || strings.HasPrefix(f.Type, "*") || !f.Flags.Has(ecs.FlagComputed) {
		t.Errorf("field %+v", f)
	}
}

func BenchmarkEnum(b *testing.B) {
	s := NewTileStorage()
	s.Make(58, 72)
	sum := 0
	for b.Loop() {
		for e := range s.Enum() {
			sum += e.xy.XY.X
		}
	}
}
