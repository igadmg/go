package main

import (
	"bytes"
	"slices"
	"testing"

	"ecs"
	"goex/gobex"
)

func TestWorldSaveLoad(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewMainWorld()

	enemy := w.Soldier.Make()
	enemy.Health.HP = 77

	mover := w.Mover.Make()
	mover.Name.Value = "saved"
	mover.Pos.X = 3
	mover.Target.Enemy = enemy.Ref()

	var buf bytes.Buffer
	if err := w.Save(gobex.NewEncoder(&buf)); err != nil {
		t.Fatalf("Save: %v", err)
	}

	w.Destroy()
	loaded := NewMainWorld()
	if err := loaded.Load(gobex.NewDecoder(&buf)); err != nil {
		t.Fatalf("Load: %v", err)
	}

	rows := slices.Collect(loaded.MoverQuery())
	if got, want := len(rows), 1; got != want {
		t.Fatalf("query Len = %d, want %d", got, want)
	}
	for _, row := range rows {
		target, ok := row.Target.Enemy.Load()
		if !ok {
			t.Fatal("saved ref did not resolve after load")
		}
		if target.Health.HP != 77 {
			t.Fatalf("target HP = %d, want 77", target.Health.HP)
		}
	}
}

// A save is packed (D37): slots freed before Save are not in the save at
// all and the live entities are renumbered without holes, so a load leaves
// no free slots whose generation is lost.
func TestWorldSaveLoadFreedSlots(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewMainWorld()
	var movers []Mover
	for range 3 {
		movers = append(movers, w.Mover.Make())
	}
	stale := movers[1].Ref()
	w.Mover.Free(movers[1])

	var buf bytes.Buffer
	if err := w.Save(gobex.NewEncoder(&buf)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	w.Destroy()
	loaded := NewMainWorld()
	if err := loaded.Load(gobex.NewDecoder(&buf)); err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got, want := loaded.Mover.Len(), 2; got != want {
		t.Fatalf("Mover.Len after load = %d, want %d", got, want)
	}
	var ids []uint64
	for e := range loaded.Mover.Enum() {
		ids = append(ids, e.Id.GetId())
	}
	if !slices.Equal(ids, []uint64{1, 2}) {
		t.Fatalf("loaded mover ids %v, want packed [1 2]", ids)
	}
	if got := loaded.Mover.Make(); got.Id.GetId() != 3 {
		t.Fatalf("Make after load got index %d, want 3 (no free slots)", got.Id.GetId())
	}
	// Ids kept outside the saved worlds (like stale here) are not
	// rewritten by a load: after packing their numbers name other
	// entities. Refs inside the save are rewritten (and a ref to a freed
	// entity becomes InvalidId, see test/gone/testdata/mod); state outside
	// the worlds is the business of a world's OnLoad.
	_ = stale
}
