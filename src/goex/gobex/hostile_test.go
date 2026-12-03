// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gobex

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/bits"
	"reflect"
	"strings"
	"testing"
)

// The decoder reads saves and network data it did not write: on broken or
// hostile input it must return an error, never panic, hang or exhaust the
// stack. These tests build such streams by hand: a real encoder writes the
// type definitions, then a crafted message carries the value.

func putUint(b *bytes.Buffer, x uint64) {
	if x <= 0x7F {
		b.WriteByte(uint8(x))
		return
	}
	var buf [9]byte
	binary.BigEndian.PutUint64(buf[1:], x)
	bc := bits.LeadingZeros64(x) >> 3
	buf[bc] = uint8(bc - 8)
	b.Write(buf[bc:])
}

func putInt(b *bytes.Buffer, i int64) {
	if i < 0 {
		putUint(b, uint64(^i<<1)|1)
	} else {
		putUint(b, uint64(i<<1))
	}
}

// crafted returns a stream that defines the type of proto (by encoding it)
// and then holds one value message of that type with the given body.
func crafted(t *testing.T, proto any, body func(b *bytes.Buffer)) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := NewEncoder(&out).Encode(proto); err != nil {
		t.Fatal(err)
	}
	var msg bytes.Buffer
	putInt(&msg, int64(mustGetTypeInfo(reflect.TypeOf(proto)).id))
	body(&msg)
	putUint(&out, uint64(msg.Len()))
	out.Write(msg.Bytes())
	return out.Bytes()
}

// decodeSecond decodes the prototype and then the crafted value, three
// ways: into the prototype's type, without a type (DecodeJson) and into
// nothing. It returns the three errors of the crafted value.
func decodeSecond(t *testing.T, data []byte, proto any) (typed, json, ignored error) {
	t.Helper()
	run := func(second func(*Decoder) error) error {
		dec := NewDecoder(bytes.NewReader(data))
		if err := dec.Decode(reflect.New(reflect.TypeOf(proto)).Interface()); err != nil {
			t.Fatalf("decoding the prototype: %v", err)
		}
		return second(dec)
	}
	typed = run(func(d *Decoder) error { return d.Decode(reflect.New(reflect.TypeOf(proto)).Interface()) })
	json = run(func(d *Decoder) error { _, err := d.DecodeJson(); return err })
	ignored = run(func(d *Decoder) error { return d.Decode(nil) })
	return
}

func wantAllErrors(t *testing.T, name string, typed, json, ignored error) {
	t.Helper()
	for way, err := range map[string]error{"typed": typed, "json": json, "ignored": ignored} {
		if err == nil {
			t.Errorf("%s: %s decode succeeded, want an error", name, way)
		}
	}
}

type hostileSlice struct{ Ids []uint64 }

type hostileEmpty struct{}

type hostileArr struct{ A [4]int16 }

// A count far above the input must not allocate by itself (decodeSliceAny
// used to make([]any, n) for any n) nor loop without reading input (a map
// of empty structs).
func TestDecodeHugeCounts(t *testing.T) {
	const huge = 1 << 40
	slice := crafted(t, hostileSlice{Ids: []uint64{1}}, func(b *bytes.Buffer) {
		putUint(b, 1) // field delta: Ids
		putUint(b, huge)
		putUint(b, 0)
	})
	typed, json, ignored := decodeSecond(t, slice, hostileSlice{})
	wantAllErrors(t, "slice", typed, json, ignored)

	m := crafted(t, map[hostileEmpty]hostileEmpty{{}: {}}, func(b *bytes.Buffer) {
		putUint(b, 0) // singleton
		putUint(b, huge)
		for range 4 {
			putUint(b, 0) // empty key, empty element
		}
	})
	typed, json, ignored = decodeSecond(t, m, map[hostileEmpty]hostileEmpty{})
	wantAllErrors(t, "map", typed, json, ignored)

	arr := crafted(t, hostileArr{}, func(b *bytes.Buffer) {
		putUint(b, 1)
		putUint(b, huge) // array length in the data does not match
		putUint(b, 0)
	})
	typed, json, ignored = decodeSecond(t, arr, hostileArr{})
	wantAllErrors(t, "array", typed, json, ignored)
}

