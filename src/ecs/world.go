package ecs

import (
	"slices"
	"sync"
	"time"

	"goex/syncex"
)

type WorldI interface {
	IsDeferable

	GetFrameTime() time.Duration

	AddSystem(system SystemI)
	RemoveSystem(system SystemI)
	Update(dt time.Duration)
}

type World struct {
	phase       int
	FrameTime   time.Duration
	tasks       TaskQueue
	Systems     []SystemI
	systemTasks map[SystemI]TaskId

	pendingSchedule   syncex.Slice[Task]
	pendingUnschedule syncex.Slice[TaskId]

	main_thread chan func()
}

var _ WorldI = (*World)(nil)

func MakeWorld() World {
	return World{
		systemTasks: map[SystemI]TaskId{},
		main_thread: make(chan func(), 1),
	}
}

func (w *World) Defer() {
	for _, s := range slices.Backward(w.Systems) {
		s.Defer()
	}

	w.Systems = nil
}

func (w *World) GetFrameTime() time.Duration {
	return w.FrameTime
}

func (w *World) AddSystem(system SystemI) {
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
	w.pendingSchedule.Do(func(v []Task) []Task {
		return append(v, task)
	})
	return task.Id()
}

// Unschedule queues removal of the task identified by id. Like Schedule, it
// is applied at the start of the next Update call.
func (w *World) Unschedule(id TaskId) {
	w.pendingUnschedule.Do(func(v []TaskId) []TaskId {
		return append(v, id)
	})
}

func (w *World) applyPendingTasks() {
	var adds []Task
	w.pendingSchedule.Do(func(v []Task) []Task {
		adds = v
		return nil
	})

	var removes []TaskId
	w.pendingUnschedule.Do(func(v []TaskId) []TaskId {
		removes = v
		return nil
	})

	for _, id := range removes {
		w.tasks = w.tasks.Unschedule(id)
	}
	for _, t := range adds {
		w.tasks = w.tasks.Schedule(t)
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
