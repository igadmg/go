// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"iter"
	"reflect"
	"slices"
	"strings"
)

// Parameters of tasks (D118): the types of what a function takes say what it
// uses, so its task needs no barriers written by hand.
//
//	func StepPhysics(p ecs.Write[Physics]) { p.Get().Step() }
//
//	func MoveUnits(units ecs.Rows[MoveQuery], in ecs.Read[Input], out ecs.Send[Arrived]) {
//		for u := range units.All() { ... }
//	}
//
//	w.Tasks(StepPhysics, MoveUnits)
//
// A parameter is good only while its task runs: do not keep it.

// taskParam is implemented by the pointer to every parameter type.
type taskParam interface {
	// bind returns t with the barriers of the parameter, and makes it one
	// of the world w.
	bind(t Task, w WorldT) Task
	// begin is called before every run of the task.
	begin()
}

var taskParamType = reflect.TypeFor[taskParam]()

// TaskOf returns a task that calls fn with the entities and events of the
// world w. Every parameter of fn is a Rows, Read, Write, Send, Inbox,
// Commands or Calls, and the barriers of the task are made of them. A function
// without parameters says nothing about what it uses, and runs alone. fn may
// also be a RowFunc, which Each makes of a function of one row.
//
// TaskOf panics if fn is not such a function.
func TaskOf(w WorldT, fn any) Task {
	if f, ok := fn.(RowFunc); ok {
		return f.task(w)
	}
	v, name := taskFunc("TaskOf", fn)
	params, args := makeParams("TaskOf", v.Type(), name, 0)
	t := MakeTask(0, func() {
		for _, p := range params {
			p.begin()
		}
		v.Call(args)
	}).Named(name)
	for _, p := range params {
		t = p.bind(t, w)
	}
	return t
}

// taskFunc checks that fn is a function without results. of is what the caller
// calls itself in a panic.
func taskFunc(of string, fn any) (v reflect.Value, name string) {
	v = reflect.ValueOf(fn)
	if v.Kind() != reflect.Func || v.IsNil() {
		panic(fmt.Sprintf("ecs: %s: %T is not a function to run", of, fn))
	}
	name = funcName(fn)
	if v.Type().NumOut() != 0 {
		panic(fmt.Sprintf("ecs: %s: %s returns a result, which nobody takes", of, name))
	}
	return v, name
}

// makeParams makes the parameters of a function of the type typ from the
// parameter first on, and room in args for all of them.
func makeParams(of string, typ reflect.Type, name string, first int) (params []taskParam, args []reflect.Value) {
	args = make([]reflect.Value, typ.NumIn())
	for i := first; i < len(args); i++ {
		if !reflect.PointerTo(typ.In(i)).Implements(taskParamType) {
			panic(fmt.Sprintf("ecs: %s: parameter %d of %s is %v, not an ecs.Rows, Read, Write, Send, Inbox, Commands or Calls", of, i+1, name, typ.In(i)))
		}
		p := reflect.New(typ.In(i))
		params = append(params, p.Interface().(taskParam))
		args[i] = p.Elem()
	}
	return params, args
}

// Rows are the entities that the query Q finds, those of other packages too.
// The task writes the components that Q has pointers to, and reads those that it
// has values of (D130) or tags ecs:"read" (D114).
type Rows[Q HasAccess] struct {
	world WorldT
	byId  map[TypeT]any // func(WorldT, Id) (Q, bool)
}

func (r *Rows[Q]) bind(t Task, w WorldT) Task {
	r.world = w
	RunQueryRegistrations()
	lost, skipped := lostEntities[Q](w)
	if len(lost) > 0 {
		// D135. Without the rows the task would do nothing, without a word.
		panic(fmt.Sprintf("ecs: %s asks for the rows of %s, but the program was built without the global query phase, which finds them in %s: build it with gone, not with go build",
			t.Name(), typeName(reflect.TypeFor[Q]()), strings.Join(lost, ", ")))
	}
	name := shortName(typeName(reflect.TypeFor[Q]()))
	if len(skipped) > 0 { // D143
		for i, s := range skipped {
			skipped[i] = shortName(s)
		}
		t.note += " (" + name + " finds " + strings.Join(skipped, ", ") + ", but the query phase left the rows out)"
	} else if !QueryHandled[Q]() {
		t.note += " (no entity has what " + name + " asks for)"
	}
	var q Q
	return t.Uses(q)
}

