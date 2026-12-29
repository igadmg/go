// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"goex/syncex"
)

type WorldI interface {
	IsDisposable

	AddSystem(system SystemI)
	RemoveSystem(system SystemI)
	Update(dt time.Duration)
}

// pendingTaskOp is a queued Schedule (remove == false) or Unschedule request.
type pendingTaskOp struct {
	task   Task
	id     TaskId
	remove bool
}

type World struct {
	phase       int // the number of systems added so far
	FrameTime   time.Duration
	tasks       TaskQueue
	graph       *taskGraph // of tasks; nil before the first frame
	Systems     []SystemI
	systemTasks map[SystemI]TaskId

	// pending holds Schedule/Unschedule requests in call order, so that a
	// task scheduled and unscheduled within one frame ends up unscheduled.
	pending syncex.Slice[pendingTaskOp]

	started   syncex.Slice[*Process] // by Go since the last frame
	processes []*Process

	id    WorldT // of the entities that Tasks gives to its functions
	hasId bool
}

var _ WorldI = (*World)(nil)

func MakeWorld() World {
	return World{
		systemTasks: map[SystemI]TaskId{},
	}
}

// MakeWorldIn returns a World whose Tasks use the entities and events of the
// world id: EcsWorldId of a declared world.
func MakeWorldIn(id WorldT) World {
	return World{
		systemTasks: map[SystemI]TaskId{},
		id:          id,
		hasId:       true,
	}
}

// Dispose ends the processes, releases the systems, the last one added first,
// and removes them: no later Update runs a released system.
func (w *World) Dispose() {
	w.stopProcesses()
	for _, s := range slices.Backward(slices.Clone(w.Systems)) {
		s.Dispose()
		w.RemoveSystem(s)
	}
}

// AddSystem adds system to the world; from the next Update on it runs once
// per frame, after the systems added and the tasks scheduled before it. Its
// Update may touch anything, so it runs alone. Adding a system twice panics.
func (w *World) AddSystem(system SystemI) {
	if slices.Contains(w.Systems, system) {
		panic(fmt.Sprintf("ecs: AddSystem: the system %T is in the world already", system))
	}
	w.Systems = append(w.Systems, system)
	system.SetPhase(w.phase)
	w.phase++

	task := MakeTask(0, func() {
		system.Update(w.FrameTime)
	}).Named(strings.TrimPrefix(fmt.Sprintf("%T", system), "*"))
	if system, ok := system.(OsSystemI); ok && system.IsOsThread() {
		task = task.OnMainThread()
	}

	w.systemTasks[system] = w.Schedule(task)
}

func (w *World) RemoveSystem(system SystemI) {
	si := slices.Index(w.Systems, system)
	if si < 0 {
		return
	}

	w.Systems = slices.Delete(w.Systems, si, si+1)

	if id, ok := w.systemTasks[system]; ok {
		w.Unschedule(id)
		delete(w.systemTasks, system)
	}
}

// Tasks adds tasks to the end of the world's list, as Schedule does. Each is a
// function whose parameters say what it uses (TaskOf), a function of one row
// (Each), or a Task. List them in
// the order you think of the frame in: the tasks that do not touch the same
// data run at the same time.
//
//	w.Tasks(ReadInput, StepPhysics, MoveUnits, Draw)
func (w *World) Tasks(tasks ...any) {
	list := make([]Task, len(tasks))
	for i, t := range tasks {
		if task, ok := t.(Task); ok {
			list[i] = task
			continue
		}
		if !w.hasId {
			panic("ecs: World.Tasks: this World does not know the world of its entities: make it with MakeWorldIn")
		}
		list[i] = TaskOf(w.id, t)
	}
	for _, t := range list {
		w.Schedule(t)
	}
}

// Schedule queues task to be added to the end of the world's tasks. The addition is
// applied at the start of the next Update call, so tasks scheduled during a
// running frame (including from within a currently executing task) never
// mutate the queue a concurrently running Run() is iterating over.
func (w *World) Schedule(task Task) TaskId {
	w.pending.Do(func(v []pendingTaskOp) []pendingTaskOp {
		return append(v, pendingTaskOp{task: task})
	})
	return task.Id()
}

// Unschedule queues removal of the task identified by id. Like Schedule, it
// is applied at the start of the next Update call.
func (w *World) Unschedule(id TaskId) {
	w.pending.Do(func(v []pendingTaskOp) []pendingTaskOp {
		return append(v, pendingTaskOp{id: id, remove: true})
	})
}

// applyPendingTasks reports whether there were any.
func (w *World) applyPendingTasks() bool {
	var ops []pendingTaskOp
	w.pending.Do(func(v []pendingTaskOp) []pendingTaskOp {
		ops = v
		return nil
	})

	// Apply in call order: Schedule followed by Unschedule of the same task
	// within one frame must leave the task unscheduled.
	for _, op := range ops {
		if op.remove {
			w.tasks = w.tasks.Unschedule(op.id)
		} else {
			w.tasks = w.tasks.Schedule(op.task)
		}
	}
	return len(ops) > 0
}

// Update runs a frame: every task once, those that do not touch the same data
// at the same time (Task), then what they asked of Commands.Dispose, and then a
// step of every process (Go). It returns
// when all of them have ended. If a task panics, Update panics with a
// *TaskPanic after the tasks that run have ended.
func (w *World) Update(dt time.Duration) {
	w.FrameTime = dt
	if w.applyPendingTasks() || w.graph == nil {
		w.graph = w.tasks.graph()
	}
	w.graph.run()
	w.graph.end()
	w.stepProcesses(dt)
}

// Explain says of every task of the last frame which ones it waited for, and
// over what data. It may be called between frames and from a task that runs
// alone.
func (w *World) Explain() string {
	if w.graph == nil {
		return ""
	}
	return w.graph.explain()
}
