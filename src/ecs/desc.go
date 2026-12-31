// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "strings"

// Compact runtime description of ecs types, emitted by the code generator.
//
// The description is deliberately flat: a field carries only its name, its
// declared Go type and a bit mask of the ecs tags it was written with. Values
// are not part of it — they are returned by the generated EcsFields() method of
// the same type, and the position of a field in TypeDesc.Fields matches the
// position of its value in that slice.
//
// Keeping names apart from values means the strings exist once per type
// instead of once per dump, and EcsFields() is only paid for when
// something actually asks for the values.

// TypeKind is what an ecs type is: an archetype, a component and so on.
type TypeKind uint8

const (
	KindInvalid TypeKind = iota
	KindArchetype
	KindFeature
	KindComponent
	KindEvent
	KindQuery
	KindSystem
)

var typeKindNames = [...]string{
	KindInvalid:   "invalid",
	KindArchetype: "archetype",
	KindFeature:   "feature",
	KindComponent: "component",
	KindEvent:     "event",
	KindQuery:     "query",
	KindSystem:    "system",
}

func (k TypeKind) String() string {
	if int(k) >= len(typeKindNames) {
		return "invalid"
	}

	return typeKindNames[k]
}

// FieldFlags carries the ecs tags of a field as a bit mask.
type FieldFlags uint32

const (
	FlagA FieldFlags = 1 << iota
	FlagDto
	FlagSave
	FlagVirtual
	FlagAbstract
	FlagTransient
	FlagReference
	FlagOptional
	FlagAbsent
	FlagSelf

	// FlagRef marks a field holding an ecs.Ref[T]. Debug tools report such
	// fields as a plain numeric id and never follow them: reference graphs in
	// game data are cyclic by nature.
	FlagRef

	// FlagRead marks a query field whose component is only read: a pointer
	// tagged ecs:"read" (D114) or a value (D130).
	FlagRead

	// FlagComputed marks an entity field declared by value: it has no column,
	// its storage computes it when it hands out the entity (D131).
	FlagComputed
)

var fieldFlagNames = []struct {
	flag FieldFlags
	name string
}{
	{FlagA, "a"},
	{FlagDto, "dto"},
	{FlagSave, "save"},
	{FlagVirtual, "virtual"},
	{FlagAbstract, "abstract"},
	{FlagTransient, "transient"},
	{FlagReference, "reference"},
	{FlagOptional, "optional"},
	{FlagAbsent, "absent"},
	{FlagSelf, "self"},
	{FlagRef, "ref"},
	{FlagRead, "read"},
	{FlagComputed, "computed"},
}

// Has reports whether every flag of o is set.
func (f FieldFlags) Has(o FieldFlags) bool {
	return f&o == o
}

// String lists the set flags in declaration order, space separated.
func (f FieldFlags) String() string {
	names := make([]string, 0, len(fieldFlagNames))
	for _, n := range fieldFlagNames {
		if f&n.flag != 0 {
			names = append(names, n.name)
		}
	}

	return strings.Join(names, " ")
}

// FieldDesc describes one field of an ecs type.
//
// Its index in TypeDesc.Fields is the index of the field's value in the
// generated EcsFields() []any of an entity or a query. A component is a pointer
// there, also of a query field that holds a copy of it (D130).
type FieldDesc struct {
	Name  string // as declared, unexported fields included
	Type  string // Go type as declared, e.g. "*UnitModelComponent", "ecs.Ref[NationEntity]"
	Flags FieldFlags
}

// TypeDesc is the compact description of a single ecs type.
type TypeDesc struct {
	Name    string // qualified by the import path: "example.com/game.Mover"
	Kind    TypeKind
	Version int
	// Fields of an archetype include the inherited ones; an overridden
	// field has the type of the override (D35).
	Fields []FieldDesc
	// Base is the qualified name of the base entity of an archetype, ""
	// for an entity without one (D35).
	Base string

	// Components are the components of an archetype by full name, with the
	// parts embedded in them: those that are not parts are in the order of
	// Fields. The barriers of a task that names the entity are made of them
	// (Task.Block, D117).
	Components []Access

	// Hash identifies the structure of the saved data, in hex, with that of
	// the types the fields hold (D102). The generator knows them, a
	// descriptor does not: without Hash the fields alone are hashed.
	Hash string
	// OldHash is the hash that saves of this version made before D102 hold,
	// or "".
	OldHash string
}

// Field looks a field description up by name.
func (d *TypeDesc) Field(name string) (FieldDesc, int, bool) {
	for i, f := range d.Fields {
		if f.Name == name {
			return f, i, true
		}
	}

	return FieldDesc{}, -1, false
}
