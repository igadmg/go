// Copyright (c) 2025 Igor Karatayev (github.com/Mishka-Squat/gamemath).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file at the root of this tree.

package rect2_test

import (
	"slices"
	"testing"

	"gamemath/rect2"
	. "gamemath/test"
	"gamemath/vector2"
)

func TestOperations(t *testing.T) {
	start := rect2.Make(vector2.Make(1.2, -2.4), vector2.Make(10.8, 12.4))

	//randSource := rand.NewSource(42)
	//r := rand.New(randSource)

	tests := map[string]struct {
		want rect2.Float64
		got  rect2.Float64
	}{
		"x":     {got: start.SetX(4), want: rect2.Make(vector2.Make(4, -2.4), vector2.Make(10.8, 12.4))},
		"y":     {got: start.SetY(4), want: rect2.Make(vector2.Make(1.2, 4), vector2.Make(10.8, 12.4))},
		"addx":  {got: start.AddX(4), want: rect2.Make(vector2.Make(5.2, -2.4), vector2.Make(10.8, 12.4))},
		"addy":  {got: start.AddY(4), want: rect2.Make(vector2.Make(1.2, 1.6), vector2.Make(10.8, 12.4))},
		"floor": {got: start.Floor(), want: rect2.Make(vector2.Make(1., -3.), vector2.Make(10., 12.))},
		"ceil":  {got: start.Ceil(), want: rect2.Make(vector2.Make(2., -2.), vector2.Make(11., 13.))},
		"round": {got: start.Round(), want: rect2.Make(vector2.Make(1., -2.), vector2.Make(11., 12.))},
		//"sqrt":           {got: start.Sqrt(), want: vector2.New(1.0954451, math.NaN())},
		//"clamp":          {got: start.Clamp(1, 2), want: vector2.New(1.2, 1.)},
		//"clampv":         {got: start.ClampV(vector2.New(0., 0.8), vector2.New(1., 2)), want: vector2.New(1., 0.8)},
		//"clamp0v":        {got: start.Clamp0V(vector2.New(1., 2.)), want: vector2.New(1., 0)},
		//"perpendicular":  {got: start.Perpendicular(), want: vector2.New(-2.4, -1.2)},
		//"normalized":     {got: start.Normalized(), want: vector2.New(0.447213, -.894427)},
		"scale":          {got: start.Scale(2.), want: rect2.Make(vector2.Make(1.2, -2.4), vector2.Make(21.6, 24.8))},
		"scale f":        {got: start.ScaleF(2.), want: rect2.Make(vector2.Make(1.2, -2.4), vector2.Make(21.6, 24.8))},
		"scale by vec":   {got: start.ScaleByVector(vector2.Make(2., 4.)), want: rect2.Make(vector2.Make(1.2, -2.4), vector2.Make(21.6, 49.6))},
		"scale by vec f": {got: start.ScaleByVectorF(vector2.Make[float32](2., 4.)), want: rect2.Make(vector2.Make(1.2, -2.4), vector2.Make(21.6, 49.6))},
		"scale by xy":    {got: start.ScaleByXY(2., 4.), want: rect2.Make(vector2.Make(1.2, -2.4), vector2.Make(21.6, 49.6))},
		"scale by xy f":  {got: start.ScaleByXYF(2., 4.), want: rect2.Make(vector2.Make(1.2, -2.4), vector2.Make(21.6, 49.6))},
		"zoom":           {got: start.Zoom(2.), want: rect2.Make(vector2.Make(2.4, -4.8), vector2.Make(21.6, 24.8))},
		"zoom f":         {got: start.ZoomF(2.), want: rect2.Make(vector2.Make(2.4, -4.8), vector2.Make(21.6, 24.8))},
		"zoom by vec":    {got: start.ZoomByVector(vector2.Make(2., 4.)), want: rect2.Make(vector2.Make(2.4, -9.6), vector2.Make(21.6, 49.6))},
		"zoom by vec f":  {got: start.ZoomByVectorF(vector2.Make[float32](2., 4.)), want: rect2.Make(vector2.Make(2.4, -9.6), vector2.Make(21.6, 49.6))},
		"zoom by xy":     {got: start.ZoomByXY(2., 4.), want: rect2.Make(vector2.Make(2.4, -9.6), vector2.Make(21.6, 49.6))},
		"zoom by xy f":   {got: start.ZoomByXYF(2., 4.), want: rect2.Make(vector2.Make(2.4, -9.6), vector2.Make(21.6, 49.6))},
		//"mul by vec":    {got: start.MulByVector(vector2.New(2., 4.)), want: vector2.New(2.4, -9.6)},
		//"div by vec":     {got: start.DivByVector(vector2.New(2., 4.)), want: vector2.New(0.6, -0.6)},
		//"center":         {got: vector2.Midpoint(start, vector2.New(2.4, 2.4)), want: vector2.New(1.8, 0.)},
		//"fill":           {got: vector2.Fill(9.3), want: vector2.New(9.3, 9.3)},
		//"yx":             {got: start.YX(), want: vector2.New(-2.4, 1.2)},
		//"random":         {got: vector2.Rand(r), want: vector2.New(.373028361, 0.066000496)},
		//"flip":           {got: start.Flip(), want: vector2.New(-1.2, 2.4)},
		//"flipX":          {got: start.FlipX(), want: vector2.New(-1.2, -2.4)},
		//"flipY":          {got: start.FlipY(), want: vector2.New(1.2, 2.4)},

		// Math package functions
		//"log":   {got: start.Log(), want: vector2.New(0.1823215, math.NaN())},
		//"log10": {got: start.Log10(), want: vector2.New(0.0791812, math.NaN())},
		//"log2":  {got: start.Log2(), want: vector2.New(0.263034, math.NaN())},
		//"exp":   {got: start.Exp(), want: vector2.New(3.320116, 0.090717)},
		//"exp2":  {got: start.Exp2(), want: vector2.New(2.297396, 0.189464)},
		//"expm1": {got: start.Expm1(), want: vector2.New(2.320116, -0.909282)},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			AssertRectangle2InDelta(t, tc.want, tc.got, 0.00001)
		})
	}
}

