// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file at the root of this tree.

package aabb2_test

import (
	"testing"

	"gamemath/aabb2"
	"gamemath/vector2"
)

func TestSize(t *testing.T) {
	b := aabb2.Make(vector2.Make(1, 2), vector2.Make(4, 8))
	if b.Width() != 3 || b.Height() != 6 || b.Size() != vector2.Make(3, 6) {
		t.Errorf("Width, Height, Size = %v, %v, %v, want 3, 6 and both", b.Width(), b.Height(), b.Size())
	}
}
