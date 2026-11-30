//go:build gone

// Package ops exercises //gone:operator end to end: a local type with
// overloaded operators, and the operators of gamemath/vector2 that come from
// export data.
package ops

import (
	"gamemath/vector2"
	"goex/mathex"
)

// Money is a local type with overloaded operators.
type Money struct{ Cents int64 }

//gone:operator +
func (m Money) Add(o Money) Money { return Money{m.Cents + o.Cents} }

//gone:operator -
func (m Money) Sub(o Money) Money { return Money{m.Cents - o.Cents} }

//gone:operator *
//gone:operator * right
func (m Money) Times(n int) Money { return Money{m.Cents * int64(n)} }

//gone:operator -
func (m Money) Neg() Money { return Money{-m.Cents} }

//gone:operator <
func (m Money) Less(o Money) bool { return m.Cents < o.Cents }

// unexported operator method: usable only in this package.
//
//gone:operator /
func (m Money) div(n int) Money { return Money{m.Cents / int64(n)} }

// Half uses the unexported operator.
func (m Money) Half() Money { return m / 2 }

// Package-level initializers use operators; Total depends on Price and Fee
// through the generated helpers, so the initialization order must follow.
var Total = Price*3 + Fee

var (
	Price = Money{250}
	Fee   = Money{99}
)

// Step moves pos by vel over dt with vector2 operators.
func Step(pos, vel vector2.Float64, dt float64) vector2.Float64 {
	return pos + vel*dt
}

// Mid works on any vector2 element type: operators apply to the
// instantiated generic type vector2.Of[T].
func Mid[T mathex.SignedNumber](a, b vector2.Of[T]) vector2.Of[T] {
	return (a + b) / 2.0
}
