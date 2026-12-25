// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "testing"

type interfaceTestEntity struct{ n int }

func (e interfaceTestEntity) Marker() int { return e.n }

type interfaceTestStorage struct {
	*BaseStorage
}

func (interfaceTestStorage) TypeName() string { return "ecs.interfaceTest" }

func (s interfaceTestStorage) EcsItems() func(yield func(Id, any) bool) {
	return func(yield func(Id, any) bool) {
		for id := range s.EntityIds() {
			if !yield(id, interfaceTestEntity{n: id.GetIndex()}) {
				return
			}
		}
	}
}

func newInterfaceTestStorage(t *testing.T, typ TypeT, world WorldT) interfaceTestStorage {
	t.Helper()
	b := MakeBaseStorageWorld(typ, world)
	s := interfaceTestStorage{&b}
	RegisterStorage(world, s)
	t.Cleanup(func() {
		storageTableMu.Lock()
		defer storageTableMu.Unlock()
		storeStorage(world, typ, nil)
	})
	return s
}

func TestInterfaceFindsEntityByInterface(t *testing.T) {
	s := newInterfaceTestStorage(t, 7301, 4)
	id := s.ForgeId()

	got, ok := Interface[interface {
		Marker() int
	}](id)
	if !ok || got.Marker() != id.GetIndex() {
		t.Fatalf("Interface = %+v, %v; want index %d", got, ok, id.GetIndex())
	}

	if _, ok := Interface[interface{ Other() }](id); ok {
		t.Fatal("Interface accepted an interface the entity does not implement")
	}
}

func TestInterfaceChecksId(t *testing.T) {
	s := newInterfaceTestStorage(t, 7302, 5)
	id := s.ForgeId()

	if _, ok := Interface[interfaceTestEntity](id.Store()); !ok {
		t.Fatal("Interface did not find the entity by a stored id")
	}

	s.Free(id)
	if _, ok := Interface[interfaceTestEntity](id); ok {
		t.Fatal("Interface found a freed entity")
	}

	reused := s.ForgeId()
	if used, ok := Interface[interfaceTestEntity](id); ok {
		t.Fatalf("Interface found a stale id as %+v", used)
	}
	if _, ok := Interface[interfaceTestEntity](reused); !ok {
		t.Fatal("Interface did not find the reused slot by its new id")
	}
}

func TestInterfaceNeedsStorage(t *testing.T) {
	id := MakeIdGenWorld(1, 7303, 5, 0, 1).Allocate()
	if _, ok := Interface[interfaceTestEntity](id); ok {
		t.Fatal("Interface found an entity without a storage")
	}
}
