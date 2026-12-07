// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package demo

import (
	"testing"

	"ecs"
)

// D41: a rare entity gets pages for its expected count; it still grows
// past it, a page at a time.
func TestRareEntityPages(t *testing.T) {
	t.Cleanup(ecs.DestroyAllWorlds)
	w := NewOverlayWorld()
	if got := w.Overlay.compDemoComponent.PerPage(); got != 2 {
		t.Fatalf("Overlay pages hold %d components, want 2 (ecs:\"rare: 2\")", got)
	}
	if got := NewDemoWorld().DemoEntity.compDemoComponent.PerPage(); got <= 2 {
		t.Fatalf("DemoEntity pages hold %d components, want a regular page", got)
	}

	var made []Overlay
	for i := range 5 {
		e := w.Overlay.Make()
		e.SetGold(10 + i)
		made = append(made, e)
	}
	for i, e := range made {
		got, ok := e.Ref().Load()
		if !ok || got.Gold() != 10+i {
			t.Fatalf("entity %d: Gold %d, ok %v; want %d", i, got.Gold(), ok, 10+i)
		}
	}
	if n := w.Overlay.Len(); n != 5 {
		t.Fatalf("Len = %d, want 5", n)
	}
}
