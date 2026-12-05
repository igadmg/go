package net

import (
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

func TestRemoteNilCaller(t *testing.T) {
	got, err := (Remote{}).Call(1, nil)
	if got != nil || err != nil {
		t.Fatalf("nil caller = %v, %v", got, err)
	}
}
