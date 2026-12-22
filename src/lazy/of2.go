// Copyright (c) 2020 zetamatta (github.com/hymkor/go-lazy).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file in this directory.

package lazy

type Of2[T1, T2 any] interface {
	Value(ref ...any) (T1, T2)
	Reset()
}

type Of2M[T1, T2 any] interface {
	SetValue(v1 T1, v2 T2)
}

// Of2Fn is a lazily initialized pair of values with the same
// initialization rules as OfFn.
type Of2Fn[T1, T2 any] struct {
	New func(ref ...any) (T1, T2)
	of  OfFn[pair[T1, T2]] // its New is not set, see newPair
}

type pair[T1, T2 any] struct {
	v1 T1
	v2 T2
}

type Of2FnCached[T1, T2 any] struct {
	Of2Fn[T1, T2]
	key any
}

func Make2Fn[T1, T2 any](newfunc func() (T1, T2)) Of2Fn[T1, T2] {
	return Of2Fn[T1, T2]{New: func(ref ...any) (T1, T2) { return newfunc() }}
}

func Make2RefFn[R, T1, T2 any](newfunc func(ref R) (T1, T2)) Of2Fn[T1, T2] {
	return Of2Fn[T1, T2]{New: func(ref ...any) (T1, T2) { return newfunc(ref[0].(R)) }}
}

func Make2AnyFn[T1, T2 any](newfunc func(ref ...any) (T1, T2)) Of2Fn[T1, T2] {
	return Of2Fn[T1, T2]{New: newfunc}
}

func New2RefFn[R, T1, T2 any](newfunc func(ref R) (T1, T2)) Of2[T1, T2] {
	of2 := Make2RefFn(newfunc)
	return &of2
}

func (this *Of2Fn[T1, T2]) newPair(ref ...any) pair[T1, T2] {
	v1, v2 := this.New(ref...)
	return pair[T1, T2]{v1, v2}
}

func (this *Of2Fn[T1, T2]) Value(ref ...any) (T1, T2) {
	if this.of.done.Load() == stateDone {
		return this.of.value.v1, this.of.value.v2
	}
	p := this.of.load(this.newPair, ref, nil)
	return p.v1, p.v2
}

func (this *Of2FnCached[T1, T2]) Value(ref ...any) (T1, T2) {
	p := this.of.loadKeyed(this.newPair, ref, &this.key)
	return p.v1, p.v2
}

func (this *Of2Fn[T1, T2]) SetValue(v1 T1, v2 T2) {
	this.of.SetValue(pair[T1, T2]{v1, v2})
}

func (this *Of2Fn[T1, T2]) Reset() {
	this.of.Reset()
}
