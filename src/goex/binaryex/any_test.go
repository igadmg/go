// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package binaryex

import (
	"bytes"
	"io"
	"testing"
)

// The fork accepts slices and arrays of interfaces: each element is written
// as the value it holds (or points to), one after another.

type anyPair struct {
	A int32
	B uint16
}

func anyInts(n int) []any {
	s := make([]any, n)
	for i := range s {
		s[i] = int32(i)
	}
	return s
}

func anyStructs(n int) []any {
	s := make([]any, n)
	for i := range s {
		s[i] = anyPair{A: int32(i), B: uint16(i)}
	}
	return s
}

func BenchmarkWriteAnySlice1000Int32s(b *testing.B) {
	s := anyInts(1000)
	b.SetBytes(4000)
	b.ReportAllocs()
	for b.Loop() {
		if err := Write(io.Discard, LittleEndian, s); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkWriteAnySlice100Structs(b *testing.B) {
	s := anyStructs(100)
	b.SetBytes(600)
	b.ReportAllocs()
	for b.Loop() {
		if err := Write(io.Discard, LittleEndian, s); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSizeAnySlice100(b *testing.B) {
	s := anyStructs(100)
	b.ReportAllocs()
	for b.Loop() {
		if Size(s) != 600 {
			b.Fatal("wrong size")
		}
	}
}

// An empty []any writes nothing; it used to index element 0 and panic.
func TestWriteAnyEmpty(t *testing.T) {
	for _, data := range []any{[]any{}, []any(nil), [0]any{}} {
		var buf bytes.Buffer
		if err := Write(&buf, LittleEndian, data); err != nil || buf.Len() != 0 {
			t.Errorf("Write(%#v) = %d bytes, %v; want 0 bytes, nil", data, buf.Len(), err)
		}
		if n := Size(data); n != 0 {
			t.Errorf("Size(%#v) = %d, want 0", data, n)
		}
	}
}

// Elements of different sizes are each written at their own size. The
// size used to be len * size of the first element: a larger element later
// overran the buffer (panic), a smaller one left zero bytes in the output.
func TestWriteAnyMixed(t *testing.T) {
	x := uint16(0x0506)
	for _, tc := range []struct {
		data any
		want []byte
	}{
		{[]any{uint8(1), uint32(0x02030405)}, []byte{1, 5, 4, 3, 2}},
		{[]any{uint32(0x02030405), uint8(1)}, []byte{5, 4, 3, 2, 1}},
		{[]any{true, int16(-2), anyPair{A: 7, B: 8}}, []byte{1, 0xfe, 0xff, 7, 0, 0, 0, 8, 0}},
		{[]any{&x, []uint8{9, 10}, [2]any{int8(-1), uint8(3)}}, []byte{6, 5, 9, 10, 0xff, 3}},
		{[]any{[]any{uint8(1), []any{uint8(2)}}, uint8(3)}, []byte{1, 2, 3}},
	} {
		var buf bytes.Buffer
		if err := Write(&buf, LittleEndian, tc.data); err != nil {
			t.Errorf("Write(%#v): %v", tc.data, err)
			continue
		}
		if !bytes.Equal(buf.Bytes(), tc.want) {
			t.Errorf("Write(%#v) = %v, want %v", tc.data, buf.Bytes(), tc.want)
		}
		if n := Size(tc.data); n != len(tc.want) {
			t.Errorf("Size(%#v) = %d, want %d", tc.data, n, len(tc.want))
		}
		got, err := Append(nil, LittleEndian, tc.data)
		if err != nil || !bytes.Equal(got, tc.want) {
			t.Errorf("Append(%#v) = %v, %v; want %v", tc.data, got, err, tc.want)
		}
		enc := make([]byte, len(tc.want))
		if n, err := Encode(enc, LittleEndian, tc.data); err != nil || n != len(tc.want) || !bytes.Equal(enc, tc.want) {
			t.Errorf("Encode(%#v) = %d, %v, %v; want %v", tc.data, n, enc, err, tc.want)
		}
	}
}

// A nil element, a nil pointer or a value that is not fixed-size is an
// error, not a panic.
func TestWriteAnyInvalid(t *testing.T) {
	var nilPtr *int32
	for _, data := range []any{
		[]any{nil},
		[]any{uint8(1), nil},
		[]any{nilPtr},
		[]any{"string"},
		[]any{uint8(1), []int{1}},
		[]any{struct{ X any }{X: 1}},
	} {
		if err := Write(io.Discard, LittleEndian, data); err == nil {
			t.Errorf("Write(%#v) succeeded", data)
		}
		if n := Size(data); n != -1 {
			t.Errorf("Size(%#v) = %d, want -1", data, n)
		}
		if _, err := Append(nil, LittleEndian, data); err == nil {
			t.Errorf("Append(%#v) succeeded", data)
		}
	}
}

// Read fills a []any whose elements point to the values; elements that
// hold values (not pointers) cannot be set and are an error.
func TestReadAny(t *testing.T) {
	var a uint8
	var b int32
	var p anyPair
	var arr [2]uint16
	data := []byte{1, 0xfe, 0xff, 0xff, 0xff, 7, 0, 0, 0, 8, 0, 1, 0, 2, 0}
	dst := []any{&a, &b, &p, &arr}
	if err := Read(bytes.NewReader(data), LittleEndian, dst); err != nil {
		t.Fatal(err)
	}
	if a != 1 || b != -2 || p != (anyPair{7, 8}) || arr != [2]uint16{1, 2} {
		t.Errorf("Read = %d %d %+v %v", a, b, p, arr)
	}
	if n, err := Decode(data, LittleEndian, dst); err != nil || n != len(data) {
		t.Errorf("Decode = %d, %v; want %d, nil", n, err, len(data))
	}

	for _, bad := range []any{
		[]any{uint8(0)},
		[]any{&a, int32(0)},
		[]any{(*uint8)(nil)},
		[]any{nil},
	} {
		if err := Read(bytes.NewReader(data), LittleEndian, bad); err == nil {
			t.Errorf("Read into %#v succeeded", bad)
		}
		if _, err := Decode(data, LittleEndian, bad); err == nil {
			t.Errorf("Decode into %#v succeeded", bad)
		}
	}
}
