// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"iter"
	"log/slog"
	"slices"
)

type HasTypeId interface {
	TypeId() TypeT
	TypeName() string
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

type IsTransientConstructable interface {
	ConstructTransient(rs ReentrySet)
}

type IsTransientInitable interface {
	InitTransient(rs ReentrySet)
}

// IsDisposable is what can be released: a system, a World, an entity. The
// Dispose of an entity is generated and does what Ref.Dispose does.
type IsDisposable interface {
	Dispose()
}

// DisposeHook is implemented by an entity that releases something of its own
// when it goes. Ref.Dispose calls OnDispose and then frees the entity; nothing
// else is to call it but the OnDispose of a derived entity (D152).
type DisposeHook interface {
	OnDispose()
}

type IsTransientDisposable interface {
	DisposeTransient()
}

type IsPersistentDisposable interface {
	DisposePersistent()
}

// StoreHook is implemented by an entity with something to do when Ref.Store
// puts it to sleep (D152).
type StoreHook interface {
	OnStore()
}

// RestoreHook is implemented by an entity with something to do when Ref.Restore
// wakes it (D152).
type RestoreHook interface {
	OnRestore()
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
// inside Id; the storage is found through the (world, type) registry. It is
// the only reference to an entity.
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

func (r Ref[T]) With(fn func(t T)) bool {
	if t, ok := r.Load(); ok {
		fn(t)
		return true
	}

	return false
}

// whole is Load that returns the entity as what it is: r may be a ref to a base
// of it, and Dispose, Store and Restore are to reach the hooks and the
// components of the derived entity too (D138).
func (r Ref[T]) whole() (any, bool) {
	if r.Id.IsNull() || r.Id.IsRemote() || !r.Id.IsAllocated() {
		return nil, false
	}
	s := StorageFor(r.Id.GetWorld(), r.Id.GetType())
	if s, ok := s.(interface{ EcsItem(id Id) (any, bool) }); ok {
		var t T
		if !t.EcsHeldBy(s) {
			return nil, false
		}
		return s.EcsItem(r.Id.Restore())
	}
	return r.Load() // a storage that is not generated
}

// Dispose deallocates the referenced object and returns the null ref, which
// the caller stores back: r = r.Dispose(). A stale ref does nothing.
//
// It calls the hook OnDispose of the entity itself, also if r is a ref to a base
// of it; the hook of the derived entity calls that of the base (D138, D152).
//
// A stored entity (asleep with the screen that owns it, see Store) has
// released its transient part already: only its persistent part is left to
// release, then the entity itself. Before D89 a stored entity was not
// released at all, a leftover of the stored entities kept in a database.
//
// Inside a loop over the members of a block, Dispose of the block panics, as
// Free does, before anything is released (D101).
//
// While the OnDispose of an entity runs, Dispose of a ref to that entity
// does nothing: of two entities that own each other each is released once.
func (r Ref[T]) Dispose() Ref[T] {
	if r.Id.IsRemote() || !isCurrentId(r.Id) {
		return Ref[T]{}
	}

	t, ok := r.whole()
	if !ok {
		return Ref[T]{}
	}
	id := r.Id.Restore() // the storage keeps ids without the stored flag
	if s, ok := StorageFor(id.GetWorld(), id.GetType()).(interface{ EcsBase() *BaseStorage }); ok {
		b := s.EcsBase()
		b.checkNotInLoop(id)
		if slices.Contains(b.disposing, id) {
			return Ref[T]{}
		}
		b.disposing = append(b.disposing, id)
		defer func() { b.disposing = b.disposing[:len(b.disposing)-1] }()
	}
	if r.Id.IsStored() {
		if dp, ok := t.(IsPersistentDisposable); ok {
			dp.DisposePersistent()
		} else if _, ok := t.(IsTransientDisposable); !ok {
			// No transient part: OnDispose is all persistent.
			if di, ok := t.(DisposeHook); ok {
				di.OnDispose()
			}
		}
	} else if di, ok := t.(DisposeHook); ok {
		di.OnDispose()
	}

	var e T
	e.EcsRelease(id)

	return Ref[T]{}
}

// Store puts the referenced entity to sleep: its hook OnStore, then
// DisposeTransient. The ref keeps the entity and is marked stored until
// Restore. A ref whose entity is gone becomes the null ref, as in Dispose; a
// remote ref is left alone: its entity lives elsewhere. The hooks are those
// of the entity itself, as in Dispose.
func (r *Ref[T]) Store() {
	// Remote before IsStored: the link of a remote id takes that bit.
	if r.Id.IsNull() || r.Id.IsRemote() || r.Id.IsStored() {
		return
	}

	t, ok := r.whole()
	if !ok {
		*r = Ref[T]{}
		return
	}
	if si, ok := t.(StoreHook); ok {
		si.OnStore()
	}

	if di, ok := t.(IsTransientDisposable); ok {
		di.DisposeTransient()
	}

	r.Id = r.Id.Store()
}

// Restore rebuilds the transient part Store released: ConstructTransient,
// the hook OnRestore, InitTransient. It does not run Prepare, as in
// mengine: whoever activates the entity prepares it (ui's activateScreen
// after a popped screen's Restore), in scene order, and a pass that needs a
// prepared part before then takes it itself (gfx's draw pass calls
// LayerComponent.EnsureLayer).
//
// A ref whose entity was freed while it slept becomes the null ref. The hooks
// are those of the entity itself, as in Dispose.
func (r *Ref[T]) Restore() {
	if r.Id.IsRemote() || !r.Id.IsStored() {
		return
	}

	t, ok := r.whole()
	if !ok {
		*r = Ref[T]{}
		return
	}
	if si, ok := t.(IsTransientConstructable); ok {
		si.ConstructTransient(ReentrySet{})
	}
	if si, ok := t.(RestoreHook); ok {
		si.OnRestore()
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

// Enum yields the entities of refs. A ref without an entity here is skipped:
// a stale or a remote one, or one whose storage is not registered. Every skip
// is logged with its index and id.
func Enum[T Entity[T]](refs []Ref[T]) iter.Seq[T] {
	return func(yield func(T) bool) {
		for i, ref := range refs {
			t, ok := ref.Load()
			if !ok {
				slog.Warn("ecs: Enum: a ref does not load and is skipped",
					"index", i, "id", ref.Id, "world", ref.Id.GetWorld())
				continue
			}
			if !yield(t) {
				return
			}
		}
	}
}
