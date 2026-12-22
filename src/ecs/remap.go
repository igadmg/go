// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"slices"
)

// SaveFormat is the version of the save stream written by Save. Format 2
// added the name->id tables used by IdRemap; format 3 saves only the worlds
// passed to Save and lists them, with their storages, in SaveHeader.Worlds;
// format 4 writes the block layout of every storage (BaseStorage.SavedBlocks)
// after its ids, so blocks made by Make(n) stay blocks after a load; format 5
// writes only the ecs:"save" components of an entity, each as a slice of its
// generated DTO (the ecs:"dto" fields); format 6 lists the saved components
// in SaveStorage.Components. Only the current format is read (D74).
const SaveFormat = 6

// SaveTypeId records the numeric id a type had in the process that wrote a
// save.
type SaveTypeId struct {
	Name string
	Id   TypeT
}

// SaveWorldId records the numeric id a world had in the process that wrote a
// save.
type SaveWorldId struct {
	Name string
	Id   WorldT
}

// SavedTypeIds returns the name->id table of every registered type, sorted
// by id. Save puts it into SaveHeader.Types.
func SavedTypeIds() []SaveTypeId {
	registerMu.Lock()
	defer registerMu.Unlock()
	var out []SaveTypeId
	for _, t := range registeredTypes {
		if t != nil && t.Id != 0 {
			out = append(out, SaveTypeId{Name: t.Name, Id: t.Id})
		}
	}
	slices.SortFunc(out, func(a, b SaveTypeId) int { return int(a.Id) - int(b.Id) })
	return out
}

// SavedWorldIds returns the name->id table of every registered world, sorted
// by id. Save does not use it: the header lists only the saved worlds.
func SavedWorldIds() []SaveWorldId {
	worldMu.Lock()
	defer worldMu.Unlock()
	out := make([]SaveWorldId, 0, len(worldByID))
	for id, name := range worldByID {
		out = append(out, SaveWorldId{Name: name, Id: id})
	}
	slices.SortFunc(out, func(a, b SaveWorldId) int { return int(a.Id) - int(b.Id) })
	return out
}

// IdRemap translates ids read from a save to the ids of the running process.
//
// Type and world ids are process-local by design: they are assigned in
// package init and world registration order, which can change between
// builds. A save stores the ids as they were, together with the name->id
// tables of the writing process. On load the names are matched against the
// current registry, and every Id in the loaded data is rewritten.
//
// A saved id whose type or world no longer exists maps to InvalidId, so a
// reference to it resolves to nothing instead of to an unrelated entity.
//
// So does an id whose type or world the tables do not name: Save writes no
// such id.
//
// A nil *IdRemap is the identity mapping.
//
// It has two parts (E6): the translation of the save header, fixed when the
// header is read, and the load table, which grows as the load reads the
// storage sections.
type IdRemap struct {
	header headerTranslation
	load   loadTable
}

// headerTranslation maps the type and world ids of a save to the current
// ones, by name. The zero value has no tables and keeps every id.
type headerTranslation struct {
	tables bool
	types  []TypeT  // by saved id; InvalidType: unknown
	worlds []WorldT // by saved id; noWorld: unknown
}

// noWorld is no world id: RegisterWorld gives out ids below MaxWorlds.
const noWorld WorldT = MaxWorlds

// translate maps the type and world of id; false for a type or world that
// no longer exists or that the save does not name.
func (h *headerTranslation) translate(id Id) (Id, bool) {
	if !h.tables {
		return id, true
	}
	t, w := id.GetType(), id.GetWorld()
	if int(t) >= len(h.types) || int(w) >= len(h.worlds) || h.types[t] == InvalidType || h.worlds[w] == noWorld {
		return InvalidId, false
	}
	return id.SetType(h.types[t]).SetWorld(h.worlds[w]), true
}

// loadTable is what one load did to the ids of its storages.
type loadTable struct {
	// numbers maps the saved ids of each loaded storage, keyed by its
	// current type and world, to the ids the load gives them (D61).
	numbers map[storageKey]map[uint64]reissued

	// skipped are the storages whose section the load skipped, keyed by
	// their saved type and world: a ref into one maps to InvalidId (D78).
	skipped map[storageKey]bool
}

