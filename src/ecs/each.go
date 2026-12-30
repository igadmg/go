// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"reflect"
	"runtime"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// RowFunc is a function to call for every row of a query: a task for
// World.Tasks and TaskOf. Each makes one.
type RowFunc struct {
	fn      any
	params  []reflect.Type // the parameters after the row
	newTask func(w WorldT, name string, params []splitParam) (t Task, uses Task)
}

// Each makes a task of a function of one row (D124). It calls fn for every row
// that the query Q finds, those of different entities at the same time if there
// is enough work for it:
//
//	func Move(m MoveQuery) { m.Pos.XY += m.Vel.XY }
//
//	w.Tasks(ReadInput, ecs.Each(Move), Draw)
//
// So fn may write its row and nothing else: neither a variable outside nor
// another row. Each1, Each2 and Each3 give it more parameters of a task:
//
//   - Read, and Rows of a query that only reads;
//   - Send and Commands. The events and the commands are in the order of the
//     rows, however the walk was split.
//
// What Q writes these may not read. A task that belongs to the main thread
// (MainThread) calls fn for one row after another.
func Each[Q HasAccess](fn func(Q)) RowFunc {
	return rowFunc(fn, func([]splitParam) func(Q) bool {
		return func(q Q) bool { fn(q); return true }
	})
}

// Each1 is Each for a function with one more parameter.
func Each1[Q HasAccess, A any](fn func(Q, A)) RowFunc {
	return rowFunc(fn, func(p []splitParam) func(Q) bool {
		a := *any(p[0]).(*A)
		return func(q Q) bool { fn(q, a); return true }
	}, reflect.TypeFor[A]())
}

// Each2 is Each for a function with two more parameters.
func Each2[Q HasAccess, A, B any](fn func(Q, A, B)) RowFunc {
	return rowFunc(fn, func(p []splitParam) func(Q) bool {
		a, b := *any(p[0]).(*A), *any(p[1]).(*B)
		return func(q Q) bool { fn(q, a, b); return true }
	}, reflect.TypeFor[A](), reflect.TypeFor[B]())
}

// Each3 is Each for a function with three more parameters.
func Each3[Q HasAccess, A, B, C any](fn func(Q, A, B, C)) RowFunc {
	return rowFunc(fn, func(p []splitParam) func(Q) bool {
		a, b, c := *any(p[0]).(*A), *any(p[1]).(*B), *any(p[2]).(*C)
		return func(q Q) bool { fn(q, a, b, c); return true }
	}, reflect.TypeFor[A](), reflect.TypeFor[B](), reflect.TypeFor[C]())
}

// splitParam is a parameter that every part of a walk can have for itself.
type splitParam interface {
	taskParam
	// fork makes the parameter that of a part of the walk of parent, which is
	// of the same type and has begun. order is of the part.
	fork(parent splitParam, order *disposes)
	// join gives the parent what the part has done. part is its number.
	join(parent splitParam, part int)
}

func (r *Rows[Q]) fork(parent splitParam, _ *disposes) { *r = *parent.(*Rows[Q]) }
func (r *Rows[Q]) join(splitParam, int)                {}

func (r *Read[C]) fork(parent splitParam, _ *disposes) { r.one = parent.(*Read[C]).one }
func (r *Read[C]) join(splitParam, int)                {}

func (s *Send[E]) fork(splitParam, *disposes) {
	if s.q.events == nil {
		s.q.events = new(Events[E])
	}
}

func (s *Send[E]) join(parent splitParam, _ int) {
	if from := s.q.events; len(from.queue) > 0 {
		to := parent.(*Send[E]).q.events
		to.mu.Lock()
		to.queue = append(to.queue, from.queue...)
		to.mu.Unlock()
		from.Reset()
	}
}

func (c *Commands[T]) fork(_ splitParam, order *disposes) {
	c.order = order
	if c.list == nil {
		c.list = new([]command[T])
	}
}

