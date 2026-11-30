// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package goex

import "testing"

func TestRingBufferLast(t *testing.T) {
	b := NewRingBuffer[string](3)
	steps := []struct {
		put     string
		len     int
		lastIdx int
	}{
		{"a", 1, 0},
		{"b", 2, 1},
		{"c", 3, 2},
		{"d", 3, 0}, // wrapped: d overwrote a
		{"e", 3, 1},
		{"f", 3, 2},
		{"g", 3, 0},
	}
	for _, s := range steps {
		b = b.Put(s.put)
		if b.Len() != s.len {
			t.Fatalf("after Put(%s): Len() = %d, want %d", s.put, b.Len(), s.len)
		}
		i, v := b.Last()
		if i != s.lastIdx || v != s.put {
			t.Fatalf("after Put(%s): Last() = %d, %q; want %d, %q", s.put, i, v, s.lastIdx, s.put)
		}
	}
	if got := b.Get(1); got != "e" {
		t.Fatalf("Get(1) = %q, want e", got)
	}
	if got := b.Get(4); got != "e" {
		t.Fatalf("Get(4) = %q, want e (index wraps)", got)
	}
	b.Set(5, "x")
	if got := b.Get(2); got != "x" {
		t.Fatalf("Get(2) after Set(5) = %q, want x", got)
	}
}

type cloneMe struct{ v int }

func (c cloneMe) Clone() any { return cloneMe{c.v} }

type eqMe struct{ v int }

func (e eqMe) Equal(o eqMe) bool { return e.v == o.v }

func TestCloneEqual(t *testing.T) {
	if c, ok := Clone[cloneMe](cloneMe{3}); !ok || c.v != 3 {
		t.Fatalf("Clone = %v, %v", c, ok)
	}
	if _, ok := Clone[cloneMe](3); ok {
		t.Fatal("Clone of a non-Cloner: ok = true")
	}
	if !Equal(eqMe{1}, eqMe{1}) || Equal(eqMe{1}, eqMe{2}) {
		t.Fatal("Equal")
	}
	x := 5
	if !EqualAny(&x, 5) || EqualAny(4, 5) {
		t.Fatal("EqualAny")
	}
}