func (l *loadTable) empty() bool { return len(l.numbers) == 0 && len(l.skipped) == 0 }

// skippedStorage is a saved storage whose section Load skips: its world id
// in the save and its type name.
type skippedStorage struct {
	world WorldT
	name  string
}

// skip records that the section of the storage typeName of the saved world
// was skipped: a ref into it maps to InvalidId, even when the type lives on
// in another world (D78). types is the type table of the save.
func (m *IdRemap) skip(types []SaveTypeId, world WorldT, typeName string) {
	for _, t := range types {
		if t.Name == typeName {
			if m.load.skipped == nil {
				m.load.skipped = map[storageKey]bool{}
			}
			m.load.skipped[storageKey{world: world, typ: t.Id}] = true
			return
		}
	}
}

// reissued is one entity of a load: its id in the save (without the Stored
// flag, type and world translated) and the id the load gave it.
type reissued struct {
	saved Id
	next  Id
}

// NewIdRemap builds the mapping from the tables stored in a save header.
func NewIdRemap(types []SaveTypeId, worlds []SaveWorldId) *IdRemap {
	m := &IdRemap{header: headerTranslation{tables: true}}
	h := &m.header

	registerMu.Lock()
	for _, t := range types {
		// A number no Id can hold names nothing: a broken save must not
		// size the table.
		if e, ok := EcsEntitiesByName[t.Name]; ok && t.Id < 1<<Id_Type_Bits {
			for int(t.Id) >= len(h.types) {
				h.types = append(h.types, InvalidType)
			}
			h.types[t.Id] = e.TypeId()
		}
	}
	registerMu.Unlock()

	for _, w := range worlds {
		if cur, ok := WorldID(w.Name); ok && w.Id < 1<<Id_World_Bits {
			for int(w.Id) >= len(h.worlds) {
				h.worlds = append(h.worlds, noWorld)
			}
			h.worlds[w.Id] = cur
		}
	}
	return m
}

// OrLocal returns m, or for a nil m a new mapping that keeps type and world
// ids: a storage section read without a world's remap (tests) still
// reissues ids and needs a place for its numbers.
func (m *IdRemap) OrLocal() *IdRemap {
	if m != nil {
		return m
	}
	return &IdRemap{}
}

// IsIdentity reports whether the mapping leaves every id unchanged: it has
// no tables of a save, and no storage was loaded into it.
func (m *IdRemap) IsIdentity() bool {
	return m == nil || !m.header.tables && m.load.empty()
}

// Id maps one saved id: its type and world to the current ones, then, for
// an entity of a loaded storage, to the id the load gave it. A saved id of
// a loaded storage that names no saved entity (freed, of another
// generation) maps to InvalidId. Null and remote ids are returned
// unchanged; the Stored flag of a reference is kept.
func (m *IdRemap) Id(id Id) Id {
	if m.IsIdentity() || id.IsNull() || id.IsRemote() {
		return id
	}
	if m.load.skipped[storageKey{world: id.GetWorld(), typ: id.GetType()}] {
		return InvalidId // its section was skipped (D78)
	}
	id, ok := m.header.translate(id)
	if !ok {
		return InvalidId
	}
	tab, ok := m.load.numbers[storageKey{world: id.GetWorld(), typ: id.GetType()}]
	if !ok {
		return id
	}
	e, ok := tab[id.GetId()]
	if !ok || e.saved != id.Restore() {
		return InvalidId
	}
	if id.IsStored() {
		return e.next.Store()
	}
	return e.next
}

// addRestored records the reissued ids of the storage of type t in world w.
func (m *IdRemap) addRestored(t TypeT, w WorldT, tab map[uint64]reissued) {
	if m.load.numbers == nil {
		m.load.numbers = map[storageKey]map[uint64]reissued{}
	}
	m.load.numbers[storageKey{world: w, typ: t}] = tab
}
