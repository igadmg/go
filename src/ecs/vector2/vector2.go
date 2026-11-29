// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package vector2 provides the 2D integer vectors used by ecs grids.
//
// It is a small, dependency-free subset of the gamemath/vector2 package. Only
// the operations used by package ecs are provided.
package vector2

// Signed is the set of signed integer types supported by Of.
type Signed interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64
}

// Of is a pair of signed integers.
type Of[T Signed] struct {
	X T
	Y T
}

// Int is the default integer vector.
type Int = Of[int]

// Make returns a vector with the given coordinates.
func Make[T Signed](x, y T) Of[T] {
	return Of[T]{X: x, Y: y}
}

// MakeInt returns an Int vector.
func MakeInt[XT, YT Signed](x XT, y YT) Int {
	return Int{X: int(x), Y: int(y)}
}

// Zero returns the zero vector.
func Zero[T Signed]() Of[T] {
	return Of[T]{}
}

// Add returns v + o.
func (v Of[T]) Add(o Of[T]) Of[T] {
	return Of[T]{X: v.X + o.X, Y: v.Y + o.Y}
}

// AddXY returns v + (x, y).
func (v Of[T]) AddXY(x, y T) Of[T] {
	return Of[T]{X: v.X + x, Y: v.Y + y}
}

// SubXY returns v - (x, y).
func (v Of[T]) SubXY(x, y T) Of[T] {
	return Of[T]{X: v.X - x, Y: v.Y - y}
}

// Clamp0V clamps both coordinates to [0, max].
func (v Of[T]) Clamp0V(limit Of[T]) Of[T] {
	return Of[T]{
		X: min(max(v.X, 0), limit.X),
		Y: min(max(v.Y, 0), limit.Y),
	}
}

// Product returns X*Y.
func (v Of[T]) Product() T {
	return v.X * v.Y
}

// GreaterEq reports whether a >= b in both coordinates.
func GreaterEq[T Signed](a, b Of[T]) bool {
	return a.X >= b.X && a.Y >= b.Y
}

// Less reports whether a < b in both coordinates.
func Less[T Signed](a, b Of[T]) bool {
	return a.X < b.X && a.Y < b.Y
}
