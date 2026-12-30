// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"iter"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
)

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
func PackageOf(id TypeT) int {
	registerMu.Lock()
	defer registerMu.Unlock()
	if t, pkg := componentTypeAt(id); pkg != 0 {
		return pkg
	} else if t != nil {
		// Named by a task only (componentTypeNamed): it is of the package
		// of its name, if that one has ecs types.
		if p, ok := EcsPackagesByName[t.Name[:max(0, strings.LastIndexByte(t.Name, '.'))]].(*Package); ok {
			return p.Id
		}
		return 0
	}
	if int(id) < len(typePackage) {
		return typePackage[id]
	}
	return 0
}

// barriers describes what a task reads and writes: individual types via
// read/block, and whole packages via readWall/blockWall (see
// Task.WallRead/WallBlock).
type barriers struct {
	read      map[TypeT]void
	block     map[TypeT]void
	readWall  map[int]void
	blockWall map[int]void

	// The components embedded in those of read and block. Such a part is
	// the same data as a row of a query of its type, but not as the part of
	// another component: Goal{Place} and Dest{Place} do not conflict.
	readPart  map[TypeT]void
	blockPart map[TypeT]void
}

func makeBarriers() barriers {
	return barriers{
		read:      map[TypeT]void{},
		block:     map[TypeT]void{},
		readWall:  map[int]void{},
		blockWall: map[int]void{},
		readPart:  map[TypeT]void{},
		blockPart: map[TypeT]void{},
	}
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
	return hasPackage(b.read, pkg) || hasPackage(b.block, pkg) ||
		hasPackage(b.readPart, pkg) || hasPackage(b.blockPart, pkg)
}

// writesPackage reports whether b writes anything in pkg.
func (b barriers) writesPackage(pkg int) bool {
	if _, ok := b.blockWall[pkg]; ok {
		return true
	}
	return hasPackage(b.block, pkg) || hasPackage(b.blockPart, pkg)
}

// everyPackage in blockWall is the wall of a task that runs alone.
const everyPackage = -1

// alone reports whether the task runs with no other one next to it: it said
// so, or it did not say what it uses.
func (b barriers) alone() bool {
	if _, ok := b.blockWall[everyPackage]; ok {
		return true
	}
	return len(b.read) == 0 && len(b.block) == 0 &&
		len(b.readWall) == 0 && len(b.blockWall) == 0 &&
		len(b.readPart) == 0 && len(b.blockPart) == 0
}

// conflictAlone is the conflict with a task that runs alone.
const conflictAlone = "alone"

// conflictsWith reports whether b and o must not run concurrently: one
// writes a type the other reads or writes (RAW/WAW/WAR), either side walls a
// whole package the other touches, or one of them runs alone.
func (b barriers) conflictsWith(o barriers) bool {
	return b.conflict(o) != ""
}

// conflict returns what b and o conflict over, for a reader, or "".
func (b barriers) conflict(o barriers) string {
	if b.alone() || o.alone() {
		return conflictAlone
	}
	var id TypeT = InvalidType
	add := func(x, y map[TypeT]void) {
		for t := range x {
			if _, ok := y[t]; ok && (id == InvalidType || t > id) {
				id = t // a component rather than an entity: its id is higher
			}
		}
	}
	add(b.block, o.read)
	add(b.block, o.block)
	add(b.read, o.block)
	if id == InvalidType {
		b.eachPartConflict(o, add)
		o.eachPartConflict(b, add)
	}
	if id != InvalidType {
		return shortName(RegisteredTypeName(id))
	}
	pkg, ok := b.wallConflict(o)
	if !ok {
		pkg, ok = o.wallConflict(b)
	}
	if ok {
		return "package " + shortName(packagePath(pkg))
	}
	return ""
}

// eachPartConflict calls add with the sets of b and o where one uses a
// component that is a part of one the other uses, and one of them writes it.
func (b barriers) eachPartConflict(o barriers, add func(x, y map[TypeT]void)) {
	add(b.block, o.readPart)
	add(b.block, o.blockPart)
	add(b.read, o.blockPart)
}

// wallConflict returns a package that b walls and o uses: a block wall
// conflicts with anything o touches in the package, a read wall only with
// what o writes into it.
func (b barriers) wallConflict(o barriers) (pkg int, ok bool) {
	for p := range b.blockWall {
		if o.touchesPackage(p) && (!ok || p < pkg) {
			pkg, ok = p, true
		}
	}
	for p := range b.readWall {
		if o.writesPackage(p) && (!ok || p < pkg) {
			pkg, ok = p, true
		}
	}
	return pkg, ok
}

