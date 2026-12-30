// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"reflect"
	"slices"
	"sync/atomic"
)

// Commands makes and frees entities T of the world after the task: other
// tasks walk their storage while it runs (D121).
//
//	func Shoot(guns ecs.Rows[GunQuery], bullets ecs.Commands[Bullet]) {
//		for g := range guns.All() {
//			at := *g.Pos
//			bullets.Make(func(b Bullet) { *b.Pos = at })
//		}
//	}
//
// The commands are carried out right after the task, in the order they were
// given, by a task of their own that writes every component of T. So the tasks
// below it in the list see what this one made, and this one does not. The task
// itself uses nothing of T: it runs next to those that walk the entities T.
//
// Dispose is the exception: it waits for the end of the frame.
//
// T may be the base of other entities: Free and Dispose free those too.
type Commands[T Entity[T]] struct {
	world WorldT
	list  *[]command[T]
	last  *lastCommands[T] // to Dispose at the end of the frame
	order *disposes        // of the task, or of a part of its walk
}

// command makes an entity, if init is not nil, or frees ref.
type command[T Entity[T]] struct {
	init  func(T)
	ref   Ref[T]
	owned disposeOrder // of Dispose, which frees what the entity owns too, or 0
}

// lastCommands are the commands of Dispose of one Commands. The first next of
// them are carried out.
type lastCommands[T Entity[T]] struct {
	list []command[T]
	next int
}

func (l *lastCommands[T]) reset() { l.list, l.next = l.list[:0], 0 }

func (l *lastCommands[T]) first() disposeOrder {
	if l.next == len(l.list) {
		return 0
	}
	return l.list[l.next].owned
}

func (l *lastCommands[T]) dispose() {
	l.next++
	l.list[l.next-1].ref.Dispose()
}

// disposeOrder is the place of a call of Dispose among those of the task,
// whatever Commands they are of: the part of a split walk (Each), and then the
// number of the call, from 1.
type disposeOrder uint64

const disposeCallBits = 40

// disposes puts the calls of Dispose of a task with several Commands in order.
type disposes struct {
	calls atomic.Uint64
	last  []interface {
		first() disposeOrder // 0 if there is none left
		dispose()
	}
}

// end carries out the commands of Dispose of all Commands, in the order they
// were given. Nothing runs next to it.
func (d *disposes) end() {
	for {
		next, at := -1, disposeOrder(0)
		for i, l := range d.last {
			if o := l.first(); o != 0 && (next < 0 || o < at) {
				next, at = i, o
			}
		}
		if next < 0 {
			return
		}
		d.last[next].dispose()
	}
}

// Make makes an entity and calls init with it. init runs after the task, next
// to other ones, and may use only the new entity: it is to hold copies of what
// it needs, not rows or pointers to components. It may be nil.
//
// An entity with computed fields has a place in a block (D131), and an abstract
// one has no storage: Make of either is a compile error (D142). In a generic
// function, where T is not known, it panics after the task.
func (c Commands[T]) Make(init func(T)) {
	if init == nil {
		init = func(T) {}
	}
	*c.list = append(*c.list, command[T]{init: init})
}

// Free frees the entity of ref, or the whole block of a ref to its first one,
// as Free of the storage does. A ref to an entity that is gone by then does
// nothing.
//
// It does not call OnDispose, and what the entity owns would stay. So Free of a T
// that has this hook is a compile error, and in a generic function, where T is
// not known, it panics: use Dispose (D137, D152). If only the entity of ref has
// it, which is derived from T, the panic comes when the command is carried out
// (D138).
func (c Commands[T]) Free(ref Ref[T]) {
	var t T
	if _, ok := any(t).(DisposeHook); ok {
		panicFreeOwner(typeName(reflect.TypeFor[T]()))
	}
	*c.list = append(*c.list, command[T]{ref: ref})
}

func panicFreeOwner(name string) {
	panic(fmt.Sprintf("ecs: Commands.Free: %s has the hook OnDispose, which Free does not call: use Commands.Dispose", shortName(name)))
}

