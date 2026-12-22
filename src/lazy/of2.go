// Copyright (c) 2020 zetamatta (github.com/hymkor/go-lazy).
// Modifications copyright 2026 The GONE Authors.
// Use of this source code is governed by the MIT license
// that can be found in the LICENSE file in this directory.

package lazy

import (
	"sync"
	"sync/atomic"
)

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
	done atomic.Uint32
	run  uint32 // guarded by m, see OfFn
	m    sync.Mutex
	New  func(ref ...any) (T1, T2)
	v1   T1
	v2   T2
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

func New2Fn[T1, T2 any](newfunc func() (T1, T2)) Of2[T1, T2] {
	of2 := Make2Fn(newfunc)
	return &of2
}

func New2RefFn[R, T1, T2 any](newfunc func(ref R) (T1, T2)) Of2[T1, T2] {
	of2 := Make2RefFn(newfunc)
	return &of2
}

func New2AnyFn[T1, T2 any](newfunc func(ref ...any) (T1, T2)) Of2[T1, T2] {
	of2 := Make2AnyFn(newfunc)
	return &of2
}

// load is the Of2Fn counterpart of OfFn.load. It returns the zero values
// if New is already running.
func (this *Of2Fn[T1, T2]) load(ref []any, published func()) (T1, T2) {
	if this.done.Load() == stateDone {
		return this.v1, this.v2
	}

	this.m.Lock()
	switch this.done.Load() {
	case stateDone:
		v1, v2 := this.v1, this.v2
		this.m.Unlock()
		return v1, v2
	case stateRunning:
		this.m.Unlock()
		var v1 T1
		var v2 T2
		return v1, v2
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
	v1, v2 := this.New(ref...)
	finished = true

	this.m.Lock()
	defer this.m.Unlock()
	if this.run != run {
		// Reset was called while New was running, and another New may have
		// started or ended since (R88); do not publish.
		return v1, v2
	}
	this.v1, this.v2 = v1, v2
	if published != nil {
		published()
	}
	this.done.Store(stateDone)
	return v1, v2
}

func (this *Of2Fn[T1, T2]) Value(ref ...any) (T1, T2) {
	return this.load(ref, nil)
}

func (this *Of2FnCached[T1, T2]) Value(ref ...any) (T1, T2) {
	if len(ref) > 0 && this.done.Load() == stateDone {
		this.m.Lock()
		if this.done.Load() == stateDone && this.key != ref[0] {
			var v1 T1
			var v2 T2
			this.done.Store(stateIdle)
			this.run++
			this.v1, this.v2 = v1, v2
		}
		this.m.Unlock()
	}
	return this.load(ref, func() {
		if len(ref) > 0 {
			this.key = ref[0]
		} else {
			this.key = nil
		}
	})
}

func (this *Of2Fn[T1, T2]) SetValue(v1 T1, v2 T2) {
	this.m.Lock()
	defer this.m.Unlock()
	this.v1, this.v2 = v1, v2
	this.done.Store(stateDone)
}

func (this *Of2Fn[T1, T2]) Reset() {
	var v1 T1
	var v2 T2
	this.m.Lock()
	defer this.m.Unlock()
	this.done.Store(stateIdle)
	this.run++
	this.v1 = v1
	this.v2 = v2
}
