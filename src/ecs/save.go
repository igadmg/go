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
type SaveHeader struct {
	Format   int
	Schema   SchemaHeader
	Storages []SaveStorage
}

// SavedSchema reconstructs the schema carried by the header.
func (h SaveHeader) SavedSchema() Schema {
	s := Schema{Format: h.Schema.Format, Hash: h.Schema.Hash, Types: make(map[string]TypeSchema, len(h.Schema.Types))}
	for _, ts := range h.Schema.Types {
		s.Types[ts.Name] = ts
	}
	return s
}

var storageByType sync.Map // TypeT -> storage instance

// RegisterStorage makes a storage discoverable from a saved reference when
// the reference's storage pointer is not serialized.
func RegisterStorage(v any) {
	if s, ok := v.(HasTypeId); ok {
		storageByType.Store(s.TypeId(), v)
	}
}

// StorageByType returns the last registered storage for a type.
func StorageByType(t TypeT) any {
	v, _ := storageByType.Load(t)
	return v
}
