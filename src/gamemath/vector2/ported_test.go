// Copyright (c) 2023 Eli Davis (github.com/EliCDavis/vector).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file in this directory.

package vector2_test

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"testing"

	"gamemath/test"
	"gamemath/vector2"
	"internal/testassert"
)

func TestToIntConversions(t *testing.T) {
	start := vector2.Make(1.2, -2.4)

	tests := map[string]struct {
		want vector2.Int
		got  vector2.Int
	}{
		"round to int": {want: start.RoundToInt(), got: vector2.Make(1, -2)},
		"floor to int": {want: start.FloorToInt(), got: vector2.Make(1, -3)},
		"ceil to int":  {want: start.CeilToInt(), got: vector2.Make(2, -2)},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			test.AssertVector2InDelta(t, tc.want, tc.got, 0.000001)
		})
	}
}

func TestDistances(t *testing.T) {
	tests := map[string]struct {
		a    vector2.Float64
		b    vector2.Float64
		want float64
	}{
		"(0, 0), (0, 0)":  {a: vector2.Zero[float64](), b: vector2.Make(0., 0.), want: 0},
		"(0, 0), (0, 1)":  {a: vector2.Zero[float64](), b: vector2.Make(0., 1.), want: 1},
		"(0, -1), (0, 1)": {a: vector2.Make(0., -1.), b: vector2.Make(0., 1.), want: 2},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.InDelta(t, tc.want, tc.a.Distance(tc.b), 0.000001)
		})
	}
}

func TestOperations(t *testing.T) {
	start := vector2.Make(1.2, -2.4)

	randSource := rand.NewPCG(42, 1337)
	r := rand.New(randSource)

	tests := map[string]struct {
		want vector2.Float64
		got  vector2.Float64
	}{
		"x":              {got: start.SetX(4), want: vector2.Make(4., -2.4)},
		"y":              {got: start.SetY(4), want: vector2.Make(1.2, 4.)},
		"addx":           {got: start.AddX(4), want: vector2.Make(5.2, -2.4)},
		"addy":           {got: start.AddY(4), want: vector2.Make(1.2, 1.6)},
		"abs":            {got: start.Abs(), want: vector2.Make(1.2, 2.4)},
		"floor":          {got: start.Floor(), want: vector2.Make(1., -3.)},
		"ceil":           {got: start.Ceil(), want: vector2.Make(2., -2.)},
		"round":          {got: start.Round(), want: vector2.Make(1., -2.)},
		"sqrt":           {got: start.Sqrt(), want: vector2.Make(1.0954451, math.NaN())},
		"clamp":          {got: start.Clamp(1, 2), want: vector2.Make(1.2, 1.)},
		"clampv":         {got: start.ClampV(vector2.Make(0., 0.8), vector2.Make(1., 2)), want: vector2.Make(1., 0.8)},
		"clamp0v":        {got: start.Clamp0V(vector2.Make(1., 2.)), want: vector2.Make(1., 0)},
		"perpendicular":  {got: start.Perpendicular(), want: vector2.Make(-2.4, -1.2)},
		"normalized":     {got: start.Normalized(), want: vector2.Make(0.447213, -.894427)},
		"scale":          {got: start.Scale(2.), want: vector2.Make(2.4, -4.8)},
		"scale f":        {got: start.ScaleF(2.), want: vector2.Make(2.4, -4.8)},
		"scale by vec":   {got: start.ScaleByVector(vector2.Make(2., 4.)), want: vector2.Make(2.4, -9.6)},
		"scale by vec f": {got: start.ScaleByVectorF(vector2.Make[float32](2., 4.)), want: vector2.Make(2.4, -9.6)},
		"mul by vec":     {got: start.MulByVector(vector2.Make(2., 4.)), want: vector2.Make(2.4, -9.6)},
		"div by vec":     {got: start.DivByVector(vector2.Make(2., 4.)), want: vector2.Make(0.6, -0.6)},
		"center":         {got: vector2.Midpoint(start, vector2.Make(2.4, 2.4)), want: vector2.Make(1.8, 0.)},
		"fill":           {got: vector2.Fill(9.3), want: vector2.Make(9.3, 9.3)},
		"yx":             {got: start.YX(), want: vector2.Make(-2.4, 1.2)},
		"random":         {got: vector2.Rand(r), want: vector2.Make(0.10814661751794552, 0.9494502371551765)},
		"reciprocal":     {got: start.Reciprocal(), want: vector2.Make(1/1.2, -1/2.4)},
		"reciprocal f":   {got: start.ReciprocalF().ToFloat64(), want: vector2.Make(1/1.2, -1/2.4)},
		"negated":        {got: start.Negated(), want: vector2.Make(-1.2, 2.4)},
		"flip":           {got: start.Flip(), want: vector2.Make(-1.2, 2.4)},
		"flipX":          {got: start.FlipX(), want: vector2.Make(-1.2, -2.4)},
		"flipY":          {got: start.FlipY(), want: vector2.Make(1.2, 2.4)},

		// Math package functions
		"log":   {got: start.Log(), want: vector2.Make(0.1823215, math.NaN())},
		"log10": {got: start.Log10(), want: vector2.Make(0.0791812, math.NaN())},
		"log2":  {got: start.Log2(), want: vector2.Make(0.263034, math.NaN())},
		"exp":   {got: start.Exp(), want: vector2.Make(3.320116, 0.090717)},
		"exp2":  {got: start.Exp2(), want: vector2.Make(2.297396, 0.189464)},
		"expm1": {got: start.Expm1(), want: vector2.Make(2.320116, -0.909282)},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			test.AssertVector2InDelta(t, tc.want, tc.got, 0.000001)
		})
	}
}

