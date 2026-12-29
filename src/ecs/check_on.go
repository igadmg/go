// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build ecscheck

package ecs

import (
	"fmt"
	"internal/runtime/pprof/label"
	"sync"
	"unsafe"
)

// The checked build, gone test -tags ecscheck (D123). The parameters of a task
// say what it is meant to use, but it can reach any entity through a Ref or a
// global. Here every load of a Ref, every loop over a storage and every Make
// and Free in a task is compared with its barriers, and one that they do not
// cover panics with the names of the task and of the entity.
//
// A component that the task said it only reads must be the same when the task
// ends (check_write.go, D141). Outside of tasks, in a process, in a handler and
// in a task that runs alone anything goes.
const checkTasks = true

// checkedTask is the labels of a goroutine that runs a task, which the
// goroutines it starts inherit: the pprof labels, with the name of the task
// among them, and the task. The profiler reads only the Set.
//
// So a goroutine that sets labels of its own (pprof.Do) is not checked from
// then on.
type checkedTask struct {
	label.Set
	task *Task
	uses sync.Map // *BaseStorage -> bool: whether the task may use its entities

	mu     sync.Mutex // the first use of a storage
	copies []pageCopy // what the task may only read of the storages it uses
}

// taskLabel is the key of the last label of a checkedTask. It is told from an
// equal one of the program by its address.
var taskLabel = string([]byte("ecs.task"))

//go:linkname runtime_setProfLabel runtime/pprof.runtime_setProfLabel
func runtime_setProfLabel(labels unsafe.Pointer)

//go:linkname runtime_getProfLabel runtime/pprof.runtime_getProfLabel
func runtime_getProfLabel() unsafe.Pointer

// call calls the function of the task as the task.
func (t *Task) call() {
	old := runtime_getProfLabel()
	c := &checkedTask{task: t}
	if old != nil {
		for _, l := range (*label.Set)(old).List {
			if l.Key != taskLabel {
				c.List = append(c.List, l)
			}
		}
	}
	c.List = append(c.List, label.Label{Key: taskLabel, Value: t.Name()})
	runtime_setProfLabel(unsafe.Pointer(c))
	defer runtime_setProfLabel(old)
	t.fn()
	c.checkWrites()
}

// currentTask returns the task that the goroutine runs or was started by, or
// nil.
func currentTask() *checkedTask {
	p := runtime_getProfLabel()
	if p == nil {
		return nil
	}
	list := (*label.Set)(p).List
	if len(list) == 0 || unsafe.StringData(list[len(list)-1].Key) != unsafe.StringData(taskLabel) {
		return nil
	}
	return (*checkedTask)(p)
}

// checkUse panics if the task that runs did not say that it uses entities of s.
func (s *BaseStorage) checkUse() {
	c := currentTask()
	if c == nil {
		return
	}
	ok, found := c.uses.Load(s)
	if !found {
		ok = c.firstUse(s)
	}
	if !ok.(bool) {
		name := shortName(RegisteredTypeName(s.typeId))
		panic(fmt.Sprintf("ecs: task %s uses a %s, and does not say so: take an ecs.Rows, Read or Write of what it has", c.task.Name(), name))
	}
}

// firstUse reports whether the task may use the entities of s, and copies what
// it may only read of them before it gets at any.
func (c *checkedTask) firstUse(s *BaseStorage) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ok, found := c.uses.Load(s); found { // another goroutine of the task was first
		return ok.(bool)
	}
	ok := c.task.barriers.covers(s.typeId)
	if ok && !c.task.barriers.alone() {
		c.copyRead(s)
	}
	c.uses.Store(s, ok)
	return ok
}

// checkMake panics if the task that runs did not say that it makes and frees
// entities of s: that changes what every query of their components walks.
func (s *BaseStorage) checkMake() {
	c := currentTask()
	if c == nil || c.task.barriers.alone() {
		return
	}
	b := c.task.barriers
	_, block := b.block[s.typeId]
	_, wall := b.blockWall[PackageOf(s.typeId)]
	if !block && !wall {
		name := shortName(RegisteredTypeName(s.typeId))
		panic(fmt.Sprintf("ecs: task %s makes or frees a %s, and does not say so: take an ecs.Commands[%s]", c.task.Name(), name, name))
	}
}

// covers reports whether b is in conflict with any task that makes or frees
// the entities of the type id: then nothing happens to them meanwhile.
func (b barriers) covers(id TypeT) bool {
	return b.conflictsWith(MakeTask(0, nil).Block(id).barriers)
}
