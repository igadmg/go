package demo

import (
	"bytes"
	"testing"

	"ecs"
	"goex/gobex"
)

// A save written before PairB was added lists only PairA; the new component
// has no section and stays zero (format 6, D57).
func TestAddedSavedComponent(t *testing.T) {
	s := NewPairEntityStorage()
	e := s.Make()

	var buf bytes.Buffer
	enc := gobex.NewEncoder(&buf)
	if err := enc.Encode([]ecs.Id{e.Id}); err != nil {
		t.Fatal(err)
	}
	if err := enc.Encode([]int{}); err != nil {
		t.Fatal(err)
	}
	if err := enc.Encode([]PairADto{{X: 42}}); err != nil {
		t.Fatal(err)
	}

	commit, err := s.EcsLoadPrepareNamed(gobex.NewDecoder(&buf), nil,
		ecs.SaveStorage{Components: []string{"gone.test/demo.PairA"}})
	if err != nil {
		t.Fatalf("EcsLoadPrepareNamed: %v", err)
	}
	commit()

	e = s.entityAt(e.Id)
	if e.A.X != 42 || e.B == nil || e.B.Y != 0 {
		t.Fatalf("loaded A=%+v B=%+v", e.A, e.B)
	}
}

// A saved component removed from the entity can be consumed by a registered
// skip migration: the old DTO is decoded and discarded.
func TestRemovedSavedComponent(t *testing.T) {
	const removed = "gone.test/demo.PairGone"
	ecs.RegisterMigration(removed, func(dec ecs.Decoder, from int, into any) error {
		if into != nil {
			t.Fatalf("skip migration got into=%T", into)
		}
		var old []string
		return dec.Decode(&old)
	})

	s := NewPairEntityStorage()
	e := s.Make()
	var buf bytes.Buffer
	enc := gobex.NewEncoder(&buf)
	if err := enc.Encode([]ecs.Id{e.Id}); err != nil {
		t.Fatal(err)
	}
	if err := enc.Encode([]int{}); err != nil {
		t.Fatal(err)
	}
	if err := enc.Encode([]PairADto{{X: 5}}); err != nil {
		t.Fatal(err)
	}
	if err := enc.Encode([]string{"removed"}); err != nil {
		t.Fatal(err)
	}

	commit, err := s.EcsLoadPrepareNamed(gobex.NewDecoder(&buf), nil,
		ecs.SaveStorage{Components: []string{"gone.test/demo.PairA", removed}})
	if err != nil {
		t.Fatalf("EcsLoadPrepareNamed: %v", err)
	}
	commit()
	e = s.entityAt(e.Id)
	if e.A.X != 5 || e.B == nil || e.B.Y != 0 {
		t.Fatalf("loaded A=%+v B=%+v", e.A, e.B)
	}
}
