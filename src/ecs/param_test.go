// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"reflect"
	"strings"
	"testing"
)

// The tests of tasks with entities are in src/cmd/gone/param_test.go: they
// need generated storages.

type paramPart struct{ N int }

type paramWindow struct {
	paramPart
	MainThread
}

type paramEvent struct{ N int }

func panicText(f func()) (text string) {
	defer func() {
		if v := recover(); v != nil {
			text, _ = v.(string)
		}
	}()
	f()
	return ""
}

func TestTaskOfRejects(t *testing.T) {
	for _, c := range []struct {
		fn   any
		want string
	}{
		{nil, "is not a function to run"},
		{(func())(nil), "is not a function to run"},
		{42, "int is not a function to run"},
		{func() int { return 0 }, "returns a result"},
		{func(Read[paramPart], int) {}, "parameter 2 of ecs.TestTaskOfRejects.func2 is int, not an ecs.Rows"},
		{func(*Read[paramPart]) {}, "is *ecs.Read[ecs.paramPart], not an ecs.Rows"},
		{func(...Read[paramPart]) {}, "not an ecs.Rows"},
		{func(Read[*paramPart]) {}, "takes *ecs.paramPart, which is not a component"},
		{func(Write[int]) {}, "takes int, which is not a component"},
		{func(Send[[]int]) {}, "takes []int, which is not an event"},
	} {
		if got := panicText(func() { TaskOf(0, c.fn) }); !strings.Contains(got, c.want) {
			t.Errorf("TaskOf(%T) panicked with %q, want %q", c.fn, got, c.want)
		}
	}
	w := MakeWorld()
	if got := panicText(func() { w.Tasks(func() {}) }); !strings.Contains(got, "MakeWorldIn") {
		t.Errorf("Tasks of a World without the id of its entities panicked with %q", got)
	}
}

func TestTaskOfBarriers(t *testing.T) {
	part := MakeTask(0, nil).Uses(usesQuery{{Component: "ecs.paramPart", Write: true}})
	readPart := MakeTask(0, nil).Uses(usesQuery{{Component: "ecs.paramPart"}})
	read := TaskOf(0, func(Read[paramWindow]) {})
	write := TaskOf(0, func(Write[paramWindow]) {})
	send := TaskOf(0, func(Send[paramEvent]) {})
	inbox := TaskOf(0, func(Inbox[paramEvent]) {})
	none := TaskOf(0, func() {})
	for _, c := range []struct {
		what string
		a, b Task
		want string
	}{
		{"two readers", read, read, ""},
		{"a reader and a writer", read, write, "ecs.paramWindow"},
		{"a reader and a writer of a part", read, part, "ecs.paramPart"},
		{"a writer and a reader of a part", write, readPart, "ecs.paramPart"},
		{"readers of a component and of its part", read, readPart, ""},
		{"two senders, whose events have an order", send, send, "ecs.paramEvent"},
		{"a sender and the receiver", send, inbox, "ecs.paramEvent"},
		{"a sender and a reader", send, read, ""},
		{"a function without parameters", none, read, conflictAlone},
	} {
		if got := c.a.barriers.conflict(c.b.barriers); got != c.want {
			t.Errorf("%s: conflict %q, want %q", c.what, got, c.want)
		}
	}

	// A MainThread moves the task, and does not make those of two windows
	// wait for one another.
	g := TaskQueue{read, write, send, part}.graph()
	for i, want := range []bool{true, true, false, false} {
		if g.tasks[i].main != want {
			t.Errorf("task %d: main thread %v, want %v", i, g.tasks[i].main, want)
		}
	}
	other := MakeTask(0, nil).Uses(usesQuery{{Component: "ecs.otherWindow", Write: true}, {Component: "ecs.MainThread", Write: true, Part: true}})
	if got := write.barriers.conflict(other.barriers); got != "" {
		t.Errorf("two components with a MainThread conflict over %s", got)
	}
}

func BenchmarkTaskOf(b *testing.B) {
	task := TaskOf(0, func(Read[paramPart], Write[paramWindow]) {})
	b.ReportAllocs()
	for b.Loop() {
		task.Run()
	}
}

func TestHandlerRejects(t *testing.T) {
	for _, c := range []struct {
		fn   any
		want string
	}{
		{nil, "OnTask: <nil> is not a function to run"},
		{func() {}, "is not the event ecs.paramEvent"},
		{func(int) {}, "is not the event ecs.paramEvent"},
		{func(paramEvent, int) {}, "parameter 2 of ecs.TestHandlerRejects.func3 is int, not an ecs.Rows"},
		{func(paramEvent) int { return 0 }, "returns a result"},
	} {
		if got := panicText(func() { OnTask[paramEvent](c.fn) }); !strings.Contains(got, c.want) {
			t.Errorf("OnTask(%T) panicked with %q, want %q", c.fn, got, c.want)
		}
	}
	if On[paramEvent](nil).IsSet() || !On(func(paramEvent) {}).IsSet() {
		t.Error("IsSet")
	}
}

