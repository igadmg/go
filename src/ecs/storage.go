package ecs

import (
	"cmp"
	"iter"
	"log/slog"
	"slices"
	"sync"
	"time"

	"xiter"

	"goex/bitsex"
	"goex/cache"
	"goex/deque"
	"goex/slicesex"
)

// That interface is a hack way to implement Free
type StorageI interface {
	HasTypeId

	Version() int
	TypeName() string
	Age() AgeT
	IsEmpty() bool
	Items() iter.Seq[any]
	Release(id Id)
	Clear(id Id)
	ClearAll()
	Free(id Id) Id
	FreeAll()

	PackedId(id Id) Id
}

func Cast[U, T any](r Ref[T]) Ref[U] {
	return Ref[U]{
		Id: r.Id,
	}
}

// Get reference to storage for a type of specific entity id.
func StorageOf[T any](id Id) (T, bool) {
	i := id.GetType()
	_ = i

	if int(i) < len(registeredTypes) {
		t, ok := registeredTypes[i].(T)
		return t, ok
	}

	var t T
	return t, false
}

// Get sequence of storages implementing some specific type or interface
func StorageSeq[T any]() iter.Seq[T] {
	return func(yield func(T) bool) {
		for _, rt := range registeredTypes {
			if t, ok := rt.(T); ok {
				if !yield(t) {
					return
				}
			}
		}
	}
}

// Implemented by Storage class
type withAny interface {
	// Function used to call 'do' callback with and instance of entity erased as any type
	// that it can be casted to interface to do a check
	WithAny(id Id, do func(any))
}

func Interface[T any](id Id) (r T, rok bool) {
	if s, ok := StorageOf[withAny](id); ok {
		s.WithAny(id, func(i any) {
			if t, ok := i.(T); ok {
				r = t
				rok = true
			}
		})
	}

	return
}

type BaseStorage struct {
	mu      sync.Mutex
	id_last int
	id_pool []Id
	typeId  TypeT
	world   WorldT
	age     AgeT

	// Idea: Implement list of retaken ids, fill it if we are iterating over storage (??abstract storage iteration??)
	// if we are iterating further then taken id put it to retaken list
	// iterate retaken list after iterating all entites
	// But seems that makes multithreaded implementation more complex.
	// but anyway we can fallback to command queue anytime
	// Bevys spawn trees looks horrifying tbh

	States []Id    // wastefull Id section is recomputed from that index - so it can be used for internal data storage
	blocks []block // sorted list of block allocations, they dont have ids

	freeDelay time.Duration
	delayed   []delayedId
}

type delayedId struct {
	id Id
	at time.Time
}

func MakeBaseStorage(typeId TypeT) BaseStorage {
	return MakeBaseStorageWorld(typeId, 0)
}

// MakeBaseStorageWorld creates a storage bound to a world id.
func MakeBaseStorageWorld(typeId TypeT, world WorldT) BaseStorage {
	return BaseStorage{
		typeId: typeId,
		world:  world,
	}
}

// SetWorld changes the world used by ForgeId.
func (s *BaseStorage) SetWorld(world WorldT) {
	s.world = world
}

// World returns the storage world id.
func (s *BaseStorage) World() WorldT {
	return s.world
}

// SetFreeDelay postpones reuse of freed ids. A positive delay keeps old ids
// (and their generation) out of circulation for that long, which gives stale
// Ref values more time to be detected before generation wraps.
func (s *BaseStorage) SetFreeDelay(d time.Duration) {
	s.freeDelay = d
}

func (s *BaseStorage) promoteDelayed() {
	if len(s.delayed) == 0 {
		return
	}
	now := time.Now()
	for len(s.delayed) > 0 && now.Sub(s.delayed[0].at) >= s.freeDelay {
		s.id_pool = append(s.id_pool, s.delayed[0].id)
		s.delayed = s.delayed[1:]
	}
}

func BaseStorageReserve[T any](a []T, size int) []T {
	return slicesex.Reserve(a, size)
}

func BaseStorageAllocate[T any](a []T, size int) []T {
	return slicesex.Reserve(a, size)[:size]
}

func BaseStorageAppend[T any](a []T, b []T) []T {
	return append(a, b...)
}

func (s *BaseStorage) Lock() func() {
	s.mu.Lock()
	return func() {
		s.mu.Unlock()
	}
}

func (s *BaseStorage) TypeId() TypeT {
	return s.typeId & TypeT(bitsex.MaskRight(PkgIdMaskShift-1))
}

func (s *BaseStorage) SetTypeId(t TypeT) {
	s.typeId = t
}

func (s *BaseStorage) Age() AgeT {
	return s.age
}

