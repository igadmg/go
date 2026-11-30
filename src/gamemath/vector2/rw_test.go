// Copyright (c) 2023 Eli Davis (github.com/EliCDavis/vector).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file in this directory.

package vector2_test

import (
	"bytes"
	"encoding/binary"
	"testing"

	"gamemath/vector2"
	"goex/mathex"
	"internal/testassert"
)

type testCaseI interface {
	test(t *testing.T)
}

type readWriteTestCase[T mathex.SignedNumber] struct {
	val vector2.Of[T]
}

func (tc readWriteTestCase[T]) test(t *testing.T) {
	buf := &bytes.Buffer{}

	var v T

	assert.NoError(t, tc.val.Write(buf, binary.LittleEndian))
	assert.Equal(t, binary.Size(v)*2, buf.Len())
	back, err := vector2.Read[T](buf, binary.LittleEndian)
	assert.NoError(t, err)
	assert.Equal(t, tc.val, back)
}

func TestReadWrite(t *testing.T) {
	tests := map[string]testCaseI{
		"float64": readWriteTestCase[float64]{
			val: vector2.Make(1., 2.),
		},
		"float32": readWriteTestCase[float32]{
			val: vector2.Make[float32](1., 2.),
		},
		"int8": readWriteTestCase[int8]{
			val: vector2.Make[int8](1., 2.),
		},
		"int16": readWriteTestCase[int16]{
			val: vector2.Make[int16](1., 2.),
		},
		"int32": readWriteTestCase[int32]{
			val: vector2.Make[int32](1., 2.),
		},
		"int64": readWriteTestCase[int64]{
			val: vector2.Make[int64](1., 2.),
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			tc.test(t)
		})
	}
}
