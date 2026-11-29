package ecs

import (
	"fmt"
	"math"
)

type Id struct {
	Value uint64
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

/**
* Id is divided into
* Flag Bits | Type Bits | Generation Bits | Index Bits | World Bits
* World lives in the low 4 bits, index is shifted left by 4.
* Id is in index + 1
 */
const (
	FlagBits       = 4
	RemoteBits     = FlagBits - 1
	WorldBits      = 4
	TypeBits       = 15
	GenerationBits = 4
	IndexBits      = 64 - FlagBits - TypeBits - GenerationBits - WorldBits
	IdBits         = WorldBits + IndexBits
)

//const (
//	LifeCycleNone  = iota
//	LifeCycleBorn  // need Init()
//	LifeCycleSetup // need Construct()
//	LifeCycleReady // all bits set all done
//)

const (
	FlagMaskShift = 64 - FlagBits
	FlagMask      = ((uint64(1) << FlagBits) - 1) << FlagMaskShift
	RemoteBit     = uint64(1) << (63 - 0)
	AllocateBit   = uint64(1) << (63 - 1)
	StoreBit      = uint64(1) << (63 - 2)
	//LifeCycleBit  = uint64(3) << (63 - 3) // questionable bit - for staged lifecycle.

	RemoteIndexMaskShift = 64 - FlagBits
	RemoteIndexMask      = ((uint64(1) << RemoteBits) - 1) << RemoteIndexMaskShift

	WorldShift      = 0
	WorldMask       = (uint64(1) << WorldBits) - 1
	IndexShift      = WorldBits
	IndexMask       = ((uint64(1) << IndexBits) - 1) << IndexShift
	GenerationShift = WorldBits + IndexBits
	GenerationMask  = ((uint64(1) << GenerationBits) - 1) << GenerationShift
	TypeMaskShift   = GenerationShift + GenerationBits
	TypeMask        = ((uint64(1) << TypeBits) - 1) << TypeMaskShift
	IdMask          = (uint64(1) << IdBits) - 1
)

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
func MakeIdGenWorld(id int, typ TypeT, world WorldT, generation uint8, fs int) Id {
	return Id{(uint64(id) << IndexShift) |
		(uint64(typ) << TypeMaskShift) |
		((uint64(world) & 0xF) << WorldShift) |
		((uint64(generation) & 0xF) << GenerationShift) |
		(uint64(fs) << FlagMaskShift),
	}
}

func (id Id) String() string {
	return fmt.Sprintf("Id(%d:%d:g%d:%s:%t:%t)", id.GetId(), id.GetType(), id.GetGeneration(), IdType.GetTypeName(id.GetType()), id.IsAllocated(), id.IsStored())
}

func (id Id) IsNull() bool {
	return id.Value == 0
}

func (id Id) GetId() uint64 {
	return (id.Value & IndexMask) >> IndexShift
}

// idomatic way to do SetIndex --
//
//	first_id.MakeId(first_id.GetId() + uint64(i))
func (id Id) MakeId(nid uint64) Id {
	return MakeIdGenWorld(int(nid), id.GetType(), id.GetWorld(), id.GetGeneration(), id.flags())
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
	return (int)((id.Value & FlagMask) >> FlagMaskShift)
}

func (id Id) GetType() TypeT {
	return (TypeT)((id.Value & TypeMask) >> TypeMaskShift)
}

// GetGeneration returns the 4-bit id generation. It changes when a freed id
// is reused, which is what makes stale handles detectable.
// GetWorld returns the 4-bit world/storage instance id.
func (id Id) GetWorld() WorldT {
	return WorldT(id.Value & WorldMask)
}

// SetWorld replaces the world bits.
func (id Id) SetWorld(world WorldT) Id {
	id.Value = (id.Value &^ WorldMask) | (uint64(world) & 0xF)
	return id
}

func (id Id) GetGeneration() uint8 {
	return uint8((id.Value & GenerationMask) >> GenerationShift)
}

// SetGeneration replaces the generation bits.
func (id Id) SetGeneration(generation uint8) Id {
	id.Value = (id.Value &^ GenerationMask) | ((uint64(generation) & 0xF) << GenerationShift)
	return id
}

// IncGeneration advances the 4-bit generation, wrapping after 16 values.
func (id Id) IncGeneration() Id {
	return id.SetGeneration(id.GetGeneration() + 1)
}

func (id Id) SetType(t TypeT) Id {
	id.Value = (id.Value & ^TypeMask) | ((uint64(t) << TypeMaskShift) & TypeMask)
	return id
}

func (id Id) IsAllocated() bool {
	return (id.Value & AllocateBit) != 0
}

func (id Id) IsStored() bool {
	return (id.Value & StoreBit) != 0
}

func (id Id) Allocate() Id {
	id.Value = id.Value | AllocateBit
	return id
}

func (id Id) Free() Id {
	id.Value = id.Value & ^AllocateBit
	return id
}

func (id Id) Store() Id {
	id.Value = id.Value | StoreBit
	return id
}

func (id Id) Restore() Id {
	id.Value = id.Value & ^StoreBit
	return id
}

func (id Id) Local() Id {
	id.Value = id.Value & ^RemoteBit
	return id
}

func (id Id) Remote(link int) Id {
	id.Value = (id.Value &^ FlagMask) | RemoteBit |
		((uint64(link) << RemoteIndexMaskShift) & RemoteIndexMask)
	return id
}

func (id Id) IsRemote() bool {
	return (id.Value & RemoteBit) != 0
}

func (id Id) RemoteIndex() int {
	return int(id.Value&RemoteIndexMask) >> RemoteIndexMaskShift
}
