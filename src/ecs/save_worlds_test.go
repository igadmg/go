// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "testing"

type filterRef struct {
	Id Id
}

type filterComp struct {
	Plain  int
	One    filterRef
	Many   []filterRef
	ByRef  map[Id]int
	Ptr    *filterRef
	hidden Id
}

func TestSaveFilterApply(t *testing.T) {
	saved := RegisterWorld("example.test/savefilter.Saved")
	temp := RegisterWorld("example.test/savefilter.Temp")
	in := MakeIdGenWorld(1, 1, saved, 1, 0).Allocate()
	out := MakeIdGenWorld(2, 1, temp, 1, 0).Allocate()

	live := filterComp{
		Plain:  7,
		One:    filterRef{out},
		Many:   []filterRef{{in}, {out}},
		ByRef:  map[Id]int{in: 1, out: 2},
		Ptr:    &filterRef{out},
		hidden: out,
	}
	vals := []filterComp{live}

	f := &SaveFilter{saved: map[WorldT]bool{saved: true}}
	f.Apply(&vals)
	got := vals[0]

	if got.Plain != 7 || got.hidden != out {
		t.Errorf("fields without exported ids changed: %+v", got)
	}
	if got.One.Id != InvalidId || got.Many[0].Id != in || got.Many[1].Id != InvalidId || got.Ptr.Id != InvalidId {
		t.Errorf("filtered = %+v, want refs to the temporary world as InvalidId", got)
	}
	// A key that becomes InvalidId is dropped with its value (DF12).
	if got.ByRef[in] != 1 || len(got.ByRef) != 1 {
		t.Errorf("filtered map = %v, want only the key in the saved world", got.ByRef)
	}
	if n := f.dropped[temp]; n != 4 {
		t.Errorf("dropped[temp] = %d, want 4", n)
	}

	// The world being saved keeps its references: shared slices, maps and
	// pointers were copied, not modified.
	if live.One.Id != out || live.Many[1].Id != out || live.ByRef[out] != 2 || live.Ptr.Id != out {
		t.Errorf("Apply modified the live value: %+v", live)
	}

	// Nothing to filter: the value is kept as is, nothing is copied.
	kept := []filterRef{{in}}
	before := &kept[0]
	f.Apply(&kept)
	if &kept[0] != before || kept[0].Id != in {
		t.Error("Apply copied or changed a value without filtered ids")
	}

	var nilFilter *SaveFilter
	vals = []filterComp{live}
	nilFilter.Apply(&vals)
	if vals[0].One.Id != out {
		t.Error("nil filter changed an id")
	}
}
