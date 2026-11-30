// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"bytes"
	"reflect"
	"testing"

	"goex/gobex"
)

// cellDto mirrors the shape of a generated *ComponentDto such as
// MapTileModelComponentDto (colonization/0.gen_ecs.go): a scalar field plus
// a reference slice that is empty for most grid cells and only non-empty for
// the (rare) cells that actually hold something, e.g. units on a map tile.
type cellDto struct {
	Terrain int
	Units   []int
}

// This reproduces, at the gobex level, the exact decode pattern used by
// (*Grid[T]).GobDecodeEx in grid_encode.go: a single reflect.Value
// destination is allocated once and reused across dec.DecodeValue calls for
// every cell in the grid block.
//
// gob (and this gobex fork of it, see doc.go:151-157) never writes a struct
// field to the wire when it holds its zero value at encode time. So a cell
// with no units ("empty") never transmits anything for Units at all.
// DecodeValue only overwrites fields that were actually present on the
// wire and leaves the rest of the destination value untouched - so reusing
// the same destination across cells makes an empty cell's decode silently
// keep whatever Units slice was sitting there from the last cell that had
// real units, instead of coming out nil/empty.
func decodeCellsWithSharedDestination(t *testing.T, cells []cellDto) []cellDto {
	t.Helper()

	var buf bytes.Buffer
	enc := gobex.NewEncoder(&buf)
	for _, c := range cells {
		if err := enc.Encode(c); err != nil {
			t.Fatalf("encode: %v", err)
		}
	}

	dec := gobex.NewDecoder(&buf)
	data := reflect.New(reflect.TypeFor[cellDto]()) // allocated once, like grid_encode.go:58
	got := make([]cellDto, len(cells))
	for i := range cells {
		if err := dec.DecodeValue(data); err != nil { // reused every iteration, like grid_encode.go:60
			t.Fatalf("decode cell %d: %v", i, err)
		}
		got[i] = data.Elem().Interface().(cellDto)
	}
	return got
}

func decodeCellsWithZeroedDestinationPerCell(t *testing.T, cells []cellDto) []cellDto {
	t.Helper()

	var buf bytes.Buffer
	enc := gobex.NewEncoder(&buf)
	for _, c := range cells {
		if err := enc.Encode(c); err != nil {
			t.Fatalf("encode: %v", err)
		}
	}

	dec := gobex.NewDecoder(&buf)
	dataType := reflect.TypeFor[cellDto]()
	data := reflect.New(dataType) // allocated once, like grid_encode.go:59
	got := make([]cellDto, len(cells))
	for i := range cells {
		data.Elem().Set(reflect.Zero(dataType)) // reset to zero value every iteration, like grid_encode.go:61
		if err := dec.DecodeValue(data); err != nil {
			t.Fatalf("decode cell %d: %v", i, err)
		}
		got[i] = data.Elem().Interface().(cellDto)
	}
	return got
}

// TestGridDecodeEx_StaleSliceCarriesOverAcrossZeroValueCells proves the root
// cause of the reported corruption: after decoding a cell that has real
// units, every following cell with no units decodes with the previous
// cell's Units slice still attached, until the next cell that actually has
// units overwrites it - producing exactly the "trailing shadow until the
// next unit" symptom.
func TestGridDecodeEx_StaleSliceCarriesOverAcrossZeroValueCells(t *testing.T) {
	cells := []cellDto{
		{Terrain: 1},                     // empty
		{Terrain: 2, Units: []int{7}},    // real unit
		{Terrain: 3},                     // should be empty, but will inherit [7]
		{Terrain: 4},                     // should be empty, but will inherit [7]
		{Terrain: 5, Units: []int{9, 8}}, // next real unit(s)
		{Terrain: 6},                     // should be empty, but will inherit [9,8]
	}

	got := decodeCellsWithSharedDestination(t, cells)

	for i, c := range got {
		t.Logf("cell %d: %+v", i, c)
	}

	if got[0].Units != nil {
		t.Fatalf("cell 0 (before any real unit) unexpectedly has Units: %v", got[0].Units)
	}
	if !reflect.DeepEqual(got[1].Units, []int{7}) {
		t.Fatalf("cell 1: got %v, want [7]", got[1].Units)
	}
	if !reflect.DeepEqual(got[2].Units, []int{7}) {
		t.Fatalf("expected bug to reproduce: cell 2 should have inherited stale Units [7], got %v", got[2].Units)
	}
	if !reflect.DeepEqual(got[3].Units, []int{7}) {
		t.Fatalf("expected bug to reproduce: cell 3 should have inherited stale Units [7], got %v", got[3].Units)
	}
	if !reflect.DeepEqual(got[4].Units, []int{9, 8}) {
		t.Fatalf("cell 4: got %v, want [9 8]", got[4].Units)
	}
	if !reflect.DeepEqual(got[5].Units, []int{9, 8}) {
		t.Fatalf("expected bug to reproduce: cell 5 should have inherited stale Units [9 8], got %v", got[5].Units)
	}
}

// TestGridDecodeEx_ZeroedDestinationPerCellFixesCorruption shows that
// resetting the reused destination to its zero value before every
// dec.DecodeValue call (instead of leaving whatever the previous cell
// decoded into it) removes the corruption entirely - this is the fix
// applied to Grid[T].GobDecodeEx.
func TestGridDecodeEx_ZeroedDestinationPerCellFixesCorruption(t *testing.T) {
	cells := []cellDto{
		{Terrain: 1},
		{Terrain: 2, Units: []int{7}},
		{Terrain: 3},
		{Terrain: 4},
		{Terrain: 5, Units: []int{9, 8}},
		{Terrain: 6},
	}

	got := decodeCellsWithZeroedDestinationPerCell(t, cells)

	for i, want := range cells {
		if want.Units == nil {
			if got[i].Units != nil {
				t.Fatalf("cell %d: got %v, want nil (no leaked units)", i, got[i].Units)
			}
			continue
		}
		if !reflect.DeepEqual(got[i].Units, want.Units) {
			t.Fatalf("cell %d: got %v, want %v", i, got[i].Units, want.Units)
		}
	}
}
