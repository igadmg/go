// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gobex

import (
	"bytes"
	"testing"
)

type fuzzRec struct {
	Name string
	Next *fuzzRec
	Kids []fuzzRec
}

type fuzzJson struct {
	Ids   []uint64
	Names []string
	Inner benchComp
	Arr   [2]int
	M     map[string]int
	S     smokeShape
	N     int
}

func fuzzSeeds(f *testing.F) {
	Register(smokeSquare{})
	for _, v := range []any{
		newBenchStorage(3),
		smokeValue{S: "x", Ints: []int{1}, M: map[string]int{"a": 1}, P: &smokeInner{Name: "p"}, Shape: smokeSquare{1}},
		fuzzRec{Name: "a", Next: &fuzzRec{Name: "b"}, Kids: []fuzzRec{{Name: "c"}}},
		fuzzJson{Ids: []uint64{1, 2}, Names: []string{"a"}, M: map[string]int{"k": 1}, S: smokeSquare{2}, N: 3},
		[]any{1, "a"},
		map[int][]string{1: {"a"}},
	} {
		var buf bytes.Buffer
		if err := NewEncoder(&buf).Encode(v); err != nil {
			f.Fatal(err)
		}
		f.Add(buf.Bytes())
	}
}

// decodeAll decodes values from data until the first error. The decoder
// must return errors, never panic, on any input.
func decodeAll(data []byte, into func(*Decoder) error) {
	dec := NewDecoder(bytes.NewReader(data))
	for range 4 {
		if into(dec) != nil {
			return
		}
	}
}

func FuzzDecode(f *testing.F) {
	fuzzSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		decodeAll(data, func(d *Decoder) error { var v benchStorage; return d.Decode(&v) })
		decodeAll(data, func(d *Decoder) error { var v smokeValue; return d.Decode(&v) })
		decodeAll(data, func(d *Decoder) error { var v fuzzRec; return d.Decode(&v) })
		decodeAll(data, func(d *Decoder) error { var v fuzzJson; return d.Decode(&v) })
		decodeAll(data, func(d *Decoder) error { var v any; return d.Decode(&v) })
		decodeAll(data, func(d *Decoder) error { var v map[int][]string; return d.Decode(&v) })
		decodeAll(data, func(d *Decoder) error { return d.Decode(nil) })
	})
}

func FuzzDecodeJson(f *testing.F) {
	fuzzSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		decodeAll(data, func(d *Decoder) error { _, err := d.DecodeJson(); return err })
	})
}
