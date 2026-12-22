package aliased

import (
	"bytes"
	"testing"

	"ecs"
	"goex/gobex"
)

func sum(w *Map) (x, hp int) {
	for q := range EachQ(&w.ByComp, &w.ByLocal) {
		x += q.Pos.X
		hp += q.HP.N
	}
	return x, hp
}

func TestAliasedComponents(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	defer ecs.BetweenFrames()()
	w := NewMap()
	a, b := w.ByComp.Make(), w.ByLocal.Make()
	a.Pos.X, a.HP.N = 1, 10
	b.Pos.X, b.HP.N = 2, 20
	if x, hp := sum(w); x != 3 || hp != 30 {
		t.Fatalf("the query sums %d, %d, want 3, 30", x, hp)
	}

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), w); err != nil {
		t.Fatal(err)
	}
	w.Destroy()
	w = NewMap()
	if err := ecs.Load(gobex.NewDecoder(&buf), w); err != nil {
		t.Fatal(err)
	}
	if x, hp := sum(w); x != 3 || hp != 30 {
		t.Fatalf("after Load the query sums %d, %d, want 3, 30", x, hp)
	}
}
