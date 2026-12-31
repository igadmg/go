package mathex

import (
	"constraints"
)

// GCD returns the greatest common divisor of a and b, by Euclid's algorithm.
func GCD[T constraints.Integer](a, b T) T {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// LCMn returns the least common multiple of rest, or 0 if it is empty.
func LCMn[T constraints.Integer](rest ...T) T {
	if len(rest) == 0 {
		return 0
	}
	// Do not modify rest: callers such as WeightedLCM use it afterwards.
	l := rest[len(rest)-1]
	for i := len(rest) - 2; i >= 0; i-- {
		l = LCM(l, rest[i])
	}
	return l
}

// LCM returns the least common multiple of a and b; if one of them is 0, the
// other one.
func LCM[T constraints.Integer](a, b T) T {
	if a == 0 {
		return b
	}
	if b == 0 {
		return a
	}

	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	return (a * b) / GCD(a, b)
}

// WeightedLCM returns the least common multiple of rest and each of them
// divided by it.
func WeightedLCM[T constraints.Integer](rest ...T) (lcm T, w []float32) {
	lcm = LCMn(rest...)
	w = DivideF(lcm, rest...)
	return
}
