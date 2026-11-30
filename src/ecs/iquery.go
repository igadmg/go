// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import "iter"

type IQuery[T any] iter.Seq[T]

func DoQuery[T any]() IQuery[T] {
	return func(yield func(T) bool) {
		for s := range StorageSeq[StorageI]() {
			for e := range s.Items() {
				if e, ok := e.(T); ok {
					if !yield(e) {
						return
					}
				}
			}
		}
	}
}

func MakeQuery[T any]() IQuery[T] {
	query := []StorageI{}
	for s := range StorageSeq[StorageI]() {
		// e := s.Any()
		// One item is enough to tell whether the storage holds T; adding
		// the storage once per item would yield every item many times.
		for e := range s.Items() {
			if _, ok := e.(T); ok {
				query = append(query, s)
			}
			break
		}
	}

	return func(yield func(T) bool) {
		for _, q := range query {
			for e := range q.Items() {
				if !yield(e.(T)) {
					return
				}
			}
		}
	}
}

func (IQuery[T]) MakeQuery() IQuery[T] {
	return MakeQuery[T]()
}
