// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file at the root of this tree.

package test

import (
	"testing"

	"gamemath/vector2"
	"gamemath/vector3"
	"gamemath/vector4"
)

// A vector of integers divided by a number is the integer quotient: 49/49
// was 0, 49 times the reciprocal of 49 being just below 1 (R84).
func TestDivByConstantInt(t *testing.T) {
	for n := 1; n < 300; n++ {
		for _, q := range []int{1, 3} {
			f := float64(n)
			if got := vector2.Make(n*q, -n*q).DivByConstant(f); got != vector2.Make(q, -q) {
				t.Fatalf("vector2 %d/%d = %v, want %d", n*q, n, got, q)
			}
			if got := vector2.Make(n*q, -n*q).DivByConstantF(float32(n)); got != vector2.Make(q, -q) {
				t.Fatalf("vector2 %d/float32(%d) = %v, want %d", n*q, n, got, q)
			}
			if got := vector3.Make(n*q, 0, n*q).DivByConstant(f); got != vector3.Make(q, 0, q) {
				t.Fatalf("vector3 %d/%d = %v, want %d", n*q, n, got, q)
			}
			if got := vector4.Make(n*q, 0, 0, n*q).DivByConstant(f); got != vector4.Make(q, 0, 0, q) {
				t.Fatalf("vector4 %d/%d = %v, want %d", n*q, n, got, q)
			}
		}
	}
}
