package mathex

func DivideF[T, U Number](v U, a ...T) (r []float32) {
	fv := float32(v)
	r = make([]float32, len(a))

	for i, ai := range a {
		r[i] = float32(ai) / fv
	}

	return
}

// BiggestF returns the element of a at the index of the first maximum of v,
// or zero if v is empty.
func BiggestF[T, U Number](v []U, a []T) (r T) {
	if i := maxIndex(len(v), func(i int) U { return v[i] }); i >= 0 {
		r = a[i]
	}
	return
}

// MaxA returns the maximum of v, or zero if v is empty.
func MaxA[T Number](v []T) (r T) {
	if i := maxIndex(len(v), func(i int) T { return v[i] }); i >= 0 {
		r = v[i]
	}
	return
}

// MaxAF returns the first element of v with the maximal fn of its index, or
// zero if v is empty.
func MaxAF[T, U Number](v []T, fn func(i int) U) (r T) {
	if i := maxIndex(len(v), fn); i >= 0 {
		r = v[i]
	}
	return
}

// maxIndex returns the first i of [0, n) with the maximal fn(i), or -1 if
// there is none. NaN is less than any number.
func maxIndex[U Number](n int, fn func(i int) U) int {
	var mu U
	r := -1
	for i := range n {
		if u := fn(i); r < 0 || u > mu || mu != mu {
			r, mu = i, u
		}
	}
	return r
}
