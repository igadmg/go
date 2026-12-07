// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "reflect"

// IdRemapper is implemented by every struct of a GONE package that holds
// ids, through a generated EcsRemapIds (D60): it rewrites every ecs.Id and
// ecs.Ref in the value in place, unexported and transient fields included.
// A storage that has such components implements it too and rewrites every
// slot.
//
// fn must keep the null id: a free slot is zero and is rewritten as well.
// A map key that fn turns into InvalidId is dropped with its value.
type IdRemapper interface {
	EcsRemapIds(fn func(Id) Id)
}

// RemapValue rewrites the ids in *p, a pointer. Generated EcsRemapIds calls
// it for a value of a type of another package: through the type's own
// EcsRemapIds when it has one, otherwise by reflection, which sees only
// exported fields.
func RemapValue(p any, fn func(Id) Id) {
	if r, ok := p.(IdRemapper); ok {
		r.EcsRemapIds(fn)
		return
	}
	rv := reflect.ValueOf(p)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return
	}
	if nv, changed := rewriteIds(rv.Elem(), fn); changed {
		rv.Elem().Set(nv)
	}
}

// RemapKey rewrites a map key. ok is false when the key named an entity that
// is gone (fn returned InvalidId for another id): generated code drops the
// entry, as two such keys would collapse into one.
func RemapKey(id Id, fn func(Id) Id) (n Id, ok bool) {
	n = fn(id)
	return n, n != InvalidId || id == InvalidId
}