func TestAdd(t *testing.T) {
	tests := map[string]struct {
		left  vector2.Float64
		right vector2.Float64
		want  vector2.Float64
	}{
		"0, 0, 0 + 0, 0, 0 = 0, 0, 0": {left: vector2.Make(0., 0.), right: vector2.Make(0., 0.), want: vector2.Make(0., 0.)},
		"1, 2, 3 + 4, 5, 6 = 5, 7, 9": {left: vector2.Make(1., 2.), right: vector2.Make(4., 5.), want: vector2.Make(5., 7.)},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := tc.left.Add(tc.right)

			test.AssertVector2InDelta(t, tc.want, got, 0.000001)
		})
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := tc.left.AddXY(tc.right.X, tc.right.Y)

			test.AssertVector2InDelta(t, tc.want, got, 0.000001)
		})
	}
}

func TestSub(t *testing.T) {
	tests := map[string]struct {
		left  vector2.Float64
		right vector2.Float64
		want  vector2.Float64
	}{
		"0, 0, 0 - 0, 0, 0 = 0, 0, 0": {left: vector2.Make(0., 0.), right: vector2.Make(0., 0.), want: vector2.Make(0., 0.)},
		"4, 5, 6 - 1, 2, 3 = 3, 3, 3": {left: vector2.Make(4., 5.), right: vector2.Make(1., 2.), want: vector2.Make(3., 3.)},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := tc.left.Sub(tc.right)

			test.AssertVector2InDelta(t, tc.want, got, 0.000001)
		})
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := tc.left.SubXY(tc.right.X, tc.right.Y)

			test.AssertVector2InDelta(t, tc.want, got, 0.000001)
		})
	}
}

func TestDefaults(t *testing.T) {
	tests := map[string]struct {
		got  vector2.Float64
		want vector2.Float64
	}{
		"zero":  {got: vector2.Zero[float64](), want: vector2.Make(0., 0.)},
		"one":   {got: vector2.One[float64](), want: vector2.Make(1., 1.)},
		"left":  {got: vector2.Left[float64](), want: vector2.Make(-1., 0.)},
		"right": {got: vector2.Right[float64](), want: vector2.Make(1., 0.)},
		"up":    {got: vector2.Up[float64](), want: vector2.Make(0., 1.)},
		"down":  {got: vector2.Down[float64](), want: vector2.Make(0., -1.)},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			test.AssertVector2InDelta(t, tc.want, tc.got, 0.000001)
		})
	}
}

