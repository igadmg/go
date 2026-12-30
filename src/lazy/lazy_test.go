// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package lazy_test

import (
	"testing"

	"lazy"
)

func TestLazyOfString(t *testing.T) {
	const sample = "x"

	called := 0

	data := lazy.OfFn[string]{
		New: func(...any) string { called++; return sample },
	}

	if called != 0 {
		t.Fatal("failed 1")
	}

	if data.Value() != sample {
		t.Fatal("failed 2")
	}

	if called != 1 {
		t.Fatal("failed 3")
	}

	if data.Value() != sample {
		t.Fatal("failed 4")
	}

	if called != 1 {
		t.Fatal("failed 5")
	}

	data2 := lazy.NewFn(func() string { return sample })
	if data2.Value() != sample {
		t.Fatal("failed 6")
	}
	// println( data2.Value())
}

func BenchmarkValue(b *testing.B) {
	data := lazy.OfFn[string]{
		New: func(...any) string { return "lazy string" },
	}

	var res string
	for i := 0; i < b.N; i++ {
		res = data.Value()
	}

	if res != "lazy string" {
		b.Fatal("bad string")
	}
}

func BenchmarkValue2(b *testing.B) {
	data := lazy.New2RefFn(func(ref *int) (string, int) { return "lazy string", *ref })
	n := 7
	data.Value(&n)
	b.ReportAllocs()
	for b.Loop() {
		if s, i := data.Value(&n); s != "lazy string" || i != 7 {
			b.Fatal("bad pair")
		}
	}
}

func BenchmarkValue2Cached(b *testing.B) {
	data := lazy.Of2FnCached[string, int]{Of2Fn: lazy.Make2RefFn(func(ref *int) (string, int) { return "lazy string", *ref })}
	n := 7
	b.ReportAllocs()
	for b.Loop() {
		if s, i := data.Value(&n); s != "lazy string" || i != 7 {
			b.Fatal("bad pair")
		}
	}
}

func BenchmarkFirstValue2(b *testing.B) {
	data := lazy.New2RefFn(func(ref *int) (string, int) { return "lazy string", *ref })
	n := 7
	b.ReportAllocs()
	for b.Loop() {
		data.Reset()
		data.Value(&n)
	}
}

func BenchmarkValueCached(b *testing.B) {
	data := lazy.OfFnCached[int]{OfFn: lazy.MakeRefFn(func(ref *int) int { return *ref })}
	n := 7
	b.ReportAllocs()
	for b.Loop() {
		data.Value(&n)
	}
}
