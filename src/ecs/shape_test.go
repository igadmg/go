// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// panicSays checks that f panics with a text that has want.
func panicSays(t *testing.T, want string, f func()) {
	t.Helper()
	if got := wantPanic(t, want, f); !strings.Contains(got, want) {
		t.Errorf("panic %q, want %q", got, want)
	}
}

// D131: a block remembers the sizes it was made with, and a window that is
// used again has those of its new block only.
func TestBlockShape(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	shape := func(id Id, want ...int) {
		t.Helper()
		if got := s.BlockShape(id); !slices.Equal(got, want) {
			t.Errorf("BlockShape(%v) = %v, want %v", id, got, want)
		}
	}
	one := s.ForgeId()
	a := s.ForgeBlockShape(4, 3)
	b := s.ForgeBlockShape(2, 3, 2)
	c := s.ForgeBlockShape(5)
	shape(one)
	shape(a, 4, 3)
	shape(a.SetId(a.GetId()+11), 4, 3)
	shape(b, 2, 3, 2)
	shape(c, 5)
	s.BlockShape(a)[0] = 9 // a copy
	shape(a, 4, 3)

	loc, got := s.BlockLoc(a.SetId(a.GetId()+7), 2)
	if loc != s.Loc(a.SetId(a.GetId()+7)) || loc.Index != 7 || loc.Len != 12 || !slices.Equal(got, []int{4, 3}) {
		t.Errorf("BlockLoc = %v, %v", loc, got)
	}
	panicSays(t, "is in a block of [4 3], but its computed fields need a cell of 3 dimensions", func() { s.BlockLoc(a, 3) })
	panicSays(t, "is not in a live block", func() { s.BlockLoc(one, 1) })

	// The window of a is cut in two: neither part is 4 by 3.
	if s.FreeEntity(a) != 12 {
		t.Fatal("the block was not freed")
	}
	shape(a)
	d := s.ForgeBlockShape(2, 2)
	e := s.ForgeBlock(8)
	if d.GetId() != a.GetId() || e.GetId() != a.GetId()+4 {
		t.Fatalf("the window at %d was not reused: %d, %d", a.GetId(), d.GetId(), e.GetId())
	}
	shape(d, 2, 2)
	shape(e, 8)

	for _, bad := range [][]int{{0, 3}, {-1, -3}, {1 << 30, 1 << 30}} {
		n, last := len(s.blocks), s.id_last
		panicSays(t, "ForgeBlockShape", func() { s.ForgeBlockShape(bad...) })
		if len(s.blocks) != n || s.id_last != last {
			t.Errorf("ForgeBlockShape(%v) changed the storage", bad)
		}
	}
}

func TestSetBlockShape(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	id := s.ForgeBlock(12)
	s.SetBlockShape(id, 4, 3)
	if got := s.BlockShape(id); !slices.Equal(got, []int{4, 3}) {
		t.Errorf("shape %v", got)
	}
	s.SetBlockShape(id, 12)
	if got := s.BlockShape(id); !slices.Equal(got, []int{12}) {
		t.Errorf("shape %v", got)
	}
	for _, bad := range [][]int{{}, {5, 3}, {4, 4}, {-4, -3}, {0, 3}, {4, 3, 2}} {
		panicSays(t, "a block of 12 entities cannot be", func() { s.SetBlockShape(id, bad...) })
	}
	panicSays(t, "is not in a live block", func() { s.SetBlockShape(s.ForgeId(), 1) })
}

// A save has the sizes after the length, and one without shapes is what it was
// before them.
func TestSavedShapes(t *testing.T) {
	s := MakeBaseStorageWorld(3, 1)
	s.ForgeBlock(5)
	s.ForgeBlockShape(4, 3)
	s.ForgeBlockShape(7)
	s.ForgeBlockShape(2, 3, 2)
	s.ForgeBlockShape(1, 1)
	saved := s.SavedBlocks()
	if want := []int{5, 12, -4, 7, 12, -2, -3, 1, -1}; !slices.Equal(saved, want) {
		t.Fatalf("SavedBlocks = %v, want %v", saved, want)
	}
	lens, shapes, ok := splitSaved(saved)
	if want := []int{5, 12, 7, 12, 1}; !ok || !slices.Equal(lens, want) {
		t.Fatalf("lengths %v, %v", lens, ok)
	}
	for i, want := range [][]int{nil, {4, 3}, nil, {2, 3, 2}, {1, 1}} {
		if !slices.Equal(shapes[i], want) {
			t.Errorf("shape %d = %v, want %v", i, shapes[i], want)
		}
	}

	var ids []Id
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	restored := func(blocks []int) (*BaseStorage, error) {
		s := MakeBaseStorageWorld(3, 1)
		return &s, s.restoreIDs(ids, blocks)
	}
	r, err := restored(saved)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.SavedBlocks(); !slices.Equal(got, saved) {
		t.Errorf("restored %v, want %v", got, saved)
	}
	const minInt = -1 << 63
	for _, bad := range [][]int{{-4, 37}, {5, 0, 32}, {12, -5, 25}, {12, -4, -4, 25}, {12, minInt, 25}, {5, 12, -4, 7, 12, -2, -3, 2, -1}} {
		if _, err := restored(bad); !errors.Is(err, ErrInvalidSave) {
			t.Errorf("PrepareRestore of blocks %v: %v", bad, err)
		}
	}
}
