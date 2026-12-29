// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

// Encoder is the subset of gobex.Encoder used by generated Save methods.
type Encoder interface {
	Encode(v any) error
}

// Decoder is the subset of gobex.Decoder used by generated Load methods.
type Decoder interface {
	Decode(v any) error
}

var ErrInvalidSave = errors.New("ecs: invalid save data")

// SaveStorage is one storage entry in the save header.
type SaveStorage struct {
	Name    string
	Version int
	Hash    [16]byte
	// Components are the full names of the saved component DTO sections,
	// in data order. A component added to the entity after the save has no
	// entry and stays zero; the section of a saved component that the
	// entity no longer has goes to its migration, and without one Load
	// returns MigrationNeeded (SkipMigrated, D110).
	Components []string
}

// SaveHeader precedes storage data in a save file written by Save.
//
// Types is the name->id table of every type of the process that wrote the
// save; Worlds lists only the saved worlds, in data order, with their ids in
// that process. Ids in the storage data keep their numeric type and world
// bits; the loader re-maps them by name with NewIdRemap. Ids of worlds that
// were not saved are written as InvalidId.
type SaveHeader struct {
	Format int
	Schema SchemaHeader
	Types  []SaveTypeId
	Worlds []SaveWorld
}

// IdRemap returns the mapping from the ids stored in the save to the ids of
// the running process.
func (h SaveHeader) IdRemap() *IdRemap {
	worlds := make([]SaveWorldId, len(h.Worlds))
	for i, w := range h.Worlds {
		worlds[i] = SaveWorldId{Name: w.Name, Id: w.Id}
	}
	return NewIdRemap(h.Types, worlds)
}

// SavedSchema reconstructs the schema carried by the header.
func (h SaveHeader) SavedSchema() Schema {
	s := Schema{Format: h.Schema.Format, Hash: h.Schema.Hash, Types: make(map[string]TypeSchema, len(h.Schema.Types))}
	for _, ts := range h.Schema.Types {
		s.Types[ts.Name] = ts
	}
	return s
}

// storageKey names one storage: a type in a world.
type storageKey struct {
	world WorldT
	typ   TypeT
}

// storageTables is the storage registry: world -> TypeT-indexed table of
// the registered storage instances and deadStorage tombstones. Type ids are
// allocated sequentially and world ids are below MaxWorlds (RegisterWorld),
// so a lookup is two slice reads. Readers take no lock, so a table is never
// modified once published: writers (registration/unregistration, only when a
// world is made or destroyed) publish a modified copy under storageTableMu.
var (
	storageTableMu sync.Mutex
	storageTables  [MaxWorlds]atomic.Pointer[[]any]
)

// storeStorage publishes v as the entry of (world, typ); storageTableMu must
// be held.
func storeStorage(world WorldT, typ TypeT, v any) {
	if int(world) >= MaxWorlds || typ == InvalidType {
		return
	}
	p := storageTables[world].Load()
	var old []any
	if p != nil {
		old = *p
	}
	table := make([]any, max(len(old), int(typ)+1))
	copy(table, old)
	table[typ] = v
	storageTables[world].Store(&table)
}

// StorageFor returns the storage for (world, type): the registered instance,
// a deadStorage tombstone if its world was destroyed, or nil. A new world of that
// name still has the tombstones of the storages it does not declare, so assert
// what the storage is to do, not just that there is one. It is small enough to
// inline into the generated EcsLoad.
func StorageFor(world WorldT, typ TypeT) any {
	if uint(world) >= MaxWorlds {
		return nil
	}
	p := storageTables[world].Load()
	if p == nil || uint(typ) >= uint(len(*p)) {
		return nil
	}
	return (*p)[typ]
}

// DestroyStorages resets and unregisters the storages that are still registered
// for world: those that <Item>StorageInOrCreate or SetWorld bound to it, which it
// does not declare. The generated Destroy calls it after its own ones. They
// would outlive the world otherwise, and the next one of its name would start
// with their entities (D146).
func DestroyStorages(world WorldT) {
	if uint(world) >= MaxWorlds {
		return
	}
	p := storageTables[world].Load()
	if p == nil {
		return
	}
	for typ, v := range *p {
		if v == nil {
			continue
		}
		if _, dead := v.(deadStorage); dead {
			continue
		}
		if s, ok := v.(interface{ Reset() }); ok {
			s.Reset()
		}
		UnregisterStorage(world, TypeT(typ), v)
	}
}

// forEachStorage calls f for every registered entry, tombstones included.
func forEachStorage(f func(v any)) {
	for w := range storageTables {
		p := storageTables[w].Load()
		if p == nil {
			continue
		}
		for _, v := range *p {
			if v != nil {
				f(v)
			}
		}
	}
}

// deadStorage is the tombstone of a (world, type) whose world was destroyed.
// It must stay registered: isCurrentId would otherwise treat a store-less
// reference to the destroyed world as a hand-made id and accept it.
//
// It also keeps the id state of the destroyed storage, every entity freed:
// a new instance of the world inherits it (RegisterStorage), so its first
// entities do not get the numbers and generations of refs into the old one.
type deadStorage struct{ ids *BaseStorage }

func (deadStorage) IsCurrent(Id) bool { return false }

// RegisterStorage makes a storage discoverable from a saved reference when
// the reference's storage pointer is not serialized. The world is part of the
// key, so different worlds can register the same type; a world id has at most
// one live instance (D48).
//
// A world id at or above MaxWorlds is not one RegisterWorld gives out and
// panics: the storage would stay unregistered while its ids carried that
// world (R39). A storage of a type that is not registered yet (InvalidType)
// is not registered either.
func RegisterStorage(world WorldT, v any) {
	if uint(world) >= MaxWorlds {
		panic(fmt.Sprintf("ecs: RegisterStorage: world %d is not below MaxWorlds (%d)", world, MaxWorlds))
	}
	s, ok := v.(HasTypeId)
	if !ok {
		return
	}
	typ := s.TypeId()
	storageTableMu.Lock()
	defer storageTableMu.Unlock()
	if dead, ok := StorageFor(world, typ).(deadStorage); ok && dead.ids != nil {
		if b, ok := v.(interface{ EcsBase() *BaseStorage }); ok {
			b.EcsBase().inheritIds(dead.ids)
		}
	}
	storeStorage(world, typ, v)
}

// UnregisterStorage replaces the (world, type) entry with a deadStorage
// tombstone if it still points to v. The generator calls it from the world's
// Destroy, after the storages are reset.
func UnregisterStorage(world WorldT, typ TypeT, v any) {
	storageTableMu.Lock()
	defer storageTableMu.Unlock()
	// Registered storages are pointers and tombstones are comparable structs,
	// so comparing the interfaces never meets an uncomparable value.
	if cur := StorageFor(world, typ); cur == nil || cur != v {
		return
	}
	dead := deadStorage{}
	if b, ok := v.(interface{ EcsBase() *BaseStorage }); ok && b.EcsBase() != nil {
		dead.ids = b.EcsBase().freedCopy()
	}
	storeStorage(world, typ, dead)
}
