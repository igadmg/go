package ecs

import (
	"bytes"
	"crypto/md5"
	"maps"
	"slices"
	"strings"
	"sync"

	"goex/gobex"
	"goex/slicesex"
)

type MetaTag struct{} // Used to add tags to structs

type ReentrySet map[TypeT]struct{}

func (s ReentrySet) Once(id TypeT) bool {
	_, ok := s[id]
	if ok {
		return false
	}

	s[id] = struct{}{}
	return true
}

//type Query[T any] struct {
//	Age   uint64
//	Items []T
//}

var registeredTypes = []any{}
var EcsEntitiesByName = map[string]HasTypeIdM{}
var EcsPacakagesByName = map[string]PackageI{}

var (
	registerMu sync.Mutex
	nextTypeID TypeT = 1
)

func RequestRegisterTypes(num int) []any {
	registeredTypes = slicesex.Reserve(registeredTypes, num)
	return registeredTypes
}

// RegisterPackage registers the generated ECS types and descriptors of one
// package.
//
// Type ids are assigned globally in registration order, so every type in the
// process gets a distinct id. Registration is idempotent per package path:
// generated init and an explicit RegisterWorld call may both run.
//
// Package paths must be stable across builds; numeric ids are not stable and
// must not be persisted. Use EcsEntitiesByName or TypeId.Name for save data.
func RegisterPackage(path string, types []*TypeId, descs []*TypeDesc) *Package {
	registerMu.Lock()
	defer registerMu.Unlock()

	if path == "" {
		path = "?"
	}
	if existing, ok := EcsPacakagesByName[path].(*Package); ok {
		return existing
	}

	p := &Package{
		Path:  path,
		Types: make(map[string]*TypeId, len(types)),
	}
	p.Entities = make([]HasTypeIdM, 0, len(types))

	for _, t := range types {
		if t == nil || t.Name == "" {
			continue
		}
		if nextTypeID >= TypeT(1)<<TypeBits {
			panic("ecs: type id space exhausted (increase TypeBits or reduce types)")
		}
		t.Id = nextTypeID
		nextTypeID++

		if int(t.Id) >= len(registeredTypes) {
			registeredTypes = slicesex.Reserve(registeredTypes, int(t.Id)+1)
		}
		registeredTypes[t.Id] = t
		EcsEntitiesByName[t.Name] = t
		p.Types[t.Name] = t
		p.Entities = append(p.Entities, t)
	}

	p.SetDescs(descs)
	EcsPacakagesByName[path] = p
	return p
}

// RegisteredTypeName resolves a type id to the name of its registered storage.
// It is the default implementation behind IdType.GetTypeName, which is what
// Id.String() prints.
func RegisteredTypeName(tid TypeT) string {
	if int(tid) >= len(registeredTypes) {
		return "<unk>"
	}

	if t, ok := registeredTypes[tid].(HasTypeId); ok {
		return t.TypeName()
	}

	return "<unk>"
}

func FindTypeIdByName(name string) TypeT {
	pkg, _, ok := strings.Cut(name, ".")
	if !ok {
		return InvalidType
	}

	if pkg, ok := EcsPacakagesByName[pkg]; ok {
		return pkg.GetTypeIdByName(name)
	}
	if t, ok := EcsEntitiesByName[name]; ok {
		return t.TypeId()
	}

	return InvalidType
}

func EcsSignature() (hash [16]byte, err error) {
	pkgNames := slices.Collect(maps.Keys(EcsPacakagesByName))
	slices.Sort(pkgNames)

	data := bytes.Buffer{}
	for _, n := range pkgNames {
		err = EcsPacakagesByName[n].Signature(&data)
		if err != nil {
			return
		}
	}

	hash = md5.Sum(data.Bytes())
	return
}

func RefId[T any](u Ref[T]) Id { return u.Id }
func PackedRefId[T any](u Ref[T]) Id {
	if c, ok := StorageOf[StorageI](u.Id); ok {
		return c.PackedId(u.Id)
	}
	return u.Id
}

type Packer interface {
	PrePack()
	Pack()
}

type Saver interface {
	Save(w *gobex.Encoder) error
}

type Loader interface {
	Load(w *gobex.Decoder) error
}

func With[T any](id Id, fn func()) {

}
