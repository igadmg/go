// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

// Ids in world data are rewritten by generated code, never by reflection
// (D62). The generator emits, for every struct of a GONE package that holds
// ids and for every generated DTO that does:
//
//	func (c *T) EcsRemapIds(fn func(ecs.Id) ecs.Id) // rewrite in place
//	func (c *T) EcsCloneIds()                       // unshare what holds ids
//
// A type of another package that holds ids must have them too: the
// generator of that package emits them, a plain Go package declares them by
// hand, otherwise the generator reports the field that holds it. The
// helpers below are what the generated code calls for type parameters,
// whose type is known only when instantiated; they are type switches.

// IdRemapper is implemented by every struct of a GONE package that holds
// refs, through a generated EcsRemapIds (D60, D62): it rewrites every
// ecs.Ref in the value in place, unexported and transient fields included.
// A raw ecs.Id is not rewritten (D64). A storage that has such components
// implements it too and rewrites every slot.
//
// fn must keep the null id: a free slot is zero and is rewritten as well.
// A map key that fn turns into InvalidId is dropped with its value.
type IdRemapper interface {
	EcsRemapIds(fn func(Id) Id)
}

// IdCloner is implemented next to IdRemapper (D62). EcsCloneIds replaces
// every slice and map through which the value reaches an id with a copy
// (pointers are not followed, D76), so a following EcsRemapIds changes this
// value only. Save calls it on a DTO, which shares them with the live
// component, before it filters the ids of the DTO.
type IdCloner interface {
	EcsCloneIds()
}

// RemapAny rewrites the ids of *p, a value of a type parameter whose pointer
// is an IdRemapper: an ecs.Ref or a type with EcsRemapIds. Any other value
// is left as it is; a raw Id too, as everywhere in world data (D64).
func RemapAny[T any](p *T, fn func(Id) Id) {
	if x, ok := any(p).(IdRemapper); ok {
		x.EcsRemapIds(fn)
	}
}

// CloneAny unshares the ids of *p, a value of a type parameter (IdCloner).
func CloneAny[T any](p *T) {
	if c, ok := any(p).(IdCloner); ok {
		c.EcsCloneIds()
	}
}

// CloneSlice returns a copy of s; nil stays nil. Generated EcsCloneIds calls
// it, so a file needs no import of package slices.
func CloneSlice[S ~[]E, E any](s S) S {
	if s == nil {
		return nil
	}
	return append(S(make([]E, 0, len(s))), s...)
}

// RemapKey rewrites a map key. ok is false when the key named an entity that
// is gone (fn returned InvalidId for another id): generated code drops the
// entry, as two such keys would collapse into one.
func RemapKey(id Id, fn func(Id) Id) (n Id, ok bool) {
	n = fn(id)
	return n, n != InvalidId || id == InvalidId
}

// RemapKeyFunc rewrites a map key that holds ids in other values (a struct,
// an array): rewrite rewrites the key with the fn it is given. ok is false
// when one of its ids named an entity that is gone, as for RemapKey.
func RemapKeyFunc(fn func(Id) Id, rewrite func(fn func(Id) Id)) (ok bool) {
	ok = true
	rewrite(func(id Id) Id {
		n := fn(id)
		if n == InvalidId && id != InvalidId {
			ok = false
		}
		return n
	})
	return ok
}

// FilterSaved filters the ids of the DTOs a storage is about to write
// (generated Save): a ref into a world the save does not write becomes
// InvalidId, and every id gets its saved (dense) number. The DTOs share
// their slices and maps with the live components, so those are unshared
// first (EcsCloneIds) and the live world keeps its refs.
func FilterSaved[T any](vals []T, f *SaveFilter) {
	if len(vals) == 0 {
		return
	}
	if _, ok := any(&vals[0]).(IdRemapper); !ok {
		return // the DTO holds no id
	}
	// A dry pass first: most saves change no id (a packed storage whose
	// blocks need no renumbering, no refs into temporary worlds), and then
	// nothing is copied. It writes every id back as it was.
	changed := false
	same := func(id Id) Id {
		if f.peek(id) != id {
			changed = true
		}
		return id
	}
	for j := range vals {
		any(&vals[j]).(IdRemapper).EcsRemapIds(same)
		if changed {
			break
		}
	}
	if !changed {
		return
	}
	fn := f.Id // see RemapLoaded
	for j := range vals {
		p := any(&vals[j])
		if c, ok := p.(IdCloner); ok {
			c.EcsCloneIds()
		}
		p.(IdRemapper).EcsRemapIds(fn)
	}
}

// RemapLoaded maps the ids of DTOs just read from a save to this process
// (generated Load): type and world ids follow the save's name tables, an id
// of a type or world this process does not have becomes InvalidId. The DTOs
// were just decoded and share nothing, so they are rewritten in place.
func RemapLoaded[T any](vals []T, m *IdRemap) {
	if m.IsIdentity() || len(vals) == 0 {
		return
	}
	if _, ok := any(&vals[0]).(IdRemapper); !ok {
		return
	}
	// The method value is made once: written in the call, m.Id is a new
	// closure on every element, and it escapes through the interface call,
	// so each one is a heap allocation (~9k on a 10k-entity load). The
	// conversion any(&vals[j]) itself does not allocate: it is a pointer.
	fn := m.Id
	for j := range vals {
		any(&vals[j]).(IdRemapper).EcsRemapIds(fn)
	}
}

// EcsRemapIds rewrites the id of the reference (D62). A value of a type
// parameter instantiated with a Ref goes through it.
func (r *Ref[T]) EcsRemapIds(fn func(Id) Id) { r.Id = fn(r.Id) }

// EcsCloneIds does nothing: a Ref is a value.
func (r *Ref[T]) EcsCloneIds() {}
