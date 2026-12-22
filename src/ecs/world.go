// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"slices"
	"sync"
	"time"

	"goex/syncex"
)

type WorldI interface {
	IsDeferable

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
	phase       int
	FrameTime   time.Duration
	tasks       TaskQueue
	Systems     []SystemI
	systemTasks map[SystemI]TaskId

	// pending holds Schedule/Unschedule requests in call order, so that a
	// task scheduled and unscheduled within one frame ends up unscheduled.
	pending syncex.Slice[pendingTaskOp]

	main_thread chan func()
}

var _ WorldI = (*World)(nil)

func MakeWorld() World {
	return World{
		systemTasks: map[SystemI]TaskId{},
		main_thread: make(chan func(), 1),
	}
}

// Defer releases the systems, the last one added first, and removes them: no
// later Update runs a released system.
func (w *World) Defer() {
	for _, s := range slices.Backward(slices.Clone(w.Systems)) {
		s.Defer()
		w.RemoveSystem(s)
	}
}

// AddSystem adds system to the world; from the next Update on it runs once
// per frame, after the systems added before it. Adding a system twice panics.
func (w *World) AddSystem(system SystemI) {
	if slices.Contains(w.Systems, system) {
		panic(fmt.Sprintf("ecs: AddSystem: the system %T is in the world already", system))
	}
	w.Systems = append(w.Systems, system)
	system.SetPhase(w.phase)
	w.phase++

	// TODO(iga): temporary here, redesign AddSystem
	task := MakeTask(system.Phase(), func() {
		system.Update(w.FrameTime)
	})
	if system, ok := system.(OsSystemI); ok {
		if system.IsOsThread() {
			task = WithOsThreadLock(w.main_thread)(task)
		}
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

// Schedule queues task to be added to the world's task queue. The addition is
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

func (w *World) applyPendingTasks() {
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
}

func (w *World) Update(dt time.Duration) {
	w.FrameTime = dt
	w.applyPendingTasks()

	tasks_done := make(chan void, 1)
	go func() {
		wg := sync.WaitGroup{}

		tasksBatch := slices.Collect(w.tasks.BatchTasks())

		for _, batch := range tasksBatch {
			for _, task := range batch {
				wg.Go(task.fn)
			}
			wg.Wait()
		}

		tasks_done <- none
	}()

task_processing:
	for {
		select {
		case f := <-w.main_thread:
			f()
		case <-tasks_done:
			break task_processing
		}
	}

	select {
	case f := <-w.main_thread:
		f()
	default:
	}
}
