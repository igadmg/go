package embedded

import (
	"bytes"
	"testing"

	"ecs"
	"gamemath/vector2"
	"goex/gobex"
)

func TestSaveEmbedded(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	defer ecs.BetweenFrames()()
	w := NewField()
	w.Monster.Free(w.Monster.Make()) // the ids move in the save
	boss, e := w.Monster.Make(), w.Monster.Make()
	boss.Unit.Name = "boss"
	u := e.Unit
	u.HP, u.Level, u.MP, u.Name = 5, 6, 7, "minion"
	u.Boss = boss.Ref()
	u.Of = vector2.Make(1.5, 2.5)

	var buf bytes.Buffer
	if err := ecs.Save(gobex.NewEncoder(&buf), w); err != nil {
		t.Fatal(err)
	}
	w.Destroy()
	w = NewField()
	if err := ecs.Load(gobex.NewDecoder(&buf), w); err != nil {
		t.Fatal(err)
	}
	for e := range w.Monster.Enum() {
		u := e.Unit
		if u.Name != "minion" {
			continue
		}
		if u.HP != 5 || u.Level != 6 || u.MP != 7 || u.Of != vector2.Make(1.5, 2.5) {
			t.Errorf("loaded HP %d, Level %d, MP %d, Of %v", u.HP, u.Level, u.MP, u.Of)
		}
		if b, ok := u.Boss.Load(); !ok || b.Unit.Name != "boss" {
			t.Errorf("the ref in the embedded component = %v, %v", u.Boss.Id, ok)
		}
		return
	}
	t.Fatal("the saved entity is not loaded")
}
