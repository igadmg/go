package net

import (
	"strings"
	"testing"

	"ecs"
)

type testCaller struct {
	id     ecs.Id
	method int
	params any
}

func (c *testCaller) Call(id ecs.Id, method int, params any) (any, error) {
	c.id, c.method, c.params = id, method, params
	return "ok", nil
}

func TestRemoteCall(t *testing.T) {
	c := &testCaller{}
	r := Remote{Id: ecs.Id{}, Caller: c}
	got, err := r.Call(7, "params")
	if err != nil || got != "ok" {
		t.Fatalf("Call = %v, %v", got, err)
	}
	if c.method != 7 || c.params != "params" {
		t.Fatalf("caller got method=%d params=%v", c.method, c.params)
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
