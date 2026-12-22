// Copyright (c) 2020 zetamatta (github.com/hymkor/go-lazy).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file in this directory.

package lazy

import (
	"sync"
	"sync/atomic"
)

type Of[T any] interface {
	Value(ref ...any) T
	ValueRef(ref ...any) *T
	Reset()
}

type OfM[T any] interface {
	SetValue(value T)
}

// Initialization states stored in the done field of OfFn and Of2Fn.
const (
	stateIdle    uint32 = iota // no value; the next Value call runs New
	stateRunning               // New is running and its result is not published yet
	stateDone                  // value is published
)

// OfFn is a lazily initialized value. The first Value or ValueRef call
// runs New and caches its result until Reset is called.
//
// New runs without holding the internal lock, so it may call SetValue,
// Reset or Value on the same OfFn without deadlocking. A Value call made
// while New is still running (from New itself or from another goroutine)
// does not wait and returns the zero value, as it always has; the
// published value is never observed half-written.
type OfFn[T any] struct {
	done  atomic.Uint32
	run   uint32 // guarded by m: the last run of New; Reset ends it too, so that its result is not published
	m     sync.Mutex
	New   func(ref ...any) T
	value T
}

type OfFnCached[T any] struct {
	OfFn[T]
	key any
}

func MakeFn[T any](newfunc func() T) OfFn[T] {
	return OfFn[T]{New: func(ref ...any) T { return newfunc() }}
}

func MakeRefFn[R, T any](newfunc func(ref R) T) OfFn[T] {
	return OfFn[T]{New: func(ref ...any) T { return newfunc(ref[0].(R)) }}
}

func MakeAnyFn[T any](newfunc func(ref ...any) T) OfFn[T] {
	return OfFn[T]{New: newfunc}
}

func NewFn[T any](newfunc func() T) Of[T] {
	of := MakeFn(newfunc)
	return &of
}

func NewRefFn[R, T any](newfunc func(ref R) T) Of[T] {
	of := MakeRefFn(newfunc)
	return &of
}

func NewAnyFn[T any](newfunc func(ref ...any) T) Of[T] {
	of := MakeAnyFn(newfunc)
	return &of
}

// load makes sure the value is initialized and returns a pointer to it.
// published is called with the lock held right before a freshly computed
// value is published. If New is already running, load returns a pointer
// to a new zero value instead of waiting.
func (this *OfFn[T]) load(ref []any, published func()) *T {
	if this.done.Load() == stateDone {
		return &this.value
	}

	this.m.Lock()
	switch this.done.Load() {
	case stateDone:
		this.m.Unlock()
		return &this.value
	case stateRunning:
		this.m.Unlock()
		return new(T)
	}
	this.done.Store(stateRunning)
	this.run++
	run := this.run
	this.m.Unlock()

	finished := false
	defer func() {
		if !finished {
			// New panicked: let a later call retry.
			this.m.Lock()
			if this.run == run && this.done.Load() == stateRunning {
				this.done.Store(stateIdle)
			}
			this.m.Unlock()
		}
	}()
	v := this.New(ref...)
	finished = true

	this.m.Lock()
	defer this.m.Unlock()
	if this.run != run {
		// Reset was called while New was running, and another New may have
		// started or ended since (R88); do not publish.
		return &v
	}
	this.value = v
	if published != nil {
		published()
	}
	this.done.Store(stateDone)
	return &this.value
}

func (this *OfFn[T]) Value(ref ...any) T {
	return *this.load(ref, nil)
}

func (this *OfFn[T]) ValueRef(ref ...any) *T {
	return this.load(ref, nil)
}

// rekey drops the cached value if it was computed for a different key
// than ref[0].
func (this *OfFnCached[T]) rekey(ref []any) {
	if len(ref) == 0 || this.done.Load() != stateDone {
		return
	}
	this.m.Lock()
	defer this.m.Unlock()
	if this.done.Load() == stateDone && this.key != ref[0] {
		var v T
		this.done.Store(stateIdle)
		this.run++
		this.value = v
	}
}

func (this *OfFnCached[T]) cachedLoad(ref []any) *T {
	this.rekey(ref)
	return this.load(ref, func() {
		if len(ref) > 0 {
			this.key = ref[0]
		} else {
			this.key = nil
		}
	})
}

func (this *OfFnCached[T]) Value(ref ...any) T {
	return *this.cachedLoad(ref)
}

func (this *OfFnCached[T]) ValueRef(ref ...any) *T {
	return this.cachedLoad(ref)
}

func (this *OfFn[T]) SetValue(value T) {
	this.m.Lock()
	defer this.m.Unlock()
	this.value = value
	this.done.Store(stateDone)
}

func (this *OfFn[T]) Reset() {
	var v T
	this.m.Lock()
	defer this.m.Unlock()
	this.done.Store(stateIdle)
	this.run++
	this.value = v
}
