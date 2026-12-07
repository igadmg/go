// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"testing"
)

func TestMakeId_Basic(t *testing.T) {
	id := MakeId(5, TypeT(7), 0)

	assert.Equal(t, uint64(5), id.GetId())
	assert.Equal(t, 4, id.GetIndex())
	assert.Equal(t, TypeT(7), id.GetType())
	assert.Equal(t, 0, id.flags())
	assert.False(t, id.IsAllocated())
	assert.False(t, id.IsStored())
}

func TestMakeId_FlagsRoundtrip(t *testing.T) {
	for fs := 0; fs < 16; fs++ {
		id := MakeId(1, TypeT(3), fs)
		assert.Equal(t, fs, id.flags(), "flags mismatch for fs=%d", fs)
		assert.Equal(t, uint64(1), id.GetId())
		assert.Equal(t, TypeT(3), id.GetType())
	}
}

func TestId_GetIndex(t *testing.T) {
	id := MakeId(1, 0, 0)
	assert.Equal(t, 0, id.GetIndex())

	id = MakeId(42, 0, 0)
	assert.Equal(t, 41, id.GetIndex())
}

func TestId_MakeIdMethod_PreservesTypeAndFlags(t *testing.T) {
	id := MakeId(3, TypeT(9), 0).Allocate().Store()
	assert.True(t, id.IsAllocated())
	assert.True(t, id.IsStored())

	moved := id.MakeId(10)

	assert.Equal(t, uint64(10), moved.GetId())
	assert.Equal(t, TypeT(9), moved.GetType(), "type must survive re-indexing")
	assert.True(t, moved.IsAllocated(), "Allocated flag must survive re-indexing")
	assert.True(t, moved.IsStored(), "Stored flag must survive re-indexing")
}

func TestId_setIndex_PreservesTypeAndFlags(t *testing.T) {
	id := MakeId(5, TypeT(2), 0).Allocate()

	moved := id.setIndex(1) // GetIndex()==1 => GetId()==2

	assert.Equal(t, 1, moved.GetIndex())
	assert.Equal(t, TypeT(2), moved.GetType())
	assert.True(t, moved.IsAllocated())
}

func TestId_Next_PreservesTypeAndFlags(t *testing.T) {
	id := MakeId(1, TypeT(4), 0).Allocate().Restore()

	n := id.Next()

	assert.Equal(t, uint64(2), n.GetId())
	assert.Equal(t, TypeT(4), n.GetType())
	assert.True(t, n.IsAllocated())
	assert.False(t, n.IsStored())
}

func TestId_Next_ChainPreservesFlags(t *testing.T) {
	id := MakeId(1, TypeT(1), 0).Allocate()

	cur := id
	for i := 2; i <= 5; i++ {
		cur = cur.Next()
		assert.Equal(t, uint64(i), cur.GetId())
		assert.True(t, cur.IsAllocated(), "flag lost after %d Next() calls", i-1)
		assert.Equal(t, TypeT(1), cur.GetType())
	}
}

func TestId_SetType_PreservesIdAndFlags(t *testing.T) {
	id := MakeId(7, TypeT(1), 0).Allocate().Store()

	retyped := id.SetType(TypeT(99))

	assert.Equal(t, uint64(7), retyped.GetId())
	assert.Equal(t, TypeT(99), retyped.GetType())
	assert.True(t, retyped.IsAllocated())
	assert.True(t, retyped.IsStored())
}

func TestId_Allocate_Free_Independent(t *testing.T) {
	id := MakeId(1, TypeT(1), 0)

	id = id.Store() // set Store first, unrelated flag
	assert.True(t, id.IsStored())
	assert.False(t, id.IsAllocated())

	id = id.Allocate()
	assert.True(t, id.IsAllocated())
	assert.True(t, id.IsStored(), "Allocate must not clear Store")

	id = id.Free()
	assert.False(t, id.IsAllocated())
	assert.True(t, id.IsStored(), "Free must not clear Store")
}