func TestMidpoint(t *testing.T) {
	tests := map[string]struct {
		left  vector2.Float64
		right vector2.Float64
		want  vector2.Float64
	}{
		"0, 0 m 0, 0 = 0, 0":   {left: vector2.Make(0., 0.), right: vector2.Make(0., 0.), want: vector2.Make(0., 0.)},
		"-1, -1 m 1, 1 = 0, 0": {left: vector2.Make(-1., -1.), right: vector2.Make(1., 1.), want: vector2.Make(0., 0.)},
		"0, 0 m 1, 2 = 0.5, 1": {left: vector2.Make(0., 0.), right: vector2.Make(1., 2.), want: vector2.Make(0.5, 1.)},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := tc.left.Midpoint(tc.right)

			test.AssertVector2InDelta(t, tc.want, got, 0.000001)
		})
	}
}

func TestLerp(t *testing.T) {
	tests := map[string]struct {
		left  vector2.Float64
		right vector2.Float64
		t     float32
		want  vector2.Float64
	}{
		"(0, 0) =(0)=> (0, 0) = (0, 0)":     {left: vector2.Make(0., 0.), right: vector2.Make(0., 0.), t: 0, want: vector2.Make(0., 0.)},
		"(0, 0) =(0.5)=> (1, 2) = (0.5, 1)": {left: vector2.Make(0., 0.), right: vector2.Make(1., 2.), t: 0.5, want: vector2.Make(0.5, 1.)},
		"(0, 0) =(1)=> (1, 2) = (1, 2)":     {left: vector2.Make(0., 0.), right: vector2.Make(1., 2.), t: 1, want: vector2.Make(1., 2.)},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := vector2.Lerp(tc.t, tc.left, tc.right)

			test.AssertVector2InDelta(t, tc.want, got, 0.000001)
		})
	}
}

func TestMin(t *testing.T) {
	tests := map[string]struct {
		left  vector2.Float64
		right vector2.Float64
		want  vector2.Float64
	}{
		"(1, 2) m (3, 2) = (1, 2)": {left: vector2.Make(1., 2.), right: vector2.Make(3., 2.), want: vector2.Make(1., 2.)},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := vector2.Min(tc.left, tc.right)

			test.AssertVector2InDelta(t, tc.want, got, 0.000001)
		})
	}
}

func TestMax(t *testing.T) {
	tests := map[string]struct {
		left  vector2.Float64
		right vector2.Float64
		want  vector2.Float64
	}{
		"(1, 2) m (3, 2) = (3, 2)": {left: vector2.Make(1., 2.), right: vector2.Make(3., 2.), want: vector2.Make(3., 2.)},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := vector2.Max(tc.left, tc.right)

			test.AssertVector2InDelta(t, tc.want, got, 0.000001)
		})
	}
}

func TestNearZero(t *testing.T) {
	tests := map[string]struct {
		vec  vector2.Float64
		want bool
	}{
		"0, 0, 0":           {vec: vector2.Make(0., 0.), want: true},
		"0, 0, 1":           {vec: vector2.Make(0., 1.), want: false},
		"0, 0, .0000000001": {vec: vector2.Make(0., 0.0000000001), want: true},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.vec.NearZero())
		})
	}
}

func TestJSON(t *testing.T) {
	in := vector2.Make(1.2, 2.3)
	out := vector2.Make(0., 0.)

	marshalledData, marshallErr := json.Marshal(in)
	unmarshallErr := json.Unmarshal(marshalledData, &out)

	assert.NoError(t, marshallErr)
	assert.NoError(t, unmarshallErr)
	assert.Equal(t, "{\"x\":1.2,\"y\":2.3}", string(marshalledData))
	assert.Equal(t, 1.2, out.X)
	assert.Equal(t, 2.3, out.Y)
}

func TestBadJSON(t *testing.T) {
	out := vector2.Make(0., 0.)

	unmarshallErr := out.UnmarshalJSON([]byte("bad json"))

	assert.Error(t, unmarshallErr)
	assert.Equal(t, 0., out.X)
	assert.Equal(t, 0., out.Y)
}

