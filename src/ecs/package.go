// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"encoding/binary"
	"io"
)

type PackageI interface {
	Name() string
	GetTypeIdByName(name string) TypeT
	EntityTypeNames() []string
	TypeDescs() []*TypeDesc
	Register(rts []any, start_enity, start_component int) ([]any, int, int)
	Signature(w io.Writer) (err error)
}

type Package struct {
	Id   int // Package Id, used for task barriers
	Path string

	Types map[string]*TypeId

	Entities         []HasTypeIdM
	EntitiesByName   map[string]HasTypeIdM
	Components       []HasTypeIdM
	ComponentsByName map[string]HasTypeIdM

	// Generated type descriptions, filled by Register. Entities and components
	// also carry their own EcsDesc(); this list is what makes types without a
	// storage of their own — queries, events, systems — discoverable.
	//
	// Pointers, so that a description reached through this list and one reached
	// through a type's EcsDesc() are the same object.
	Descs       []*TypeDesc
	DescsByName map[string]*TypeDesc
}

// Name returns the package import path.
func (p *Package) Name() string {
	return p.Path
}

// GetTypeIdByName resolves a fully qualified type name in this package.
func (p *Package) GetTypeIdByName(name string) TypeT {
	if t, ok := p.Types[name]; ok {
		return t.TypeId()
	}
	if t, ok := p.EntitiesByName[name]; ok {
		return t.TypeId()
	}
	if t, ok := p.ComponentsByName[name]; ok {
		return t.TypeId()
	}
	return InvalidType
}

// Register is a compatibility shim for the PackageI interface. GONE registers
// packages through RegisterPackage, so there is nothing to allocate here.
func (p *Package) Register(rts []any, startEntity, startComponent int) ([]any, int, int) {
	return rts, startEntity, startComponent
}

// SetDescs stores the generated type descriptions of the package.
// Called from generated code.
func (p *Package) SetDescs(descs []*TypeDesc) {
	p.Descs = descs
	p.DescsByName = make(map[string]*TypeDesc, len(descs))

	for _, d := range p.Descs {
		p.DescsByName[d.Name] = d
	}
}

// TypeDescs returns the descriptions of every ecs type in the package.
func (p *Package) TypeDescs() []*TypeDesc {
	return p.Descs
}

// TypeDescByName looks a type description up by its qualified name.
func (p *Package) TypeDescByName(name string) (*TypeDesc, bool) {
	d, ok := p.DescsByName[name]
	return d, ok
}

// EntityTypeNames returns names of all entity archetypes registered in the package,
// in registration order.
func (p *Package) EntityTypeNames() []string {
	names := make([]string, 0, len(p.Entities))
	for _, e := range p.Entities {
		names = append(names, e.TypeName())
	}

	return names
}

func (p *Package) Signature(w io.Writer) (err error) {
	for _, e := range p.Entities {
		err = binary.Write(w, binary.LittleEndian, e.TypeId())
		if err != nil {
			return
		}

		typeName := e.TypeName()
		err = binary.Write(w, binary.LittleEndian, int32(len(typeName)))
		if err != nil {
			return
		}

		err = binary.Write(w, binary.LittleEndian, []byte(typeName))
		if err != nil {
			return
		}
	}

	return
}