func (r *Rows[Q]) begin() { r.byId = queryRowsOf[Q]() }

// lostEntities returns the names of the entity types that the world w has and Q
// finds, but that have no rows: the global query phase has not seen those of
// lost, and has left out those of skipped, for example because a package would
// import itself (D103).
//
// The phase alone knows the whole rule (gonemeta.Match). What is not certain
// here is taken for no match (hasColumn).
func lostEntities[Q any](w WorldT) (lost, skipped []string) {
	queryRegistryMu.RLock()
	defer queryRegistryMu.RUnlock()
	registerMu.Lock()
	defer registerMu.Unlock()

	rows := queryRows[reflect.TypeFor[Q]()]
	for id, typ := range registeredTypes {
		id := TypeT(id)
		if typ == nil || rows[id] != nil {
			continue
		}
		s, ok := StorageFor(w, id).(interface{ EcsDesc() *TypeDesc })
		if !ok || !queryFinds(reflect.TypeFor[Q](), s.EcsDesc()) {
			continue
		}
		if queryEntities[id] {
			skipped = append(skipped, typ.TypeName())
		} else {
			lost = append(lost, typ.TypeName())
		}
	}
	return lost, skipped
}

// queryFinds reports whether the query q finds the entity d.
func queryFinds(q reflect.Type, d *TypeDesc) bool {
	groups := map[string]bool{} // of optional fields: whether one is there
	for i := range q.NumField() {
		f := q.Field(i)
		if f.Anonymous { // Query
			continue
		}
		c, pointer := f.Type, f.Type.Kind() == reflect.Pointer
		if pointer {
			c = c.Elem()
		}
		there := slices.ContainsFunc(d.Components, func(a Access) bool { return a.Component == typeName(c) })
		optional, group, absent := queryFieldTag(f.Tag)
		switch {
		case absent:
			if there {
				return false
			}
			continue
		case pointer:
			there = there && hasColumn(d, c)
		}
		switch {
		case group != "":
			groups[group] = groups[group] || there
		case !optional && !there:
			return false
		}
	}
	for _, there := range groups {
		if !there {
			return false
		}
	}
	return true
}

// hasColumn reports whether the entity d, which has the component c, stores it:
// a pointer in a query does not find a computed one (D131). In an entity with
// computed fields a component that is embedded in another one is not certain.
func hasColumn(d *TypeDesc, c reflect.Type) bool {
	// The types of the fields are as they are written, without the path of the
	// package. The full names are in Components, which has the component of
	// every field in the same order, and the parts of these.
	name, i := typeName(c), 0
	for _, a := range d.Components {
		if a.Part {
			continue
		}
		if i < len(d.Fields) && a.Component == name {
			return !d.Fields[i].Flags.Has(FlagComputed)
		}
		i++
	}
	return !slices.ContainsFunc(d.Fields, func(f FieldDesc) bool { return f.Flags.Has(FlagComputed) })
}

// queryFieldTag returns the options of a query field that say which entities it
// finds.
func queryFieldTag(tag reflect.StructTag) (optional bool, group string, absent bool) {
	for option := range strings.SplitSeq(tag.Get("ecs"), ",") {
		name, value, _ := strings.Cut(option, ":")
		switch strings.TrimSpace(name) {
		case "optional":
			optional, group = true, strings.TrimSpace(value)
		case "absent":
			absent = true
		}
	}
	return optional, group, absent
}

// All yields every row.
func (r Rows[Q]) All() iter.Seq[Q] { return QuerySeq[Q](r.world) }

// At returns the row of the entity id, for one found through a Ref:
// rows.At(ref.Id). It returns false if the entity is gone, is not one of this
// world or does not have what Q asks for.
func (r Rows[Q]) At(id Id) (row Q, ok bool) {
	if id.IsNull() || id.IsRemote() || !id.IsAllocated() || id.GetWorld() != r.world {
		return row, false
	}
	if at, ok := r.byId[id.GetType()].(func(WorldT, Id) (Q, bool)); ok {
		return at(r.world, id.Restore())
	}
	return row, false
}

