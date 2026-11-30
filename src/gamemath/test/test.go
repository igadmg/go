// Copyright (c) 2025 Igor Karatayev (github.com/Mishka-Squat/gamemath).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file at the root of this tree.

package test

import (
	"gamemath/rect2"
	"gamemath/vector2"
	"gamemath/vector3"
	"goex/mathex"
	"internal/testassert"
)

func AssertVector2InDelta[T mathex.SignedNumber](t assert.TestingT, expected, actual vector2.Of[T], delta float64) {
	assert.InDelta(t, expected.X, actual.X, delta)
	assert.InDelta(t, expected.Y, actual.Y, delta)
}

func AssertVector3InDelta[T mathex.SignedNumber](t assert.TestingT, expected, actual vector3.Of[T], delta float64) {
	assert.InDelta(t, expected.X, actual.X, delta)
	assert.InDelta(t, expected.Y, actual.Y, delta)
	assert.InDelta(t, expected.Z, actual.Z, delta)
}

func AssertRectangle2InDelta[T mathex.SignedNumber](t assert.TestingT, expected, actual rect2.Of[T], delta float64) {
	AssertVector2InDelta(t, expected.Position, actual.Position, delta)
	AssertVector2InDelta(t, expected.Size, actual.Size, delta)
}