func (s *BaseStorage) Mature() {
	s.age++
}

func (s *BaseStorage) IsEmpty() bool {
	return len(s.States) == 0 &&
		len(s.blocks) == 0
}

func (s *BaseStorage) PackedId(id Id) Id {
	// Here we expect that is called after PrePack and id_pool is sorted
	si, found := slices.BinarySearchFunc(s.id_pool, id, func(a, b Id) int {
		return cmp.Compare(a.GetIndex(), b.GetIndex())
	})

	if !found {
		return id
	}

	return id.setIndex(id.GetIndex() - (si + 1))
}

func (s *BaseStorage) BlockIndex(id int) int {
	bi, found := slices.BinarySearchFunc(s.blocks, id, func(b block, id int) int {
		return cmp.Compare(b.start, id)
	})

	if !found {
		bi--
	}

	return bi
}

func (s *BaseStorage) StateIndex(id int) (i int) {
	i = id
	if len(s.blocks) == 0 {
		return i
	}

	bi := s.BlockIndex(id)
	if bi >= 0 && bi < len(s.blocks) {
		if s.blocks[bi].contain(id) {
			return -1 // id's from blocks does not have states (or maybe they should have on for all?)
		}

		i -= s.blocks[bi].shift + s.blocks[bi].length
	}

	return i
}

func (s *BaseStorage) IsBlock(id int) bool {
	if len(s.blocks) == 0 {
		return false
	}

	bi := s.BlockIndex(id)
	if bi >= 0 && bi < len(s.blocks) {
		return s.blocks[bi].contain(id)
	}

	return false
}

func (s *BaseStorage) ForgeId() (id Id) {
	s.promoteDelayed()
	if len(s.id_pool) > 0 {
		id = s.PopId().IncGeneration()
	} else {
		s.id_last++
		id = MakeIdGenWorld(s.id_last, s.typeId, s.world, 1, 0)
	}

	// init
	id = id.
		Allocate().
		Restore()

	s.age++
	index := s.StateIndex(id.GetIndex())
	s.States = slicesex.Reserve(s.States, index+1)
	s.States[index] = id

	return
}

func (s *BaseStorage) ForgeIds(num int) (first_id Id) {
	first_id = MakeIdGenWorld(s.id_last+1, s.typeId, s.world, 1, 0)
	s.id_last += num

	// init
	first_i := first_id.GetIndex()
	first_id_id := first_id.GetId()
	first_id = first_id.
		Allocate().
		Restore()

	s.age++
	index := s.StateIndex(first_id.GetIndex())
	s.States = slicesex.Reserve(s.States, index+num)
	for i := range num {
		s.States[first_i+i] = first_id.
			MakeId(first_id_id + uint64(i)).
			Allocate().
			Restore()
	}

	return
}

func (s *BaseStorage) ForgeBlock(length int) (id Id) {
	s.id_last++
	b := block{
		start:  s.id_last,
		length: length,
		shift: xiter.Reduce(slices.Values(s.blocks),
			0, func(prev int, b block) int { return prev + b.length }),
	}
	s.blocks = append(s.blocks, b)
	id = MakeIdGenWorld(s.id_last, s.typeId, s.world, 1, 0)

	id = id.
		Allocate().
		Restore()

	s.age++
	s.id_last += length - 1

	return
}

func (s *BaseStorage) AllEntityIds() iter.Seq[Id] {
	return func(yield func(id Id) bool) {
		for _, id := range s.States {
			if !yield(id) {
				return
			}
		}

		// Idea: here we can iterate retaken id list to include
		// new object to the processing
	}
}

func (s *BaseStorage) EntityIds() iter.Seq[Id] {
	return func(yield func(id Id) bool) {
		for _, id := range s.States {
			if id.IsAllocated() && !id.IsStored() {
				if !yield(id) {
					return
				}
			}
		}

		for _, b := range s.blocks {
			first_id := MakeIdGenWorld(b.start, s.typeId, s.world, 1, 0).Allocate().Restore()
			for range b.length {
				if !yield(first_id) {
					return
				}
				first_id = first_id.Next()
			}
		}

		// Idea: here we can iterate retaken id list to include
		// new object to the processing
	}
}

func (s *BaseStorage) EntitiesSeq[T any]() iter.Seq[T] {
	return func(yield func(T) bool) {
		for id := range s.EntityIds() {
			if !yield(Ref[T]{Id: id}.Get()) {
				return
			}
		}
	}
}

func (s *BaseStorage) PackedIds() {
	s.id_pool = s.id_pool[0:0]
	s.id_last = len(s.States)
}

