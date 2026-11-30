// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"fmt"
	"math"
)

// Id identifies an entity. It is one 64-bit word; the fields below are
// packed from the most significant bit down:
//
//	63 Remote | 62 Allocated | 61 Stored | 60 reserved |
//	59..45 Type | 44..41 Generation | 40..37 World | 36..0 Id
//
// The bits declaration lowers Id to struct{ Value uint64 } (Value stays
// exported for gob) and generates, for every named field X, the constants
// IdXBits, IdXShift and IdXMask (mask in place) and the accessors
// GetX() and SetX(v) Id. Setters return the updated copy and truncate v to
// the field width. The layout is documented in gone/doc/09.id-layout.md.
type Id bits {
	Remote     bool   : 1
	Allocated  bool   : 1
	Stored     bool   : 1
	_          uint8  : 1 // reserved (formerly the staged lifecycle bit)
	Type       TypeT  : 15
	Generation uint8  : 4 // changes when a freed slot is reused
	World      WorldT : 4
	Id         uint64     // the rest (37 bits): index + 1; 0 is the null id
}

type IdType_ struct {
	GetTypeName func(tid TypeT) string
}

// IdType is an override point for debug printing. It resolves a type id
// through the registry by default, so Id.String() is readable as soon as
// RegisterWorld has run.
var IdType IdType_ = IdType_{
	GetTypeName: RegisteredTypeName,
}

// Other views of the same word, like a C union of bit-field structs. Every
// bits type lowers to struct{ Value uint64 }, so Id converts to and from
// them for free.

// idRemote is the remote form of an Id: Remote(link) reuses the three bits
// below Remote (Allocated, Stored, reserved) as the link index, so a remote
// id has no local allocation state.
type idRemote bits {
	Remote bool  : 1
	Link   uint8 : 3
	_      uint64
}

// idFlags is the flag group (Remote, Allocated, Stored, reserved) as one
// number: the fs argument of MakeId* and the result of flags().
type idFlags bits {
	Flags uint8 : 4
	_     uint64
}

var (
	InvalidId Id = Id{0}
)

type TypeT uint32
type WorldT uint8
type AgeT uint64

const InvalidType = math.MaxUint32

func MakeId(id int, typ TypeT, fs int) Id {
	return MakeIdGen(id, typ, 0, fs)
}

// MakeIdWorld builds an Id in a specific world with generation 0.
func MakeIdWorld(id int, typ TypeT, world WorldT, fs int) Id {
	return MakeIdGenWorld(id, typ, world, 0, fs)
}

// MakeIdGen builds an Id with an explicit 4-bit generation in world 0.
func MakeIdGen(id int, typ TypeT, generation uint8, fs int) Id {
	return MakeIdGenWorld(id, typ, 0, generation, fs)
}

// MakeIdGenWorld builds an Id with an explicit world and generation.
//
// Every part is truncated to its field width.
func MakeIdGenWorld(id int, typ TypeT, world WorldT, generation uint8, fs int) Id {
	return Id{}.SetId(uint64(id)).SetType(typ).SetWorld(world).SetGeneration(generation).setFlags(fs)
}

func (id Id) String() string {
	return fmt.Sprintf("Id(%d:%d:g%d:%s:%t:%t)", id.GetId(), id.GetType(), id.GetGeneration(), IdType.GetTypeName(id.GetType()), id.IsAllocated(), id.IsStored())
}

func (id Id) IsNull() bool {
	return id.Value == 0
}

// MakeId returns id with the index part replaced by nid (truncated to the
// field); type, world, generation and flags are kept. Idiomatic offsetting:
//
//	first_id.MakeId(first_id.GetId() + uint64(i))
func (id Id) MakeId(nid uint64) Id {
	return id.SetId(nid)
}

func (id Id) Next() Id {
	return id.MakeId(id.GetId() + 1)
}

func (id Id) GetIndex() int {
	return int(id.GetId() - 1)
}

// setIndex: idomatic way to do that --
//
//	first_id.SetId(first_id.GetId() + uint64(i))
func (id Id) setIndex(i int) Id {
	return id.MakeId(uint64(i + 1))
}

func (id Id) flags() int {
	return int(idFlags(id).GetFlags())
}

func (id Id) setFlags(fs int) Id {
	return Id(idFlags(id).SetFlags(uint8(fs)))
}

// IncGeneration advances the 4-bit generation, wrapping after 16 values.
func (id Id) IncGeneration() Id {
	return id.SetGeneration(id.GetGeneration() + 1)
}

func (id Id) IsAllocated() bool { return id.GetAllocated() }

func (id Id) IsStored() bool { return id.GetStored() }

func (id Id) Allocate() Id { return id.SetAllocated(true) }

func (id Id) Free() Id { return id.SetAllocated(false) }

func (id Id) Store() Id { return id.SetStored(true) }

func (id Id) Restore() Id { return id.SetStored(false) }

func (id Id) Local() Id { return id.SetRemote(false) }

func (id Id) IsRemote() bool { return id.GetRemote() }

// Remote marks id as remote and stores link (3 bits, truncated) in place of
// the local flags; see idRemote.
func (id Id) Remote(link int) Id {
	return Id(idRemote(id).SetRemote(true).SetLink(uint8(link)))
}

// RemoteIndex returns the link stored by Remote.
func (id Id) RemoteIndex() int {
	return int(idRemote(id).GetLink())
}
