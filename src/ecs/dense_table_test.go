// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "testing"

// Readers of the dense (world, type) table take no lock, so a published
// table is never written in place: a writer publishes a copy, also when the
// table does not grow.
func TestDenseTableCopyOnWrite(t *testing.T) {
	const world = WorldT(MaxWorlds - 1)
	t.Cleanup(func() { storageTables[world].Store(nil) })

	storeStorageDense(world, 3, "a")
	before := storageTables[world].Load()
	storeStorageDense(world, 2, "b") // fits in the published table
	if (*before)[2] != nil {
		t.Fatal("a write changed a published table in place")
	}
	if got := loadStorageDense(world, 2); got != "b" {
		t.Fatalf("loadStorageDense = %v, want b", got)
	}
	if got := loadStorageDense(world, 3); got != "a" {
		t.Fatalf("loadStorageDense = %v, want a", got)
	}
}