func (s *BaseStorage) NewId_() (id Id) {
	s.id_last++
	id = MakeIdGenWorld(s.id_last, s.typeId, s.world, 1, 0)

	// init
	id = id.
		Allocate().
		Restore()

	return id
}

// get id from pool
func (s *BaseStorage) PopId() (id Id) {
	l := len(s.id_pool)
	if l == 0 {
		panic("Internal error.")
	}

	id = s.id_pool[l-1]
	s.id_pool = s.id_pool[:l-1]

	// init
	id = id.
		Allocate().
		Restore()

	return id
}

// RestoreID puts a saved id back into States without touching the free pool.
func (s *BaseStorage) RestoreID(id Id) {
	if id.IsNull() {
		return
	}
	index := id.GetIndex()
	s.States = slicesex.Reserve(s.States, index+1)
	s.States[index] = id
	if n := int(id.GetId()); n > s.id_last {
		s.id_last = n
	}
}

func (s *BaseStorage) FreeAll() {
	s.id_last = 0
	s.id_pool = []Id{}
	s.delayed = nil
	s.States = []Id{}
	s.blocks = []block{}
}

// IsCurrent reports whether id, including its generation, is still the id
// stored in its slot. A freed or reused slot makes a stale id non-current.
func (s *BaseStorage) IsCurrent(id Id) bool {
	if id.IsNull() || !id.IsAllocated() {
		return false
	}
	i := id.GetIndex()
	if i < 0 || i >= len(s.States) {
		return false
	}
	return s.States[i] == id && s.States[i].IsAllocated()
}

func (s *BaseStorage) Free(id Id) Id {
	if !id.IsAllocated() {
		return id
	}

	index := int(id.GetId() - 1)
	if len(s.States) <= index {
		return id
	}

	if !s.States[index].IsAllocated() {
		return id
	}

	id = id.Free()
	s.age++
	//if !id.IsStored() { // leave stored entities in db
	if s.freeDelay > 0 {
		s.delayed = append(s.delayed, delayedId{id: id, at: time.Now()})
	} else {
		s.id_pool = append(s.id_pool, id)
	}
	//}
	s.States[index] = id

	return id
}

func (s *BaseStorage) EntitiesCount() int64 {
	return int64(s.id_last) - int64(len(s.id_pool)) - int64(len(s.delayed))
}

/*
PrePack готовит (сортирует) список свободных id, Repack по этому списку пересчитывает
индекс произвольного id так, будто уплотнение уже произошло — этим механизмом при
сохранении игры перезаписываются все ecs.Ref[T]-ссылки в компонентах, чтобы они
указывали на правильные (сжатые) индексы, даже если сами хранилища-цели ещё
физически не сжаты.
*/
func (s *BaseStorage) PrePack() {
	slices.SortFunc(s.id_pool, func(a, b Id) int {
		return cmp.Compare(a.GetIndex(), b.GetIndex())
	})
}

func (s *BaseStorage) Repack(id Id) Id {
	if len(s.id_pool) == 0 {
		return id
	}

	i, ok := slices.BinarySearchFunc(s.id_pool, id, func(a, b Id) int {
		return cmp.Compare(a.GetIndex(), b.GetIndex())
	})

	if ok {
		slog.Warn("Pooled entity id referenced duting pack.", "Id", id)
	}

	return id.setIndex(id.GetIndex() - i)
}

// ComponentStorage is a paged store for one component type. It keeps generated
// code independent of the concrete deque import: generators only need ecs.
type ComponentStorage[T any] struct {
	d *deque.Of[T]
}

func newComponentDeque[T any]() *deque.Of[T] {
	d := deque.Make[T](cache.CacheLinePadSize)
	return &d
}

// MakeComponentStorage returns an initialized component store.
func MakeComponentStorage[T any]() ComponentStorage[T] {
	return ComponentStorage[T]{d: newComponentDeque[T]()}
}

func (s *ComponentStorage[T]) ensure() *deque.Of[T] {
	if s.d == nil {
		s.d = newComponentDeque[T]()
	}
	return s.d
}

// Reserve ensures that the store can hold at least n components.
func (s *ComponentStorage[T]) Reserve(n int) {
	d := s.ensure()
	*d = d.Reserve(n)
}

// Item returns a pointer to component i, or nil if it was not reserved.
func (s *ComponentStorage[T]) Item(i int) *T {
	if s.d == nil {
		return nil
	}
	return s.d.Item(i)
}

// Len returns the number of reserved component slots.
func (s *ComponentStorage[T]) Len() int {
	if s.d == nil {
		return 0
	}
	return s.d.Len()
}

// Clear drops all pages.
func (s *ComponentStorage[T]) Clear() {
	if s.d != nil {
		s.d.Clear()
	}
}