func TestId_Store_Restore_Independent(t *testing.T) {
	id := MakeId(1, TypeT(1), 0).Allocate()

	id = id.Store()
	assert.True(t, id.IsStored())
	assert.True(t, id.IsAllocated(), "Store must not clear Allocate")

	id = id.Restore()
	assert.False(t, id.IsStored())
	assert.True(t, id.IsAllocated(), "Restore must not clear Allocate")
}

func TestId_IsNull(t *testing.T) {
	assert.True(t, InvalidId.IsNull())
	assert.True(t, Id{}.IsNull())

	id := MakeId(1, 0, 0)
	assert.False(t, id.IsNull())
}

func TestId_Local_ClearsOnlyRemoteBit(t *testing.T) {
	id := MakeId(1, TypeT(1), 0).Allocate().Store()
	remoteOnly := Id{id.Value | Id_Remote_Mask}

	assert.True(t, remoteOnly.IsRemote())

	local := remoteOnly.Local()

	assert.False(t, local.IsRemote())
	assert.True(t, local.IsAllocated(), "Local must not disturb Allocate bit")
	assert.True(t, local.IsStored(), "Local must not disturb Store bit")
	assert.Equal(t, uint64(1), local.GetId())
	assert.Equal(t, TypeT(1), local.GetType())
}

func TestId_Remote_RoundtripsLinkIndex(t *testing.T) {
	id := MakeId(5, TypeT(2), 0)

	remote := id.Remote(3)

	assert.True(t, remote.IsRemote())
	assert.Equal(t, 3, remote.RemoteIndex())
	assert.Equal(t, uint64(5), remote.GetId(), "index/id payload must survive Remote()")
	assert.Equal(t, TypeT(2), remote.GetType(), "type must survive Remote()")
}

// Remote ids intentionally repurpose the Allocate/Store bit positions to
// store the link index (idRemote_Link_Mask overlaps them), so marking an id
// Remote necessarily drops any local Allocate/Store state. This test
// documents that trade-off so a future bit-layout change doesn't silently
// alter it.
func TestId_Remote_DropsLocalAllocateAndStoreBits_ByDesign(t *testing.T) {
	id := MakeId(1, TypeT(1), 0).Allocate().Store()

	remote := id.Remote(1)

	assert.False(t, remote.IsAllocated())
	assert.False(t, remote.IsStored())
}

func TestId_String_DoesNotPanic(t *testing.T) {
	id := MakeId(1, TypeT(1), 0).Allocate()
	assert.NotPanics(t, func() { _ = id.String() })
}

// TestIdLayout pins the bit layout of Id. It must stay identical to the
// handwritten masks Id had before it became a bits declaration: saved Id
// values and the wire format depend on it.
func TestIdLayout(t *testing.T) {
	masks := []struct {
		name string
		got  uint64
		want uint64
	}{
		{"Remote", Id_Remote_Mask, 1 << 63},
		{"Allocated", Id_Allocated_Mask, 1 << 62},
		{"Stored", Id_Stored_Mask, 1 << 61},
		{"flags view", idFlags_Flags_Mask, 0xF << 60},
		{"remote view Remote", idRemote_Remote_Mask, Id_Remote_Mask},
		{"remote view Link", idRemote_Link_Mask, 0x7 << 60},
		{"Type", Id_Type_Mask, 0x7FFF << 45},
		{"Generation", Id_Generation_Mask, 0xF << 41},
		{"World", Id_World_Mask, 0xF << 37},
		{"Id", Id_Id_Mask, 1<<37 - 1},
	}
	for _, m := range masks {
		assert.Equal(t, m.want, m.got, "%s mask", m.name)
	}
	assert.Equal(t, 45, Id_Type_Shift)
	assert.Equal(t, 15, Id_Type_Bits)
	assert.Equal(t, 37, Id_Id_Bits)
	assert.Equal(t, 60, idFlags_Flags_Shift)
	assert.Equal(t, 60, idRemote_Link_Shift)

	// The fields (with the reserved bit 60) tile the word exactly.
	var all uint64
	fields := []uint64{Id_Remote_Mask, Id_Allocated_Mask, Id_Stored_Mask, 1 << 60, Id_Type_Mask, Id_Generation_Mask, Id_World_Mask, Id_Id_Mask}
	for i, a := range fields {
		for _, b := range fields[i+1:] {
			assert.Zero(t, a&b, "masks %#x and %#x overlap", a, b)
		}
		all |= a
	}
	assert.Equal(t, ^uint64(0), all)

	// A fully populated id encodes to the same word as before.
	id := MakeIdGenWorld(123, 456, 7, 9, 0b0110)
	assert.Equal(t, uint64(123|456<<45|7<<37|9<<41|6<<60), id.Value)
	assert.True(t, id.IsAllocated())
	assert.True(t, id.IsStored())
	assert.False(t, id.IsRemote())
	assert.Equal(t, 0b0110, id.flags())
}

