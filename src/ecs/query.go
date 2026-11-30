// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"iter"
	"slices"
)

type Query struct {
	Id Id
}

func (a Query) IsNil() bool {
	return a.Id.IsNull()
}

func (a Query) GetId() Id {
	return a.Id
}

type QueryType[T any] interface {
	Age() (age AgeT)
	Do() iter.Seq[T]
}

type QueryCache interface {
	Query() bool
}

type QueryCacheT[T any] interface {
	QueryCache
	Collect(fn func(iter.Seq[T]) iter.Seq[T]) bool
}

type QueryCacheImpl[T any] struct {
	QueryType[T]
	Age   AgeT
	Cache []T
}

var _ QueryCache = (*QueryCacheImpl[any])(nil)

func (q *QueryCacheImpl[T]) Query() bool {
	q_age := q.QueryType.Age()
	if q.Age != q_age {
		q.Age = q_age
		q.Cache = slices.Collect(q.QueryType.Do())
		return true
	}

	return false
}

func (q *QueryCacheImpl[T]) Collect(fn func(iter.Seq[T]) iter.Seq[T]) bool {
	q_age := q.QueryType.Age()
	if q.Age != q_age {
		q.Age = q_age
		q.Cache = slices.Collect(fn(q.QueryType.Do()))
		return true
	}

	return false
}
