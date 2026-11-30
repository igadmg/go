// Copyright (c) 2025 Igor Karatayev (github.com/Mishka-Squat/gamemath).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file at the root of this tree.

package contains2

import (
	"testing"

	"gamemath/rect2"
	"gamemath/vector2"
	"internal/testassert"
)

func TestRectRect(t *testing.T) {
	a := rect2.MakeFloat32(
		vector2.MakeFloat32(5, 5),
		vector2.MakeFloat32(20, 40),
	)

	b := rect2.MakeFloat32(
		vector2.MakeFloat32(55, 95),
		vector2.MakeFloat32(20, 40),
	)

	r, q := RectRect(a, b)
	assert.Equal(t, r, Exclude)
	assert.Equal(t, q, Right|Bottom)
}
