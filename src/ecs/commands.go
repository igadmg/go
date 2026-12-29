// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"reflect"
	"slices"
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
// T may be the base of other entities: Free frees those too.
type Commands[T Entity[T]] struct {
	world WorldT
	list  *[]command[T]
}

// command makes an entity, if init is not nil, or frees ref.
type command[T Entity[T]] struct {
	init func(T)
	ref  Ref[T]
}

// Make makes an entity and calls init with it. init runs after the task, next
// to other ones, and may use only the new entity: it is to hold copies of what
// it needs, not rows or pointers to components. It may be nil.
func (c Commands[T]) Make(init func(T)) {
	if init == nil {
		init = func(T) {}
	}
	*c.list = append(*c.list, command[T]{init: init})
}

// Free frees the entity of ref, or the whole block of a ref to its first one,
// as Free of the storage does: it does not call a Defer method. A ref to an
// entity that is gone by then does nothing.
func (c Commands[T]) Free(ref Ref[T]) {
	*c.list = append(*c.list, command[T]{ref: ref})
}

func (c *Commands[T]) bind(t Task, w WorldT) Task {
	c.world, c.list = w, new([]command[T])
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
	clear(*c.list)
	*c.list = (*c.list)[:0]
}

// apply carries the commands out.
func (c *Commands[T]) apply() {
	if len(*c.list) == 0 {
		return
	}
	defer c.begin()
	name := typeName(reflect.TypeFor[T]())
	s, _ := StorageFor(c.world, FindTypeIdByName(name)).(interface{ Make(size ...int) T })
	for _, cmd := range *c.list {
		if cmd.init == nil {
			if id := cmd.ref.Id; !id.IsNull() && !id.IsRemote() && id.IsAllocated() {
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
