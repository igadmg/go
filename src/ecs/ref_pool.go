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
	IsAllocatable[T]
	IsFreeable
	IsReferable[T]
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

func GetFromPool[T interface {
	HasTypeId
	IsAllocatable[T]
	IsReferable[T]
}](p *RefPool) (r Ref[T], ok bool) {
	var t T
	if a, ok := p.pool[t.TypeId()]; ok {
		id := a[0]
		r = t.RefFromId(id)

		if c, ok := StorageOf[StorageI](id); ok {
			c.Clear(id)
		}

		if len(a) > 1 {
			p.pool[t.TypeId()] = a[1:]
		} else {
			delete(p.pool, t.TypeId())
		}

		return r, ok
	}

	ok = false
	return
}

func TakeFromPool[T interface {
	HasTypeId
	IsAllocatable[T]
	IsReferable[T]
}](p *RefPool, id Id) (r Ref[T], ok bool) {
	var t T
	if a, found := p.pool[t.TypeId()]; found {
		i := slices.Index(a, id)
		if i < 0 {
			return r, false
		}

		id := a[i]
		r = t.RefFromId(id)

		if c, ok := StorageOf[StorageI](id); ok {
			c.Clear(id)
		}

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

func (p RefPool) Defer() {
	for _, a := range p.pool {
		for _, id := range a {
			if rel, ok := StorageOf[StorageI](id); ok {
				rel.Release(id)
			}
		}
	}
}

func Defer(id Id) {
	if rel, ok := StorageOf[StorageI](id); ok {
		rel.Release(id)
	}
}

func DeferRefSeq(m iter.Seq[Id]) {
	for id := range m {
		if rel, ok := StorageOf[StorageI](id); ok {
			rel.Release(id)
		}
	}
}
