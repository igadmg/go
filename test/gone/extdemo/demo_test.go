package demo

import (
	"testing"
	"time"

	"ecs"
	"gamemath/vector2"
)

func TestGogLifecycle(t *testing.T) {
	w := NewMainWorld()
	defer w.Destroy()

	friend := NewPlayer(&w.Player, 1, "friend", ecs.Ref[Player]{})
	p := NewPlayer(&w.Player, 7, "toy", friend.Ref())

	if p.Toy.A != 7 || p.Toy.Name != "toy" {
		t.Fatalf("component not initialized: %+v", p.Toy)
	}
	got, ok := p.Toy.Friend.Load()
	if !ok || got.Toy.Name != "friend" {
		t.Fatalf("ref not wired: ok=%v got=%+v", ok, got)
	}

	p.Prepare()
	p.Defer()
}

func TestNetDispatch(t *testing.T) {
	w := NewMainWorld()
	defer w.Destroy()

	friend := NewPlayer(&w.Player, 1, "friend", ecs.Ref[Player]{})
	p := NewPlayer(&w.Player, 7, "toy", friend.Ref())

	table := Rpc_Register(nil)
	fn := table[_PlayerType.Id][Rpc_id_Player_Damage]
	if fn == nil {
		t.Fatal("rpc_Damage is not registered")
	}
	got, ok := fn(p.Id, rpc_Player_Damage_params{N: 5})
	if !ok {
		t.Fatal("rpc_Damage failed")
	}
	if got != 2 {
		t.Fatalf("rpc_Damage result = %v, want 2", got)
	}
	if p.Toy.A != 2 {
		t.Fatalf("rpc_Damage did not mutate the component: %d", p.Toy.A)
	}
}

func TestGogInheritance(t *testing.T) {
	w := NewMainWorld()
	defer w.Destroy()

	friend := NewPlayer(&w.Player, 1, "friend", ecs.Ref[Player]{})
	d := NewDerived(&w.Derived, 3, "derived", friend.Ref(), 4)
	if d.Toy.Name != "derived" || d.Toy.A != 3 {
		t.Fatalf("base component not initialized: %+v", d.Toy)
	}
	if d.Extra.N != 4 {
		t.Fatalf("derived component not initialized: %+v", d.Extra)
	}
	d.Prepare()
	d.Defer()
}

func TestImportedParam(t *testing.T) {
	w := NewMainWorld()
	defer w.Destroy()

	at := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	timer := NewTimer(&w.Timer, at)
	if !timer.Timed.At.Equal(at) {
		t.Fatalf("imported parameter not passed: %v", timer.Timed.At)
	}
}

func TestNetImportedParam(t *testing.T) {
	w := NewMainWorld()
	defer w.Destroy()

	at := time.Date(2026, 12, 3, 1, 2, 3, 0, time.UTC)
	timer := NewTimer(&w.Timer, at)
	fn := Rpc_Register(nil)[_TimerType.Id][Rpc_id_Timer_At]
	if fn == nil {
		t.Fatal("rpc_At is not registered")
	}
	got, ok := fn(timer.Id, rpc_Timer_At_params{At: at})
	if !ok || !got.(time.Time).Equal(at) {
		t.Fatalf("rpc_At = %v, %v", got, ok)
	}
}

func TestOperatorBody(t *testing.T) {
	w := NewMainWorld()
	defer w.Destroy()

	m := NewMover(&w.Mover)
	m.Moving.Pos = vector2.Float64{X: 1, Y: 2}
	m.Moving.Vel = vector2.Float64{X: 3, Y: 4}
	m.Moving.Step(2)
	if m.Moving.Pos.X != 7 || m.Moving.Pos.Y != 10 {
		t.Fatalf("step = %+v, want (7,10)", m.Moving.Pos)
	}
}
