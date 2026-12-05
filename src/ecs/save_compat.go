package ecs

import "iter"

// Compatibility layer for old save/dump call sites. GONE has no global
// storage sequence; the world owns its storages. These are deliberately
// empty so old code compiles and reports "nothing to save" until the world
// provider is wired.
type Packer interface {
	PrePack()
	Pack()
	PostPack()
}

type StorageI interface {
	IsEmpty() bool
	TypeName() string
	Version() int
	ClearAll()
}

func StorageSeq[T any]() iter.Seq[T] {
	return func(yield func(T) bool) {}
}

func StorageOf[T any](id Id) (T, bool) {
	var zero T
	return zero, false
}
