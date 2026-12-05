// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"sync"
)

// MigrationFunc decodes one old storage section. into is a pointer to the
// current generated DTO slice (for example *[]PositionDto); the function
// decodes the old DTO shape with dec and writes the current values through
// into. fromVersion is the version recorded in the save.
//
// A migration is registered for a type name (the same full name as in
// TypeDesc.Name); Load calls it instead of dec.Decode when the saved version
// is older than the current one. The generated storage section is still read
// by DecodeMigrated, so the migration must consume exactly one gob value.
type MigrationFunc func(dec Decoder, fromVersion int, into any) error

var (
	migrationMu sync.RWMutex
	migrations  = map[string]MigrationFunc{}

	loadSchemaMu sync.Mutex
	loadSchema   *Schema // set for the duration of Load
)

// RegisterMigration registers a forward migration for typeName. Registering
// twice replaces the previous function. It is meant to be called from init.
func RegisterMigration(typeName string, fn MigrationFunc) {
	migrationMu.Lock()
	migrations[typeName] = fn
	migrationMu.Unlock()
}

// HasMigration reports whether a forward migration is registered for typeName.
func HasMigration(typeName string) bool {
	migrationMu.RLock()
	_, ok := migrations[typeName]
	migrationMu.RUnlock()
	return ok
}

// DecodeMigrated decodes one saved value into into, applying a registered
// migration when the save's type version is older. It is called by generated
// storage code; a direct storage Load without a save schema decodes normally.
func DecodeMigrated(dec Decoder, typeName string, into any) error {
	loadSchemaMu.Lock()
	saved := loadSchema
	loadSchemaMu.Unlock()
	if saved == nil {
		return dec.Decode(into)
	}
	old, ok := saved.Types[typeName]
	if !ok {
		return fmt.Errorf("%w: the save has no type %s", ErrInvalidSave, typeName)
	}
	cur, ok := CurrentSchema().Types[typeName]
	if !ok {
		return fmt.Errorf("%w: type %s is not registered", ErrInvalidSave, typeName)
	}
	if old.Version == cur.Version {
		return dec.Decode(into)
	}
	if old.Version > cur.Version {
		return fmt.Errorf("%w: save is newer than this build for %s", ErrInvalidSave, typeName)
	}
	migrationMu.RLock()
	fn := migrations[typeName]
	migrationMu.RUnlock()
	if fn == nil {
		return &MigrationNeeded{Types: []string{typeName}}
	}
	return fn(dec, old.Version, into)
}

// setLoadSchema installs s for the duration of Load and returns the previous
// value. Load is not concurrent with another Load: a save's schema is the
// context of the generated DecodeMigrated calls in its storage sections.
func setLoadSchema(s *Schema) *Schema {
	loadSchemaMu.Lock()
	prev := loadSchema
	loadSchema = s
	loadSchemaMu.Unlock()
	return prev
}

// SkipMigrated consumes the section of a saved component that no longer
// exists in the current build. A registered migration decodes the old DTO
// and discards it (into is nil); without one the save cannot be read.
func SkipMigrated(dec Decoder, typeName string) error {
	loadSchemaMu.Lock()
	saved := loadSchema
	loadSchemaMu.Unlock()
	from := 0
	if saved != nil {
		old, ok := saved.Types[typeName]
		if !ok {
			return fmt.Errorf("%w: the save has no type %s", ErrInvalidSave, typeName)
		}
		from = old.Version
	}
	migrationMu.RLock()
	fn := migrations[typeName]
	migrationMu.RUnlock()
	if fn == nil {
		return &MigrationNeeded{Types: []string{typeName}}
	}
	return fn(dec, from, nil)
}
