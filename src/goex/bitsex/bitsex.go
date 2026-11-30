package bitsex

import "math/bits"

const uintSize = 32 << (^uint(0) >> 63)

// MaskLeft returns a mask with the width most significant bits set.
func MaskLeft(width uint) uint {
	return (1<<(width+1) - 1) << (uintSize - width)
}

// MaskRight returns a mask with the width+1 least significant bits set,
// that is, bits 0 through width. Note that this differs from MaskLeft,
// which sets exactly width bits; callers such as ecs rely on this
// (MaskRight(PkgIdMaskShift-1) selects the low PkgIdMaskShift bits).
func MaskRight(width uint) uint {
	return (1<<(width+1) - 1)
}

func HaveIncodedMask(n uint) int {
	lz := bits.LeadingZeros(^n)

	return lz
}