func TestDot(t *testing.T) {
	a := vector2.Make(2, 3)
	b := vector2.Make(6, 7)

	assert.Equal(t, 33, a.Dot(b))
}

func TestReciprocal(t *testing.T) {
	a := vector2.Make(2, 3)

	test.AssertVector2InDelta(t, vector2.Make(float64(1)/2, float64(1)/3), a.Reciprocal(), 0.000001)
	test.AssertVector2InDelta(t, vector2.Make(float32(1)/2, float32(1)/3), a.ReciprocalF(), 0.000001)
}

func TestProduct(t *testing.T) {
	a := vector2.Make(2, 3)

	assert.Equal(t, 6, a.Product())
}

func TestLengthSquared(t *testing.T) {
	a := vector2.Make(2, 3)

	assert.Equal(t, 13, a.LengthSquared())
}

func TestLength(t *testing.T) {
	a := vector2.Make(2, 3)

	assert.InDelta(t, 3.60555127, a.Length(), 0.000001)
}

func TestFromArray(t *testing.T) {
	tests := map[string]struct {
		arr  []float64
		want vector2.Float64
	}{
		"nil => (0, 0, 0)":    {arr: nil, want: vector2.Zero[float64]()},
		"[] => (0, 0, 0)":     {arr: []float64{}, want: vector2.Zero[float64]()},
		"[1] => (1, 0, 0)":    {arr: []float64{1}, want: vector2.Make(1., 0.)},
		"[1, 2] => (1, 2, 0)": {arr: []float64{1, 2}, want: vector2.Make(1., 2.)},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := vector2.FromArray(tc.arr)

			test.AssertVector2InDelta(t, tc.want, got, 0.000001)
		})
	}
}

func TestToInt(t *testing.T) {
	in := vector2.Make(1.2, 2.3)
	out := in.ToInt()
	assert.Equal(t, 1, out.X)
	assert.Equal(t, 2, out.Y)
}

func TestToInt64(t *testing.T) {
	in := vector2.Make(1.2, 2.3)
	out := in.ToInt64()
	assert.Equal(t, int64(1), out.X)
	assert.Equal(t, int64(2), out.Y)
}

func TestToFloat32(t *testing.T) {
	in := vector2.Make(1.2, 2.3)
	out := in.ToFloat32()
	assert.Equal(t, float32(1.2), out.X)
	assert.Equal(t, float32(2.3), out.Y)
}

func TestToFloat64(t *testing.T) {
	in := vector2.Make(1, 2)
	out := in.ToFloat64()
	assert.Equal(t, float64(1), out.X)
	assert.Equal(t, float64(2), out.Y)
}

func TestMaxComponent(t *testing.T) {
	assert.Equal(t, 4., vector2.Make(-2., 4.).MaxComponent())
}

func TestMinComponent(t *testing.T) {
	assert.Equal(t, -2., vector2.Make(-2., 4.).MinComponent())
}

var result float64

func BenchmarkDistance(b *testing.B) {
	var r float64
	a := vector2.Make(1., 2.)
	c := vector2.Make(4., 5.)
	for i := 0; i < b.N; i++ {
		r = a.Distance(c)
	}
	result = r
}

func TestFormat(t *testing.T) {
	tests := map[string]struct {
		vec       vector2.Int
		formatter string
		want      string
	}{
		"1 2":  {vec: vector2.Make(1, 2), formatter: "%d %d", want: "1 2"},
		"1, 2": {vec: vector2.Make(1, 2), formatter: "%d, %d", want: "1, 2"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := tc.vec.Format(tc.formatter)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestContainsNaN(t *testing.T) {
	tests := map[string]struct {
		vec  vector2.Float64
		want bool
	}{
		"x nan":  {vec: vector2.Make(math.NaN(), 0.), want: true},
		"y nan":  {vec: vector2.Make(0., math.NaN()), want: true},
		"no nan": {vec: vector2.Make(0., 0.), want: false},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.vec.ContainsNaN())
		})
	}
}

