// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"strings"
	"testing"
)

// forgePanic runs f and returns its panic message, or "" if it did not
// panic.
func forgePanic(f func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg, _ = r.(string)
			if msg == "" {
				msg = "non-string panic"
			}
		}
	}()
	f()
	return ""
}

// A block of no entities, or of a negative number of them, is an error.
// ForgeBlock(0) used to add an empty block and move id_last back by one,
// so the next entity got the number of the one before it.
func TestForgeBlockRejectsNonPositiveLength(t *testing.T) {
	for _, n := range []int{0, -1, -5} {
		s := MakeBaseStorageWorld(3, 1)
		a := s.ForgeId()
		msg := forgePanic(func() { s.ForgeBlock(n) })
		if !strings.Contains(msg, "positive") {
			t.Errorf("ForgeBlock(%d): panic %q, want one about a positive length", n, msg)
		}
		if b := s.ForgeId(); b.GetId() != a.GetId()+1 || len(s.blocks) != 0 {
			t.Errorf("ForgeBlock(%d) changed the storage: next id %d after %d, %d blocks", n, b.GetId(), a.GetId(), len(s.blocks))
		}
	}
}

// Fresh ids end at the largest number the 37-bit Id field holds. Past it
// the number used to be truncated: the next entity got number 0, the null
// id, or a block wrapped onto numbers in use.
func TestForgeRejectsIdOverflow(t *testing.T) {
	const max = 1<<Id_Id_Bits - 1

	// A storage with every number taken (as id_last says; forging them
	// would size States to 2^37 slots).
	s := MakeBaseStorageWorld(3, 1)
	s.id_last = max
	if msg := forgePanic(func() { s.ForgeId() }); !strings.Contains(msg, "overflow") {
		t.Errorf("ForgeId past the last id: panic %q, want an overflow", msg)
	}
	if s.id_last != max {
		t.Errorf("id_last = %d after the failed ForgeId, want %d", s.id_last, max)
	}

	s = MakeBaseStorageWorld(3, 1)
	s.id_last = max - 10
	if id := s.ForgeBlock(10); id.GetId() != max-9 {
		t.Fatalf("block at %d, want %d", id.GetId(), max-9)
	}
	s.id_last = max - 10
	s.blocks = nil
	for _, n := range []int{11, 1 << 40, int(^uint(0) >> 1)} {
		if msg := forgePanic(func() { s.ForgeBlock(n) }); !strings.Contains(msg, "overflow") {
			t.Errorf("ForgeBlock(%d) past the last id: panic %q, want an overflow", n, msg)
		}
		if s.id_last != max-10 || len(s.blocks) != 0 {
			t.Errorf("ForgeBlock(%d) changed the storage: id_last %d, %d blocks", n, s.id_last, len(s.blocks))
		}
	}

	// A freed block is reused whatever id_last is.
	s = MakeBaseStorageWorld(3, 1)
	s.SetFreeDelay(0)
	b := s.ForgeBlock(4)
	s.FreeEntity(b)
	s.id_last = max
	if id := s.ForgeBlock(4); id.GetId() != b.GetId() {
		t.Errorf("ForgeBlock(4) at %d, want the freed block at %d", id.GetId(), b.GetId())
	}
}
