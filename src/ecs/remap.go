// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"reflect"
	"slices"
	"sync"
)

// SaveFormat is the version of the save stream written by Save. Format 2
// added the name->id tables used by IdRemap; format 3 saves only the worlds
// passed to Save and lists them, with their storages, in SaveHeader.Worlds;
// format 4 writes the block layout of every storage (BaseStorage.SavedBlocks)
// after its ids, so blocks made by Make(n) stay blocks after a load; format 5
// writes only the ecs:"save" components of an entity, each as a slice of its
// generated DTO (the ecs:"dto" fields); format 6 lists the saved components
// in SaveStorage.Components and reads format 5 for compatibility.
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
	for _, rt := range registeredTypes {
		if t, ok := rt.(*TypeId); ok && t.Id != 0 {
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
type IdRemap struct {
	types    map[TypeT]TypeT
	worlds   map[WorldT]WorldT
	identity bool
}

// NewIdRemap builds the mapping from the tables stored in a save header.
func NewIdRemap(types []SaveTypeId, worlds []SaveWorldId) *IdRemap {
	m := &IdRemap{
		types:    make(map[TypeT]TypeT, len(types)),
		worlds:   make(map[WorldT]WorldT, len(worlds)),
		identity: true,
	}

	registerMu.Lock()
	for _, t := range types {
		var cur TypeT
		if e, ok := EcsEntitiesByName[t.Name]; ok {
			cur = e.TypeId()
		}
		m.types[t.Id] = cur
		if cur != t.Id {
			m.identity = false
		}
	}
	registerMu.Unlock()

	for _, w := range worlds {
		cur, ok := WorldID(w.Name)
		if !ok {
			// Unknown world: ids in it cannot be resolved.
			m.identity = false
			continue
		}
		m.worlds[w.Id] = cur
		if cur != w.Id {
			m.identity = false
		}
	}
	return m
}

// IsIdentity reports whether the mapping leaves every id unchanged.
func (m *IdRemap) IsIdentity() bool {
	return m == nil || m.identity
}

// Id maps one saved id. Null and remote ids are returned unchanged.
func (m *IdRemap) Id(id Id) Id {
	if m.IsIdentity() || id.IsNull() || id.IsRemote() {
		return id
	}
	t, ok := m.types[id.GetType()]
	if !ok || t == 0 {
		return InvalidId
	}
	w, ok := m.worlds[id.GetWorld()]
	if !ok {
		return InvalidId
	}
	return id.SetType(t).SetWorld(w)
}

var idType = reflect.TypeFor[Id]()

// Apply rewrites every Id reachable from v, which must be a pointer. It
// follows exported struct fields, arrays, slices, maps and pointers, which is
// everything gob encodes. Interface values are not followed.
func (m *IdRemap) Apply(v any) {
	if m.IsIdentity() {
		return
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return
	}
	m.walk(rv.Elem(), nil)
}

// walk rewrites the ids in v. dead, if not nil, is set when a valid id
// becomes InvalidId (its type or world is not in this process).
func (m *IdRemap) walk(v reflect.Value, dead *bool) {
	t := v.Type()
	if !containsId(t) {
		return
	}
	switch v.Kind() {
	case reflect.Struct:
		if t == idType {
			if v.CanSet() {
				id := v.Interface().(Id)
				n := m.Id(id)
				if dead != nil && n == InvalidId && id != InvalidId {
					*dead = true
				}
				v.Set(reflect.ValueOf(n))
			}
			return
		}
		for i := range t.NumField() {
			if t.Field(i).IsExported() {
				m.walk(v.Field(i), dead)
			}
		}
	case reflect.Array, reflect.Slice:
		for i := range v.Len() {
			m.walk(v.Index(i), dead)
		}
	case reflect.Pointer:
		if !v.IsNil() {
			m.walk(v.Elem(), dead)
		}
	case reflect.Map:
		if v.IsNil() || !v.CanSet() {
			return
		}
		out := reflect.MakeMapWithSize(t, v.Len())
		it := v.MapRange()
		for it.Next() {
			k := reflect.New(t.Key()).Elem()
			k.Set(it.Key())
			// A key that cannot be resolved is dropped with its value, as
			// in a save (DF12): several of them would become one.
			keyDead := false
			m.walk(k, &keyDead)
			if keyDead {
				continue
			}
			e := reflect.New(t.Elem()).Elem()
			e.Set(it.Value())
			m.walk(e, dead)
			out.SetMapIndex(k, e)
		}
		v.Set(out)
	}
}

var containsIdCache sync.Map // reflect.Type -> bool

// containsId reports whether values of type t can hold an Id that Apply
// would rewrite.
func containsId(t reflect.Type) bool {
	if v, ok := containsIdCache.Load(t); ok {
		return v.(bool)
	}
	r := containsIdVisit(t, map[reflect.Type]bool{})
	containsIdCache.Store(t, r)
	return r
}

func containsIdVisit(t reflect.Type, visiting map[reflect.Type]bool) bool {
	if t == idType {
		return true
	}
	if visiting[t] {
		// Recursive type: the answer comes from the other branches.
		return false
	}
	visiting[t] = true
	defer delete(visiting, t)

	switch t.Kind() {
	case reflect.Struct:
		for i := range t.NumField() {
			if f := t.Field(i); f.IsExported() && containsIdVisit(f.Type, visiting) {
				return true
			}
		}
	case reflect.Array, reflect.Slice, reflect.Pointer:
		return containsIdVisit(t.Elem(), visiting)
	case reflect.Map:
		return containsIdVisit(t.Key(), visiting) || containsIdVisit(t.Elem(), visiting)
	}
	return false
}
