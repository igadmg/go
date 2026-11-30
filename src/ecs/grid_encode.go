// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"iter"
	"math"
	"reflect"

	"goex/gobex"
)

type anyDto interface {
	DtoAny() any
	FromDtoAny(v any)
}

func (g Grid[T]) GobEncodeEx(enc *gobex.Encoder) error {
	err := enc.Encode(g.Size)
	if err != nil {
		return err
	}

	for cell := range g.CellsSeq() {
		switch dto := any(cell).(type) {
		case anyDto:
			err = enc.Encode(dto.DtoAny())
			if err != nil {
				return err
			}
		default:
		}
	}

	return err
}

type allocateBlock[T any] interface {
	AllocateBlock(length int) iter.Seq[Ref[T]]
}

func (g *Grid[T]) GobDecodeEx(dec *gobex.Decoder) error {
	var _ gobex.GobDecoderEx = (*Grid[T])(nil)

	err := dec.Decode(&g.Size)
	if err != nil {
		return err
	}
	// The size comes from the stream: reject values that would make
	// AllocateBlock allocate a negative or overflowing number of cells.
	if g.Size.X < 0 || g.Size.Y < 0 || (g.Size.X > 0 && g.Size.Y > math.MaxInt32/g.Size.X) {
		return ErrInvalidSave
	}

	type decodable interface {
		anyDto
		allocateBlock[T]
	}

	var cell T
	switch dto := any(cell).(type) {
	case decodable:
		for start := range dto.AllocateBlock(g.Size.Product()) {
			g.Start = start
			cell := any(g.CellIndex(0)).(decodable).DtoAny()
			dataType := reflect.ValueOf(cell).Type()
			data := reflect.New(dataType)
			for i := range g.Size.Product() {
				data.Elem().Set(reflect.Zero(dataType))
				err := dec.DecodeValue(data)
				if err != nil {
					return err
				}

				any(g.CellIndex(i)).(decodable).FromDtoAny(data.Elem().Interface())
			}

			break
		}
	default:
	}

	return err
}
