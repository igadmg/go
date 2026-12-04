// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"iter"
	"maps"
	"slices"
	"sync/atomic"
	"time"

	"goex/mapsex"
)

// ECS task used to update bulks of entities
type TaskI interface {
	Update(dt time.Duration)
}

// TaskId uniquely identifies a scheduled Task so it can later be removed
// via TaskQueue.Unschedule / World.Unschedule. The zero value is never
// issued and can be used as an "unset" sentinel.
type TaskId uint64

var taskIdCounter atomic.Uint64

func nextTaskId() TaskId {
	return TaskId(taskIdCounter.Add(1))
}

// PackageOf returns the Id of the package a TypeT belongs to (Package.Id, as
// assigned by RegisterPackage). It's how a whole package can be treated as a
// dependency unit via Task.WallRead/WallBlock without enumerating every type
// in it. It returns 0 for unknown types.
//
// Types built with the legacy encoding, which keeps the package id in the
// bits above PkgIdMaskShift, report those bits instead.
func PackageOf(id TypeT) int {
	if p := int(id >> PkgIdMaskShift); p != 0 {
		return p
	}
	registerMu.Lock()
	defer registerMu.Unlock()
	if _, pkg := componentTypeAt(id); pkg != 0 {
		return pkg
	}
	if int(id) < len(typePackage) {
		return typePackage[id]
	}
	return 0
}

// barriers describes what a task (or, in batchTasks, a whole batch so far)
// reads and writes: individual types via read/block, and whole packages via
// readWall/blockWall (see Task.WallRead/WallBlock).
type barriers struct {
	read      map[TypeT]void
	block     map[TypeT]void
	readWall  map[int]void
	blockWall map[int]void
}

func makeBarriers() barriers {
	return barriers{
		read:      map[TypeT]void{},
		block:     map[TypeT]void{},
		readWall:  map[int]void{},
		blockWall: map[int]void{},
	}
}

func (b barriers) clear() {
	clear(b.read)
	clear(b.block)
	clear(b.readWall)
	clear(b.blockWall)
}

func (b barriers) merge(o barriers) {
	maps.Copy(b.read, o.read)
	maps.Copy(b.block, o.block)
	maps.Copy(b.readWall, o.readWall)
	maps.Copy(b.blockWall, o.blockWall)
}

func hasPackage(m map[TypeT]void, pkg int) bool {
	for id := range m {
		if PackageOf(id) == pkg {
			return true
		}
	}
	return false
}

// touchesPackage reports whether b reads or writes anything in pkg, either
// through an exact type barrier or a whole-package wall.
func (b barriers) touchesPackage(pkg int) bool {
	if _, ok := b.blockWall[pkg]; ok {
		return true
	}
	if _, ok := b.readWall[pkg]; ok {
		return true
	}
	return hasPackage(b.read, pkg) || hasPackage(b.block, pkg)
}

// writesPackage reports whether b writes anything in pkg.
func (b barriers) writesPackage(pkg int) bool {
	if _, ok := b.blockWall[pkg]; ok {
		return true
	}
	return hasPackage(b.block, pkg)
}

// wallConflicts reports whether b's whole-package walls conflict with o:
// a block wall on a package conflicts with anything o touches in it, a read
// wall only conflicts with what o writes into it.
func (b barriers) wallConflicts(o barriers) bool {
	for pkg := range b.blockWall {
		if o.touchesPackage(pkg) {
			return true
		}
	}
	for pkg := range b.readWall {
		if o.writesPackage(pkg) {
			return true
		}
	}
	return false
}

// conflictsWith reports whether b and o must not run concurrently: one
// writes a type the other reads or writes (RAW/WAW/WAR), or either side
// walls a whole package the other touches.
func (b barriers) conflictsWith(o barriers) bool {
	if mapsex.Intersect(b.block, o.read) ||
		mapsex.Intersect(b.block, o.block) ||
		mapsex.Intersect(b.read, o.block) {
		return true
	}

	return b.wallConflicts(o) || o.wallConflicts(b)
}

type Task struct {
	id       TaskId
	phase    int
	fn       func()
	barriers barriers
}

func (t Task) Id() TaskId {
	return t.id
}

