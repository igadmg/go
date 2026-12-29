// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
)

// taskGraph is a task list with what each task waits for (D117). A task waits
// for the tasks above it in the list that it conflicts with, so any order the
// graph allows gives what running the list one by one gives.
type taskGraph struct {
	tasks []Task
	prev  [][]int // the tasks a task waits for, without those implied by others
	next  [][]int // the tasks that wait for a task
}

func (list TaskQueue) graph() *taskGraph {
	// Every task with what follows it: its Commands.
	var t []Task
	var of []int // the index of the task that a task follows, or -1
	for _, task := range list {
		at := len(t)
		t, of = append(t, task), append(of, -1)
		for _, a := range task.after {
			t, of = append(t, a.Named(task.Name()+": "+a.name)), append(of, at)
		}
	}
	g := &taskGraph{
		tasks: t,
		prev:  make([][]int, len(t)),
		next:  make([][]int, len(t)),
	}
	for i := range t {
		t[i].setMain()
	}
	// before[j][i] says that the task j runs after i, directly or not.
	before := make([][]bool, len(t))
	for j := range t {
		before[j] = make([]bool, j)
		// The nearest tasks first: what they wait for needs no edge.
		for i := j - 1; i >= 0; i-- {
			if before[j][i] || of[j] != i && !t[i].barriers.conflictsWith(t[j].barriers) {
				continue
			}
			g.prev[j] = append(g.prev[j], i)
			g.next[i] = append(g.next[i], j)
			before[j][i] = true
			for k, b := range before[i] {
				before[j][k] = before[j][k] || b
			}
		}
		slices.Reverse(g.prev[j])
	}
	return g
}

// explain says of every task what it waits for and why.
func (g *taskGraph) explain() string {
	names := make([]string, len(g.tasks))
	width := 0
	for i, t := range g.tasks {
		names[i] = t.Name()
		width = max(width, len(names[i]))
	}
	var b strings.Builder
	for j, t := range g.tasks {
		fmt.Fprintf(&b, "%-*s ", width, names[j])
		if t.barriers.alone() {
			b.WriteString(" (alone)")
		}
		if t.main {
			b.WriteString(" (main thread)")
		}
		b.WriteString(t.note)
		if len(g.prev[j]) == 0 {
			b.WriteString(" starts at once")
		}
		for _, i := range g.prev[j] {
			fmt.Fprintf(&b, " <- %s", names[i])
			// "alone" is said at the task itself, and the Commands of the
			// task i name it.
			if why := g.tasks[i].barriers.conflict(t.barriers); why != conflictAlone && why != "" {
				fmt.Fprintf(&b, " (%s)", why)
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// TaskPanic is what World.Update panics with if a task or a process panicked.
type TaskPanic struct {
	Task  string // Task.Name, or the function of the process
	Value any    // what the task panicked with
	Stack []byte // where
}

func (p *TaskPanic) Error() string {
	return fmt.Sprintf("ecs: task %s panicked: %v\n\n%s", p.Task, p.Value, p.Stack)
}

// Unwrap returns the value of the panic, if it is an error.
func (p *TaskPanic) Unwrap() error {
	err, _ := p.Value.(error)
	return err
}

// graphRun is one run of a graph.
type graphRun struct {
	g    *taskGraph
	wake chan void // tells the goroutine of run to look at main and running

	mu      sync.Mutex
	left    []int // the number of tasks a task still waits for
	main    []int // the ready tasks of the main thread, in list order
	running int   // the tasks that are ready or run
	failed  *TaskPanic
}

// run runs every task and returns when the last one has. The tasks of the
// main thread run on the calling goroutine. If a task panics, no other one is
// started, and run panics with a *TaskPanic after those that run have ended.
func (g *taskGraph) run() {
	r := &graphRun{g: g, wake: make(chan void, 1), left: make([]int, len(g.tasks))}
	r.mu.Lock()
	for i, prev := range g.prev {
		r.left[i] = len(prev)
	}
	for i, prev := range g.prev {
		if len(prev) == 0 {
			r.start(i)
		}
	}
	r.mu.Unlock()

	for {
		r.mu.Lock()
		if len(r.main) > 0 {
			i := r.main[0]
			r.main = r.main[1:]
			r.mu.Unlock()
			r.finish(i, r.exec(i), true)
			continue
		}
		done := r.running == 0
		r.mu.Unlock()
		if done {
			break
		}
		<-r.wake
	}
	if r.failed != nil {
		panic(r.failed)
	}
}

// end does what the tasks left for the end of the frame, in list order, on the
// calling goroutine.
func (g *taskGraph) end() {
	for i := range g.tasks {
		if t := &g.tasks[i]; len(t.last) > 0 {
			t.end()
		}
	}
}

func (t *Task) end() {
	ended := false
	defer func() {
		if ended {
			return
		}
		if v := recover(); v != nil {
			panic(&TaskPanic{Task: t.Name(), Value: v, Stack: debug.Stack()})
		}
	}()
	for _, end := range t.last {
		end()
	}
	ended = true
}

// start starts the task i, which waits for nothing. r.mu must be held.
func (r *graphRun) start(i int) {
	r.running++
	if r.g.tasks[i].main {
		at, _ := slices.BinarySearch(r.main, i)
		r.main = slices.Insert(r.main, at, i)
		return
	}
	go r.work(i)
}

// work runs the task i and then, on the same goroutine, one that waited for
// it, and so on.
func (r *graphRun) work(i int) {
	for i >= 0 {
		i = r.finish(i, r.exec(i), false)
	}
}

// exec runs the task i and returns its panic, if any.
func (r *graphRun) exec(i int) (p *TaskPanic) {
	t := &r.g.tasks[i]
	ended := false
	defer func() {
		if ended {
			return
		}
		if v := recover(); v != nil {
			var ok bool
			if p, ok = v.(*TaskPanic); ok && p.Task == t.Name() {
				return // in a part of a walk, with the stack of there
			}
			p = &TaskPanic{Task: t.Name(), Value: v, Stack: debug.Stack()}
			return
		}
		// runtime.Goexit: this goroutine does not come back from here.
		r.finish(i, &TaskPanic{Task: t.Name(), Value: "runtime.Goexit called", Stack: debug.Stack()}, true)
	}()
	t.call()
	ended = true
	return nil
}

// finish starts the tasks that waited only for i. One of them is not started
// but returned, for the calling goroutine to go on with, unless startAll says
// to start them all; without one finish returns -1.
func (r *graphRun) finish(i int, p *TaskPanic, startAll bool) (next int) {
	next = -1
	r.mu.Lock()
	r.running--
	if r.failed == nil {
		r.failed = p
	}
	if r.failed != nil {
		r.running -= len(r.main)
		r.main = nil
	} else {
		for _, k := range r.g.next[i] {
			if r.left[k]--; r.left[k] > 0 {
				continue
			}
			if next < 0 && !startAll && !r.g.tasks[k].main {
				next = k
				r.running++
			} else {
				r.start(k)
			}
		}
	}
	wake := r.running == 0 || len(r.main) > 0
	r.mu.Unlock()
	if wake {
		select {
		case r.wake <- none:
		default:
		}
	}
	return next
}