// Out-of-range parts are truncated to their field and never leak into the
// neighbouring fields.
func TestMakeIdTruncatesParts(t *testing.T) {
	id := MakeIdGenWorld(1<<37|5, 1<<15|3, 0x1F, 0x1F, 0x1F)
	assert.Equal(t, uint64(5), id.GetId())
	assert.Equal(t, TypeT(3), id.GetType())
	assert.Equal(t, WorldT(0xF), id.GetWorld())
	assert.Equal(t, uint8(0xF), id.GetGeneration())
	assert.Equal(t, 0xF, id.flags())

	id = id.SetType(1<<15 | 1)
	assert.Equal(t, TypeT(1), id.GetType())
	assert.Equal(t, uint8(0xF), id.GetGeneration(), "SetType must not touch Generation")
	assert.True(t, id.IsRemote(), "SetType must not touch the flags")

	r := MakeIdGen(3, 2, 1, 0).Allocate().Remote(9) // link is 3 bits wide
	assert.Equal(t, 1, r.RemoteIndex())
	assert.Equal(t, 0b1001, r.flags(), "Remote replaces all four flag bits: Remote=1, Link=1")
	assert.Equal(t, TypeT(2), r.GetType())
	assert.Equal(t, uint8(1), r.GetGeneration())

	m := MakeIdGenWorld(4, 5, 6, 7, 0b0110).MakeId(9)
	assert.Equal(t, MakeIdGenWorld(9, 5, 6, 7, 0b0110), m, "MakeId keeps everything but the index")
}

func TestIdGeneration(t *testing.T) {
	id := MakeIdGen(7, TypeT(3), 5, 0)
	assert.Equal(t, uint8(5), id.GetGeneration())
	assert.Equal(t, uint64(7), id.GetId())
	assert.Equal(t, TypeT(3), id.GetType())

	moved := id.MakeId(9)
	assert.Equal(t, uint8(5), moved.GetGeneration(), "MakeId must preserve generation")
	assert.Equal(t, uint64(9), moved.GetId())

	next := id.IncGeneration()
	assert.Equal(t, uint8(6), next.GetGeneration())
	assert.Equal(t, uint8(0), next.SetGeneration(15).IncGeneration().GetGeneration(), "generation must wrap at 4 bits")
}

func TestIdWorld(t *testing.T) {
	id := MakeIdGenWorld(5, TypeT(3), 7, 2, 0)
	assert.Equal(t, uint64(5), id.GetId())
	assert.Equal(t, TypeT(3), id.GetType())
	assert.Equal(t, WorldT(7), id.GetWorld())
	assert.Equal(t, uint8(2), id.GetGeneration())

	moved := id.MakeId(9)
	assert.Equal(t, WorldT(7), moved.GetWorld(), "MakeId must preserve world")
	assert.Equal(t, uint8(2), moved.GetGeneration(), "MakeId must preserve generation")
	assert.Equal(t, uint64(9), moved.GetId())
}
