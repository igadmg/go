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
		for e := range s.Items() {
			if _, ok := e.(T); ok {
				query = append(query, s)
			}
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
