package events

import (
	"bytes"
	"slices"
	"testing"

	"ecs"
	"goex/gobex"

	"gone.test/demo/signal"
)

func TestWorldEvents(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewEventWorld()

	var _ *ecs.Events[Ping] = &w.Ping
	var _ *ecs.Events[signal.Tick] = &w.Tick

	w.Ping.Schedule(Ping{From: "a"})
	w.Ping.Schedule(Ping{From: "b"})
	w.Tick.Schedule(signal.Tick{N: 1})

	var got []string
	for e := range w.Ping.Do() {
		got = append(got, e.From)
	}
	if !slices.Equal(got, []string{"a", "b"}) || w.Ping.Len() != 0 {
		t.Fatalf("Ping.Do = %v, %d left; want [a b] and none", got, w.Ping.Len())
	}
	if w.Tick.Len() != 1 {
		t.Fatal("handling Ping took the Tick queue")
	}

	w.Destroy()
	if w.Tick.Len() != 0 {
		t.Fatal("Destroy left Tick events queued")
	}
}

// A world with event queues saves and loads its entities; the queues are
// not part of the save.
func TestWorldEventsSave(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewEventWorld()
	c := w.Counter.Make()
	c.Count.N = 5
	w.Ping.Schedule(Ping{From: "kept out"})

	for _, s := range w.EcsStorages() {
		if s.Name != w.Counter.TypeName() {
			t.Fatalf("the save lists storage %s; want only the entity's", s.Name)
		}
	}

	var buf bytes.Buffer
	if err := w.Save(gobex.NewEncoder(&buf)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	w.Destroy()

	w = NewEventWorld()
	if err := w.Load(gobex.NewDecoder(&buf)); err != nil {
		t.Fatalf("Load: %v", err)
	}
	n := 0
	for c := range w.Counter.Enum() {
		if c.Count.N != 5 {
			t.Fatalf("loaded count %d, want 5", c.Count.N)
		}
		n++
	}
	if n != 1 || w.Ping.Len() != 0 {
		t.Fatalf("loaded %d entities and %d events; want 1 and none", n, w.Ping.Len())
	}
}
