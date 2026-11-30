// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"testing"
)

func Test_FieldFlagsHas(t *testing.T) {
	f := FlagA | FlagDto | FlagRef

	assert.True(t, f.Has(FlagA))
	assert.True(t, f.Has(FlagA|FlagRef))
	assert.False(t, f.Has(FlagSave))
	assert.False(t, f.Has(FlagA|FlagSave), "Has requires every flag, not any")
}

func Test_FieldFlagsString(t *testing.T) {
	assert.Equal(t, "a dto ref", (FlagA | FlagDto | FlagRef).String())
	assert.Equal(t, "", FieldFlags(0).String())
}

func Test_TypeKindString(t *testing.T) {
	assert.Equal(t, "archetype", KindArchetype.String())
	assert.Equal(t, "system", KindSystem.String())
	assert.Equal(t, "invalid", KindInvalid.String())
	assert.Equal(t, "invalid", TypeKind(200).String())
}

func Test_TypeDescField(t *testing.T) {
	d := TypeDesc{
		Name:    "test.UnitEntity",
		Kind:    KindArchetype,
		Version: 3,
		Fields: []FieldDesc{
			{Name: "Model", Type: "*UnitModelComponent", Flags: FlagA},
			{Name: "Nation", Type: "ecs.Ref[NationEntity]", Flags: FlagA | FlagRef},
		},
	}

	f, i, ok := d.Field("Nation")
	require.True(t, ok)
	assert.Equal(t, 1, i)
	assert.True(t, f.Flags.Has(FlagRef))

	_, i, ok = d.Field("Missing")
	assert.False(t, ok)
	assert.Equal(t, -1, i)
}

func Test_PackageSetDescs(t *testing.T) {
	p := Package{}
	p.SetDescs([]*TypeDesc{
		&TypeDesc{Name: "test.Alpha", Kind: KindArchetype},
		&TypeDesc{Name: "test.Beta", Kind: KindComponent},
	})

	require.Len(t, p.TypeDescs(), 2)

	d, ok := p.TypeDescByName("test.Beta")
	require.True(t, ok)
	assert.Equal(t, KindComponent, d.Kind)

	_, ok = p.TypeDescByName("test.Missing")
	assert.False(t, ok)
}

func Test_PackageDescsPointIntoSlice(t *testing.T) {
	// DescsByName must alias the slice, not copies of it: tools look types up
	// by name and expect the same description the list carries.
	p := Package{}
	p.SetDescs([]*TypeDesc{{Name: "test.Alpha", Version: 1}})

	d, ok := p.TypeDescByName("test.Alpha")
	require.True(t, ok)
	assert.Same(t, p.Descs[0], d)
}

func Test_PackageTypeDescsEmpty(t *testing.T) {
	p := Package{}
	assert.Empty(t, p.TypeDescs())
}