// The handlers run when Dispatch does, in the order of Add whatever their
// events are; what they add waits for the next Dispatch.
func TestDispatchOrder(t *testing.T) {
	const world = 5
	w := MakeWorldIn(world)
	var log []string
	say := On(func(s string) { log = append(log, s) })
	num := On(func(n int) {
		log = append(log, strings.Repeat("i", n))
		CallsOf(world).Add(Id{}, say, "later")
	})
	w.Tasks(
		func(c Calls) {
			c.Add(Id{}, say, "a")
			c.Add(Id{}, num, 2)
			c.Add(Id{}, Handler[int]{}, 3)
			log = append(log, "asked")
		},
		func(c Calls) { c.Add(Id{}, say, "b") },
		Dispatch,
	)
	w.Update(0)
	if got := strings.Join(log, " "); got != "asked a ii b" {
		t.Errorf("the first frame: %s", got)
	}
	w.Update(0)
	if got := strings.Join(log, " "); got != "asked a ii b asked later a ii b" {
		t.Errorf("two frames: %s", got)
	}
	if n := CallsOf(world).Len(); n != 1 {
		t.Errorf("%d calls wait", n)
	}
	CallsOf(world).q.Reset()
}

type (
	lostPos  struct{}
	lostVel  struct{}
	lostTile struct{}
)

// D135: what a task without the query phase misses. An uncertain case is no
// match: Rows would panic in a program that works.
func TestQueryFinds(t *testing.T) {
	entity := func(flags FieldFlags, components ...string) *TypeDesc {
		d := &TypeDesc{Fields: []FieldDesc{{Name: "F", Flags: flags}}}
		for _, c := range components {
			d.Components = append(d.Components, Access{Component: "ecs." + c, Part: c == "lostTile"})
		}
		return d
	}
	moving := entity(0, "lostPos", "lostVel")
	still := entity(0, "lostPos")
	part := entity(0, "lostVel", "lostTile")
	computed := entity(FlagComputed, "lostPos")
	for _, c := range []struct {
		query any
		want  [4]bool // moving, still, part, computed
	}{
		{struct {
			Query
			P *lostPos
		}{}, [4]bool{true, true, false, false}},
		{struct {
			Query
			P lostPos
		}{}, [4]bool{true, true, false, true}},
		{struct {
			Query
			P *lostPos
			V *lostVel
		}{}, [4]bool{true, false, false, false}},
		{struct {
			Query
			P *lostPos
			V *lostVel `ecs:"optional, read"`
		}{}, [4]bool{true, true, false, false}},
		{struct {
			Query
			P lostPos
			V *lostVel `ecs:"absent"`
		}{}, [4]bool{false, true, false, true}},
		{struct {
			Query
			V *lostVel  `ecs:"optional: any"`
			T *lostTile `ecs:"optional: any, read"`
		}{}, [4]bool{true, false, true, false}},
		{struct {
			Query
			T lostTile
		}{}, [4]bool{false, false, true, false}},
	} {
		q := reflect.TypeOf(c.query)
		if got := [4]bool{queryFinds(q, moving), queryFinds(q, still), queryFinds(q, part), queryFinds(q, computed)}; got != c.want {
			t.Errorf("%v finds %v, want %v", q, got, c.want)
		}
	}
}

// D143: a pointer finds what an entity with computed fields stores.
func TestHasColumn(t *testing.T) {
	d := &TypeDesc{Fields: []FieldDesc{
		{Name: "At", Type: "game.lostPos", Flags: FlagComputed},
		{Name: "Vel", Type: "*game.lostVel"},
	}}
	d.Components = []Access{{Component: "ecs.lostPos"}, {Component: "ecs.lostTile", Part: true}, {Component: "ecs.lostVel"}}
	stored := &TypeDesc{Fields: d.Fields[1:], Components: d.Components[1:]}
	// Components of other packages have the same names.
	computedOther := &TypeDesc{
		Fields: []FieldDesc{
			{Name: "Other", Type: "far.lostPos", Flags: FlagComputed},
			{Name: "Pos", Type: "*lostPos"},
		},
		Components: []Access{{Component: "far.lostPos"}, {Component: "ecs.lostPos"}},
	}
	storedOther := &TypeDesc{
		Fields: []FieldDesc{
			{Name: "Vel", Type: "game.lostVel", Flags: FlagComputed},
			{Name: "Other", Type: "*far.lostPos"},
		},
		Components: []Access{{Component: "ecs.lostVel"}, {Component: "ecs.lostPos", Part: true}, {Component: "far.lostPos"}},
	}
	for _, c := range []struct {
		d    *TypeDesc
		c    reflect.Type
		want bool
	}{
		{d, reflect.TypeFor[lostPos](), false},
		{d, reflect.TypeFor[lostVel](), true},
		{d, reflect.TypeFor[lostTile](), false}, // embedded in either
		{stored, reflect.TypeFor[lostTile](), true},
		{computedOther, reflect.TypeFor[lostPos](), true},
		{storedOther, reflect.TypeFor[lostPos](), false}, // embedded in either
	} {
		if got := hasColumn(c.d, c.c); got != c.want {
			t.Errorf("hasColumn(%v, %v) = %v", c.d.Fields, c.c, got)
		}
	}
}
