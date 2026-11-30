// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"errors"
	"sync"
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
}

// SaveHeader precedes storage data in a save file.
//
// Types and Worlds are the name->id tables of the process that wrote the
// save. Ids in the storage data keep their numeric type and world bits; the
// loader re-maps them by name with NewIdRemap.
type SaveHeader struct {
	Format   int
	Schema   SchemaHeader
	Storages []SaveStorage
	Types    []SaveTypeId
	Worlds   []SaveWorldId
}

// IdRemap returns the mapping from the ids stored in the save to the ids of
// the running process.
func (h SaveHeader) IdRemap() *IdRemap {
	return NewIdRemap(h.Types, h.Worlds)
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
	storageByWorldType sync.Map // storageKey -> storage instance
	storageByType      sync.Map // TypeT -> last storage instance
)

// RegisterStorage makes a storage discoverable from a saved reference when
// the reference's storage pointer is not serialized. The world is part of the
// key, so several worlds can register the same type.
func RegisterStorage(world WorldT, v any) {
	s, ok := v.(HasTypeId)
	if !ok {
		return
	}
	storageByWorldType.Store(storageKey{world: world, typ: s.TypeId()}, v)
	storageByType.Store(s.TypeId(), v)
}

// StorageFor returns the storage for (world, type).
func StorageFor(world WorldT, typ TypeT) any {
	v, _ := storageByWorldType.Load(storageKey{world: world, typ: typ})
	return v
}

// StorageByType returns the last registered storage for a type, regardless of
// world. Kept as a compatibility fallback for single-world code.
func StorageByType(t TypeT) any {
	v, _ := storageByType.Load(t)
	return v
}
