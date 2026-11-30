package main

import (
	"bytes"
	"slices"
	"testing"

	"goex/gobex"
)

func TestWorldSaveLoad(t *testing.T) {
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

	loaded := NewMainWorld()
	if err := loaded.Load(gobex.NewDecoder(&buf)); err != nil {
		t.Fatalf("Load: %v", err)
	}

	rows := slices.Collect(loaded.MoverQuery())
	if got, want := len(rows), 1; got != want {
		t.Fatalf("query Len = %d, want %d", got, want)
	}
	for _, row := range rows {
		target, ok := row.Target.Enemy.Get()
		if !ok {
			t.Fatal("saved ref did not resolve after load")
		}
		if target.Health.HP != 77 {
			t.Fatalf("target HP = %d, want 77", target.Health.HP)
		}
	}
}

// Slots freed before Save are free again after Load: they do not count as
// entities and are reused by Make.
func TestWorldSaveLoadFreedSlots(t *testing.T) {
	w := NewMainWorld()
	var movers []Mover
	for range 3 {
		movers = append(movers, w.Mover.Make())
	}
	freed := movers[1].Id
	w.Mover.Free(movers[1])

	var buf bytes.Buffer
	if err := w.Save(gobex.NewEncoder(&buf)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded := NewMainWorld()
	if err := loaded.Load(gobex.NewDecoder(&buf)); err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got, want := loaded.Mover.Len(), 2; got != want {
		t.Fatalf("Mover.Len after load = %d, want %d", got, want)
	}
	if got := loaded.Mover.Make(); got.Id.GetId() != freed.GetId() {
		t.Fatalf("Make after load got index %d, want the freed index %d", got.Id.GetId(), freed.GetId())
	}
}
