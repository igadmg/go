// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"slices"
	"testing"
)

// D145: every way to make an entity is reported once, with the id it gets.
func TestSetMakeTrace(t *testing.T) {
	type made struct {
		id Id
		n  int
	}
	var got []made
	SetMakeTrace(func(first Id, n int) { got = append(got, made{first, n}) })
	defer SetMakeTrace(nil)

	s := MakeBaseStorageWorld(3, 1)
	fresh := s.ForgeId()
	want := []made{{fresh, 1}}
	s.Free(fresh)
	again := s.ForgeId()
	if again.GetId() != fresh.GetId() || again == fresh {
		t.Fatalf("%v after %v: want the number again", again, fresh)
	}
	want = append(want, made{again, 1})

	block := s.ForgeBlock(4)
	want = append(want, made{block, 4})
	s.Free(block)
	reused := s.ForgeBlock(3)
	if reused.GetId() != block.GetId() {
		t.Fatalf("%v after %v: want the window again", reused, block)
	}
	want = append(want, made{reused, 3})
	want = append(want, made{s.ForgeBlockShape(2, 5), 10})
	if !slices.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}

	// What is not made is not reported.
	forgePanic(func() { s.ForgeBlock(0) })
	SetMakeTrace(nil)
	s.ForgeId()
	if len(got) != len(want) {
		t.Errorf("reported %v", got[len(want):])
	}
}

func BenchmarkForgeId(b *testing.B) {
	s := MakeBaseStorageWorld(3, 1)
	for b.Loop() {
		s.Free(s.ForgeId())
	}
}