func (c *Commands[T]) join(parent splitParam, part int) {
	for i := range *c.list {
		if cmd := &(*c.list)[i]; cmd.owned != 0 {
			cmd.owned |= disposeOrder(part) << disposeCallBits
		}
	}
	to := parent.(*Commands[T]).list
	*to = append(*to, *c.list...)
	c.clear()
}

// rowFunc makes the RowFunc of fn. body makes the function to call with every
// row out of the parameters of the walk, or of a part of it.
func rowFunc[Q HasAccess](fn any, body func([]splitParam) func(Q) bool, params ...reflect.Type) RowFunc {
	if reflect.ValueOf(fn).IsNil() {
		panic("ecs: Each: the function is nil")
	}
	return RowFunc{fn: fn, params: params, newTask: func(w WorldT, name string, ps []splitParam) (t, rows Task) {
		walk := &rowWalk[Q]{world: w, body: body, params: ps, types: params, name: name}
		var r Rows[Q]
		rows = r.bind(MakeTask(0, nil).Named(name), w)
		t = r.bind(MakeTask(0, walk.run).Named(name), w)
		t.split = &walk.split
		return t, rows
	}}
}

// task makes the task of f in the world w.
func (f RowFunc) task(w WorldT) Task {
	name := funcName(f.fn)
	ps := make([]splitParam, len(f.params))
	for i, typ := range f.params {
		p, ok := reflect.New(typ).Interface().(splitParam)
		if !ok {
			panic(fmt.Sprintf("ecs: Each: parameter %d of %s is %v, not an ecs.Read, Rows, Send or Commands: its rows are walked at the same time", i+2, name, typ))
		}
		ps[i] = p
	}
	t, rows := f.newTask(w, name, ps)
	delete(rows.barriers.blockWall, everyPackage)
	for i, p := range ps {
		t = p.bind(t, w)

		own := reflect.New(f.params[i]).Interface().(splitParam)
		uses := own.bind(MakeTask(0, nil).Named(name), w)
		delete(uses.barriers.blockWall, everyPackage) // to see what is under it
		if why := uses.barriers.conflict(rows.barriers); why != "" && why != conflictAlone {
			panic(fmt.Sprintf("ecs: Each: parameter %d of %s, %v, uses the %s of other rows, which are written at the same time", i+2, name, f.params[i], why))
		}
		if r, ok := own.(interface{ writes() string }); ok && r.writes() != "" {
			panic(fmt.Sprintf("ecs: Each: parameter %d of %s, %v, writes a %s for several rows at the same time: only ecs:\"read\" fields may be in it", i+2, name, f.params[i], r.writes()))
		}
	}
	return t
}

// writes returns a component that the rows are written through, or "".
func (r *Rows[Q]) writes() string {
	var q Q
	for _, a := range q.EcsAccess() {
		if a.Write {
			return shortName(a.Component)
		}
	}
	return ""
}

// split is whether a walk may be split, and how long it takes.
type split struct {
	never bool // the task belongs to the main thread

	// cost is the work of a walk, on one thread, in the last walks. The clock
	// of Windows ticks every half a millisecond, so a short walk takes either
	// nothing or a tick: only the mean of many says how long it is.
	cost  float64 // ns
	walks int
}

// The mean of the last walks, about.
const splitMean = 16

// A walk is split if it takes at least splitMin on one thread. A part takes at
// least splitPart: starting a goroutine costs a few µs.
const (
	splitMin  = 100 * time.Microsecond
	splitPart = 20 * time.Microsecond
)

func (s *split) add(cost time.Duration) {
	s.walks = min(s.walks+1, splitMean)
	s.cost += (float64(cost) - s.cost) / float64(s.walks)
}

// parts returns in how many parts to walk, 1 not to split.
func (s *split) parts() int {
	threads := runtime.GOMAXPROCS(0)
	if s.never || threads == 1 || s.cost < float64(splitMin) {
		return 1
	}
	// Some rows take longer than others: with several parts a thread the
	// others take over what is left.
	return min(4*threads, int(s.cost/float64(splitPart)))
}

