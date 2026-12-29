package demo

import (
	"testing"
	"time"

	"ecs"
	"gamemath/vector2"
	gonenet "gone.ext/net"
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
	p.Dispose()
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

// loopback is a transport whose other peer is this process: a call goes
// through the generated proxy, the RemoteCaller and Dispatch to the entity.
type loopback struct{ table gonenet.RpcTypeFuncsMap }

func (l loopback) Call(id ecs.Id, epoch uint64, method int, params any) (any, error) {
	return l.table.Dispatch(epoch, id, method, params)
}

func TestNetRoundTrip(t *testing.T) {
	w := NewMainWorld()
	defer w.Destroy()

	p := NewPlayer(&w.Player, 7, "toy", ecs.Ref[Player]{})
	var codec gonenet.Codec
	r := Remote_Player{gonenet.Remote{Id: p.Id, Epoch: ecs.IdEpoch(), Caller: loopback{Rpc_Register(&codec)}}}

	if got, err := r.Damage(5); err != nil || got != 2 {
		t.Fatalf("Damage = %v, %v, want 2", got, err)
	}
	// rpc_remote_ is dispatched on the receiving peer.
	if got, err := r.Heal(3); err != nil || got != 5 {
		t.Fatalf("Heal = %v, %v, want 5", got, err)
	}
	if len(codec.Types()) == 0 {
		t.Fatal("Rpc_Register recorded no types")
	}

	stale := r
	stale.Epoch++
	if _, err := stale.Heal(1); err != gonenet.ErrStaleIds {
		t.Fatalf("stale epoch: err = %v, want ErrStaleIds", err)
	}
	if _, err := (Remote_Player{}).Heal(1); err != gonenet.ErrNoCaller {
		t.Fatalf("no caller: err = %v, want ErrNoCaller", err)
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
	d.Dispose()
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
