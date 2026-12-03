// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gobex

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"
)

// The decode benchmarks read a prepared stream, so they measure the decoder
// alone. "Stream" benchmarks read many values through one Decoder (the
// engine is compiled once); the others start a new Decoder per value, as
// ecs.Load does with a save.

type benchComp struct {
	X, Y   float32
	Target uint64
	Name   string
	Flags  uint8
}

type benchStorage struct {
	Ids   []uint64
	Free  []int
	Comps []benchComp
	Index map[string]int
	Arr   [8]int16
	Inner *benchComp
	Shape smokeShape
}

func newBenchStorage(n int) benchStorage {
	s := benchStorage{
		Ids:   make([]uint64, n),
		Free:  make([]int, n/10),
		Comps: make([]benchComp, n),
		Index: make(map[string]int, n/100),
		Inner: &benchComp{X: 1, Name: "inner"},
		Shape: smokeSquare{Side: 3},
	}
	for i := range s.Ids {
		s.Ids[i] = uint64(i)<<20 | 7
		s.Comps[i] = benchComp{X: float32(i), Y: -float32(i), Target: uint64(i * 3), Name: "mover", Flags: uint8(i)}
	}
	for i := range s.Free {
		s.Free[i] = i * 10
	}
	for i := 0; i < n/100; i++ {
		s.Index[fmt.Sprint("k", i)] = i
	}
	for i := range s.Arr {
		s.Arr[i] = int16(i * -100)
	}
	return s
}

func encodeAll(b *testing.B, vs ...any) []byte {
	b.Helper()
	Register(smokeSquare{})
	var buf bytes.Buffer
	enc := NewEncoder(&buf)
	for _, v := range vs {
		if err := enc.Encode(v); err != nil {
			b.Fatal(err)
		}
	}
	return buf.Bytes()
}

func benchDecode[T any](b *testing.B, data []byte, values int) {
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		dec := NewDecoder(bytes.NewReader(data))
		for range values {
			var v T
			if err := dec.Decode(&v); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkDecodeStorage(b *testing.B) {
	for _, n := range []int{100, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			benchDecode[benchStorage](b, encodeAll(b, newBenchStorage(n)), 1)
		})
	}
}

func BenchmarkDecodeStream(b *testing.B) {
	const values = 1000
	vs := make([]any, values)
	for i := range vs {
		vs[i] = benchComp{X: float32(i), Target: uint64(i), Name: "mover", Flags: 1}
	}
	benchDecode[benchComp](b, encodeAll(b, vs...), values)
}

func BenchmarkDecodeSlices(b *testing.B) {
	ints := make([]int64, 10000)
	strs := make([]string, 1000)
	for i := range ints {
		ints[i] = int64(i * 7919)
	}
	for i := range strs {
		strs[i] = fmt.Sprint("str", i)
	}
	b.Run("int64", func(b *testing.B) { benchDecode[[]int64](b, encodeAll(b, ints), 1) })
	b.Run("bytes", func(b *testing.B) { benchDecode[[]byte](b, encodeAll(b, make([]byte, 1<<16)), 1) })
	b.Run("string", func(b *testing.B) { benchDecode[[]string](b, encodeAll(b, strs), 1) })
	b.Run("struct", func(b *testing.B) { benchDecode[[]benchComp](b, encodeAll(b, newBenchStorage(1000).Comps), 1) })
	b.Run("map", func(b *testing.B) { benchDecode[map[string]int](b, encodeAll(b, newBenchStorage(10000).Index), 1) })
}

// DecodeJson reads a value without a Go type, into maps and []any.
func BenchmarkDecodeJson(b *testing.B) {
	type flat struct {
		Ids   []uint64
		Names []string
		Inner benchComp
		N     int
	}
	v := flat{Ids: newBenchStorage(1000).Ids, Names: []string{"a", "b", "c"}, Inner: benchComp{Name: "x"}, N: 5}
	data := encodeAll(b, v)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := NewDecoder(bytes.NewReader(data)).DecodeJson(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEncodeStorage(b *testing.B) {
	s := newBenchStorage(10000)
	var buf bytes.Buffer
	b.ReportAllocs()
	for b.Loop() {
		buf.Reset()
		if err := NewEncoder(&buf).Encode(s); err != nil {
			b.Fatal(err)
		}
	}
	b.SetBytes(int64(buf.Len()))
}

// The benchmark data must round-trip, or the numbers measure nothing.
func TestBenchDataRoundTrip(t *testing.T) {
	Register(smokeSquare{})
	want := newBenchStorage(100)
	var buf bytes.Buffer
	if err := NewEncoder(&buf).Encode(want); err != nil {
		t.Fatal(err)
	}
	var got benchStorage
	if err := NewDecoder(&buf).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip mismatch")
	}
}