// A value message whose type id was never defined, or is a builtin id
// that is not a value type, is an error, not a nil dereference or a failed
// type assertion.
func TestDecodeUnknownTypeIds(t *testing.T) {
	for name, id := range map[string]typeId{
		"undefined":  firstUserId + 500,
		"wire type":  tWireType,
		"field type": mustGetTypeInfo(reflect.TypeFor[fieldType]()).id,
		"reserved":   tReserved1,
	} {
		var msg bytes.Buffer
		putInt(&msg, int64(id))
		putUint(&msg, 0)
		putUint(&msg, 0)
		var stream bytes.Buffer
		putUint(&stream, uint64(msg.Len()))
		stream.Write(msg.Bytes())

		if _, err := NewDecoder(bytes.NewReader(stream.Bytes())).DecodeJson(); err == nil {
			t.Errorf("%s: DecodeJson succeeded", name)
		}
		// A builtin struct type decodes into any struct, matching fields
		// by name (as in encoding/gob); the others have no struct to match.
		var v hostileSlice
		if err := NewDecoder(bytes.NewReader(stream.Bytes())).Decode(&v); err == nil && name != "field type" {
			t.Errorf("%s: Decode succeeded", name)
		}
		if err := NewDecoder(bytes.NewReader(stream.Bytes())).Decode(nil); err == nil {
			t.Errorf("%s: Decode(nil) succeeded", name)
		}
	}
}

func chain(n int) *fuzzRec {
	r := &fuzzRec{Name: "end"}
	for range n {
		r = &fuzzRec{Name: "x", Next: r}
	}
	return r
}

// Data nested deeper than maxNestingDepth is an error. A recursive type
// lets the data nest as deep as its size allows, and the decoder recurses
// once per level, so without the bound a few megabytes overflow the stack,
// which no recover catches.
func TestDecodeDeepNesting(t *testing.T) {
	var buf bytes.Buffer
	if err := NewEncoder(&buf).Encode(chain(maxNestingDepth + 10)); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	var v fuzzRec
	if err := NewDecoder(bytes.NewReader(data)).Decode(&v); !errors.Is(err, errNesting) {
		t.Errorf("typed: err = %v, want errNesting", err)
	}
	if _, err := NewDecoder(bytes.NewReader(data)).DecodeJson(); !errors.Is(err, errNesting) {
		t.Errorf("json: err = %v, want errNesting", err)
	}
	if err := NewDecoder(bytes.NewReader(data)).Decode(nil); !errors.Is(err, errNesting) {
		t.Errorf("ignored: err = %v, want errNesting", err)
	}

	// A nesting below the bound decodes, and the count starts over for the
	// next value of the same stream.
	buf.Reset()
	enc := NewEncoder(&buf)
	want := chain(maxNestingDepth / 2)
	for range 3 {
		if err := enc.Encode(want); err != nil {
			t.Fatal(err)
		}
	}
	dec := NewDecoder(&buf)
	for i := range 3 {
		var got fuzzRec
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("value %d: %v", i, err)
		}
		if !reflect.DeepEqual(&got, want) {
			t.Fatalf("value %d does not round-trip", i)
		}
	}
}

