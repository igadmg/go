package ecs

import (
	"bytes"
	"crypto/md5"
	"maps"
	"slices"
	"strings"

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

func RequestRegisterTypes(num int) []any {
	registeredTypes = slicesex.Reserve(registeredTypes, num)
	return registeredTypes
}

// RegisterType makes a generated type id visible to name lookup and to
// Id.String. The type id itself is assigned by the generator.
func RegisterType(t *TypeId) {
	if t == nil || t.Name == "" {
		return
	}
	if int(t.Id) >= len(registeredTypes) {
		registeredTypes = slicesex.Reserve(registeredTypes, int(t.Id)+1)
	}
	registeredTypes[t.Id] = t
	EcsEntitiesByName[t.Name] = t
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
