// Package lazy is a tiny stand-in for github.com/hymkor/go-lazy. It exists so
// GONE compiler tests can build generated code without network access.
package lazy

import "sync"

type Of[T any] interface {
	Value(ref ...any) T
	ValueRef(ref ...any) *T
	Reset()
}

type OfM[T any] interface {
	SetValue(value T)
}

type ofFn[T any] struct {
	mu    sync.Mutex
	new   func(ref ...any) T
	done  bool
	value T
}

func NewRefFn[R, T any](newfunc func(ref R) T) Of[T] {
	return &ofFn[T]{new: func(ref ...any) T { return newfunc(ref[0].(R)) }}
}

func (o *ofFn[T]) get(ref ...any) *T {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.done {
		o.value = o.new(ref...)
		o.done = true
	}
	return &o.value
}

func (o *ofFn[T]) Value(ref ...any) T {
	return *o.get(ref...)
}

func (o *ofFn[T]) ValueRef(ref ...any) *T {
	return o.get(ref...)
}

func (o *ofFn[T]) SetValue(value T) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.value = value
	o.done = true
}

func (o *ofFn[T]) Reset() {
	o.mu.Lock()
	defer o.mu.Unlock()
	var zero T
	o.value = zero
	o.done = false
}

type Of2[T1, T2 any] interface {
	Value(ref ...any) (T1, T2)
	Reset()
}

type Of2M[T1, T2 any] interface {
	SetValue(v1 T1, v2 T2)
}

type of2Fn[T1, T2 any] struct {
	mu   sync.Mutex
	new  func(ref ...any) (T1, T2)
	done bool
	v1   T1
	v2   T2
}

func New2RefFn[R, T1, T2 any](newfunc func(ref R) (T1, T2)) Of2[T1, T2] {
	return &of2Fn[T1, T2]{new: func(ref ...any) (T1, T2) { return newfunc(ref[0].(R)) }}
}

func (o *of2Fn[T1, T2]) get(ref ...any) (T1, T2) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.done {
		o.v1, o.v2 = o.new(ref...)
		o.done = true
	}
	return o.v1, o.v2
}

func (o *of2Fn[T1, T2]) Value(ref ...any) (T1, T2) {
	return o.get(ref...)
}

func (o *of2Fn[T1, T2]) SetValue(v1 T1, v2 T2) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.v1, o.v2 = v1, v2
	o.done = true
}

func (o *of2Fn[T1, T2]) Reset() {
	o.mu.Lock()
	defer o.mu.Unlock()
	var z1 T1
	var z2 T2
	o.v1, o.v2 = z1, z2
	o.done = false
}
