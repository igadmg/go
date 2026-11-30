// Copyright (c) 2025 Igor Karatayev (github.com/Mishka-Squat/gamemath).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file at the root of this tree.

package vector3_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"gamemath/vector3"
	"goex/mathex"
	"internal/testassert"
)

type testCaseI interface {
	test(t *testing.T)
}

type readWriteTestCase[T mathex.SignedNumber] struct {
	val vector3.Of[T]
}

func (tc readWriteTestCase[T]) test(t *testing.T) {
	buf := &bytes.Buffer{}

	var v T

	assert.NoError(t, tc.val.Write(buf, binary.LittleEndian))
	assert.Equal(t, binary.Size(v)*3, buf.Len())
	back, err := vector3.Read[T](buf, binary.LittleEndian)
	assert.NoError(t, err)
	assert.Equal(t, tc.val, back)
}

func TestReadWrite(t *testing.T) {
	tests := map[string]testCaseI{
		"float64": readWriteTestCase[float64]{
			val: vector3.Make(1., 2., 3.),
		},
		"float32": readWriteTestCase[float32]{
			val: vector3.Make[float32](1., 2., 3.),
		},
		"int8": readWriteTestCase[int8]{
			val: vector3.Make[int8](1., 2., 3.),
		},
		"int16": readWriteTestCase[int16]{
			val: vector3.Make[int16](1., 2., 3.),
		},
		"int32": readWriteTestCase[int32]{
			val: vector3.Make[int32](1., 2., 3.),
		},
		"int64": readWriteTestCase[int64]{
			val: vector3.Make[int64](1., 2., 3.),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			tc.test(t)
		})
	}
}
