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

func (sleepThing) OnStore()           { sleepCalls = append(sleepCalls, "OnStore") }
func (sleepThing) OnRestore()         { sleepCalls = append(sleepCalls, "OnRestore") }
func (sleepThing) DisposeTransient()  { sleepCalls = append(sleepCalls, "DisposeTransient") }
func (sleepThing) DisposePersistent() { sleepCalls = append(sleepCalls, "DisposePersistent") }
func (sleepThing) OnDispose()         { sleepCalls = append(sleepCalls, "OnDispose") }

// A sleeping entity (D89: owned by a screen pushed down the stack) is
// released by Dispose: only its persistent part is left, its transient part
// went with Store. Before D89 a stored ref was not released at all, and the
// views of a screen freed while it slept leaked.
func TestDisposeReleasesStoredEntity(t *testing.T) {
	s := newStaleStorage(t, 7101, 3)

	sleepCalls = nil
	r := MakeRef[sleepThing](s.ForgeId())
	r.Store()
	if !r.Id.IsStored() {
		t.Fatal("Store did not mark the ref stored")
	}
	live := r
	r = r.Dispose()

	want := []string{"OnStore", "DisposeTransient", "DisposePersistent"}
	if !equalCalls(sleepCalls, want) {
		t.Fatalf("calls = %v, want %v", sleepCalls, want)
	}
	if !r.Id.IsNull() {
		t.Errorf("Dispose returned %v, want the null ref", r.Id)
	}
	if live.IsValid() {
		t.Error("the stored entity was not released")
	}

	// Awake, Dispose runs the whole OnDispose.
	sleepCalls = nil
	r = MakeRef[sleepThing](s.ForgeId())
	live = r
	r.Dispose()
	if want := []string{"OnDispose"}; !equalCalls(sleepCalls, want) {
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

func (e needsEntity) OnStore()                      { e.hook() }
func (e needsEntity) OnRestore()                    { e.hook() }
func (e needsEntity) DisposeTransient()             { e.hook() }
func (e needsEntity) ConstructTransient(ReentrySet) { e.hook() }
func (e needsEntity) InitTransient(ReentrySet)      { e.hook() }

// Store and Restore of a ref whose entity is gone run no hook and leave the
// null ref, as Dispose does (R81).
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

// pairThing owns another entity and releases it in its OnDispose.
type pairThing struct {
	staleThing
	id Id
}

var pairOf map[Id]Ref[pairThing]

func (pairThing) EcsLoad(id Id) (pairThing, bool) {
	t, ok := staleThing{}.EcsLoad(id)
	return pairThing{t, id}, ok
}

func (p pairThing) OnDispose() {
	sleepCalls = append(sleepCalls, "OnDispose")
	if len(sleepCalls) > 100 {
		panic("OnDispose does not end")
	}
	pairOf[p.id].Dispose()
}

// Two entities that own each other are released once each: Dispose of one
// called Dispose of the other and back without an end (R91).
func TestDisposeOfMutualOwners(t *testing.T) {
	s := newStaleStorage(t, 7101, 3)
	sleepCalls = nil
	a, b := MakeRef[pairThing](s.ForgeId()), MakeRef[pairThing](s.ForgeId())
	pairOf = map[Id]Ref[pairThing]{a.Id: b, b.Id: a}

	a.Dispose()
	if want := []string{"OnDispose", "OnDispose"}; !equalCalls(sleepCalls, want) {
		t.Fatalf("calls = %v, want %v", sleepCalls, want)
	}
	if a.IsValid() || b.IsValid() {
		t.Error("an entity of the pair was not released")
	}
}

// An OnDispose that panics leaves the entity as it was: it can be released again.
func TestDisposeAfterPanic(t *testing.T) {
	s := newStaleStorage(t, 7101, 3)
	sleepCalls = make([]string, 100)
	a := MakeRef[pairThing](s.ForgeId())
	pairOf = nil
	wantPanic(t, "Dispose", func() { a.Dispose() })
	sleepCalls = nil
	a.Dispose()
	if a.IsValid() || len(sleepCalls) != 1 {
		t.Errorf("after a panic Dispose released nothing: calls %v", sleepCalls)
	}
}