// Read is the only component C of the world, for reading: a thing there is
// one of, like the input or the settings, or what stands for a resource
// outside of the program. The task reads C.
type Read[C any] struct{ one single[C] }

func (r *Read[C]) bind(t Task, w WorldT) Task { return r.one.bind(t, w, false) }
func (r *Read[C]) begin()                     { r.one.find() }

// Get returns a copy of the component. It panics if no entity has one, or
// if several do.
func (r Read[C]) Get() C { return *r.one.get() }

// Load is Get that returns false if no entity has the component.
func (r Read[C]) Load() (c C, ok bool) {
	if p, ok := r.one.load(); ok {
		return *p, true
	}
	return c, false
}

// Write is the only component C of the world, for writing. See Read.
type Write[C any] struct{ one single[C] }

func (r *Write[C]) bind(t Task, w WorldT) Task { return r.one.bind(t, w, true) }
func (r *Write[C]) begin()                     { r.one.find() }

// Get returns the component. It panics if no entity has one, or if several
// do.
func (r Write[C]) Get() *C { return r.one.get() }

// Load is Get that returns false if no entity has the component.
func (r Write[C]) Load() (*C, bool) { return r.one.load() }

// Send is the queue of the events E of the world, to add to. The task writes
// E: events are queued in the order of the tasks.
type Send[E any] struct{ q eventQueue[E] }

func (s *Send[E]) bind(t Task, w WorldT) Task { return s.q.bind(t, w) }
func (s *Send[E]) begin()                     { s.q.find() }

// Send queues e.
func (s Send[E]) Send(e E) { s.q.events.Schedule(e) }

// Inbox is the queue of the events E of the world, to take from. The task
// writes E: it gets what the tasks above it have sent and, from the frame
// before, those below.
type Inbox[E any] struct{ q eventQueue[E] }

func (s *Inbox[E]) bind(t Task, w WorldT) Task { return s.q.bind(t, w) }
func (s *Inbox[E]) begin()                     { s.q.find() }

// All yields the queued events in order and removes them (Events.Do).
func (s Inbox[E]) All() iter.Seq[E] { return s.q.events.Do() }

// MainThread, embedded in a component, makes every task that uses the
// component run on the goroutine that calls World.Update, as OnMainThread
// does. It is for a component that stands for a window or a GPU context:
//
//	type Window struct {
//		ecs.MainThread
//		...
//	}
type MainThread struct{}

var mainThreadName = typeName(reflect.TypeFor[MainThread]())

// usesMainThread reports whether a component that b names has a MainThread.
func (b barriers) usesMainThread() bool {
	id := componentTypeNamed(mainThreadName)
	_, read := b.readPart[id]
	_, block := b.blockPart[id]
	return read || block
}

// typeName returns the full name of t, as the generated code spells it: the
// path of a package named main is "main", though a test compiles it under its
// import path.
func typeName(t reflect.Type) string {
	if strings.HasPrefix(t.String(), "main.") {
		return "main." + t.Name()
	}
	return t.PkgPath() + "." + t.Name()
}

// addType adds the barriers of the type c and of what it embeds, which the
// generator adds to those of a query (Access.Part).
func (t Task) addType(c reflect.Type, write bool) {
	t.addAccess(Access{Component: typeName(c), Write: write})
	var addParts func(c reflect.Type)
	addParts = func(c reflect.Type) {
		if c.Kind() != reflect.Struct {
			return
		}
		for i := range c.NumField() {
			if f := c.Field(i); f.Anonymous && f.Type.Kind() != reflect.Pointer && f.Type.Name() != "" {
				t.addAccess(Access{Component: typeName(f.Type), Write: write, Part: true})
				addParts(f.Type)
			}
		}
	}
	addParts(c)
}

// single finds the only component C of a world.
type single[C any] struct {
	world   WorldT
	columns []column[C]
	known   int // the number of the types that columns are made of

	c    *C
	many bool
}

