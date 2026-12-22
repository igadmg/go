// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "testing"

// sleepCalls records the lifecycle calls of sleepThing, in order.
var sleepCalls []string

// sleepThing is an entity with split release passes, as gog generates them
// for an entity with a transient and a persistent part.
type sleepThing struct{ staleThing }

func (sleepThing) EcsLoad(id Id) (sleepThing, bool) {
	t, ok := staleThing{}.EcsLoad(id)
	return sleepThing{t}, ok
}

func (sleepThing) Store()           { sleepCalls = append(sleepCalls, "Store") }
func (sleepThing) Restore()         { sleepCalls = append(sleepCalls, "Restore") }
func (sleepThing) DeferTransient()  { sleepCalls = append(sleepCalls, "DeferTransient") }
func (sleepThing) DeferPersistent() { sleepCalls = append(sleepCalls, "DeferPersistent") }
func (sleepThing) Defer()           { sleepCalls = append(sleepCalls, "Defer") }

// A sleeping entity (D89: owned by a screen pushed down the stack) is
// released by Defer: only its persistent part is left, its transient part
// went with Store. Before D89 a stored ref was not released at all, and the
// views of a screen freed while it slept leaked.
func TestDeferReleasesStoredEntity(t *testing.T) {
	s := newStaleStorage(t, 7101, 3)

	sleepCalls = nil
	r := MakeRef[sleepThing](s.ForgeId())
	r.Store()
	if !r.Id.IsStored() {
		t.Fatal("Store did not mark the ref stored")
	}
	live := r
	r = r.Defer()

	want := []string{"Store", "DeferTransient", "DeferPersistent"}
	if !equalCalls(sleepCalls, want) {
		t.Fatalf("calls = %v, want %v", sleepCalls, want)
	}
	if !r.Id.IsNull() {
		t.Errorf("Defer returned %v, want the null ref", r.Id)
	}
	if live.IsValid() {
		t.Error("the stored entity was not released")
	}

	// Awake, Defer runs the whole Defer.
	sleepCalls = nil
	r = MakeRef[sleepThing](s.ForgeId())
	live = r
	r.Defer()
	if want := []string{"Defer"}; !equalCalls(sleepCalls, want) {
		t.Fatalf("calls = %v, want %v", sleepCalls, want)
	}
	if live.IsValid() {
		t.Error("the entity was not released")
	}
}

func equalCalls(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// needsEntity panics in every hook on the zero value, as generated hooks do
// on an entity without components.
type needsEntity struct{ staleThing }

func (needsEntity) EcsLoad(id Id) (needsEntity, bool) {
	t, ok := staleThing{}.EcsLoad(id)
	return needsEntity{t}, ok
}

func (e needsEntity) hook() {
	if e.n == 0 {
		panic("a lifecycle hook got no entity")
	}
}

func (e needsEntity) Store()                        { e.hook() }
func (e needsEntity) Restore()                      { e.hook() }
func (e needsEntity) DeferTransient()               { e.hook() }
func (e needsEntity) ConstructTransient(ReentrySet) { e.hook() }
func (e needsEntity) InitTransient(ReentrySet)      { e.hook() }

// Store and Restore of a ref whose entity is gone run no hook and leave the
// null ref, as Defer does (R81).
func TestStoreRestoreStaleRef(t *testing.T) {
	s := newStaleStorage(t, 7102, 3)

	r := MakeRef[needsEntity](s.ForgeId())
	r.Store()
	s.Free(r.Id.Restore())
	r.Restore()
	if !r.Id.IsNull() {
		t.Errorf("Restore of a freed entity left %v, want the null ref", r.Id)
	}

	r = MakeRef[needsEntity](s.ForgeId())
	s.Free(r.Id)
	r.Store()
	if !r.Id.IsNull() {
		t.Errorf("Store of a freed entity left %v, want the null ref", r.Id)
	}

	// The entity of a remote ref lives elsewhere: nothing to put to sleep.
	remote := MakeRef[needsEntity](MakeIdGenWorld(5, 7102, 3, 1, 0).Allocate().SetRemote(true))
	want := remote
	remote.Store()
	if remote != want {
		t.Errorf("Store changed the remote ref %v to %v", want.Id, remote.Id)
	}
}

// Enum yields loaded entities only: a remote ref and a ref whose storage is
// not registered are valid but have no entity here (R86).
func TestEnumSkipsRefsWithoutEntity(t *testing.T) {
	s := newStaleStorage(t, 7103, 3)
	live := MakeRef[staleThing](s.ForgeId())
	refs := []Ref[staleThing]{
		MakeRef[staleThing](MakeIdGenWorld(5, 7103, 3, 1, 0).Allocate().SetRemote(true)),
		live,
		MakeRef[staleThing](MakeIdGenWorld(5, 7104, 3, 1, 0).Allocate()),
	}
	n := 0
	for e := range Enum(refs) {
		n++
		if e != live.Get() {
			t.Errorf("Enum yields %+v, want only the live entity", e)
		}
	}
	if n != 1 {
		t.Errorf("Enum yields %d entities, want 1", n)
	}
}

// pairThing owns another entity and releases it in its Defer.
type pairThing struct {
	staleThing
	id Id
}

var pairOf map[Id]Ref[pairThing]

func (pairThing) EcsLoad(id Id) (pairThing, bool) {
	t, ok := staleThing{}.EcsLoad(id)
	return pairThing{t, id}, ok
}

func (p pairThing) Defer() {
	sleepCalls = append(sleepCalls, "Defer")
	if len(sleepCalls) > 100 {
		panic("Defer does not end")
	}
	pairOf[p.id].Defer()
}

// Two entities that own each other are released once each: Defer of one
// called Defer of the other and back without an end (R91).
func TestDeferOfMutualOwners(t *testing.T) {
	s := newStaleStorage(t, 7101, 3)
	sleepCalls = nil
	a, b := MakeRef[pairThing](s.ForgeId()), MakeRef[pairThing](s.ForgeId())
	pairOf = map[Id]Ref[pairThing]{a.Id: b, b.Id: a}

	a.Defer()
	if want := []string{"Defer", "Defer"}; !equalCalls(sleepCalls, want) {
		t.Fatalf("calls = %v, want %v", sleepCalls, want)
	}
	if a.IsValid() || b.IsValid() {
		t.Error("an entity of the pair was not released")
	}
}

// A Defer that panics leaves the entity as it was: it can be released again.
func TestDeferAfterPanic(t *testing.T) {
	s := newStaleStorage(t, 7101, 3)
	sleepCalls = make([]string, 100)
	a := MakeRef[pairThing](s.ForgeId())
	pairOf = nil
	wantPanic(t, "Defer", func() { a.Defer() })
	sleepCalls = nil
	a.Defer()
	if a.IsValid() || len(sleepCalls) != 1 {
		t.Errorf("after a panic Defer released nothing: calls %v", sleepCalls)
	}
}
