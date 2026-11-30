// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file at the root of the
// GONE source tree.

package vector2

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"slices"
	"testing"

	"gamemath"
)

func TestArithmetic(t *testing.T) {
	a := Make(1, 2)
	b := Make(3, -4)
	if got := a.Add(b); got != Make(4, -2) {
		t.Errorf("Add = %v", got)
	}
	if got := a.Sub(b); got != Make(-2, 6) {
		t.Errorf("Sub = %v", got)
	}
	if got := a.Dot(b); got != -5 {
		t.Errorf("Dot = %d", got)
	}
	if got := a.Cross(b); got != -10 {
		t.Errorf("Cross = %d", got)
	}
	if got := b.LengthSquared(); got != 25 {
		t.Errorf("LengthSquared = %d", got)
	}
	if got := b.Length(); got != 5 {
		t.Errorf("Length = %v", got)
	}
	if got := a.DistanceSquared(b); got != 40 {
		t.Errorf("DistanceSquared = %d", got)
	}
	if got := a.MulByVector(b); got != Make(3, -8) {
		t.Errorf("MulByVector = %v", got)
	}
	if got := a.ScaleI(3); got != Make(3, 6) {
		t.Errorf("ScaleI = %v", got)
	}
	if got := a.YX(); got != Make(2, 1) {
		t.Errorf("YX = %v", got)
	}
	if got := a.Perpendicular(); got.Dot(a) != 0 {
		t.Errorf("Perpendicular = %v is not perpendicular", got)
	}
	if got := Min(a, b); got != Make(1, -4) {
		t.Errorf("Min = %v", got)
	}
	if got := Max(a, b); got != Make(3, 2) {
		t.Errorf("Max = %v", got)
	}
	if got := Midpoint(Make(0, 0), Make(4, 2)); got != Make(2, 1) {
		t.Errorf("Midpoint = %v", got)
	}
	if got := a.SetAxis(gamemath.AxisY, 9); got.Axis(gamemath.AxisY) != 9 || got.X != 1 {
		t.Errorf("SetAxis/Axis = %v", got)
	}
	if got := MakeIndex(7, 3); got != Make(1, 2) {
		t.Errorf("MakeIndex = %v", got)
	}
	if got := Index(Make(3, 5), 7); got != Make(1, 2) {
		t.Errorf("Index = %v", got)
	}
	if Compare(Make(5, 1), Make(0, 2)) >= 0 || Compare(a, a) != 0 {
		t.Errorf("Compare orders by Y then X")
	}
}

func TestFloat(t *testing.T) {
	v := Make(3.0, 4.0)
	n := v.Normalized()
	if math.Abs(n.Length()-1) > 1e-12 {
		t.Errorf("Normalized length = %v", n.Length())
	}
	if got := Make(1.0, 0.0).Angle(Make(0.0, 1.0)); math.Abs(got-math.Pi/2) > 1e-12 {
		t.Errorf("Angle = %v", got)
	}
	if got := Lerp(0.5, Make(0.0, 0.0), Make(2.0, 4.0)); got != Make(1.0, 2.0) {
		t.Errorf("Lerp = %v", got)
	}
	if got := Make(2.0, 3.0).Project(Make(1.0, 0.0)); got != Make(2.0, 0.0) {
		t.Errorf("Project = %v", got)
	}
	if got := Make(1.5, -1.5).Round(); got != Make(2.0, -2.0) {
		t.Errorf("Round = %v", got)
	}
	if !NanFloat64().IsNan() || v.IsNan() {
		t.Errorf("IsNan")
	}
	if got := Make(1.0, -1.0).RotateVector(Make(0.0, 1.0)); got != Make(1.0, 1.0) {
		t.Errorf("RotateVector by 90deg = %v", got)
	}
	if got := Make(1.0, 1.0).InvRotateVector(Make(0.0, 1.0)); got != Make(1.0, -1.0) {
		t.Errorf("InvRotateVector = %v", got)
	}
}

func TestJSON(t *testing.T) {
	in := Make[int32](3, -7)
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out Int32
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("JSON round trip = %v, want %v (%s)", out, in, b)
	}
}

func TestReadWrite(t *testing.T) {
	check := func(name string, write func(*bytes.Buffer) error, read func(*bytes.Buffer) (any, error), want any) {
		t.Helper()
		var buf bytes.Buffer
		if err := write(&buf); err != nil {
			t.Fatalf("%s: Write: %v", name, err)
		}
		got, err := read(&buf)
		if err != nil || got != want {
			t.Fatalf("%s: Read = %v, %v; want %v", name, got, err, want)
		}
	}
	le := binary.LittleEndian
	f64 := Make(1.5, -2.25)
	check("float64", func(b *bytes.Buffer) error { return f64.Write(b, le) },
		func(b *bytes.Buffer) (any, error) { return Read[float64](b, le) }, f64)
	f32 := Make[float32](1.5, -2.25)
	check("float32", func(b *bytes.Buffer) error { return f32.Write(b, le) },
		func(b *bytes.Buffer) (any, error) { return Read[float32](b, le) }, f32)
	i8 := Make[int8](-3, 4)
	check("int8", func(b *bytes.Buffer) error { return i8.Write(b, le) },
		func(b *bytes.Buffer) (any, error) { return Read[int8](b, le) }, i8)
	i16 := Make[int16](-300, 400)
	check("int16", func(b *bytes.Buffer) error { return i16.Write(b, binary.BigEndian) },
		func(b *bytes.Buffer) (any, error) { return Read[int16](b, binary.BigEndian) }, i16)
	i32 := Make[int32](-70000, 80000)
	check("int32", func(b *bytes.Buffer) error { return i32.Write(b, le) },
		func(b *bytes.Buffer) (any, error) { return Read[int32](b, le) }, i32)
	i64 := Make[int64](math.MinInt64, math.MaxInt64)
	check("int64", func(b *bytes.Buffer) error { return i64.Write(b, le) },
		func(b *bytes.Buffer) (any, error) { return Read[int64](b, le) }, i64)
}

func TestEnumRegion(t *testing.T) {
	var got []Int
	for p := range Make(1, 1).EnumRegion(1, 1) {
		got = append(got, p)
	}
	want := []Int{{1, 1}, {2, 1}, {1, 2}, {2, 2}}
	if !slices.Equal(got, want) {
		t.Errorf("EnumRegion = %v, want %v", got, want)
	}
	n := 0
	for range Make(0, 0).EnumRegionAround(1, 1) {
		n++
	}
	if n != 9 {
		t.Errorf("EnumRegionAround(1, 1) yielded %d points, want 9", n)
	}
}
