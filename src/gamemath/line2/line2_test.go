// Copyright (c) 2025 Igor Karatayev (github.com/Mishka-Squat/gamemath).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file at the root of this tree.

package line2_test

import (
	"testing"

	"gamemath/line2"
	"gamemath/vector2"
	"internal/testassert"
)

func collect[T any](seq func(yield func(T) bool)) []T {
	var out []T
	for v := range seq {
		out = append(out, v)
	}
	return out
}

func TestEnumIncludesEndpoints(t *testing.T) {
	tests := map[string]struct {
		a vector2.Int
		b vector2.Int
	}{
		"horizontal +x":       {a: vector2.Make(0, 0), b: vector2.Make(5, 0)},
		"horizontal -x":       {a: vector2.Make(5, 0), b: vector2.Make(0, 0)},
		"vertical +y":         {a: vector2.Make(0, 0), b: vector2.Make(0, 5)},
		"vertical -y":         {a: vector2.Make(0, 5), b: vector2.Make(0, 0)},
		"diagonal +x+y":       {a: vector2.Make(0, 0), b: vector2.Make(4, 4)},
		"diagonal -x-y":       {a: vector2.Make(4, 4), b: vector2.Make(0, 0)},
		"diagonal +x-y":       {a: vector2.Make(0, 4), b: vector2.Make(4, 0)},
		"shallow slope":       {a: vector2.Make(0, 0), b: vector2.Make(7, 2)},
		"steep slope":         {a: vector2.Make(0, 0), b: vector2.Make(2, 7)},
		"negative quadrant":   {a: vector2.Make(-3, -2), b: vector2.Make(2, 3)},
		"single point (a==b)": {a: vector2.Make(2, 2), b: vector2.Make(2, 2)},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			points := collect(line2.Enum(tc.a, tc.b))

			assert.Contains(t, points, tc.a, "a should be included in the enumerated line")
			assert.Contains(t, points, tc.b, "b should be included in the enumerated line")
		})
	}
}

func TestEnumMethodIncludesEndpoints(t *testing.T) {
	l := line2.Make(vector2.Make(1, 1), vector2.Make(6, 3))

	points := collect(l.Enum())

	assert.Contains(t, points, l.A)
	assert.Contains(t, points, l.B)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func assertEnum4(t *testing.T, a, b vector2.Int, points []vector2.Int) {
	d := b.Sub(a).Abs()
	if !assert.Len(t, points, d.X+d.Y+1, "4-connected line has |dx|+|dy|+1 points") {
		return
	}
	assert.Equal(t, a, points[0], "line starts at a")
	assert.Equal(t, b, points[len(points)-1], "line ends at b")

	lo := vector2.Make(min(a.X, b.X), min(a.Y, b.Y))
	hi := vector2.Make(max(a.X, b.X), max(a.Y, b.Y))
	for i, p := range points {
		assert.True(t, p.X >= lo.X && p.X <= hi.X && p.Y >= lo.Y && p.Y <= hi.Y, "point %v is out of bounding box", p)
		if i > 0 {
			s := p.Sub(points[i-1])
			assert.Equal(t, 1, abs(s.X)+abs(s.Y), "step %v -> %v is not 4-connected", points[i-1], p)
		}
	}
}

func TestEnum4(t *testing.T) {
	tests := map[string]struct {
		a vector2.Int
		b vector2.Int
	}{
		"horizontal +x":       {a: vector2.Make(0, 0), b: vector2.Make(5, 0)},
		"horizontal -x":       {a: vector2.Make(5, 0), b: vector2.Make(0, 0)},
		"vertical +y":         {a: vector2.Make(0, 0), b: vector2.Make(0, 5)},
		"vertical -y":         {a: vector2.Make(0, 5), b: vector2.Make(0, 0)},
		"diagonal +x+y":       {a: vector2.Make(0, 0), b: vector2.Make(4, 4)},
		"diagonal -x-y":       {a: vector2.Make(4, 4), b: vector2.Make(0, 0)},
		"diagonal +x-y":       {a: vector2.Make(0, 4), b: vector2.Make(4, 0)},
		"shallow slope":       {a: vector2.Make(0, 0), b: vector2.Make(7, 2)},
		"steep slope":         {a: vector2.Make(0, 0), b: vector2.Make(2, 7)},
		"negative quadrant":   {a: vector2.Make(-3, -2), b: vector2.Make(2, 3)},
		"single point (a==b)": {a: vector2.Make(2, 2), b: vector2.Make(2, 2)},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assertEnum4(t, tc.a, tc.b, collect(line2.Enum4(tc.a, tc.b)))
		})
	}
}

func TestEnum4Method(t *testing.T) {
	l := line2.Make(vector2.Make(1, 1), vector2.Make(6, 3))

	assertEnum4(t, l.A, l.B, collect(l.Enum4()))
}

// Coordinates that are not a whole number of steps apart: the line ends at
// the point nearest to b.
func TestEnumFraction(t *testing.T) {
	f := func(xs ...float64) (ps []vector2.Float64) {
		for i := 0; i < len(xs); i += 2 {
			ps = append(ps, vector2.Make(xs[i], xs[i+1]))
		}
		return ps
	}
	for _, tc := range []struct{ line, want []vector2.Float64 }{
		{f(0, 0, 2.25, 0), f(0, 0, 1, 0, 2, 0)},
		{f(0, 0, -2.75, 0), f(0, 0, -1, 0, -2, 0, -3, 0)},
		{f(0.5, 1, 0.5, 3), f(0.5, 1, 0.5, 2, 0.5, 3)},
		{f(0, 0, 0.25, 0.25), f(0, 0)},
		{f(0, 0, 2.5, 2.5), f(0, 0, 1, 1, 2, 2, 3, 3)},
	} {
		var got []vector2.Float64
		for p := range line2.Enum(tc.line[0], tc.line[1]) {
			if got = append(got, p); len(got) > 10 {
				break
			}
		}
		assert.Equal(t, tc.want, got)
	}
	// So far from zero that a step changes nothing.
	n := 0
	for range line2.Enum(vector2.Make[float32](1<<25, 0), vector2.Make[float32](1<<25+4, 0)) {
		if n++; n > 10 {
			t.Fatal("no end")
		}
	}
}

// The line of integers ends exactly at b, also if the difference of the
// coordinates does not fit in their type.
func TestEnumWhole(t *testing.T) {
	for x := -9; x <= 9; x++ {
		for y := -9; y <= 9; y++ {
			points := collect(line2.Enum(vector2.Make(1, 2), vector2.Make(1+x, 2+y)))
			if n := max(x, -x, y, -y) + 1; len(points) != n || points[n-1] != vector2.Make(1+x, 2+y) {
				t.Errorf("to (%d, %d): %v", x, y, points)
			}
		}
	}
	line := line2.Enum(vector2.Make(0, 0), vector2.Make(7, 2))
	want := collect(line)
	for range line {
		break
	}
	assert.Equal(t, want, collect(line)) // a second walk starts anew
	if n := len(collect(line2.Enum(vector2.Make[int8](-100, 0), vector2.Make[int8](100, 0)))); n != 201 {
		t.Errorf("int8: %d points, want 201", n)
	}
}
