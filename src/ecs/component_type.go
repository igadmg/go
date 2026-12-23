// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// ComponentTypeBase is the first type id given to a component. Components
// are not storages: their ids never go into an Id, a save or the name->id
// tables, they only name a component in task barriers (Task.Read/Block,
// ReadType/BlockType). They start above the range an Id can hold, so a
// component id never equals the id of an entity type.
const ComponentTypeBase TypeT = 1 << Id_Type_Bits

var (
	nextComponentID = ComponentTypeBase
	// componentTypes and componentPackage are indexed by
	// id - ComponentTypeBase.
	componentTypes   []*TypeId
	componentPackage []int
	componentByName  = map[string]*TypeId{}
)

// RegisterComponents gives the generated component type ids of package p
// (the X_Type of every component the package declares, D54) their ids.
// It is idempotent: a type that already has an id keeps it.
func RegisterComponents(p *Package, types []*TypeId) {
	registerMu.Lock()
	defer registerMu.Unlock()

	if p.ComponentsByName == nil {
		p.ComponentsByName = make(map[string]HasTypeIdM, len(types))
	}
	for _, t := range types {
		if t == nil || t.Name == "" || t.Id != 0 {
			continue
		}
		if named := componentByName[t.Name]; named != nil {
			// A task named it before its package was registered.
			t.Id = named.Id
			componentTypes[t.Id-ComponentTypeBase] = t
			componentPackage[t.Id-ComponentTypeBase] = p.Id
			componentByName[t.Name] = t
		} else {
			addComponentType(t, p.Id)
		}
		p.Components = append(p.Components, t)
		p.ComponentsByName[t.Name] = t
	}
}

// addComponentType gives t the next id. registerMu must be held.
func addComponentType(t *TypeId, pkg int) {
	t.Id = nextComponentID
	nextComponentID++
	componentTypes = append(componentTypes, t)
	componentPackage = append(componentPackage, pkg)
	componentByName[t.Name] = t
}

// componentTypeNamed returns the id of the component of the full name name.
// Not every component has an X_Type: a package that only declares the struct
// knows nothing of the entities of others. Such a component gets its id here,
// the same for every task that names it.
func componentTypeNamed(name string) TypeT {
	registerMu.Lock()
	defer registerMu.Unlock()

	t := componentByName[name]
	if t == nil {
		t = &TypeId{Name: name}
		addComponentType(t, 0)
	}
	return t.Id
}

// IsComponentType reports whether id is the id of a component type.
func IsComponentType(id TypeT) bool {
	return id >= ComponentTypeBase && id != InvalidType
}

// componentTypeAt returns the registered component type of id, or nil.
// registerMu must be held.
func componentTypeAt(id TypeT) (*TypeId, int) {
	if !IsComponentType(id) {
		return nil, 0
	}
	i := int(id - ComponentTypeBase)
	if i >= len(componentTypes) {
		return nil, 0
	}
	return componentTypes[i], componentPackage[i]
}
