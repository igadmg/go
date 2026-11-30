// Copyright (c) 2025 Igor Karatayev (github.com/Mishka-Squat/gamemath).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file at the root of this tree.

package rect2

import (
	"iter"
	"math/rand/v2"

	"gamemath/vector2"
)

func (r Of[T]) EachUnitCell() iter.Seq[vector2.Of[T]] {
	return func(yield func(vector2.Of[T]) bool) {
		for x := T(0); x < r.Size.X; x++ {
			for y := T(0); y < r.Size.Y; y++ {
				if !yield(vector2.Make(r.Position.X+x, r.Position.X+y)) {
					return
				}
			}
		}
	}
}

func (r Of[T]) EachRandomGrid(rnd *rand.Rand) iter.Seq[vector2.Of[T]] {
	return func(yield func(vector2.Of[T]) bool) {

	}
}
