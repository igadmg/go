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