// rowWalk is the task of a RowFunc.
type rowWalk[Q HasAccess] struct {
	split
	world  WorldT
	name   string
	body   func([]splitParam) func(Q) bool
	params []splitParam
	types  []reflect.Type
	parts  []*rowPart // reused
}

// rowPart is a part of a walk: some positions of one source.
type rowPart struct {
	source querySource
	part   Part
	params []splitParam
	order  disposes // of its Commands
	cost   time.Duration
	failed *TaskPanic
}

func (r *rowWalk[Q]) run() {
	for _, p := range r.params {
		p.begin()
	}
	srcs := querySourcesOf[Q]()
	if n := r.split.parts(); n > 1 {
		if parts := r.cut(srcs, n); len(parts) > 1 {
			r.runParts(parts)
			return
		}
	}
	start := time.Now()
	row := r.body(r.params)
	for _, src := range srcs {
		src.seq.(func(WorldT, func(Q) bool))(r.world, row)
	}
	r.add(time.Since(start))
}

// cut cuts the rows of the sources into about n parts, in order.
func (r *rowWalk[Q]) cut(srcs []querySource, n int) []*rowPart {
	total := 0
	sizes := make([]int, len(srcs))
	for i, src := range srcs {
		if src.part != nil {
			if s, ok := StorageFor(r.world, src.entity).(interface{ EcsBase() *BaseStorage }); ok {
				sizes[i] = s.EcsBase().positions()
				total += sizes[i]
			}
		}
	}
	// So that two threads seldom write to one cache line: 64 components of any
	// size are a whole number of lines.
	size := (total/n + 64) &^ 63
	parts := r.parts[:0]
	add := func(src querySource, part Part) {
		if len(parts) < cap(parts) {
			parts = parts[:len(parts)+1]
		} else {
			parts = append(parts, nil)
		}
		p := parts[len(parts)-1]
		if p == nil {
			p = &rowPart{params: make([]splitParam, len(r.params))}
			for i, typ := range r.types {
				p.params[i] = reflect.New(typ).Interface().(splitParam)
			}
			parts[len(parts)-1] = p
		}
		p.source, p.part, p.cost, p.failed = src, part, 0, nil
	}
	for i, src := range srcs {
		if src.part == nil {
			add(src, Part{})
			continue
		}
		for from := 0; from < sizes[i]; from += size {
			add(src, Part{From: from, To: min(from+size, sizes[i])})
		}
	}
	r.parts = parts
	return parts
}

func (r *rowWalk[Q]) runParts(parts []*rowPart) {
	for _, p := range parts {
		p.order.calls.Store(0)
		for i, param := range p.params {
			param.fork(r.params[i], &p.order)
		}
	}
	var next atomic.Int64
	var failed atomic.Bool
	work := func() {
		for !failed.Load() {
			i := int(next.Add(1)) - 1
			if i >= len(parts) {
				return
			}
			if r.runPart(parts[i]); parts[i].failed != nil {
				failed.Store(true)
			}
		}
	}
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(parts)) - 1 {
		wg.Go(work)
	}
	work()
	wg.Wait()

	if failed.Load() {
		// What the parts did not get to say is not said later either.
		r.parts = nil
		panic(parts[slices.IndexFunc(parts, func(p *rowPart) bool { return p.failed != nil })].failed)
	}
	var cost time.Duration
	for n, p := range parts {
		cost += p.cost
		for i, param := range p.params {
			param.join(r.params[i], n)
		}
	}
	r.add(cost)
}

func (r *rowWalk[Q]) runPart(p *rowPart) {
	start := time.Now()
	ended := false
	defer func() {
		p.cost = time.Since(start)
		if !ended {
			v := recover()
			if v == nil {
				v = "runtime.Goexit called"
			}
			p.failed = &TaskPanic{Task: r.name, Value: v, Stack: debug.Stack()}
		}
	}()
	row := r.body(p.params)
	if p.source.part == nil {
		p.source.seq.(func(WorldT, func(Q) bool))(r.world, row)
	} else {
		p.source.part.(func(WorldT, Part, func(Q) bool))(r.world, p.part, row)
	}
	ended = true
}
