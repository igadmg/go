// Copyright (c) 2025 Igor Karatayev (github.com/Mishka-Squat/gamemath).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file at the root of this tree.

// Benchmarks that informed the design of the vector types, ported from
// github.com/EliCDavis/vector: a method that takes and returns the struct by
// value is as fast as any other, one that goes through a pointer is slower,
// and an accessor costs nothing over a field.
package experiments_test

import (
	"runtime"
	"testing"

	"gamemath/vector3"
)

var addResultFloat64 vector3.Of[float64]
var addResultMFloat64 MVector[float64]

func BenchmarkAddVector(b *testing.B) {
	var r vector3.Of[float64]
	va := vector3.Make(1., 2., 3.)
	vb := vector3.Make(2., 3., 4.)

	for n := 0; n < b.N; n++ {
		r = r.Add(va).MulByVector(va).
			Add(va.Reciprocal()).MulByVector(va.Reciprocal()).
			MulByVector(vb.Reciprocal()).Add(vb.Reciprocal())
	}
	addResultFloat64 = r
	runtime.KeepAlive(r)
}

func BenchmarkAddMutableVector(b *testing.B) {
	var r MVector[float64]
	va := MVector[float64]{1., 2., 3.}
	vb := MVector[float64]{2., 3., 4.}

	for n := 0; n < b.N; n++ {
		r = r.Add(va).MulByVector(va).
			Add(va.Reciprocal()).MulByVector(va.Reciprocal()).
			MulByVector(vb.Reciprocal()).Add(vb.Reciprocal())
	}
	addResultMFloat64 = r
	runtime.KeepAlive(r)
}

func BenchmarkAddMutableVectorInPlace(b *testing.B) {
	var r MVector[float64]
	va := MVector[float64]{1., 2., 3.}
	vb := MVector[float64]{2., 3., 4.}
	for n := 0; n < b.N; n++ {
		r.AddInPlace(va)
		r.MultInPlace(va)
		r.AddInPlace(va.Reciprocal())
		r.MultInPlace(va.Reciprocal())
		r.MultInPlace(vb.Reciprocal())
		r.AddInPlace(vb.Reciprocal())
	}
	addResultMFloat64 = r
	runtime.KeepAlive(r)
}

func BenchmarkAddMutableVectorInPlaceUsingPointer(b *testing.B) {
	var r *MVector[float64] = &MVector[float64]{1, 2, 3}
	va := MVector[float64]{1., 2., 3.}
	vb := MVector[float64]{2., 3., 4.}

	for n := 0; n < b.N; n++ {
		r.AddInPlace(va)
		r.MultInPlace(va)
		r.AddInPlace(va.Reciprocal())
		r.MultInPlace(va.Reciprocal())
		r.MultInPlace(vb.Reciprocal())
		r.AddInPlace(vb.Reciprocal())
	}

	addResultMFloat64 = *r
	runtime.KeepAlive(r)
}

func BenchmarkAddMutableVectorInPlaceDirect(b *testing.B) {
	var r MVector[float64]
	va := MVector[float64]{1., 2., 3.}
	vb := MVector[float64]{2., 3., 4.}
	for n := 0; n < b.N; n++ {
		r.X = ((r.X+va.X)*va.X+1/va.X)/va.X/vb.X + 1/vb.X
		r.Y = ((r.Y+va.Y)*va.Y+1/va.Y)/va.Y/vb.Y + 1/vb.Y
		r.Z = ((r.Z+va.Z)*va.Z+1/va.Z)/va.Z/vb.Z + 1/vb.Z
	}
	addResultMFloat64 = r
	runtime.KeepAlive(r)
}

func BenchmarkAddMutableVectorInPlaceWithReturn(b *testing.B) {
	var r MVector[float64]
	va := MVector[float64]{1., 2., 3.}
	vb := MVector[float64]{2., 3., 4.}
	for n := 0; n < b.N; n++ {
		r.AddInPlaceAndReturn(va)
		r.MultInPlaceAndReturn(va)
		r.AddInPlaceAndReturn(va.Reciprocal())
		r.MultInPlaceAndReturn(va.Reciprocal())
		r.MultInPlaceAndReturn(vb.Reciprocal())
		r.AddInPlaceAndReturn(vb.Reciprocal())
	}
	addResultMFloat64 = r
	runtime.KeepAlive(r)
}

func BenchmarkAddMutableVectorInPlaceWithReturnUsingPointer(b *testing.B) {
	var r *MVector[float64] = &MVector[float64]{1, 2, 3}
	va := MVector[float64]{1., 2., 3.}
	vb := MVector[float64]{2., 3., 4.}

	for n := 0; n < b.N; n++ {
		r.AddInPlaceAndReturn(va)
		r.MultInPlaceAndReturn(va)
		r.AddInPlaceAndReturn(va.Reciprocal())
		r.MultInPlaceAndReturn(va.Reciprocal())
		r.MultInPlaceAndReturn(vb.Reciprocal())
		r.AddInPlaceAndReturn(vb.Reciprocal())
	}

	addResultMFloat64 = *r
	runtime.KeepAlive(r)
}

func BenchmarkAddMutableVectorInPlaceTakingPointerUsingPointer(b *testing.B) {
	var r *MVector[float64] = &MVector[float64]{1, 2, 3}
	va := &MVector[float64]{1., 2., 3.}
	vb := &MVector[float64]{2., 3., 4.}

	for n := 0; n < b.N; n++ {
		ra := va.Reciprocal()
		rb := vb.Reciprocal()
		r.AddInPlaceTakingPointer(va)
		r.MultInPlaceTakingPointer(va)
		r.AddInPlaceTakingPointer(&ra)
		r.MultInPlaceTakingPointer(&ra)
		r.MultInPlaceTakingPointer(&rb)
		r.AddInPlaceTakingPointer(&rb)
	}

	addResultMFloat64 = *r
	runtime.KeepAlive(r)
	runtime.KeepAlive(addResultMFloat64)
}
