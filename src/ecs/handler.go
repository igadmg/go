// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"reflect"
)

// Handler is a function that a component keeps to be told of the events E: a
// callback. Whoever finds that E happened does not call it, for it may touch
// anything, but queues the call (Calls), and Dispatch makes it later (D122).
//
//	type Button struct {
//		OnPress ecs.Handler[Press]
//	}
//
//	b.OnPress = ecs.On(func(e Press) { quit() })
//
//	func HandleKeys(buttons ecs.Rows[ButtonQuery], calls ecs.Calls) {
//		for b := range buttons.All() {
//			if pressed(b) {
//				calls.Add(b.Id, b.Button.OnPress, Press{})
//			}
//		}
//	}
//
//	w.Tasks(HandleKeys, ecs.Dispatch)
//
// The zero Handler does nothing.
type Handler[E any] struct{ h *handler[E] }

type handler[E any] struct {
	plain func(E)

	// Of OnTask.
	fn     reflect.Value
	name   string
	params []taskParam
	args   []reflect.Value // the event and the params
	world  WorldT
	task   Task // what the params use, in the world; id 0 before the first call
}

// On returns a handler that calls fn. A nil fn makes the zero Handler.
func On[E any](fn func(E)) Handler[E] {
	if fn == nil {
		return Handler[E]{}
	}
	return Handler[E]{&handler[E]{plain: fn}}
}

// OnTask returns a handler that calls fn with the event and with the
// parameters of a task (TaskOf), which are of the world of the queue:
//
//	b.OnPress = ecs.OnTask[Press](func(e Press, units ecs.Rows[OrdersQuery]) { ... })
//
// It panics if fn is not such a function.
func OnTask[E any](fn any) Handler[E] {
	v, name := taskFunc("OnTask", fn)
	if v.Type().NumIn() == 0 || v.Type().In(0) != reflect.TypeFor[E]() {
		panic(fmt.Sprintf("ecs: OnTask: the first parameter of %s is not the event %v", name, reflect.TypeFor[E]()))
	}
	h := &handler[E]{fn: v, name: name}
	h.params, h.args = makeParams("OnTask", v.Type(), name, 1)
	return Handler[E]{h}
}

// IsSet reports whether h has a function to call.
func (h Handler[E]) IsSet() bool { return h.h != nil }

func (h *handler[E]) call(w WorldT, e E) {
	if h.plain != nil {
		h.plain(e)
		return
	}
	if h.task.id == 0 || h.world != w {
		h.world, h.task = w, MakeTask(0, nil).Named(h.name)
		for _, p := range h.params {
			h.task = p.bind(h.task, w)
		}
	}
	for _, p := range h.params {
		p.begin()
	}
	h.args[0] = reflect.ValueOf(&e).Elem()
	h.fn.Call(h.args)
	for _, a := range h.task.after {
		a.call()
	}
	for _, end := range h.task.last {
		end()
	}
}

// Calls is the queue of the handlers to call, one for the whole world: they
// are called in the order they were added in, whatever events they are for.
// The task writes the queue.
type Calls struct{ q *callQueue }

// queuedCall is a call of a handler of any event.
type queuedCall interface {
	run(w WorldT)
	remap(fn func(Id) Id)
}

type callQueue = Events[queuedCall]

// callQueues are by the id of the world, not in the instance: a world does
// not list the handlers it has. ReleaseWorld empties the queue.
var callQueues [1 << Id_World_Bits]callQueue

type callOf[E any] struct {
	owner Id
	h     *handler[E]
	e     E
}

func (c *callOf[E]) run(w WorldT) {
	if c.owner.IsNull() || isCurrentId(c.owner) {
		c.h.call(w, c.e)
	}
}

func (c *callOf[E]) remap(fn func(Id) Id) {
	if !c.owner.IsNull() {
		if c.owner = fn(c.owner); c.owner.IsNull() {
			c.h = &handler[E]{plain: func(E) {}} // the owner is gone
		}
	}
	RemapAny(&c.e, fn)
}

// CallsOf returns the queue of the world w, for code that is not a function of
// TaskOf. It may be used from any goroutine.
func CallsOf(w WorldT) Calls { return Calls{&callQueues[w]} }

func (c *Calls) bind(t Task, w WorldT) Task {
	c.q = CallsOf(w).q
	t.addType(reflect.TypeFor[Calls](), true)
	return t
}

func (c *Calls) begin() {}

// Add queues a call of h with e. The entity owner is the one whose handler it
// is: if it is gone when the turn of the call comes, the call is dropped. A
// null owner is never gone. A zero h is not queued.
func (c Calls) Add[E any](owner Id, h Handler[E], e E) {
	if h.h != nil {
		c.q.Schedule(&callOf[E]{owner, h.h, e})
	}
}

// Len returns the number of calls that wait for Dispatch.
func (c Calls) Len() int { return c.q.Len() }

// Dispatch is a task that calls the handlers queued so far (Calls). It runs
// alone and on the main thread, as handlers may do anything. What they queue
// themselves waits for the next Dispatch: that of the next frame, if there is
// one in the list.
func Dispatch(q dispatched) {
	for c := range q.q.Do() {
		c.run(q.world)
	}
}

type dispatched struct {
	world WorldT
	q     *callQueue
}

func (d *dispatched) bind(t Task, w WorldT) Task {
	d.world, d.q = w, CallsOf(w).q
	return t.Alone().OnMainThread()
}

func (d *dispatched) begin() {}

// remapCalls rewrites the ids in the queued calls (PackWorlds).
func remapCalls(fn func(Id) Id) {
	for i := range callQueues {
		q := &callQueues[i]
		q.mu.Lock()
		for _, c := range q.queue {
			c.remap(fn)
		}
		q.mu.Unlock()
	}
}
