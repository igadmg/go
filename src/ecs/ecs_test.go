// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"slices"
	"testing"
)

func TestId_String(t *testing.T) {
	tests := []struct {
		id       Id
		expected string
	}{
		{MakeId(1, 1, 0), "Id(1:1:g0:<unk>:false:false)"},
		{MakeId(0, 0, 0), "Id(0:0:g0:<unk>:false:false)"},
		{MakeId(12345, 3, 0), "Id(12345:3:g0:<unk>:false:false)"},
		{MakeId(1, 1, 0).Allocate(), "Id(1:1:g0:<unk>:true:false)"},
		{MakeId(12345, 3, 0).Store(), "Id(12345:3:g0:<unk>:false:true)"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			if got := tt.id.String(); got != tt.expected {
				t.Errorf("Id.String() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func Test_RepackList(t *testing.T) {
	free_ids := []int{10, 3, 7, 4, 16}

	slices.Sort(free_ids)
	i, ok := slices.BinarySearch(free_ids, 6)
	assert.Equal(t, 2, i)
	assert.False(t, ok)
}
