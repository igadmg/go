// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"errors"
	"reflect"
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
	// in data order (format 6). A component added to the entity after the
	// save has no entry and stays zero; a saved component missing from the
	// current storage is an invalid save.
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

type storageKey struct {
	world WorldT
	typ   TypeT
}

var (
	storageByWorldType sync.Map // storageKey -> storage instance or deadStorage
	storageByType      sync.Map // TypeT -> last storage instance or deadStorage
)

// storageTables is the hot read path: world -> dense TypeT-indexed table.
// Type ids are allocated sequentially, so this is a slice read instead of a
// sync.Map hash lookup. Readers take no lock, so a table is never modified
// once published: writers (registration/unregistration, only when a world is
// made or destroyed) publish a modified copy under storageTableMu.
var (
	storageTableMu sync.Mutex
	storageTables  [MaxWorlds]atomic.Pointer[[]any]
)

func storeStorageDense(world WorldT, typ TypeT, v any) {
	if int(world) >= MaxWorlds || typ == InvalidType {
		return
	}
	storageTableMu.Lock()
	defer storageTableMu.Unlock()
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

func loadStorageDense(world WorldT, typ TypeT) any {
	if int(world) >= MaxWorlds || typ == InvalidType {
		return nil
	}
	p := storageTables[world].Load()
	if p == nil || int(typ) >= len(*p) {
		return nil
	}
	return (*p)[typ]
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

// sameStorage reports whether a and b are the same value. Storages are
// normally pointers; reflect keeps UnregisterStorage from panicking on a
// hypothetical uncomparable value storage.
func sameStorage(a, b any) bool {
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	if !va.IsValid() || !vb.IsValid() || va.Type() != vb.Type() || !va.Comparable() {
		return false
	}
	return va.Interface() == vb.Interface()
}

// RegisterStorage makes a storage discoverable from a saved reference when
// the reference's storage pointer is not serialized. The world is part of the
// key, so different worlds can register the same type; a world id has at most
// one live instance (D48).
func RegisterStorage(world WorldT, v any) {
	s, ok := v.(HasTypeId)
	if !ok {
		return
	}
	key := storageKey{world: world, typ: s.TypeId()}
	if prev, ok := storageByWorldType.Load(key); ok {
		if dead, ok := prev.(deadStorage); ok && dead.ids != nil {
			if b, ok := v.(interface{ EcsBase() *BaseStorage }); ok {
				b.EcsBase().inheritIds(dead.ids)
			}
		}
	}
	storageByWorldType.Store(key, v)
	storageByType.Store(s.TypeId(), v)
	storeStorageDense(world, s.TypeId(), v)
}

// StorageFor returns the storage for (world, type).
func StorageFor(world WorldT, typ TypeT) any {
	if v := loadStorageDense(world, typ); v != nil {
		return v
	}
	v, _ := storageByWorldType.Load(storageKey{world: world, typ: typ})
	return v
}

// UnregisterStorage drops the (world, type) binding if it still points to v,
// and leaves a deadStorage tombstone in its place. The generator calls it
// from the world's Destroy, after the storages are reset.
func UnregisterStorage(world WorldT, typ TypeT, v any) {
	key := storageKey{world: world, typ: typ}
	if cur, ok := storageByWorldType.Load(key); ok && sameStorage(cur, v) {
		storeStorageDense(world, typ, nil)
		dead := deadStorage{}
		if b, ok := v.(interface{ EcsBase() *BaseStorage }); ok && b.EcsBase() != nil {
			dead.ids = b.EcsBase().freedCopy()
		}
		storageByWorldType.Store(key, dead)
	}
	if cur, ok := storageByType.Load(typ); ok && sameStorage(cur, v) {
		storageByType.Store(typ, deadStorage{})
	}
}

// StorageByType returns the last registered storage for a type, regardless of
// world. Kept as a compatibility fallback for single-world code.
func StorageByType(t TypeT) any {
	v, _ := storageByType.Load(t)
	return v
}
