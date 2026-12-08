package net

import (
	"errors"
	"strings"
	"testing"

	"ecs"
)

type testCaller struct {
	id     ecs.Id
	epoch  uint64
	method int
	params any
}

func (c *testCaller) Call(id ecs.Id, epoch uint64, method int, params any) (any, error) {
	c.id, c.epoch, c.method, c.params = id, epoch, method, params
	return "ok", nil
}

func TestRemoteCall(t *testing.T) {
	c := &testCaller{}
	r := Remote{Id: ecs.Id{}, Epoch: 3, Caller: c}
	got, err := r.Call(7, "params")
	if err != nil || got != "ok" {
		t.Fatalf("Call = %v, %v", got, err)
	}
	if c.method != 7 || c.params != "params" || c.epoch != 3 {
		t.Fatalf("caller got method=%d params=%v epoch=%d", c.method, c.params, c.epoch)
	}
}

// D80: a call is dispatched only in the id epoch it was made for; one of
// an older epoch is refused with ErrStaleIds and reaches no entity.
func TestDispatchEpoch(t *testing.T) {
	id := ecs.MakeId(1, 5, 0)
	called := 0
	m := RpcTypeFuncsMap{5: {2: func(got ecs.Id, data any) (any, bool) {
		called++
		return data, got == id
	}}}
	cur := ecs.IdEpoch()
	if got, err := m.Dispatch(cur, id, 2, "x"); err != nil || got != "x" {
		t.Fatalf("Dispatch in the current epoch = %v, %v", got, err)
	}
	if _, err := m.Dispatch(cur+1, id, 2, "x"); !errors.Is(err, ErrStaleIds) {
		t.Fatalf("Dispatch of another epoch = %v, want ErrStaleIds", err)
	}
	if _, err := m.Dispatch(cur, id, 3, "x"); !errors.Is(err, ErrNoRpc) {
		t.Fatalf("Dispatch of a missing method = %v, want ErrNoRpc", err)
	}
	if called != 1 {
		t.Fatalf("rpc called %d times, want 1", called)
	}
}

func TestCodecSchema(t *testing.T) {
	var a, b Codec
	a.AddSchema("p", 1)
	a.AddSchema("q", 2)
	b.AddSchema("q", 2)
	b.AddSchema("p", 1)
	if err := a.CheckSchema(b.SchemaHash()); err != nil {
		t.Fatalf("same schemas: %v", err)
	}
	b.AddSchema("p", 3)
	err := a.CheckSchema(b.SchemaHash())
	if err == nil || !strings.Contains(err.Error(), "rpc schema mismatch") {
		t.Fatalf("different schemas: %v", err)
	}
	var nilCodec *Codec
	nilCodec.AddSchema("p", 1) // Rpc_Register(nil) must not panic
	if got := a.Schemas(); got["p"] != 1 || got["q"] != 2 {
		t.Fatalf("Schemas = %v", got)
	}
}

func TestRemoteNilCaller(t *testing.T) {
	got, err := (Remote{}).Call(1, nil)
	if got != nil || err != nil {
		t.Fatalf("nil caller = %v, %v", got, err)
	}
}
