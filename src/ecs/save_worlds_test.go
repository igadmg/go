// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "testing"

type filterRef struct {
	Id Id
}

// The methods below are what the generator emits for these types (D62).
func (c *filterRef) EcsRemapIds(fn func(Id) Id) { c.Id = fn(c.Id) }
func (c *filterRef) EcsCloneIds()               {}

type filterComp struct {
	Plain int
	One   filterRef
	Many  []filterRef
	ByRef map[Id]int
	Ptr   *filterRef
}

func (c *filterComp) EcsRemapIds(fn func(Id) Id) {
	c.One.EcsRemapIds(fn)
	for i0 := range c.Many {
		c.Many[i0].EcsRemapIds(fn)
	}
	if len(c.ByRef) > 0 {
		m0 := make(map[Id]int, len(c.ByRef))
		for k0, v0 := range c.ByRef {
			var ok bool
			if k0, ok = RemapKey(k0, fn); !ok {
				continue
			}
			m0[k0] = v0
		}
		c.ByRef = m0
	}
	if c.Ptr != nil {
		c.Ptr.EcsRemapIds(fn)
	}
}

func (c *filterComp) EcsCloneIds() {
	c.Many = CloneSlice(c.Many)
	if c.ByRef != nil {
		m0 := make(map[Id]int, len(c.ByRef))
		for k0, v0 := range c.ByRef {
			m0[k0] = v0
		}
		c.ByRef = m0
	}
	if c.Ptr != nil {
		p0 := *c.Ptr
		c.Ptr = &p0
	}
}

func TestFilterSaved(t *testing.T) {
	saved := RegisterWorld("example.test/savefilter.Saved")
	temp := RegisterWorld("example.test/savefilter.Temp")
	in := MakeIdGenWorld(1, 1, saved, 1, 0).Allocate()
	out := MakeIdGenWorld(2, 1, temp, 1, 0).Allocate()

	live := filterComp{
		Plain: 7,
		One:   filterRef{out},
		Many:  []filterRef{{in}, {out}},
		ByRef: map[Id]int{in: 1, out: 2},
		Ptr:   &filterRef{out},
	}
	// A DTO is a copy of the component that shares its slices, maps and
	// pointers.
	vals := []filterComp{live}

	f := &SaveFilter{saved: map[WorldT]bool{saved: true}}
	FilterSaved(vals, f)
	got := vals[0]

	if got.Plain != 7 {
		t.Errorf("a field without ids changed: %+v", got)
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
		t.Errorf("FilterSaved modified the live value: %+v", live)
	}

	// A filter that saves every world, or none at all, changes nothing.
	for _, f := range []*SaveFilter{nil, {}} {
		vals = []filterComp{live}
		FilterSaved(vals, f)
		if vals[0].One.Id != out || &vals[0].Many[0] != &live.Many[0] {
			t.Error("a filter without unsaved worlds changed or copied a value")
		}
	}

	// A DTO without ids is left alone.
	plain := []int{1, 2}
	FilterSaved(plain, f)
}
