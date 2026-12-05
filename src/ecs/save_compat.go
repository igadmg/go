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

// StorageSeq walks the storages registered for the main world. The world id
// is set by the project (ecs.SetMainWorld); this is the world-level provider
// for old save/dump code without a process-global generated storage list.
func StorageSeq[T any]() iter.Seq[T] {
	return func(yield func(T) bool) {
		world := MainWorld()
		storageByWorldType.Range(func(k, v any) bool {
			key, ok := k.(storageKey)
			if !ok || key.world != world {
				return true
			}
			if t, ok := v.(T); ok {
				return yield(t)
			}
			return true
		})
	}
}

func StorageOf[T any](id Id) (T, bool) {
	v := StorageFor(id.GetWorld(), id.GetType())
	t, ok := v.(T)
	return t, ok
}