func TestContains(t *testing.T) {
	tests := map[string]struct {
		rect     rect2.Float64
		point    vector2.Float64
		expected bool
	}{
		"point inside rectangle": {
			rect:     rect2.Make(vector2.Make(1.0, 1.0), vector2.Make(4.0, 4.0)),
			point:    vector2.Make(2.0, 2.0),
			expected: true,
		},
		"point on edge of rectangle": {
			rect:     rect2.Make(vector2.Make(1.0, 1.0), vector2.Make(4.0, 4.0)),
			point:    vector2.Make(1.0, 1.0),
			expected: true,
		},
		"point outside rectangle": {
			rect:     rect2.Make(vector2.Make(1.0, 1.0), vector2.Make(4.0, 4.0)),
			point:    vector2.Make(6.0, 5.0),
			expected: false,
		},
		"point on opposite edge of rectangle": {
			rect:     rect2.Make(vector2.Make(1.0, 1.0), vector2.Make(4.0, 4.0)),
			point:    vector2.Make(4.0, 4.0),
			expected: true,
		},
		"point outside negative coordinates": {
			rect:     rect2.Make(vector2.Make(-5.0, -5.0), vector2.Make(10.0, 10.0)),
			point:    vector2.Make(-6.0, -6.0),
			expected: false,
		},
		"point inside negative coordinates": {
			rect:     rect2.Make(vector2.Make(-5.0, -5.0), vector2.Make(10.0, 10.0)),
			point:    vector2.Make(-4.0, -4.0),
			expected: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result := tc.rect.Contains(tc.point)
			if result != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, result)
			}
		})
	}
}

func TestEachUnitCell(t *testing.T) {
	var got []vector2.Int
	for c := range rect2.Make(vector2.Make(10, 20), vector2.Make(2, 2)).EachUnitCell() {
		got = append(got, c)
	}
	want := []vector2.Int{{X: 10, Y: 20}, {X: 10, Y: 21}, {X: 11, Y: 20}, {X: 11, Y: 21}}
	if !slices.Equal(got, want) {
		t.Errorf("EachUnitCell = %v, want %v", got, want)
	}
}

// SetA and SetB move one corner and keep the other.
func TestSetCorner(t *testing.T) {
	r := rect2.Make(vector2.Make(10, 20), vector2.Make(5, 6))
	p := vector2.Make(12, 23)
	if got := r.SetA(p); got.A() != p || got.B() != r.B() {
		t.Errorf("SetA = %v, want the corners %v and %v", got, p, r.B())
	}
	if got := r.SetB(p); got.A() != r.A() || got.B() != p {
		t.Errorf("SetB = %v, want the corners %v and %v", got, r.A(), p)
	}
}

func TestCenter(t *testing.T) {
	const big = 1<<24 + 1 // no float32 holds it
	if got, want := rect2.MakeXYWH(1, 2, 2*big, -2*big).Center(), vector2.Make(1+big, 2-big); got != want {
		t.Errorf("Center = %v, want %v", got, want)
	}
	const huge = 1<<53 + 1 // no float64 holds it
	if got, want := rect2.MakeXYWH[int64](0, 0, 2*huge, 0).Center(), vector2.Make[int64](huge, 0); got != want {
		t.Errorf("Center = %v, want %v", got, want)
	}
	if got, want := rect2.MakeXYWH(0, 0, 5, -5).Center(), vector2.Make(2, -2); got != want {
		t.Errorf("Center of an odd size = %v, want %v", got, want)
	}
	if got, want := rect2.MakeXYWH(0, 0, 10.8, 5).Center(), vector2.Make(5.4, 2.5); got != want {
		t.Errorf("Center = %v, want %v", got, want)
	}
}

// Centered moves the rectangle by its center; it does not put the center at
// the old position.
func TestCentered(t *testing.T) {
	r := rect2.MakeXYWH(10, 20, 4, 6)
	if got, want := r.Centered(), rect2.MakeXYWH(22, 43, 4, 6); got != want {
		t.Errorf("Centered = %v, want %v", got, want)
	}
	if got, want := rect2.MakeXYWH(0, 0, 4, 6).Centered(), rect2.MakeXYWH(2, 3, 4, 6); got != want {
		t.Errorf("Centered = %v, want %v", got, want)
	}
}