// A nil interface is written as kind 0 with no type and no value; the
// decoder used to read a type id and value after it anyway.
func TestNilInterface(t *testing.T) {
	type withAny struct {
		A []any
		M map[string]any
		N int
	}
	want := withAny{A: []any{nil, 1, nil, "s"}, M: map[string]any{"nil": nil, "one": 1}, N: 7}
	var buf bytes.Buffer
	enc := NewEncoder(&buf)
	for range 2 {
		if err := enc.Encode(want); err != nil {
			t.Fatal(err)
		}
	}
	data := buf.Bytes()
	dec := NewDecoder(bytes.NewReader(data))
	for i := range 2 {
		var got withAny
		if err := dec.Decode(&got); err != nil {
			t.Fatalf("value %d: %v", i, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("value %d = %+v, want %+v", i, got, want)
		}
	}
	dec = NewDecoder(bytes.NewReader(data))
	for i := range 2 {
		if err := dec.Decode(nil); err != nil {
			t.Fatalf("ignored value %d: %v", i, err)
		}
	}
}

// DecodeJson reads every kind of field, so the fields after an array, map
// or interface keep their values (they used to be skipped without reading
// their bytes, and the stream went out of step).
func TestDecodeJsonKinds(t *testing.T) {
	Register(smokeSquare{})
	v := fuzzJson{
		Ids:   []uint64{1, 2},
		Names: []string{"a"},
		Inner: benchComp{X: 1.5, Name: "in"},
		Arr:   [2]int{3, -4},
		M:     map[string]int{"k": 5},
		S:     smokeSquare{Side: 2},
		N:     6,
	}
	type more struct {
		B     []byte
		IntM  map[int]string
		Rec   fuzzRec
		Pairs [][]int16
	}
	w := more{B: []byte("raw"), IntM: map[int]string{1: "one"}, Rec: fuzzRec{Name: "r", Kids: []fuzzRec{{Name: "k"}}}, Pairs: [][]int16{{1}, {2, 3}}}
	var buf bytes.Buffer
	enc := NewEncoder(&buf)
	for _, x := range []any{v, w, v} {
		if err := enc.Encode(x); err != nil {
			t.Fatal(err)
		}
	}
	dec := NewDecoder(&buf)
	wantV := map[string]any{
		"Ids":   []any{uint64(1), uint64(2)},
		"Names": []any{"a"},
		"Inner": map[string]any{"X": float32(1.5), "Name": "in"},
		"Arr":   []any{int64(3), int64(-4)},
		"M":     map[string]any{"k": int64(5)},
		"S":     nil,
		"N":     int64(6),
	}
	wantW := map[string]any{
		"B":     []byte("raw"),
		"IntM":  map[any]any{int64(1): "one"},
		"Rec":   map[string]any{"Name": "r", "Kids": []any{map[string]any{"Name": "k"}}},
		"Pairs": []any{[]any{int16(1)}, []any{int16(2), int16(3)}},
	}
	for i, want := range []map[string]any{wantV, wantW, wantV} {
		got, err := dec.DecodeJson()
		if err != nil {
			t.Fatalf("value %d: %v", i, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("value %d =\n%#v\nwant\n%#v", i, got, want)
		}
	}
}

// An interface destination of map kind takes a struct; anything else is
// an error, not a reflect panic on an invalid value.
func TestDecodeInterfaceIntoMap(t *testing.T) {
	type holder struct{ V any }
	type target struct{ V map[string]any }
	var buf bytes.Buffer
	if err := NewEncoder(&buf).Encode(holder{V: 5}); err != nil {
		t.Fatal(err)
	}
	var got target
	err := NewDecoder(&buf).Decode(&got)
	if err == nil || !strings.Contains(err.Error(), "can only be decoded from a struct") {
		t.Fatalf("err = %v, want a struct-only error", err)
	}

	buf.Reset()
	if err := NewEncoder(&buf).Encode(holder{V: benchComp{Name: "c", Flags: 2}}); err != nil {
		t.Fatal(err)
	}
	Register(benchComp{})
	if err := NewDecoder(&buf).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if want := (map[string]any{"Name": "c", "Flags": uint8(2)}); !reflect.DeepEqual(got.V, want) {
		t.Fatalf("V = %#v, want %#v", got.V, want)
	}
}

type mutualA struct {
	N int
	B *mutualB
}

type mutualB struct {
	S string
	A *mutualA
}

// Recursion through two types is found as well: the engine met again
// while compiling counts the depth.
func TestDecodeDeepMutualRecursion(t *testing.T) {
	deep := &mutualA{N: 1}
	for range maxNestingDepth + 10 {
		deep = &mutualA{N: 1, B: &mutualB{S: "b", A: deep}}
	}
	var buf bytes.Buffer
	if err := NewEncoder(&buf).Encode(deep); err != nil {
		t.Fatal(err)
	}
	var v mutualA
	if err := NewDecoder(&buf).Decode(&v); !errors.Is(err, errNesting) {
		t.Errorf("err = %v, want errNesting", err)
	}
}
