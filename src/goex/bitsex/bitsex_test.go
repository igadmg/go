// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package bitsex

import (
	"math/bits"
	"testing"
)

func TestMaskRight(t *testing.T) {
	// MaskRight(w) sets bits 0 through w (w+1 bits); see its doc comment.
	tests := []struct {
		w    uint
		want uint
	}{
		{0, 0x1},
		{3, 0xf},
		{7, 0xff},
		{23, 0xffffff}, // ecs: MaskRight(PkgIdMaskShift-1) with PkgIdMaskShift = 24
	}
	for _, tt := range tests {
		if got := MaskRight(tt.w); got != tt.want {
			t.Errorf("MaskRight(%d) = %#x, want %#x", tt.w, got, tt.want)
		}
	}
}

func TestMaskLeft(t *testing.T) {
	for _, w := range []uint{0, 1, 8, 24, uintSize} {
		m := MaskLeft(w)
		if n := uint(bits.OnesCount(m)); n != w {
			t.Errorf("MaskLeft(%d) = %#x has %d bits set, want %d", w, m, n, w)
		}
		if w > 0 && bits.LeadingZeros(m) != 0 {
			t.Errorf("MaskLeft(%d) = %#x is not left aligned", w, m)
		}
	}
}

func TestHaveIncodedMask(t *testing.T) {
	if got := HaveIncodedMask(MaskLeft(5)); got != 5 {
		t.Errorf("HaveIncodedMask(MaskLeft(5)) = %d, want 5", got)
	}
	if got := HaveIncodedMask(0); got != 0 {
		t.Errorf("HaveIncodedMask(0) = %d, want 0", got)
	}
}
