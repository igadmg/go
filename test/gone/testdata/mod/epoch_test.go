// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package demo

import (
	"bytes"
	"testing"

	"ecs"
	"goex/gobex"
)

// D80: the id epoch grows on every renumbering, a pack, a Save (it packs)
// and a Load, and only then: a refused Load leaves it as it was.
func TestIdEpoch(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	d := NewDemoWorld()
	d.DemoEntity.Make()

	e := ecs.IdEpoch()
	ecs.PackWorlds()
	if got := ecs.IdEpoch(); got != e+1 {
		t.Fatalf("epoch after a pack = %d, want %d", got, e+1)
	}
	var buf bytes.Buffer
	if err := d.Save(gobex.NewEncoder(&buf)); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got := ecs.IdEpoch(); got != e+2 {
		t.Fatalf("epoch after a save = %d, want %d", got, e+2)
	}
	save := buf.Bytes()
	if err := d.Load(gobex.NewDecoder(bytes.NewReader(save[:len(save)/2]))); err == nil {
		t.Fatal("Load of a cut save succeeded")
	}
	if got := ecs.IdEpoch(); got != e+2 {
		t.Fatalf("epoch after a refused load = %d, want %d", got, e+2)
	}
	if err := d.Load(gobex.NewDecoder(bytes.NewReader(save))); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := ecs.IdEpoch(); got != e+3 {
		t.Fatalf("epoch after a load = %d, want %d", got, e+3)
	}
}
