// Copyright (c) 2023 Eli Davis (github.com/EliCDavis/vector).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file in this directory.

package vector2

import (
	"iter"
)

func (v Of[T]) EnumRegion(w, h T, step ...T) iter.Seq[Of[T]] {
	return func(yield func(Of[T]) bool) {
		sx := T(1)
		sy := T(1)
		if len(step) > 0 {
			sx = step[0]
		}
		if len(step) > 1 {
			sy = step[1]
		}

		for y := v.Y; y <= v.Y+h; y += sy {
			for x := v.X; x <= v.X+w; x += sx {
				if !yield(Of[T]{X: x, Y: y}) {
					return
				}
			}
		}
	}
}

// Enumerate coordinates around vector position
// rw and rh are width and height radiuses of enumerated region
func (v Of[T]) EnumRegionAround(wr, hr T, step ...T) iter.Seq[Of[T]] {
	return func(yield func(Of[T]) bool) {
		sx := T(1)
		sy := T(1)
		if len(step) > 0 {
			sx = step[0]
		}
		if len(step) > 1 {
			sy = step[1]
		}

		for y := v.Y - hr; y <= v.Y+hr; y += sy {
			for x := v.X - wr; x <= v.X+wr; x += sx {
				if !yield(Of[T]{X: x, Y: y}) {
					return
				}
			}
		}
	}
}

// EnumRegionOrigin returns the points of the region from the origin to v,
// stepping by step (1 by default).
func (v Of[T]) EnumRegionOrigin(step ...T) iter.Seq[Of[T]] {
	return func(yield func(Of[T]) bool) {
		sx := T(1)
		sy := T(1)
		if len(step) > 0 {
			sx = step[0]
		}
		if len(step) > 1 {
			sy = step[1]
		}

		for y := T(0); y < v.Y; y += sy {
			for x := T(0); x < v.X; x += sx {
				if !yield(Of[T]{X: x, Y: y}) {
					return
				}
			}
		}
	}
}
