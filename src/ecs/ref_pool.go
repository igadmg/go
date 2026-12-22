// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"iter"
	"slices"

	"goex/mapsex"
)

type RefPool struct {
	pool map[TypeT][]Id
}

func MakeRefPool() RefPool {
	return RefPool{
		pool: map[TypeT][]Id{},
	}
}

func Reuse[T interface {
	Entity[T]
	IsFreeable
}](s []Ref[T]) (p RefPool) {
	p = MakeRefPool()
	p.StoreSeq(Ids(s))
	return
}

// Store returns p with ids in it; null and freed ids are left out. The
// result shares the pool with p, unless p is the zero RefPool: use it as
// append, p = p.Store(id).
func (p RefPool) Store(ids ...Id) RefPool {
	return p.StoreSeq(slices.Values(ids))
}

// StoreSeq is Store of a sequence.
func (p RefPool) StoreSeq(ids iter.Seq[Id]) RefPool {
	if p.pool == nil {
		p = MakeRefPool()
	}
	for id := range ids {
		if id.IsNull() || !id.IsAllocated() {
			continue
		}

		t := id.GetType()
		p.pool = mapsex.AppendMultiMap(p.pool, t, id)
	}

	return p
}

// GetFromPoolOf takes an entity of type typ out of p. GONE entities have no
// TypeId method: generated code passes its _XType.Id.
func GetFromPoolOf[T Entity[T]](p *RefPool, typ TypeT) (r Ref[T], ok bool) {
	a := p.pool[typ]
	if len(a) == 0 {
		return r, false
	}
	r = MakeRef[T](a[0])
	if len(a) > 1 {
		p.pool[typ] = a[1:]
	} else {
		delete(p.pool, typ)
	}
	return r, true
}

func TakeFromPool[T interface {
	HasTypeId
	Entity[T]
}](p *RefPool, id Id) (r Ref[T], ok bool) {
	var t T
	if a, found := p.pool[t.TypeId()]; found {
		i := slices.Index(a, id)
		if i < 0 {
			return r, false
		}

		id := a[i]
		r = MakeRef[T](id)

		if len(a) > 1 {
			p.pool[t.TypeId()] = slices.Delete(a, i, i+1)
		} else {
			delete(p.pool, t.TypeId())
		}

		return r, true
	}

	ok = false
	return
}