func MakeTask(phase int, fn func()) Task {
	return Task{
		id:       nextTaskId(),
		phase:    phase,
		fn:       fn,
		barriers: makeBarriers(),
	}
}

func WithOsThreadLock(ch chan<- func()) func(Task) Task {
	return func(t Task) Task {
		fn := t.fn
		t.fn = func() {
			done := make(chan void, 1)
			ch <- func() {
				fn()
				done <- none
			}
			<-done
		}
		return t
	}
}

// Read declares that the task reads entities/components of type id. Returns
// the task so calls can be chained, e.g. MakeTask(phase, fn).Read(a).Read(b).
func (t Task) Read(id TypeT) Task {
	t.barriers.read[id] = none
	return t
}

// Block declares that the task writes (has exclusive access to)
// entities/components of type id.
func (t Task) Block(id TypeT) Task {
	t.barriers.block[id] = none
	return t
}

// Reads declares that the task reads all of the given types.
func (t Task) Reads(ids ...TypeT) Task {
	for _, id := range ids {
		t.barriers.read[id] = none
	}
	return t
}

// Blocks declares that the task writes all of the given types.
func (t Task) Blocks(ids ...TypeT) Task {
	for _, id := range ids {
		t.barriers.block[id] = none
	}
	return t
}

// ReadType is Read for the generated *_Type descriptors (e.g.
// gfx.BoundComponent_Type), so callers don't need to reach for .Id.
func (t Task) ReadType(ti HasTypeId) Task {
	return t.Read(ti.TypeId())
}

// BlockType is Block for the generated *_Type descriptors.
func (t Task) BlockType(ti HasTypeId) Task {
	return t.Block(ti.TypeId())
}

// WallRead declares that the task reads every type in package pkgId (see
// PackageOf, or a package's own .Id field, e.g. gfx.EcsPackage.Id), without
// enumerating them. It only conflicts with tasks that write into pkgId;
// other readers of the package, or of individual types outside a wall, are
// unaffected.
func (t Task) WallRead(pkgId int) Task {
	t.barriers.readWall[pkgId] = none
	return t
}

// WallBlock declares that the task has exclusive access to every type in
// package pkgId: it conflicts with any other task that reads or writes
// anything in that package. Use this to wall a task off by system/package
// boundary instead of enumerating every type it touches.
func (t Task) WallBlock(pkgId int) Task {
	t.barriers.blockWall[pkgId] = none
	return t
}

type TaskQueue []Task

// Schedule inserts task into the queue, keeping tasks grouped contiguously by
// ascending phase (required by batchTasks) and, within a phase, ordered so a
// task always appears after any preceding task it depends on (RAW/WAW/WAR on
// the declared Read/Block/Wall barriers). Among tasks with no such
// dependency it places the new task as early as possible in its phase to
// maximize batching.
func (t TaskQueue) Schedule(task Task) TaskQueue {
	insertAt := len(t)
	for i := len(t) - 1; i >= 0; i-- {
		prev := &t[i]
		switch {
		case prev.phase > task.phase:
			insertAt = i
		case prev.phase < task.phase:
			return slices.Insert(t, insertAt, task)
		default:
			if prev.barriers.conflictsWith(task.barriers) {
				return slices.Insert(t, i+1, task)
			}
			insertAt = i
		}
	}

	return slices.Insert(t, insertAt, task)
}

// Unschedule removes the task identified by id from the queue, if present.
func (t TaskQueue) Unschedule(id TaskId) TaskQueue {
	return slices.DeleteFunc(t, func(tk Task) bool { return tk.id == id })
}

func (t TaskQueue) BatchTasks() iter.Seq[[]*Task] {
	return func(yield func([]*Task) bool) {
		phase := 0
		acc := makeBarriers() // union of barriers of tasks already in batch
		batch := []*Task{}

		for i := range t {
			task := &t[i]
			if task.phase != phase {
				if len(batch) > 0 && !yield(batch) {
					return
				}

				phase = task.phase

				acc.clear()
				batch = make([]*Task, 0)
			}

			if acc.conflictsWith(task.barriers) {
				if !yield(batch) {
					return
				}

				acc.clear()
				batch = make([]*Task, 0)
			}

			batch = append(batch, task)
			acc.merge(task.barriers)
		}
		if len(batch) > 0 && !yield(batch) {
			return
		}
	}
}
