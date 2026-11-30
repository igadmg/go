// Copyright (c) 2025 Igor Karatayev (github.com/Mishka-Squat/gamemath).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file at the root of this tree.

package experiments_test

import (
	"runtime"
	"testing"

	"gamemath/vector3"
)

var accessResult int

func BenchmarkAccessVector(b *testing.B) {
	var r int

	for n := 0; n < b.N; n++ {
		a := vector3.Make(n, n, n)
		r += a.X + a.Y + a.Z
	}

	accessResult = r
	runtime.KeepAlive(r)
}

func BenchmarkAccessMutableVector(b *testing.B) {
	var r int

	for n := 0; n < b.N; n++ {
		a := MVector[int]{n, n, n}
		r += a.X + a.Y + a.Z
	}

	accessResult = r
	runtime.KeepAlive(r)
}
