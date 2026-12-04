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

func (p RefPool) IsPooled(id Id) bool {
	if a, ok := p.pool[id.GetType()]; ok {
		for _, i := range a {
			if i == id {
				return true
			}
		}
	}

	return false
}

func (p RefPool) Store(ids ...Id) RefPool {
	for _, id := range ids {
		if id.IsNull() || !id.IsAllocated() {
			continue
		}

		t := id.GetType()
		p.pool = mapsex.AppendMultiMap(p.pool, t, id)
	}

	return p
}

func (p RefPool) StoreSeq(ids iter.Seq[Id]) RefPool {
	for id := range ids {
		t := id.GetType()
		p.pool = mapsex.AppendMultiMap(p.pool, t, id)
	}

	return p
}

// GetFromPool takes a pooled T out of p.
func GetFromPool[T interface {
	HasTypeId
	Entity[T]
}](p *RefPool) (r Ref[T], ok bool) {
	var t T
	return GetFromPoolOf[T](p, t.TypeId())
}

// GetFromPoolOf takes an entity of type typ out of p. GONE entities have no
// TypeId method: generated code passes its _XType.Id.
func GetFromPoolOf[T Entity[T]](p *RefPool, typ TypeT) (r Ref[T], ok bool) {
	a, ok := p.pool[typ]
	if !ok {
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
