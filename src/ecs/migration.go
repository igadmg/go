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
// is older than the current one. The section is one gob value: a migration
// reads it with one dec.Decode, or not at all, and then it is skipped (D110).
//
// For a component the entity no longer has into is nil, and the migration may
// be empty: it says that the saved data is dropped on purpose.
type MigrationFunc func(dec Decoder, fromVersion int, into any) error

// readDecoder notes whether a migration has read its section.
type readDecoder struct {
	Decoder
	read bool
}

func (d *readDecoder) Decode(v any) error {
	d.read = true
	return d.Decoder.Decode(v)
}

// migrate calls fn for the next section of dec and skips the section if fn
// did not read it: otherwise the next one would be read from its data.
func migrate(fn MigrationFunc, dec Decoder, fromVersion int, into any) error {
	d := &readDecoder{Decoder: dec}
	if err := fn(d, fromVersion, into); err != nil {
		return err
	}
	if !d.read {
		return dec.Decode(nil)
	}
	return nil
}

var (
	migrationMu sync.RWMutex
	migrations  = map[string]MigrationFunc{}

	loadSchemaMu sync.Mutex
	loadSchema   *loadSchemas // set for the duration of Load
)

// loadSchemas are the schemas a Load compares: of the save and of the
// program. The second one is built once per Load, not once per component
// section (R90).
type loadSchemas struct {
	saved, cur Schema
}

func newLoadSchemas(saved Schema) *loadSchemas {
	return &loadSchemas{saved: saved, cur: CurrentSchema()}
}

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
	load := loadSchema
	loadSchemaMu.Unlock()
	if load == nil {
		return dec.Decode(into)
	}
	old, ok := load.saved.Types[typeName]
	if !ok {
		return fmt.Errorf("%w: the save has no type %s", ErrInvalidSave, typeName)
	}
	cur, ok := load.cur.Types[typeName]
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
	return migrate(fn, dec, old.Version, into)
}

// setLoadSchema installs s for the duration of Load and returns the previous
// value. Load is not concurrent with another Load: the schemas are the
// context of the generated DecodeMigrated calls in its storage sections.
func setLoadSchema(s *loadSchemas) *loadSchemas {
	loadSchemaMu.Lock()
	prev := loadSchema
	loadSchema = s
	loadSchemaMu.Unlock()
	return prev
}

// SkipMigrated consumes the section of a saved component that no longer
// exists in the current build. Its registered migration is called with a nil
// into and may be empty; without one the save is not loaded, so that the data
// of a renamed component is not lost silently (D110).
func SkipMigrated(dec Decoder, typeName string) error {
	loadSchemaMu.Lock()
	load := loadSchema
	loadSchemaMu.Unlock()
	from := 0
	if load != nil {
		old, ok := load.saved.Types[typeName]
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
	return migrate(fn, dec, from, nil)
}

// removedStorages are the entity types removed from the program whose saved
// data Load drops (RegisterRemovedStorage); removedIn, per world name, the
// types removed from one world only (RegisterRemovedStorageIn).
var (
	removedStorages = map[string]bool{}
	removedIn       = map[string]map[string]bool{}
)

// RegisterRemovedStorage declares that the entity type typeName (the full
// name, as in SaveStorage.Name) was removed from the program: Load skips
// its section in an older save instead of failing, and a ref to one of its
// entities loads as InvalidId. Without it such a save is not loaded: a
// renamed type would otherwise lose its data silently. It covers only a
// type the program no longer has: a type that moved to another world is
// dropped from its old world with RegisterRemovedStorageIn (D78). It is
// meant to be called from init.
func RegisterRemovedStorage(typeName string) {
	migrationMu.Lock()
	removedStorages[typeName] = true
	migrationMu.Unlock()
}

// RegisterRemovedStorageIn declares that the storage of the entity type
// typeName was removed from the world named world, while the type may stay
// in the program, in another world: Load skips its section of that world
// and a ref into it loads as InvalidId (D78). It is meant to be called from
// init.
func RegisterRemovedStorageIn(world, typeName string) {
	migrationMu.Lock()
	if removedIn[world] == nil {
		removedIn[world] = map[string]bool{}
	}
	removedIn[world][typeName] = true
	migrationMu.Unlock()
}

// checkRemovedStorage returns nil if the saved storage typeName of the
// world named world, which the world does not have, may be skipped: it was
// removed from that world, or the type was removed and the program has no
// such type (D78). Else the save is invalid.
func checkRemovedStorage(world, typeName string) error {
	migrationMu.RLock()
	inWorld, removed := removedIn[world][typeName], removedStorages[typeName]
	migrationMu.RUnlock()
	if inWorld {
		return nil
	}
	if typeInProgram(typeName) {
		return fmt.Errorf("%w: world %s has no storage %s, but the program has the type: if it moved to another world, call ecs.RegisterRemovedStorageIn(%q, %q) to drop its saved data in %s", ErrInvalidSave, world, typeName, world, typeName, world)
	}
	if removed {
		return nil
	}
	return fmt.Errorf("%w: world %s has no storage %s; if the type was removed, call ecs.RegisterRemovedStorage(%q) to drop its saved data", ErrInvalidSave, world, typeName, typeName)
}

// typeInProgram reports whether an entity type of the program has the full
// name typeName.
func typeInProgram(typeName string) bool {
	registerMu.Lock()
	defer registerMu.Unlock()
	_, ok := EcsEntitiesByName[typeName]
	return ok
}

// SkipStorage consumes the section of a saved storage whose entity type was
// removed (RegisterRemovedStorage): its ids, its blocks and one value per
// saved component, none of which needs its type to exist. Generated
// EcsLoadNamed calls it for a storage the world does not declare.
func SkipStorage(dec Decoder, world WorldT, st SaveStorage) error {
	name, _ := WorldName(world)
	if err := checkRemovedStorage(name, st.Name); err != nil {
		return err
	}
	for range 2 + len(st.Components) {
		if err := dec.Decode(nil); err != nil {
			return err
		}
	}
	return nil
}
