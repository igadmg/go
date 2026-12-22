// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gobex

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"testing"
)

// The types below are used by one test each: descriptions and engines of a
// type are kept for the whole process.

func roundTrip(t *testing.T, in, out any) {
	t.Helper()
	var buf bytes.Buffer
	if err := NewEncoder(&buf).Encode(in); err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if err := NewDecoder(&buf).Decode(out); err != nil {
		t.Fatalf("Decode: %v", err)
	}
}

func typeIdOf(t *testing.T, v any) int {
	t.Helper()
	info, err := getTypeInfo(userType(reflect.TypeOf(v)))
	if err != nil {
		t.Fatal(err)
	}
	return int(info.id)
}

type transformPoint struct{ X int }

type transformHolder struct {
	P  transformPoint
	Ps []transformPoint
}

// A transform function belongs to its encoder: encoders without one, used
// before or after, write the values as they are.
func TestTransformIsPerEncoder(t *testing.T) {
	in := transformHolder{P: transformPoint{1}, Ps: []transformPoint{{2}, {3}}}
	id := typeIdOf(t, transformPoint{})
	encode := func(add int) transformHolder {
		t.Helper()
		var buf bytes.Buffer
		enc := NewEncoder(&buf)
		if add != 0 {
			enc.SetTypeTransform(id, func(v any) any {
				p := v.(transformPoint)
				p.X += add
				return p
			})
		}
		if err := enc.Encode(in); err != nil {
			t.Fatal(err)
		}
		var out transformHolder
		if err := NewDecoder(&buf).Decode(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, add := range []int{10, 0, 20, 0} {
		want := transformHolder{P: transformPoint{1 + add}, Ps: []transformPoint{{2 + add}, {3 + add}}}
		if got := encode(add); !reflect.DeepEqual(got, want) {
			t.Errorf("transform +%d: got %+v, want %+v", add, got, want)
		}
	}
}

type lateHolder struct{ P latePoint }
type latePoint struct{ X int }

// A transform set or replaced after the first value takes effect: the
// network codec of mengine registers a type by encoding it first.
func TestTransformSetLater(t *testing.T) {
	var buf bytes.Buffer
	enc, dec := NewEncoder(&buf), NewDecoder(&buf)
	id := typeIdOf(t, latePoint{})
	for _, add := range []int{0, 10, 20} {
		if add != 0 {
			enc.TypeTransformFunctions[id] = func(v any) any { return latePoint{v.(latePoint).X + add} }
		}
		if err := enc.Encode(lateHolder{latePoint{1}}); err != nil {
			t.Fatal(err)
		}
		var out lateHolder
		if err := dec.Decode(&out); err != nil {
			t.Fatal(err)
		}
		if out.P.X != 1+add {
			t.Errorf("transform +%d: X = %d", add, out.P.X)
		}
	}
}

type transformNames struct{ Name string }

// A transform of a basic type changes values, not the names in the type
// descriptions of the stream.
func TestTransformOfBasicType(t *testing.T) {
	var buf bytes.Buffer
	enc := NewEncoder(&buf)
	enc.SetTypeTransform(int(tString), func(v any) any { return v.(string) + "!" })
	if err := enc.Encode(transformNames{"a"}); err != nil {
		t.Fatal(err)
	}
	var out transformNames
	if err := NewDecoder(&buf).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.Name != "a!" {
		t.Errorf("Name = %q", out.Name)
	}
}

type nestedPayload struct{ N int }

// nestedCodec writes itself with the encoder it is given.
type nestedCodec struct{ p nestedPayload }

func (c nestedCodec) GobEncodeEx(enc *Encoder) error  { return enc.Encode(c.p) }
func (c *nestedCodec) GobDecodeEx(dec *Decoder) error { return dec.Decode(&c.p) }

type nestedWriter struct {
	Gone nestedCodec
	Kept nestedCodec
}

// The reader does not know the field that defined the type first.
type nestedReader struct {
	Kept nestedCodec
}

func TestGobEncoderExFieldSkipped(t *testing.T) {
	in := nestedWriter{nestedCodec{nestedPayload{1}}, nestedCodec{nestedPayload{2}}}
	var out nestedReader
	roundTrip(t, in, &out)
	if out.Kept.p.N != 2 {
		t.Errorf("got %+v", out)
	}
	var full nestedWriter
	roundTrip(t, in, &full)
	if full != in {
		t.Errorf("got %+v, want %+v", full, in)
	}
}

type deepPayload struct{ N int }
type deepInner struct{ p deepPayload }
type deepOuter struct{ in deepInner }

func (c deepInner) GobEncodeEx(enc *Encoder) error  { return enc.Encode(c.p) }
func (c *deepInner) GobDecodeEx(dec *Decoder) error { return dec.Decode(&c.p) }
func (c deepOuter) GobEncodeEx(enc *Encoder) error {
	if err := enc.Encode([]any{c.in.p}); err != nil {
		return err
	}
	return enc.Encode(c.in)
}
func (c *deepOuter) GobDecodeEx(dec *Decoder) error {
	var vs []any
	if err := dec.Decode(&vs); err != nil {
		return err
	}
	if len(vs) != 1 || vs[0] != c.in.p && vs[0].(deepPayload).N == 0 {
		return fmt.Errorf("got %v", vs)
	}
	return dec.Decode(&c.in)
}

type deepWriter struct {
	Any  any
	Gone deepOuter
	Kept any
}
type deepReader struct {
	Any  any
	Kept any
}

// The same through two levels of encoders, inside interface values.
func TestGobEncoderExNestedSkipped(t *testing.T) {
	Register(deepOuter{})
	Register(deepPayload{})
	v := deepOuter{deepInner{deepPayload{5}}}
	in := deepWriter{v, v, v}
	var out deepReader
	roundTrip(t, in, &out)
	if out.Any != any(v) || out.Kept != any(v) {
		t.Errorf("got %+v", out)
	}
	var full deepWriter
	roundTrip(t, in, &full)
	if full != in {
		t.Errorf("got %+v, want %+v", full, in)
	}
}

type nameField struct{ N int }
type nameElem struct{ N int }
type nameValue struct{ N int }
type nameKey struct{ N int }
type nameArray struct{ N int }
type namePtr struct{ N int }
type nameCustom struct{ N int }
type nameCustomPtr struct{ N int }

type nameHolder struct {
	Field nameField
	Elems []nameElem
	Map   map[nameKey]nameValue
	Arr   [1]nameArray
	Ptr   *namePtr
	C     nameCustom
	CP    *nameCustomPtr
	Ints  [][]int32
	V     any
}

// The value of an interface is found by the registered name of its type,
// wherever the encoder met the type first.
func TestInterfaceAfterField(t *testing.T) {
	RegisterName("custom", nameCustom{})
	RegisterName("customPtr", &nameCustomPtr{})
	for _, v := range []any{
		nameField{1}, nameElem{2}, nameValue{3}, nameKey{4}, nameArray{5},
		&namePtr{6}, nameCustom{7}, &nameCustomPtr{8}, []int32{9}, []byte{10},
	} {
		rt := reflect.TypeOf(v)
		if _, ok := concreteTypeToName.Load(userType(rt).base); !ok {
			Register(v)
		}
		t.Run(rt.String(), func(t *testing.T) {
			var out nameHolder
			in := nameHolder{
				Elems: []nameElem{{1}}, Map: map[nameKey]nameValue{{1}: {2}},
				Ptr: &namePtr{1}, CP: &nameCustomPtr{1}, Ints: [][]int32{{1}}, V: v,
			}
			roundTrip(t, in, &out)
			if !reflect.DeepEqual(in, out) {
				t.Errorf("got %+v, want %+v", out, in)
			}
		})
	}
}

type streamElem struct{ N int }

// The names in the descriptions of field and element types are part of the
// bytes of existing saves.
func TestDescriptionNames(t *testing.T) {
	var buf bytes.Buffer
	type streamHolder struct {
		In  streamElem
		Any []any
	}
	Register(streamElem{})
	in := streamHolder{In: streamElem{1}, Any: []any{streamElem{2}, streamElem{3}}}
	if err := NewEncoder(&buf).Encode(in); err != nil {
		t.Fatal(err)
	}
	dec := NewDecoder(&buf)
	if err := dec.Decode(nil); err != nil {
		t.Fatal(err)
	}
	names := map[string]int{}
	for _, w := range dec.wireType {
		names[w.Name()]++
	}
	want := map[string]int{"gobex.streamHolder": 1, "streamElem": 1, "gobex.streamElem": 1, "[]interface {}": 1}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("descriptions %v, want %v", names, want)
	}
}

type errorHolder struct {
	Err  error
	N    int
	Errs []error
	M    map[string]error
}

func errorText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

// An error is written as its text.
func TestErrorField(t *testing.T) {
	in := errorHolder{
		Err:  fmt.Errorf("open: %w", errors.New("no file")),
		N:    7,
		Errs: []error{errors.New("a"), nil, errors.New("b")},
		M:    map[string]error{"k": errors.New("c")},
	}
	var out errorHolder
	roundTrip(t, in, &out)
	if errorText(out.Err) != "open: no file" || out.N != 7 || errorText(out.M["k"]) != "c" {
		t.Errorf("got %+v", out)
	}
	if len(out.Errs) != 3 || errorText(out.Errs[0]) != "a" || out.Errs[1] != nil || errorText(out.Errs[2]) != "b" {
		t.Errorf("Errs = %v", out.Errs)
	}

	var none errorHolder
	roundTrip(t, errorHolder{N: 1}, &none)
	if none.Err != nil || none.N != 1 {
		t.Errorf("got %+v", none)
	}

	// A reader without the fields skips them.
	var skipped struct{ N int }
	roundTrip(t, in, &skipped)
	if skipped.N != 7 {
		t.Errorf("got %+v", skipped)
	}

	var buf bytes.Buffer
	if err := NewEncoder(&buf).Encode(in); err != nil {
		t.Fatal(err)
	}
	v, err := NewDecoder(&buf).DecodeJson()
	if err != nil {
		t.Fatal(err)
	}
	if m := v.(map[string]any); m["Err"] != "open: no file" || m["N"] != int64(7) {
		t.Errorf("DecodeJson = %v", m)
	}
}

type skipLeaf struct{ N int }
type skipBox struct {
	N    int
	V, W any
}
type skipWriter struct {
	Gone any
	N    int
	Kept any
}

// An interface value the reader does not know may hold others, whose types
// are defined inside it.
func TestInterfaceSkipped(t *testing.T) {
	Register(skipLeaf{})
	Register(skipBox{})
	for _, gone := range []any{
		skipBox{1, skipLeaf{2}, skipLeaf{3}}, uintptr(1), "s", []byte{1}, []string{"a"}, nil,
	} {
		in := skipWriter{Gone: gone, N: 4, Kept: skipBox{5, skipLeaf{6}, nil}}
		var out struct {
			N    int
			Kept any
		}
		roundTrip(t, in, &out)
		if out.N != 4 || out.Kept != in.Kept {
			t.Errorf("%v: got %+v", gone, out)
		}
	}
}