// column is where the entities of one type have their C.
type column[C any] struct {
	entity  TypeT
	storage any // what base and items are of; a world made anew has another
	base    *BaseStorage
	items   *ComponentStorage[C]
}

func (s *single[C]) bind(t Task, w WorldT, write bool) Task {
	c := reflect.TypeFor[C]()
	if c.Name() == "" || c.PkgPath() == "" {
		panic(fmt.Sprintf("ecs: TaskOf: %s takes %v, which is not a component", t.Name(), c))
	}
	s.world = w
	t.addType(c, write)
	return t
}

func (s *single[C]) find() {
	s.c, s.many = nil, false
	s.findColumns()
	for i := range s.columns {
		col := &s.columns[i]
		if v := StorageFor(s.world, col.entity); v != col.storage {
			col.bind(v)
		}
		if col.items == nil {
			continue
		}
		for id := range col.base.EntityIds() {
			if s.c != nil {
				s.many = true
				return
			}
			s.c = col.items.At(col.base.Loc(id))
		}
	}
}

// findColumns makes columns of the entity types that have a C.
func (s *single[C]) findColumns() {
	registerMu.Lock()
	defer registerMu.Unlock()
	if s.known == len(registeredTypes) {
		return
	}
	s.known, s.columns = len(registeredTypes), nil
	name := typeName(reflect.TypeFor[C]())
	for id := range registeredTypes {
		if slices.ContainsFunc(componentsOf(TypeT(id)), func(a Access) bool { return !a.Part && a.Component == name }) {
			s.columns = append(s.columns, column[C]{entity: TypeT(id)})
		}
	}
}

// bind finds the components C in the generated storage v, which may be nil or
// the tombstone of one.
func (col *column[C]) bind(v any) {
	col.storage, col.base, col.items = v, nil, nil
	s, ok := v.(interface{ EcsBase() *BaseStorage })
	p := reflect.ValueOf(v)
	if !ok || p.Kind() != reflect.Pointer || p.Elem().Kind() != reflect.Struct {
		return
	}
	for _, f := range p.Elem().Fields() {
		if f.Type() == reflect.TypeFor[ComponentStorage[C]]() {
			col.base, col.items = s.EcsBase(), (*ComponentStorage[C])(f.Addr().UnsafePointer())
			return
		}
	}
}

func (s *single[C]) load() (*C, bool) {
	if s.many {
		panic(fmt.Sprintf("ecs: several entities of the world %s have a %v: take an ecs.Rows of a query", worldName(s.world), reflect.TypeFor[C]()))
	}
	return s.c, s.c != nil
}

func (s *single[C]) get() *C {
	c, ok := s.load()
	if !ok {
		panic(fmt.Sprintf("ecs: no entity of the world %s has a %v", worldName(s.world), reflect.TypeFor[C]()))
	}
	return c
}

func worldName(w WorldT) string {
	if name, ok := WorldName(w); ok {
		return shortName(name)
	}
	return fmt.Sprint(w)
}

// eventQueue finds the queue of the events E in the live instance of a world.
type eventQueue[E any] struct {
	world  WorldT
	of     any // the instance that events is of
	events *Events[E]
}

func (q *eventQueue[E]) bind(t Task, w WorldT) Task {
	e := reflect.TypeFor[E]()
	if e.Name() == "" || e.PkgPath() == "" {
		panic(fmt.Sprintf("ecs: TaskOf: %s takes %v, which is not an event", t.Name(), e))
	}
	q.world = w
	t.addAccess(Access{Component: typeName(e), Write: true})
	return t
}

func (q *eventQueue[E]) find() {
	w := WorldInstance(q.world)
	if w != nil && w == q.of {
		return
	}
	q.of, q.events = w, nil
	if p := reflect.ValueOf(w); p.Kind() == reflect.Pointer && p.Elem().Kind() == reflect.Struct {
		for _, f := range p.Elem().Fields() {
			if f.Type() == reflect.TypeFor[Events[E]]() {
				q.events = (*Events[E])(f.Addr().UnsafePointer())
				return
			}
		}
	}
	q.of = nil
	panic(fmt.Sprintf("ecs: the world %s does not list the event %v, or is not alive", worldName(q.world), reflect.TypeFor[E]()))
}
