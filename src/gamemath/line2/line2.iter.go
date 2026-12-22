// Copyright (c) 2025 Igor Karatayev (github.com/Mishka-Squat/gamemath).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file at the root of this tree.

package line2

import (
	"iter"
	"math"

	"gamemath/vector2"
	"goex/mathex"
	"xiter"
)

// Enum yields the points of the line from a to b (Bresenham): a, then a step of
// 1 along the longer axis each time, with one along the other where the line
// needs it. The last point is b, or the nearest to it if b is not a whole
// number of steps away.
func Enum[T mathex.SignedNumber](a, b vector2.Of[T]) iter.Seq[vector2.Of[T]] {
	d := a.Sub(b).Abs()

	sx := -1
	if a.X < b.X {
		sx = 1
	}
	sy := -1
	if a.Y < b.Y {
		sy = 1
	}

	err := d.X - d.Y
	// Not from d, which may overflow in a small T.
	steps := int(math.Round(max(
		math.Abs(float64(b.X)-float64(a.X)),
		math.Abs(float64(b.Y)-float64(a.Y)))))

	return func(yield func(vector2.Of[T]) bool) {
		err := err
		for p, i := a, 0; ; i++ {
			// Send current coordinate to the caller
			if !yield(p) {
				return
			}
			if i >= steps {
				return
			}

			e2 := 2 * err
			if e2 > -d.Y {
				err -= d.Y
				p.X += T(sx)
			}
			if e2 < d.X {
				err += d.X
				p.Y += T(sy)
			}
		}
	}
}

func (l Of[T]) Enum() iter.Seq[vector2.Of[T]] {
	return Enum(l.A, l.B)
}

// Enum4 - 4-connected line from a to b (no diagonal steps), both ends included, |dx|+|dy|+1 points.
// Every step goes along the axis whose next cell border the line crosses first, ties step along Y.
func Enum4[T mathex.SignedNumber](a, b vector2.Of[T]) iter.Seq[vector2.Of[T]] {
	d := b.Sub(a).Abs()

	sx := T(-1)
	if a.X < b.X {
		sx = 1
	}
	sy := T(-1)
	if a.Y < b.Y {
		sy = 1
	}

	return func(yield func(vector2.Of[T]) bool) {
		p := a
		if !yield(p) {
			return
		}
		for ix, iy := T(0), T(0); ix < d.X || iy < d.Y; {
			if (1+2*ix)*d.Y < (1+2*iy)*d.X {
				p.X += sx
				ix++
			} else {
				p.Y += sy
				iy++
			}
			if !yield(p) {
				return
			}
		}
	}
}

func (l Of[T]) Enum4() iter.Seq[vector2.Of[T]] {
	return Enum4(l.A, l.B)
}

func (c Of[T]) EnumScoreCheck() iter.Seq2[vector2.Of[T], *float32] {
	return func(yield func(vector2.Of[T], *float32) bool) {
		var score float32
		var prev_xy vector2.Of[T]
		for line_i, line_xy := range xiter.Enumerate(Enum(c.A, c.B)) {
			if line_i == 0 {
				prev_xy = line_xy
				continue
			}

			delta_score := score
			if !yield(line_xy, &delta_score) {
				return
			}
			// returns delta score in score
			if delta_score < 0 {
				return
			} else {
				var length_coef float32 = 1
				d_xy := line_xy.Sub(prev_xy)
				if d_xy.X != 0 && d_xy.Y != 0 {
					length_coef = math.Sqrt2
				}

				score = score + length_coef*delta_score
			}

			prev_xy = line_xy
		}
	}
}
