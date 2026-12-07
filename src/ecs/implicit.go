// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"slices"
	"sync"
)

// WorldStorage is the part of a generated entity storage a world needs to
// own it: bind it to the world, reset it, save and load it.
type WorldStorage interface {
	TypeId() TypeT
	TypeName() string
	SetWorld(world WorldT)
	Reset()
	EcsSaveStorage() SaveStorage
	EcsPack(filter *SaveFilter)
	SaveFiltered(enc Encoder, filter *SaveFilter) error
	EcsLoadPrepareNamed(dec Decoder, remap *IdRemap, saved SaveStorage) (func(), error)
}

var (
	// storageFactories makes a new storage of a concrete entity type,
	// indexed by TypeT. Guarded by registerMu, like the type registry.
	storageFactories []func() WorldStorage

	implicitMu sync.Mutex
	// implicitStorages are the storages a live world made for the entity
	// types it does not declare, sorted by type name.
	implicitStorages [MaxWorlds][]WorldStorage
)

// RegisterStorageFactory records how to make a storage of the entity type t.
// The generated RegisterWorld calls it for every concrete entity of its
// package, after RegisterPackage has assigned t.Id.
func RegisterStorageFactory(t *TypeId, f func() WorldStorage) {
	if t == nil || t.Id == InvalidType || f == nil {
		return
	}
	registerMu.Lock()
	defer registerMu.Unlock()
	if int(t.Id) >= len(storageFactories) {
		storageFactories = append(storageFactories, make([]func() WorldStorage, int(t.Id)+1-len(storageFactories))...)
	}
	storageFactories[t.Id] = f
}

// MakeImplicitStorages gives the world a storage of every registered entity
// type it does not declare, so an entity of any type can live in it (an
// entity made by gog for a member of a declared one, say). New<World> calls
// it once, after binding its declared storages: storages are registered only
// when a world is made, never on the Make path. The storages belong to the
// world: they are saved, loaded and destroyed with it.
//
// Types registered after the world was made (a package initialized later)
// get no storage in it.
func MakeImplicitStorages(world WorldT, declared ...TypeT) {
	if int(world) >= MaxWorlds {
		return
	}
	registerMu.Lock()
	factories := slices.Clone(storageFactories)
	registerMu.Unlock()

	var made []WorldStorage
	for typ, f := range factories {
		if f == nil || slices.Contains(declared, TypeT(typ)) {
			continue
		}
		s := f()
		s.SetWorld(world)
		made = append(made, s)
	}
	// Save order: by type name, which is stable across builds, unlike type
	// ids (they follow package init order).
	slices.SortFunc(made, func(a, b WorldStorage) int {
		if a.TypeName() < b.TypeName() {
			return -1
		} else if a.TypeName() > b.TypeName() {
			return 1
		}
		return 0
	})

	implicitMu.Lock()
	defer implicitMu.Unlock()
	implicitStorages[world] = made
}

// ImplicitStorages returns the storages MakeImplicitStorages made for the
// live world, sorted by type name. The slice must not be modified.
func ImplicitStorages(world WorldT) []WorldStorage {
	if int(world) >= MaxWorlds {
		return nil
	}
	implicitMu.Lock()
	defer implicitMu.Unlock()
	return implicitStorages[world]
}

// ImplicitStorageNamed returns the implicit storage of the world whose
// SaveStorage name is name, or nil.
func ImplicitStorageNamed(world WorldT, name string) WorldStorage {
	for _, s := range ImplicitStorages(world) {
		if s.TypeName() == name {
			return s
		}
	}
	return nil
}

// DestroyImplicitStorages resets and unregisters the implicit storages of
// the world. The generated Destroy calls it after releasing the world.
func DestroyImplicitStorages(world WorldT) {
	if int(world) >= MaxWorlds {
		return
	}
	implicitMu.Lock()
	storages := implicitStorages[world]
	implicitStorages[world] = nil
	implicitMu.Unlock()
	for _, s := range storages {
		s.Reset()
		UnregisterStorage(world, s.TypeId(), s)
	}
}
