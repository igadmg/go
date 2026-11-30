// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gobex

import (
	"bytes"
	"io"
	"reflect"
	"strings"
	"testing"
)

type smokeInner struct {
	Name string
	Tags []string
}

type smokeShape interface{ Area() float64 }

type smokeSquare struct{ Side float64 }

func (s smokeSquare) Area() float64 { return s.Side * s.Side }

type smokeValue struct {
	I     int
	U     uint16
	F     float64
	B     bool
	S     string
	Bytes []byte
	Ints  []int
	Arr   [3]int8
	M     map[string]int
	P     *smokeInner
	In    smokeInner
	Shape smokeShape
}

// TestRoundTrip is a smoke test for the gob fork: a few values of
// different kinds survive an encode/decode round trip through one
// stream.
func TestRoundTrip(t *testing.T) {
	Register(smokeSquare{})

	values := []smokeValue{
		{
			I: -7, U: 65535, F: 3.5, B: true, S: "hello",
			Bytes: []byte{0, 1, 2},
			Ints:  []int{1, -2, 3},
			Arr:   [3]int8{-1, 0, 1},
			M:     map[string]int{"a": 1, "b": 2},
			P:     &smokeInner{Name: "p", Tags: []string{"x", "y"}},
			In:    smokeInner{Name: "in"},
			Shape: smokeSquare{Side: 2},
		},
		{S: "second", Ints: []int{42}},
	}

	var buf bytes.Buffer
	enc := NewEncoder(&buf)
	for _, v := range values {
		if err := enc.Encode(v); err != nil {
			t.Fatalf("Encode: %v", err)
		}
	}

	dec := NewDecoder(&buf)
	for i, want := range values {
		var got smokeValue
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("Decode %d: %v", i, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("Decode %d = %+v, want %+v", i, got, want)
		}
	}
	var extra smokeValue
	if err := dec.Decode(&extra); err != io.EOF {
		t.Fatalf("Decode at end of stream: err = %v, want io.EOF", err)
	}
}

func TestRoundTripScalars(t *testing.T) {
	var buf bytes.Buffer
	enc := NewEncoder(&buf)
	in := []any{int64(-5), "str", 2.5, []string{"a", "b"}, map[int]bool{1: true}}
	for _, v := range in {
		if err := enc.Encode(v); err != nil {
			t.Fatalf("Encode(%v): %v", v, err)
		}
	}
	dec := NewDecoder(&buf)
	for _, want := range in {
		got := reflect.New(reflect.TypeOf(want))
		if err := dec.DecodeValue(got); err != nil {
			t.Fatalf("DecodeValue(%T): %v", want, err)
		}
		if !reflect.DeepEqual(got.Elem().Interface(), want) {
			t.Fatalf("DecodeValue = %v, want %v", got.Elem().Interface(), want)
		}
	}
}

func TestSaferio(t *testing.T) {
	data := strings.Repeat("x", 10)
	b, err := saferio_ReadData(nil, strings.NewReader(data), 10)
	if err != nil || string(b) != data {
		t.Fatalf("ReadData = %q, %v", b, err)
	}
	if _, err := saferio_ReadData(nil, strings.NewReader("abc"), 10); err != io.ErrUnexpectedEOF {
		t.Fatalf("short ReadData: err = %v, want io.ErrUnexpectedEOF", err)
	}
	big := strings.Repeat("y", chunk+5)
	b, err = saferio_ReadData(make([]byte, 3), strings.NewReader(big), uint64(len(big)))
	if err != nil || string(b) != big {
		t.Fatalf("chunked ReadData: len %d, err %v", len(b), err)
	}
	if _, err := saferio_ReadData(nil, strings.NewReader(""), 1<<63); err != io.ErrUnexpectedEOF {
		t.Fatalf("huge ReadData: err = %v, want io.ErrUnexpectedEOF", err)
	}
	if c := saferio_SliceCap[int64](10); c != 10 {
		t.Fatalf("SliceCap(10) = %d", c)
	}
	if c := saferio_SliceCap[int64](1 << 40); c != chunk/8 {
		t.Fatalf("SliceCap(1<<40) = %d, want %d", c, chunk/8)
	}
	if c := saferio_SliceCapWithSize(1, 1<<63); c != -1 {
		t.Fatalf("SliceCapWithSize(1, 1<<63) = %d, want -1", c)
	}
}
