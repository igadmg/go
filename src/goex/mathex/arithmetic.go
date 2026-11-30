package mathex

import (
	"constraints"
)

// GCD вычисляет наибольший общий делитель двух чисел с помощью алгоритма Евклида.
func GCD[T constraints.Integer](a, b T) T {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// LCM вычисляет наименьшее общее кратное двух чисел.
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

// LCM вычисляет наименьшее общее кратное двух чисел.
func WeightedLCM[T constraints.Integer](rest ...T) (gdc T, w []float32) {
	gdc = LCMn(rest...)
	w = DivideF(gdc, rest...)
	return
}
