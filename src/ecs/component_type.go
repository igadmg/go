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
		if nextComponentID>>PkgIdMaskShift != 0 {
			panic("ecs: component type id space exhausted")
		}
		t.Id = nextComponentID
		nextComponentID++
		componentTypes = append(componentTypes, t)
		componentPackage = append(componentPackage, p.Id)
		p.Components = append(p.Components, t)
		p.ComponentsByName[t.Name] = t
	}
}

// IsComponentType reports whether id is the id of a component type.
func IsComponentType(id TypeT) bool {
	return id >= ComponentTypeBase && id>>PkgIdMaskShift == 0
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