// Dispose frees the entity of ref with what it owns, as Ref.Dispose does: with the
// OnDispose of the entity, also if that is derived from T.
//
// That hook may touch anything, so it is called at the end of the frame,
// after all tasks and before the processes, on the goroutine that called
// World.Update: in the order of the tasks and, in one, of its commands
// (D137). Until then the entity is there, and the tasks below this one see it.
// Task.Run and Dispatch, which do not wait for a frame, call it right after
// the task or the handler. If the frame panics it is not called.
//
// A ref to an entity that is gone by then does nothing.
func (c Commands[T]) Dispose(ref Ref[T]) {
	*c.list = append(*c.list, command[T]{ref: ref, owned: disposeOrder(c.order.calls.Add(1))})
}

func (c *Commands[T]) bind(t Task, w WorldT) Task {
	if t.disposes == nil {
		t.disposes = new(disposes)
		t.last = append(t.last, t.disposes.end)
	}
	c.world, c.list, c.last, c.order = w, new([]command[T]), new(lastCommands[T]), t.disposes
	t.disposes.last = append(t.disposes.last, c.last)
	name := typeName(reflect.TypeFor[T]())
	after := MakeTask(0, c.apply).Named("Commands[" + shortName(name) + "]")
	types := derivedTypes(name)
	if len(types) == 0 {
		panic(fmt.Sprintf("ecs: TaskOf: %s takes Commands of %s, which is not an entity of a storage", t.Name(), name))
	}
	for _, id := range types {
		after = after.Block(id)
	}
	t.after = append(t.after, after)
	// A task that takes only Commands has said what it uses.
	t.addType(reflect.TypeFor[commandsMark](), false)
	return t
}

// commandsMark is a component that every task with Commands reads.
type commandsMark struct{}

func (c *Commands[T]) begin() {
	c.clear()
	c.last.reset()
	c.order.calls.Store(0)
}

func (c *Commands[T]) clear() {
	clear(*c.list)
	*c.list = (*c.list)[:0]
}

// apply carries the commands out, but for those of Dispose: disposes.end does.
func (c *Commands[T]) apply() {
	if len(*c.list) == 0 {
		return
	}
	defer c.clear()
	name := typeName(reflect.TypeFor[T]())
	seen := FindTypeIdByName(name)
	s, _ := StorageFor(c.world, seen).(interface{ Make(size ...int) T })
	for _, cmd := range *c.list {
		if cmd.owned != 0 {
			c.last.list = append(c.last.list, cmd)
			continue
		}
		if cmd.init == nil {
			if id := cmd.ref.Id; !id.IsNull() && !id.IsRemote() && id.IsAllocated() {
				// Free has looked at T, not at what is derived from it. The
				// entities of a type are all alike: one look is enough.
				if id.GetType() != seen {
					if e, ok := cmd.ref.whole(); ok {
						if _, ok := e.(DisposeHook); ok {
							panicFreeOwner(RegisteredTypeName(id.GetType()))
						}
						seen = id.GetType()
					}
				}
				var t T
				t.EcsRelease(id.Restore())
			}
			continue
		}
		if s == nil {
			if StorageFor(c.world, FindTypeIdByName(name)) != nil {
				panic(fmt.Sprintf("ecs: Commands.Make: %s has computed fields and is made only as a block, with the Make of its storage (D131)", shortName(name)))
			}
			panic(fmt.Sprintf("ecs: Commands.Make: the world %s has no storage of %s", worldName(c.world), shortName(name)))
		}
		cmd.init(s.Make())
	}
}

// derivedTypes returns the entity types with a storage that are the entity
// name or derived from it, sorted.
func derivedTypes(name string) []TypeT {
	registerMu.Lock()
	defer registerMu.Unlock()
	descs := map[string]*TypeDesc{}
	for _, p := range EcsPackagesByName {
		if p, ok := p.(*Package); ok {
			for n, d := range p.DescsByName {
				if d.Kind == KindArchetype {
					descs[n] = d
				}
			}
		}
	}
	var out []TypeT
	for id, t := range registeredTypes {
		if t == nil {
			continue
		}
		for n := t.Name; n != ""; {
			if n == name {
				out = append(out, TypeT(id))
				break
			}
			d := descs[n]
			if d == nil {
				break
			}
			n = d.Base
		}
	}
	slices.Sort(out)
	return out
}
