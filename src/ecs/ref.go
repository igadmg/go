// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"iter"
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

type IsReferable[T Entity[T]] interface {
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

// Entity is what Ref[T] needs of T: loading and releasing the entity an Id
// names. The GONE generator implements it on every entity type (D40), so
// Ref[T] of anything that is not an entity does not compile.
//
// The methods ignore their receiver: T's zero value is enough to call them.
// EcsLoad returns false for a stale or unknown Id; EcsRelease frees the
// entity (a whole block through its first entity) and reports whether it
// did. EcsHeldBy reports whether the storage s (as StorageFor returns it)
// holds T values: its entity is T or derived from T.
type Entity[T any] interface {
	EcsLoad(id Id) (T, bool)
	EcsRelease(id Id) bool
	EcsHeldBy(s any) bool
}

// Ref is the generic id-only reference to an entity. The generation lives
// inside Id; the storage is found through the (world, type) registry.
//
// GONE entities also generate a typed XRef (for example MoverRef) that keeps
// a storage back-pointer and provides Get/Release without a registry lookup.
// Prefer that typed ref on hot paths.
type Ref[T Entity[T]] struct {
	Id Id
}

func MakeRef[T Entity[T]](id Id) Ref[T] {
	return Ref[T]{
		Id: id,
	}
}

// currentChecker is implemented by every storage (through *BaseStorage):
// it reports whether an id, including its generation, still owns its slot.
type currentChecker interface {
	IsCurrent(id Id) bool
}

// isCurrentId reports whether id still names a live entity. The storage is
// found through the (world, type) registry. A remote id has no local state
// and is accepted. When no storage is registered for the id (an id built by
// hand, or a storage that was never created) only the Allocated bit can be
// checked.
func isCurrentId(id Id) bool {
	if id.IsNull() {
		return false
	}
	if id.IsRemote() {
		return true
	}
	if !id.IsAllocated() {
		return false
	}
	if s, ok := StorageFor(id.GetWorld(), id.GetType()).(currentChecker); ok {
		// Stored is a flag of the ref (Ref.Store), not of the entity:
		// storage states never carry it.
		return s.IsCurrent(id.Restore())
	}
	return true
}

// IsValid reports whether r refers to a live T: the id is allocated and,
// when its storage is registered, Load finds a T there (that storage's
// entity is a T or derived from T) and its generation is still current. A
// ref to a freed entity is invalid even after its slot is reused by another
// entity, and so is a ref holding the id of an entity of another type. A
// remote ref is valid; a ref whose storage is not registered is checked
// only for the Allocated bit.
func (r Ref[T]) IsValid() bool {
	id := r.Id
	if id.IsNull() {
		return false
	}
	if id.IsRemote() {
		return true
	}
	if !id.IsAllocated() {
		return false
	}
	s := StorageFor(id.GetWorld(), id.GetType())
	if s == nil {
		return true
	}
	// A live entity of another type is not a T: Load would fail on it.
	var t T
	if !t.EcsHeldBy(s) {
		return false
	}
	c, ok := s.(currentChecker)
	// Stored is a flag of the ref (Ref.Store), not of the entity.
	return !ok || c.IsCurrent(id.Restore())
}

func (r Ref[T]) GetId() Id {
	return r.Id
}

// Load returns the referenced entity and whether r is still valid. A stale
// ref (freed entity, or a slot reused by another entity) yields the zero T
// and false.
func (r Ref[T]) Load() (T, bool) {
	var t T
	if r.Id.IsNull() || r.Id.IsRemote() || !r.Id.IsAllocated() {
		return t, false
	}
	// Stored is a flag of the ref (Store), not of the entity.
	return t.EcsLoad(r.Id.Restore())
}

// Get returns the referenced entity, or the zero T for a stale ref.
func (r Ref[T]) Get() T {
	t, _ := r.Load()
	return t
}

func (r *Ref[T]) With(fn func(t T)) bool {
	if t, ok := r.Load(); ok {
		fn(t)
		return true
	}

	return false
}

// Defer deallocates the referenced object and returns the null ref, which
// the caller stores back: r = r.Defer(). A stale ref does nothing.
// TODO(iga): rename to Dispose?
func (r Ref[T]) Defer() Ref[T] {
	if r.Id.IsRemote() || !isCurrentId(r.Id) {
		return Ref[T]{}
	}

	e, ok := r.Load()
	if !ok {
		return Ref[T]{}
	}
	if di, ok := any(e).(IsDeferable); ok {
		di.Defer()
	}

	if !r.Id.IsStored() {
		e.EcsRelease(r.Id)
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

// Restore rebuilds the transient part Store released: ConstructTransient,
// the user's Restore, InitTransient. It does not run Prepare, as in
// mengine: whoever activates the entity prepares it (ui's activateScreen
// after a popped screen's Restore), in scene order, and a pass that needs a
// prepared part before then takes it itself (gfx's draw pass calls
// LayerComponent.EnsureLayer).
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
func Ids[A Entity[A]](s []Ref[A]) iter.Seq[Id] {
	return func(yield func(Id) bool) {
		for _, a := range s {
			if !yield(a.Id) {
				return
			}
		}
	}
}

// Convert array of Ref[A] to sequence of A
func IndexedEnum[T Entity[T]](refs []Ref[T]) iter.Seq2[int, T] {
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
func Enum[T Entity[T]](refs []Ref[T]) iter.Seq[T] {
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
func EnumSeq[A Entity[A]](s iter.Seq[Ref[A]]) iter.Seq[A] {
	return func(yield func(A) bool) {
		for a := range s {
			if !yield(a.Get()) {
				return
			}
		}
	}
}

// Convert sequence of Ref[A] and Ref[B] to sequence of A and B
func EnumSeq2[A Entity[A], B Entity[B]](s iter.Seq2[Ref[A], Ref[B]]) iter.Seq2[A, B] {
	return func(yield func(A, B) bool) {
		for a, b := range s {
			if !yield(a.Get(), b.Get()) {
				return
			}
		}
	}
}
