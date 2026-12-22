// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mathex

import (
	"math"
	"slices"
	"testing"
)

func TestGCDLCM(t *testing.T) {
	tests := []struct{ a, b, gcd, lcm int }{
		{12, 18, 6, 36},
		{7, 5, 1, 35},
		{0, 5, 5, 5},
		{5, 0, 5, 5},
		{-4, 6, 2, 12},
	}
	for _, tt := range tests {
		if g := GCD(tt.a, tt.b); g != tt.gcd && g != -tt.gcd {
			t.Errorf("GCD(%d, %d) = %d, want %d", tt.a, tt.b, g, tt.gcd)
		}
		if l := LCM(tt.a, tt.b); l != tt.lcm {
			t.Errorf("LCM(%d, %d) = %d, want %d", tt.a, tt.b, l, tt.lcm)
		}
	}
}

func TestLCMn(t *testing.T) {
	tests := []struct {
		in   []int
		want int
	}{
		{nil, 0},
		{[]int{7}, 7},
		{[]int{2, 3}, 6},
		{[]int{2, 3, 4}, 12},
		{[]int{4, 6, 10}, 60},
	}
	for _, tt := range tests {
		in := slices.Clone(tt.in)
		if got := LCMn(in...); got != tt.want {
			t.Errorf("LCMn(%v) = %d, want %d", tt.in, got, tt.want)
		}
		if !slices.Equal(in, tt.in) {
			t.Errorf("LCMn modified its argument: %v, want %v", in, tt.in)
		}
	}
}

func TestWeightedLCM(t *testing.T) {
	l, w := WeightedLCM(2, 3, 4)
	if l != 12 {
		t.Fatalf("WeightedLCM(2, 3, 4) lcm = %d, want 12", l)
	}
	want := []float32{2.0 / 12, 3.0 / 12, 4.0 / 12}
	if !slices.Equal(w, want) {
		t.Fatalf("WeightedLCM(2, 3, 4) weights = %v, want %v", w, want)
	}
}

func TestScalar(t *testing.T) {
	if got := Npot(5); got != 8 {
		t.Errorf("Npot(5) = %d", got)
	}
	if got := Npot(8); got != 8 {
		t.Errorf("Npot(8) = %d", got)
	}
	if got := Clamp(5, 0, 3); got != 3 {
		t.Errorf("Clamp = %d", got)
	}
	if got := Clamp0(-2, 3); got != 0 {
		t.Errorf("Clamp0 = %d", got)
	}
	if got := Lerp(0.5, 0.0, 10.0); got != 5 {
		t.Errorf("Lerp = %v", got)
	}
	if got := Remap(5.0, 0, 10, 0, 100); got != 50 {
		t.Errorf("Remap = %v", got)
	}
	if got := Wrap(12.0, 0, 10); got != 2 {
		t.Errorf("Wrap(12, 0, 10) = %v", got)
	}
	if got := Abs(-3); got != 3 {
		t.Errorf("Abs = %d", got)
	}
	if got := Fract(2.25); got != 0.25 {
		t.Errorf("Fract = %v", got)
	}
	if !NearZero(1e-9) || NearZero(1e-3) {
		t.Errorf("NearZero")
	}
	if got := MaxA([]int{1, 5, 3}); got != 5 {
		t.Errorf("MaxA = %d", got)
	}
	if got := BiggestF([]int{1, 5, 3}, []float32{10, 20, 30}); got != 20 {
		t.Errorf("BiggestF = %v", got)
	}
	if got := DivideF(4, 1, 2); !slices.Equal(got, []float32{0.25, 0.5}) {
		t.Errorf("DivideF = %v", got)
	}
}

func TestMaxNegative(t *testing.T) {
	if got := MaxA([]int{-3, -1, -2}); got != -1 {
		t.Errorf("MaxA = %d, want -1", got)
	}
	if got := MaxA([]float64{math.NaN(), -3, -1}); got != -1 {
		t.Errorf("MaxA with NaN = %v, want -1", got)
	}
	if got := MaxA([]int{1, 5, 5, 2}); got != 5 {
		t.Errorf("MaxA = %d, want 5", got)
	}
	if got := MaxA[int](nil); got != 0 {
		t.Errorf("MaxA(nil) = %d, want 0", got)
	}
	weights := []int{-3, -1, -2}
	if got := MaxAF([]int{10, 20, 30}, func(i int) int { return weights[i] }); got != 20 {
		t.Errorf("MaxAF = %d, want 20", got)
	}
	if got := BiggestF(weights, []int{10, 20, 30}); got != 20 {
		t.Errorf("BiggestF = %d, want 20", got)
	}
}
