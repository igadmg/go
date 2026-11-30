// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package mapsex

import (
	"cmp"
	"slices"
	"testing"
)

func TestMapsex(t *testing.T) {
	if _, _, ok := First(map[int]int{}); ok {
		t.Error("First(empty): ok = true")
	}
	if k, v, ok := Only(map[int]string{1: "a"}); !ok || k != 1 || v != "a" {
		t.Errorf("Only = %d, %q, %v", k, v, ok)
	}
	if _, _, ok := Only(map[int]int{1: 1, 2: 2}); ok {
		t.Error("Only(two entries): ok = true")
	}
	if got := SortedValues(map[string]int{"a": 3, "b": 1, "c": 2}, cmp.Compare[int]); !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("SortedValues = %v", got)
	}
	if got := IndexedSlice([]string{"x", "y"}); got["x"] != 0 || got["y"] != 1 {
		t.Errorf("IndexedSlice = %v", got)
	}
	if got := IndexedSeq(slices.Values([]string{"x", "y"})); got["x"] != 0 || got["y"] != 1 {
		t.Errorf("IndexedSeq = %v", got)
	}
	mm := AppendMultiMap(map[int][]int{}, 1, 10)
	mm = AppendMultiMap(mm, 1, 11)
	if !slices.Equal(mm[1], []int{10, 11}) {
		t.Errorf("AppendMultiMap = %v", mm)
	}
	if got := InsertKeys[int, bool](nil, 1, 2); len(got) != 2 {
		t.Errorf("InsertKeys = %v", got)
	}
	if !Intersect(map[int]int{1: 0, 2: 0}, map[int]int{2: 0}) || Intersect(map[int]int{1: 0}, map[int]int{2: 0}) {
		t.Error("Intersect")
	}
	var keys []int
	for k := range SortedByKeySeq(map[int]string{3: "", 1: "", 2: ""}) {
		keys = append(keys, k)
	}
	if !slices.Equal(keys, []int{1, 2, 3}) {
		t.Errorf("SortedByKeySeq = %v", keys)
	}
	set := CollectSet(slices.Values([]int{1, 1, 2}))
	if len(set) != 2 {
		t.Errorf("CollectSet = %v", set)
	}
}
