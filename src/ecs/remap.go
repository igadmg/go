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
// ones, by name.
type headerTranslation struct {
	types    map[TypeT]TypeT
	worlds   map[WorldT]WorldT
	identity bool // types and worlds keep their ids
}

// translate maps the type and world of id; false for a type or world that
// no longer exists.
func (h *headerTranslation) translate(id Id) (Id, bool) {
	if h.identity {
		return id, true
	}
	t, ok := h.types[id.GetType()]
	if !ok || t == 0 {
		return InvalidId, false
	}
	w, ok := h.worlds[id.GetWorld()]
	if !ok {
		return InvalidId, false
	}
	return id.SetType(t).SetWorld(w), true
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
	m := &IdRemap{header: headerTranslation{
		types:    make(map[TypeT]TypeT, len(types)),
		worlds:   make(map[WorldT]WorldT, len(worlds)),
		identity: true,
	}}
	h := &m.header

	registerMu.Lock()
	for _, t := range types {
		var cur TypeT
		if e, ok := EcsEntitiesByName[t.Name]; ok {
			cur = e.TypeId()
		}
		h.types[t.Id] = cur
		if cur != t.Id {
			h.identity = false
		}
	}
	registerMu.Unlock()

	for _, w := range worlds {
		cur, ok := WorldID(w.Name)
		if !ok {
			// Unknown world: ids in it cannot be resolved.
			h.identity = false
			continue
		}
		h.worlds[w.Id] = cur
		if cur != w.Id {
			h.identity = false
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
	return &IdRemap{header: headerTranslation{identity: true}}
}

// IsIdentity reports whether the mapping leaves every id unchanged: types
// and worlds keep their ids and no storage was loaded into it.
func (m *IdRemap) IsIdentity() bool {
	return m == nil || m.header.identity && m.load.empty()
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