// packagePath returns the path of the package id.
func packagePath(id int) string {
	registerMu.Lock()
	defer registerMu.Unlock()
	for path, p := range EcsPackagesByName {
		if p, ok := p.(*Package); ok && p.Id == id {
			return path
		}
	}
	return "?"
}

// shortName cuts the directories off a name qualified by an import path:
// example.com/game.Mover is game.Mover.
func shortName(name string) string {
	args := ""
	if i := strings.IndexByte(name, '['); i >= 0 {
		name, args = name[:i], name[i:]
	}
	return name[strings.LastIndexByte(name, '/')+1:] + args
}

// Task is a function that a World calls once per frame, and what it uses.
//
// The order of the tasks is the order they were scheduled in: a task sees what
// those above it wrote. Tasks that do not touch the same data run at the same
// time. A task that says nothing about what it uses runs alone (D117).
type Task struct {
	id       TaskId
	name     string
	fn       func()
	main     bool
	note     string // for Explain
	barriers barriers
	after    []Task    // run right after this one: its Commands
	last     []func()  // called after all tasks of the frame: Commands.Dispose
	disposes *disposes // of all Commands of the task, or nil
	split    *split    // of a RowFunc, or nil
}

func (t Task) Id() TaskId {
	return t.id
}

// MakeTask returns a task that calls fn. Until Read, Block, Uses or a wall
// says what fn uses, the task runs alone. TaskOf reads it off the parameters
// of the function instead.
//
// The first parameter was the phase of the task. It means nothing now: the
// place of a task is where it was scheduled (D117).
func MakeTask(_ int, fn func()) Task {
	return Task{
		id:       nextTaskId(),
		fn:       fn,
		barriers: makeBarriers(),
	}
}

// Run calls the function of the task now, on this goroutine, and carries out
// its Commands: for a test, or to do what the task does between frames.
func (t Task) Run() {
	t.setMain()
	t.call()
	for _, a := range t.after {
		a.call()
	}
	for _, end := range t.last {
		end()
	}
}

// setMain finds out whether the task belongs to the main thread.
func (t *Task) setMain() {
	t.main = t.main || t.barriers.usesMainThread()
	if t.split != nil {
		t.split.never = t.main
	}
}

// Named sets the name of the task in World.Explain and in a TaskPanic.
func (t Task) Named(name string) Task {
	t.name = name
	return t
}

// Name returns the name set by Named, or else that of the function.
func (t Task) Name() string {
	if t.name != "" {
		return t.name
	}
	return funcName(t.fn)
}

func funcName(fn any) string {
	v := reflect.ValueOf(fn)
	if v.Kind() != reflect.Func || v.IsNil() {
		return "nil"
	}
	f := runtime.FuncForPC(v.Pointer())
	if f == nil {
		return "?"
	}
	name, _, _ := strings.Cut(f.Name(), "[")
	return strings.TrimSuffix(shortName(name), "-fm")
}

// OnMainThread makes the task run on the goroutine that calls World.Update:
// for a window or a GPU context, which belong to one OS thread. A task that
// uses a component with a MainThread in it needs no OnMainThread.
func (t Task) OnMainThread() Task {
	t.main = true
	return t
}

// Alone makes the task run with no other one next to it, whatever else it
// says: for a task that calls functions it does not know.
func (t Task) Alone() Task {
	t.barriers.blockWall[everyPackage] = none
	return t
}

// Read declares that the task reads entities/components of type id. Returns
// the task so calls can be chained, e.g. MakeTask(phase, fn).Read(a).Read(b).
// An entity stands for all its components too.
func (t Task) Read(id TypeT) Task {
	t.barriers.read[id] = none
	t.addComponents(id, false)
	return t
}

// Block declares that the task writes (has exclusive access to)
// entities/components of type id. An entity stands for all its components
// too: a task that makes or frees one changes the storage that every query of
// its components walks.
func (t Task) Block(id TypeT) Task {
	t.barriers.block[id] = none
	t.addComponents(id, true)
	return t
}

// addComponents adds the components of the entity type id.
func (t Task) addComponents(id TypeT, write bool) {
	for _, a := range entityComponents(id) {
		a.Write = write
		t.addAccess(a)
	}
}

