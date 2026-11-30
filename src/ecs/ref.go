// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"iter"
	"log"
)

const PkgIdMaskShift = 32 - 8

type HasTypeId interface {
	TypeId() TypeT
	TypeName() string
}

type HasId interface {
	GetId() Id
}

type HasTypeIdM interface {
	HasTypeId
	SetTypeId(TypeT)
}

type TypeId struct {
	Id      TypeT
	Name    string
	Version int
}

func (t TypeId) TypeId() TypeT {
	return t.Id
}

func (t TypeId) TypeName() string {
	return t.Name
}

func (t *TypeId) SetTypeId(id TypeT) {
	t.Id = id
}

type IsReferable[T any] interface {
	Ref() Ref[T]
	RefFromId(id Id) Ref[T]
}

type IsAllocatable[T any] interface {
	Allocate() T
}

type IsLoadable[T any] interface {
	//Load(age uint64, id Id) (latestAge uint64, e T)
	Load(id Id) (e T)
}

type IsClearable interface {
	Clear()
}

type IsTransientConstructable interface {
	ConstructTransient(rs ReentrySet)
}

type IsTransientInitable interface {
	InitTransient(rs ReentrySet)
}

type IsDeferable interface {
	Defer()
}

type IsTransientDeferable interface {
	DeferTransient()
}

type IsFreeable interface {
	Free()
}

type IsStorable interface {
	Store()
	Restore()
}

type IsEntity[T any] interface {
	IsAllocatable[T]
	IsStorable
	IsDeferable
}

// Ref is the generic id-only reference. The generation lives inside Id.
//
// GONE entities also generate a typed XRef (for example MoverRef) that keeps
// a storage back-pointer and provides Get/Release without a world argument.
// Prefer that typed ref for persistent entity references.
type Ref[T any] struct {
	Id Id
}

func MakeRef[T any](id Id) Ref[T] {
	return Ref[T]{
		Id: id,
	}
}

func (r Ref[T]) IsValid() bool {
	return !r.Id.IsNull() && r.Id.IsAllocated()
}

func (r Ref[T]) GetId() Id {
	return r.Id
}

func (r Ref[T]) Get() T {
	if !r.Id.IsRemote() && !r.Id.IsAllocated() {
		log.Printf("Trying to get from unallocated reference.")
		var t T
		return t
	}

	var t T
	if ai, ok := any(t).(IsLoadable[T]); ok {
		t = ai.Load(r.Id)
	}

	return t
}

func GetT[T IsLoadable[T]](id Id) (ae T) {
	var t T
	return t.Load(id)
}

func (r *Ref[T]) With(fn func(t T)) bool {
	if r.IsValid() {
		fn(r.Get())
		return true
	}

	return false
}

// Deallocates object. For some reason is called Defer
// TODO(iga): rename to Dispose?
func (r Ref[T]) Defer() Ref[T] {
	if r.Id.IsNull() || !r.Id.IsAllocated() || r.Id.IsRemote() {
		return Ref[T]{}
	}

	var t any = r.Get()
	if di, ok := t.(IsDeferable); ok {
		di.Defer()
	}

	if !r.Id.IsStored() {
		if fi, ok := t.(IsFreeable); ok {
			fi.Free()
		}
		r.Id = r.Id.Free()
	}

	return Ref[T]{}
}

func (r *Ref[T]) Store() {
	// it looks like IsNull is checked to not call Store and Defer on null object.
	// also Store flag is not set for null references, so they are not restored,
	// only IsStored flag is checked in Restore() function.
	if r.Id.IsNull() {
		return
	}

	if r.Id.IsStored() {
		return
	}

	var t any = r.Get()
	if si, ok := t.(IsStorable); ok {
		si.Store()
	}

	if di, ok := t.(IsTransientDeferable); ok {
		di.DeferTransient()
	}

	r.Id = r.Id.Store()
}

func (r *Ref[T]) Restore() {
	if !r.Id.IsStored() {
		return
	}

	var t any = r.Get()
	if si, ok := t.(IsTransientConstructable); ok {
		si.ConstructTransient(ReentrySet{})
	}
	if si, ok := t.(IsStorable); ok {
		si.Restore()
	}
	if si, ok := t.(IsTransientInitable); ok {
		si.InitTransient(ReentrySet{})
	}

	r.Id = r.Id.Restore()
}

// Convert array of Ref[A] to sequence of Id
func Ids[A any](s []Ref[A]) iter.Seq[Id] {
	return func(yield func(Id) bool) {
		for _, a := range s {
			if !yield(a.Id) {
				return
			}
		}
	}
}

// Convert array of Ref[A] to sequence of A
func IndexedEnum[T any](refs []Ref[T]) iter.Seq2[int, T] {
	return func(yield func(int, T) bool) {
		for i, ref := range refs {
			if !ref.IsValid() {
				continue
			}

			if !yield(i, ref.Get()) {
				return
			}
		}
	}
}

// Convert array of Ref[A] to sequence of A
func Enum[T any](refs []Ref[T]) iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, ref := range refs {
			if !ref.IsValid() {
				continue
			}

			if !yield(ref.Get()) {
				return
			}
		}
	}
}

// Convert sequence of Ref[A] to sequence of A
func EnumSeq[A any](s iter.Seq[Ref[A]]) iter.Seq[A] {
	return func(yield func(A) bool) {
		for a := range s {
			if !yield(a.Get()) {
				return
			}
		}
	}
}

// Convert sequence of Ref[A] and Ref[B] to sequence of A and B
func EnumSeq2[A, B any](s iter.Seq2[Ref[A], Ref[B]]) iter.Seq2[A, B] {
	return func(yield func(A, B) bool) {
		for a, b := range s {
			if !yield(a.Get(), b.Get()) {
				return
			}
		}
	}
}