func TestAngle(t *testing.T) {
	tests := map[string]struct {
		a     vector2.Float64
		b     vector2.Float64
		angle float64
	}{
		"up => down: Pi": {
			a:     vector2.Up[float64](),
			b:     vector2.Down[float64](),
			angle: math.Pi,
		},
		"up => right: Pi": {
			a:     vector2.Up[float64](),
			b:     vector2.Right[float64](),
			angle: math.Pi / 2,
		},
		"up => up: 0": {
			a:     vector2.Up[float64](),
			b:     vector2.Up[float64](),
			angle: 0,
		},
		"0 => 0: 0": {
			a:     vector2.Zero[float64](),
			b:     vector2.Zero[float64](),
			angle: 0,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.InDelta(t, tc.angle, tc.a.Angle(tc.b), 0.000001)
		})
	}
}

func TestMaxMinComponents(t *testing.T) {
	tests := map[string]struct {
		a    vector2.Float64
		b    vector2.Float64
		f    func(a, b vector2.Float64) float64
		want float64
	}{
		"maxX((0, 0), (1, 0))": {a: vector2.Make(0., 0.), b: vector2.Make(1., 0.), f: vector2.MaxX[float64], want: 1},
		"maxX((2, 0), (0, 0))": {a: vector2.Make(2., 0.), b: vector2.Make(0., 0.), f: vector2.MaxX[float64], want: 2},
		"maxY((0, 0), (0, 1))": {a: vector2.Make(0., 0.), b: vector2.Make(0., 1.), f: vector2.MaxY[float64], want: 1},
		"maxY((0, 2), (0, 0))": {a: vector2.Make(0., 2.), b: vector2.Make(0., 0.), f: vector2.MaxY[float64], want: 2},

		"minX((0, 0, 0), (-1, 0))": {a: vector2.Make(0., 0.), b: vector2.Make(-1., 0.), f: vector2.MinX[float64], want: -1},
		"minX((-2, 0, 0), (0, 0))": {a: vector2.Make(-2., 0.), b: vector2.Make(0., 0.), f: vector2.MinX[float64], want: -2},
		"minY((0, 0, 0), (0, -1))": {a: vector2.Make(0., 0.), b: vector2.Make(0., -1.), f: vector2.MinY[float64], want: -1},
		"minY((0, -2, 0), (0, 0))": {a: vector2.Make(0., -2.), b: vector2.Make(0., 0.), f: vector2.MinY[float64], want: -2},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.f(tc.a, tc.b))
		})
	}
}

func TestValues(t *testing.T) {
	x, y := vector2.Make(1, 2).Values()
	assert.Equal(t, x, 1)
	assert.Equal(t, y, 2)
}