func (t Task) addAccess(a Access) {
	b, id := t.barriers, componentTypeNamed(a.Component)
	set := b.read
	switch {
	case a.Part && a.Write:
		set = b.blockPart
	case a.Part:
		set = b.readPart
	case a.Write:
		set = b.block
	}
	set[id] = none
}

// entityComponents returns the components of the entity type id, nil for
// anything else.
func entityComponents(id TypeT) []Access {
	registerMu.Lock()
	defer registerMu.Unlock()
	return componentsOf(id)
}

// componentsOf is entityComponents with registerMu held.
func componentsOf(id TypeT) []Access {
	if int(id) >= len(registeredTypes) || registeredTypes[id] == nil {
		return nil
	}
	name := registeredTypes[id].TypeName()
	p, ok := EcsPackagesByName[name[:max(0, strings.LastIndexByte(name, '.'))]].(*Package)
	if !ok || p.DescsByName[name] == nil {
		return nil
	}
	return p.DescsByName[name].Components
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

// Access is a component that a query gives to its user, by full name.
type Access struct {
	Component string
	Write     bool // false for a value field and one tagged ecs:"read"
	Part      bool // embedded in a component of the query, not a field of it
}

// HasAccess is implemented by every query.
type HasAccess interface {
	EcsAccess() []Access
}

// Uses adds the barriers of the query q (D114): the task reads the components
// of its value fields (D130) and of the pointers tagged ecs:"read", and blocks
// those of the other pointers. Only the type of q matters:
//
//	ecs.MakeTask(phase, fn).Uses(MoverQuery{})
//
// What the task reaches in another way (through a Ref, a global) and the
// entities it creates or frees are not known from a query: name them with
// Read and Block.
//
// A query without a component that a row must have walks every entity, and
// the task of one runs alone.
func (t Task) Uses(q HasAccess) Task {
	for _, a := range q.EcsAccess() {
		t.addAccess(a)
	}
	if walksEverything(q) {
		return t.Alone()
	}
	return t
}

// walksEverything reports whether every field of the query q is optional or
// absent.
func walksEverything(q HasAccess) bool {
	d, ok := q.(interface{ EcsDesc() *TypeDesc })
	return ok && !slices.ContainsFunc(d.EcsDesc().Fields, func(f FieldDesc) bool {
		return f.Flags&(FlagOptional|FlagAbsent) == 0
	})
}

// QueryTask returns a task that calls fn for every row of a query in the
// world w and has the barriers of the query (Uses). seq is the generated
// function of a query over the entities of its package, or QuerySeq for one
// over the entities of all packages:
//
//	ecs.QueryTask(phase, w, EachMoverQueryIn, UpdateMover)
//	ecs.QueryTask(phase, w, ecs.QuerySeq[MoverQuery], UpdateMover)
//
// phase means nothing, see MakeTask.
func QueryTask[Q HasAccess](phase int, w WorldT, seq func(WorldT) Seq[Q], fn func(Q)) Task {
	var q Q
	return MakeTask(phase, func() {
		for row := range seq(w) {
			fn(row)
		}
	}).Named(funcName(fn)).Uses(q)
}

// TaskQueue is a list of tasks in the order they are to have an effect in.
type TaskQueue []Task

// Schedule adds task to the end of the list.
func (t TaskQueue) Schedule(task Task) TaskQueue {
	return append(t, task)
}

// Unschedule removes the task identified by id from the list, if present.
func (t TaskQueue) Unschedule(id TaskId) TaskQueue {
	return slices.DeleteFunc(t, func(tk Task) bool { return tk.id == id })
}

// Explain says of every task which ones it waits for, and over what data.
func (t TaskQueue) Explain() string {
	return t.graph().explain()
}

// BatchTasks yields the tasks in batches: those of one batch do not conflict,
// and each waits for a task of the batch before. A World does not run batches,
// where the slowest task holds up all of the next ones, but the graph they
// are made of.
func (t TaskQueue) BatchTasks() iter.Seq[[]*Task] {
	return func(yield func([]*Task) bool) {
		g := t.graph()
		var batches [][]*Task
		level := make([]int, len(g.tasks))
		for i := range g.tasks {
			for _, p := range g.prev[i] {
				level[i] = max(level[i], level[p]+1)
			}
			if level[i] == len(batches) {
				batches = append(batches, nil)
			}
			batches[level[i]] = append(batches[level[i]], &g.tasks[i])
		}
		for _, b := range batches {
			if !yield(b) {
				return
			}
		}
	}
}
