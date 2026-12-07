// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"sync"

	"goex/slicesex"
)

type MetaTag struct{} // Used to add tags to structs

// ReentrySet makes a lifecycle pass (ConstructTransient, InitTransient) run
// once per key. The key is anything comparable: gog keys a component pass
// by the component's address, so a component reached twice in one pass (a
// base and a derived entity both naming it) is handled once.
type ReentrySet map[any]struct{}

func (s ReentrySet) Once(key any) bool {
	_, ok := s[key]
	if ok {
		return false
	}

	s[key] = struct{}{}
	return true
}

// registeredTypes is indexed by TypeT.
var registeredTypes = []*TypeId{}
var EcsEntitiesByName = map[string]HasTypeIdM{}
var EcsPackagesByName = map[string]PackageI{}

var (
	registerMu    sync.Mutex
	nextTypeID    TypeT = 1
	nextPackageID       = 1
	// typePackage maps a registered TypeT to the Id of its Package.
	typePackage []int
)

// RegisterPackage registers the generated ECS types and descriptors of one
// package.
//
// Type ids are assigned globally in registration order, so every type in the
// process gets a distinct id. Registration is idempotent per package path:
// generated init and an explicit RegisterWorld call may both run.
//
// Package paths must be stable across builds. Numeric type ids are not: they
// depend on package init order. Save data stores them together with the
// name->id table of the writing process (SaveHeader.Types), and the loader
// re-maps them to the current ids by name (see IdRemap).
func RegisterPackage(path string, types []*TypeId, descs []*TypeDesc) *Package {
	registerMu.Lock()
	defer registerMu.Unlock()

	if path == "" {
		path = "?"
	}
	if existing, ok := EcsPackagesByName[path].(*Package); ok {
		return existing
	}

	p := &Package{
		Id:    nextPackageID,
		Path:  path,
		Types: make(map[string]*TypeId, len(types)),
	}
	nextPackageID++
	p.Entities = make([]HasTypeIdM, 0, len(types))

	for _, t := range types {
		if t == nil || t.Name == "" {
			continue
		}
		if nextTypeID >= TypeT(1)<<Id_Type_Bits {
			panic("ecs: type id space exhausted (increase the Id.Type width or reduce types)")
		}
		t.Id = nextTypeID
		nextTypeID++

		if int(t.Id) >= len(registeredTypes) {
			registeredTypes = slicesex.Reserve(registeredTypes, int(t.Id)+1)
		}
		registeredTypes[t.Id] = t
		typePackage = slicesex.Reserve(typePackage, int(t.Id)+1)
		typePackage[t.Id] = p.Id
		EcsEntitiesByName[t.Name] = t
		p.Types[t.Name] = t
		p.Entities = append(p.Entities, t)
	}

	p.SetDescs(descs)
	EcsPackagesByName[path] = p
	return p
}

// RegisteredTypeName resolves a type id to the name of its registered storage.
// It is the default implementation behind IdType.GetTypeName, which is what
// Id.String() prints.
func RegisteredTypeName(tid TypeT) string {
	if IsComponentType(tid) {
		registerMu.Lock()
		t, _ := componentTypeAt(tid)
		registerMu.Unlock()
		if t != nil {
			return t.Name
		}
		return "<unk>"
	}
	if int(tid) >= len(registeredTypes) {
		return "<unk>"
	}

	if t := registeredTypes[tid]; t != nil {
		return t.TypeName()
	}

	return "<unk>"
}

func FindTypeIdByName(name string) TypeT {
	// Names are qualified by import path ("example.com/game.Mover"); the
	// path itself may contain dots, so split at the last one.
	i := strings.LastIndexByte(name, '.')
	if i < 0 {
		return InvalidType
	}
	pkg := name[:i]

	if pkg, ok := EcsPackagesByName[pkg]; ok {
		return pkg.GetTypeIdByName(name)
	}
	if t, ok := EcsEntitiesByName[name]; ok {
		return t.TypeId()
	}

	return InvalidType
}