func TestGreaterEq(t *testing.T) {
	tests := map[string]struct {
		a        vector2.Float64
		b        vector2.Float64
		expected bool
	}{
		"a > b": {
			a:        vector2.Make(3.0, 4.0),
			b:        vector2.Make(2.0, 3.0),
			expected: true,
		},
		"a == b": {
			a:        vector2.Make(3.0, 4.0),
			b:        vector2.Make(3.0, 4.0),
			expected: true,
		},
		"a < b": {
			a:        vector2.Make(2.0, 3.0),
			b:        vector2.Make(3.0, 4.0),
			expected: false,
		},
		"a.x > b.x, a.y == b.y": {
			a:        vector2.Make(4.0, 3.0),
			b:        vector2.Make(3.0, 3.0),
			expected: true,
		},
		"a.x == b.x, a.y > b.y": {
			a:        vector2.Make(3.0, 4.0),
			b:        vector2.Make(3.0, 3.0),
			expected: true,
		},
		"a.x < b.x, a.y == b.y": {
			a:        vector2.Make(2.0, 3.0),
			b:        vector2.Make(3.0, 3.0),
			expected: false,
		},
		"a.x == b.x, a.y < b.y": {
			a:        vector2.Make(3.0, 2.0),
			b:        vector2.Make(3.0, 3.0),
			expected: false,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result := vector2.GreaterEq(tc.a, tc.b)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestLessEq(t *testing.T) {
	tests := map[string]struct {
		a        vector2.Float64
		b        vector2.Float64
		expected bool
	}{
		"a < b": {
			a:        vector2.Make(1.0, 1.0),
			b:        vector2.Make(2.0, 2.0),
			expected: true,
		},
		"a == b": {
			a:        vector2.Make(2.0, 2.0),
			b:        vector2.Make(2.0, 2.0),
			expected: true,
		},
		"a > b": {
			a:        vector2.Make(3.0, 3.0),
			b:        vector2.Make(2.0, 2.0),
			expected: false,
		},
		"a.x < b.x, a.y == b.y": {
			a:        vector2.Make(1.0, 2.0),
			b:        vector2.Make(2.0, 2.0),
			expected: true,
		},
		"a.x == b.x, a.y < b.y": {
			a:        vector2.Make(2.0, 1.0),
			b:        vector2.Make(2.0, 2.0),
			expected: true,
		},
		"a.x > b.x, a.y == b.y": {
			a:        vector2.Make(3.0, 2.0),
			b:        vector2.Make(2.0, 2.0),
			expected: false,
		},
		"a.x == b.x, a.y > b.y": {
			a:        vector2.Make(2.0, 3.0),
			b:        vector2.Make(2.0, 2.0),
			expected: false,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result := vector2.LessEq(tc.a, tc.b)
			assert.Equal(t, tc.expected, result)
		})
	}
}

func TestEnumRegionAround(t *testing.T) {
	tests := map[string]struct {
		vec  vector2.Int
		w, h int
		step []int
		want []vector2.Int
	}{
		"around (0,0) 1x1 default step": {
			vec:  vector2.Make(0, 0),
			w:    1,
			h:    1,
			step: nil,
			want: []vector2.Int{
				{X: -1, Y: -1}, {X: 0, Y: -1}, {X: 1, Y: -1},
				{X: -1, Y: 0}, {X: 0, Y: 0}, {X: 1, Y: 0},
				{X: -1, Y: 1}, {X: 0, Y: 1}, {X: 1, Y: 1},
			},
		},
		"around (1,1) 1x1 default step": {
			vec:  vector2.Make(1, 1),
			w:    1,
			h:    1,
			step: nil,
			want: []vector2.Int{
				{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 2, Y: 0},
				{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 2, Y: 1},
				{X: 0, Y: 2}, {X: 1, Y: 2}, {X: 2, Y: 2},
			},
		},
		"around (0,0) 1x1 step 2": {
			vec:  vector2.Make(0, 0),
			w:    1,
			h:    1,
			step: []int{2, 2},
			want: []vector2.Int{
				{X: -1, Y: -1}, {X: 1, Y: -1},
				{X: -1, Y: 1}, {X: 1, Y: 1},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var got []vector2.Int
			for v := range tc.vec.EnumRegionAround(tc.w, tc.h, tc.step...) {
				got = append(got, v)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestEnumRegion(t *testing.T) {
	tests := map[string]struct {
		vec  vector2.Int
		w, h int
		step []int
		want []vector2.Int
	}{
		"(0,0) 2x2 default step": {
			vec:  vector2.Make(0, 0),
			w:    2,
			h:    2,
			step: nil,
			want: []vector2.Int{
				{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 2, Y: 0},
				{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 2, Y: 1},
				{X: 0, Y: 2}, {X: 1, Y: 2}, {X: 2, Y: 2},
			},
		},
		"(1,1) 2x2 default step": {
			vec:  vector2.Make(1, 1),
			w:    2,
			h:    2,
			step: nil,
			want: []vector2.Int{
				{X: 1, Y: 1}, {X: 2, Y: 1}, {X: 3, Y: 1},
				{X: 1, Y: 2}, {X: 2, Y: 2}, {X: 3, Y: 2},
				{X: 1, Y: 3}, {X: 2, Y: 3}, {X: 3, Y: 3},
			},
		},
		"(0,0) 2x2 step 2": {
			vec:  vector2.Make(0, 0),
			w:    2,
			h:    2,
			step: []int{2, 2},
			want: []vector2.Int{
				{X: 0, Y: 0}, {X: 2, Y: 0},
				{X: 0, Y: 2}, {X: 2, Y: 2},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var got []vector2.Int
			for v := range tc.vec.EnumRegion(tc.w, tc.h, tc.step...) {
				got = append(got, v)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}
