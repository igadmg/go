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
