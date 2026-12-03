// Copyright 2026 The GONE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecs

import (
	"cmp"
	"fmt"
	"iter"
	"math/bits"
	"slices"
	"sync"
	"time"
	"unsafe"

	"xiter"

	"goex/bitsex"
	"goex/deque"
	"goex/slicesex"
)

func Cast[U Entity[U], T Entity[T]](r Ref[T]) Ref[U] {
	return Ref[U]{
		Id: r.Id,
	}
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

	freedBlockLen int // entities in freed blocks, not counted as live

	freeDelay time.Duration
	delayed   []delayedId
}

type delayedId struct {
	id Id
	at time.Time
}

// DefaultFreeDelay is the free delay (SetFreeDelay) of every new storage.
// A freed id is not reused before it passes, so a slot's 4-bit generation
// wraps at most once per 16 delays (80 s at 5 s), not once per 16 frees.
// Set it before storages are created; 0 reuses freed ids at once.
var DefaultFreeDelay = 5 * time.Second

func MakeBaseStorage(typeId TypeT) BaseStorage {
	return MakeBaseStorageWorld(typeId, 0)
}

// MakeBaseStorageWorld creates a storage bound to a world id.
func MakeBaseStorageWorld(typeId TypeT, world WorldT) BaseStorage {
	return BaseStorage{
		typeId:    typeId,
		world:     world,
		freeDelay: DefaultFreeDelay,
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
// Ref values more time to be detected before generation wraps. New storages
// start with DefaultFreeDelay; 0 reuses freed ids at once.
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

// slot returns the index of id in States, or -1 if id has no state slot:
// a null id or an id that belongs to a block. StateIndex works on 1-based id
// numbers (Id.GetId), States is 0-based.
func (s *BaseStorage) slot(id Id) int {
	n := int(id.GetId())
	if n <= 0 {
		return -1
	}
	i := s.StateIndex(n)
	if i <= 0 {
		return -1
	}
	return i - 1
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

// maxIdNumber is the largest number an Id holds: the Id field is IdIdBits
// wide. Fresh numbers end there; past it they would be truncated onto the
// null id and onto numbers in use.
const maxIdNumber = 1<<IdIdBits - 1

// panicIdOverflow reports that n more fresh numbers do not fit after
// id_last. It panics, like the other misuses of a storage: the storage is
// left as it was.
func (s *BaseStorage) panicIdOverflow(n int) {
	panic(fmt.Sprintf("ecs: storage of type %d: %d more entities after number %d overflow the %d-bit id", s.typeId, n, s.id_last, IdIdBits))
}

func (s *BaseStorage) ForgeId() (id Id) {
	s.promoteDelayed()
	if len(s.id_pool) > 0 {
		id = s.PopId().IncGeneration()
	} else {
		if int64(s.id_last) >= maxIdNumber {
			s.panicIdOverflow(1)
		}
		s.id_last++
		id = MakeIdGenWorld(s.id_last, s.typeId, s.world, 1, 0)
	}

	// init
	id = id.
		Allocate().
		Restore()

	s.age++
	index := s.slot(id)
	if index < 0 {
		panic("ecs: internal error: forged id has no state slot")
	}
	s.States = slicesex.Reserve(s.States, index+1)
	s.States[index] = id

	return
}

// ForgeBlock allocates length contiguous entities and returns the first id.
// A free window at least as long is reused first: the block takes its front,
// with a generation no stale id into the window has (see reuseBlock);
// otherwise the block takes fresh ids after id_last. The whole block is
// freed through its first id.
//
// It panics, leaving the storage as it was, for a length that is not
// positive and for a block whose fresh ids would not fit in the Id field
// (maxIdNumber).
func (s *BaseStorage) ForgeBlock(length int) (id Id) {
	if length <= 0 {
		panic(fmt.Sprintf("ecs: ForgeBlock: block length %d, want a positive one", length))
	}
	if b := s.reuseBlock(length); b != nil {
		s.age++
		return s.blockId(b, b.start)
	}
	if int64(length) > maxIdNumber-int64(s.id_last) {
		s.panicIdOverflow(length)
	}
	s.id_last++
	b := block{
		start:  s.id_last,
		length: length,
		shift: xiter.Reduce(slices.Values(s.blocks),
			0, func(prev int, b block) int { return prev + b.length }),
		gen: 1,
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

		for i := range s.blocks {
			b := &s.blocks[i]
			if b.free {
				continue
			}
			first_id := s.blockId(b, b.start)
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

func (s *BaseStorage) EntitiesSeq[T Entity[T]]() iter.Seq[T] {
	return func(yield func(T) bool) {
		for id := range s.EntityIds() {
			if !yield(Ref[T]{Id: id}.Get()) {
				return
			}
		}
	}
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

// RestoreID puts a saved id back into States and returns it bound to this
// storage: type and world bits are replaced with the storage's own, since
// both are process-local and may differ from the process that wrote the save.
// The generation is kept.
//
// It returns ErrInvalidSave for an id that cannot come from Save: null, not
// allocated, or restored twice. Call FinishRestore after the last RestoreID.
//
// RestoreID reserves States up to the number of id, whatever it is: data
// that is not trusted goes through RestoreIDs, which bounds the numbers.
func (s *BaseStorage) RestoreID(id Id) (Id, error) {
	if id.IsNull() || !id.IsAllocated() || id.IsRemote() {
		return id, ErrInvalidSave
	}
	id = id.SetType(s.typeId).SetWorld(s.world).Restore()
	index := s.slot(id)
	if index < 0 {
		return id, ErrInvalidSave
	}
	if index < len(s.States) && s.States[index].IsAllocated() {
		return id, ErrInvalidSave
	}
	s.States = slicesex.Reserve(s.States, index+1)
	s.States[index] = id
	if n := int(id.GetId()); n > s.id_last {
		s.id_last = n
	}
	return id, nil
}

// SavedBlocks returns the lengths of the live blocks in EntityIds order. A
// save writes it next to the storage's ids: EntityIds yields the ordinary
// entities first and then the members of each live block in a row, so the
// last sum(lengths) saved ids are the blocks, one after another. RestoreIDs
// reads it back.
func (s *BaseStorage) SavedBlocks() []int {
	var lens []int
	for i := range s.blocks {
		if b := &s.blocks[i]; !b.free {
			lens = append(lens, b.length)
		}
	}
	return lens
}

// RestoreIDs puts the ids of a save back into the storage and rebinds each
// of them in place (see RestoreID). blocks is what SavedBlocks returned when
// the save was written: the tail of ids holds the members of those blocks,
// and they are restored as blocks again, so a block is still freed as a
// whole through its first entity. The other ids get ordinary slots.
// RestoreIDs ends with FinishRestore.
//
// It returns ErrInvalidSave for ids that cannot come from Save: see
// RestoreID; a number above len(ids) (a save is packed, its numbers are
// 1..len(ids)); for blocks, members that are not consecutive numbers of one
// generation, or blocks that overlap the ordinary ids or each other.
//
// The storage is expected to be empty. Load uses PrepareRestore instead,
// which leaves the storage alone until the whole save is read.
func (s *BaseStorage) RestoreIDs(ids []Id, blocks []int) error {
	// Checked before anything is reserved (DF6): a broken number would
	// otherwise size States, and the component pages after it, by itself.
	for _, id := range ids {
		if n := id.GetId(); n == 0 || n > uint64(len(ids)) {
			return ErrInvalidSave
		}
	}
	total := 0
	for _, n := range blocks {
		if n <= 0 || n > len(ids)-total {
			return ErrInvalidSave
		}
		total += n
	}
	plain := len(ids) - total

	// Blocks first: the state slot of an ordinary id depends on the blocks
	// before it.
	next := plain
	for _, n := range blocks {
		if err := s.restoreBlock(ids[next : next+n]); err != nil {
			return err
		}
		next += n
	}
	for i := range plain {
		id, err := s.RestoreID(ids[i])
		if err != nil {
			return err
		}
		ids[i] = id
	}
	s.FinishRestore()
	return nil
}

// RestoredIds holds the id state of a storage restored from a save by
// PrepareRestore, until CommitRestore puts it into the storage.
type RestoredIds struct {
	tmp BaseStorage
}

// PrepareRestore is RestoreIDs into a fresh storage of the same type and
// world: s is not changed, and on ErrInvalidSave nothing is left to undo.
// ids are rebound in place as by RestoreIDs. Load reads every storage of
// every world this way and commits only when all of them are read (DF6).
func (s *BaseStorage) PrepareRestore(ids []Id, blocks []int) (*RestoredIds, error) {
	r := &RestoredIds{tmp: MakeBaseStorageWorld(s.typeId, s.world)}
	if err := r.tmp.RestoreIDs(ids, blocks); err != nil {
		return nil, err
	}
	return r, nil
}

// CommitRestore replaces the ids of s, live and free, with r. The free
// delay and the type and world of s are kept.
func (s *BaseStorage) CommitRestore(r *RestoredIds) {
	t := &r.tmp
	s.id_last = t.id_last
	s.id_pool = t.id_pool
	s.delayed = t.delayed
	s.States = t.States
	s.blocks = t.blocks
	s.freedBlockLen = t.freedBlockLen
}

// restoreBlock restores one saved block from the ids of its members.
func (s *BaseStorage) restoreBlock(ids []Id) error {
	first := ids[0]
	if first.IsNull() || !first.IsAllocated() || first.IsRemote() {
		return ErrInvalidSave
	}
	start := int(first.GetId())
	if start <= s.id_last {
		// Blocks come in ascending order, after every id restored so far.
		return ErrInvalidSave
	}
	b := block{
		start:  start,
		length: len(ids),
		shift: xiter.Reduce(slices.Values(s.blocks),
			0, func(prev int, b block) int { return prev + b.length }),
		gen: first.GetGeneration(),
	}
	for i, id := range ids {
		id = id.SetType(s.typeId).SetWorld(s.world).Restore()
		if !id.IsAllocated() || id.IsRemote() || int(id.GetId()) != start+i || id != s.blockId(&b, start+i) {
			return ErrInvalidSave
		}
		ids[i] = id
	}
	s.blocks = append(s.blocks, b)
	s.id_last = b.end()
	return nil
}

// FinishRestore rebuilds the free pool after a series of RestoreID calls:
// every slot that was not restored becomes free, so it is reused by ForgeId
// and not counted by EntitiesCount.
func (s *BaseStorage) FinishRestore() {
	s.id_pool = s.id_pool[:0]
	s.delayed = nil
	for i := len(s.States) - 1; i >= 0; i-- {
		st := s.States[i]
		if st.IsAllocated() {
			continue
		}
		// PopId takes from the end: push high indexes first so that the
		// lowest free index is reused first.
		s.id_pool = append(s.id_pool, MakeIdGenWorld(i+1, s.typeId, s.world, st.GetGeneration(), 0))
	}
}

// FreeAll frees every live entity, as Free of each ordinary id and of the
// first id of each block would. Id numbers and generations are kept, so an
// id issued before the reset stays stale: the next Make of its number gets
// the next generation, after the free delay. (Starting over from number 1
// and generation 1 made every old id current again for the first entities
// made after the reset.)
func (s *BaseStorage) FreeAll() {
	var now time.Time
	if s.freeDelay > 0 {
		now = time.Now()
	}
	// PopId takes from the end: push high indexes first so that the lowest
	// free index is reused first.
	for i := len(s.States) - 1; i >= 0; i-- {
		id := s.States[i]
		if !id.IsAllocated() {
			continue
		}
		id = id.Free()
		s.States[i] = id
		if s.freeDelay > 0 {
			s.delayed = append(s.delayed, delayedId{id: id, at: now})
		} else {
			s.id_pool = append(s.id_pool, id)
		}
	}
	for i := range s.blocks {
		b := &s.blocks[i]
		if b.free {
			continue
		}
		b.free = true
		b.stale |= 1 << b.gen
		b.freedAt = now
		s.freedBlockLen += b.length
	}
	for i := 0; i+1 < len(s.blocks); {
		if s.adjacentFree(i, i+1) {
			s.absorb(i, i+1)
			continue
		}
		i++
	}
	s.age++
}

// EcsBase returns s. Generated storages embed *BaseStorage, so the runtime
// reaches the id state of any storage through this promoted method.
func (s *BaseStorage) EcsBase() *BaseStorage { return s }

// freedCopy returns a copy of the id state of s with every entity freed
// (FreeAll) and every free number ready for reuse at once, lowest first;
// the copy shares nothing with s.
//
// No free delay here: a new instance reuses the numbers with the next
// generation, which already makes every ref into the old instance stale, and
// stays as dense as the old one. (Honouring the delay would give the new
// instance fresh numbers after the old id_last for its first entities.)
func (s *BaseStorage) freedCopy() *BaseStorage {
	c := &BaseStorage{
		id_last:       s.id_last,
		id_pool:       slices.Clone(s.id_pool),
		typeId:        s.typeId,
		world:         s.world,
		States:        slices.Clone(s.States),
		blocks:        slices.Clone(s.blocks),
		freedBlockLen: s.freedBlockLen,
	}
	c.FreeAll() // freeDelay 0: straight to the pool
	for _, d := range s.delayed {
		c.id_pool = append(c.id_pool, d.id)
	}
	// PopId takes from the end: highest numbers first.
	slices.SortFunc(c.id_pool, func(a, b Id) int { return cmp.Compare(b.GetId(), a.GetId()) })
	for i := range c.blocks {
		c.blocks[i].freedAt = time.Time{}
	}
	return c
}

// inheritIds gives the empty storage s the (freed) id state of the
// destroyed instance old of the same world and type, so that refs into the
// old instance stay stale in s (D48). A storage that already has ids keeps
// its own.
func (s *BaseStorage) inheritIds(old *BaseStorage) {
	if s.id_last != 0 || len(s.blocks) != 0 || old == nil {
		return
	}
	s.id_last = old.id_last
	s.id_pool = slices.Clone(old.id_pool)
	s.delayed = slices.Clone(old.delayed)
	s.States = slices.Clone(old.States)
	s.blocks = slices.Clone(old.blocks)
	s.freedBlockLen = old.freedBlockLen
	s.age++
}

// IsCurrent reports whether id, including its generation, is still the id
// stored in its slot. A freed or reused slot makes a stale id non-current.
//
// Ids from a block have no state slot; they are current while the block is
// not freed and their generation matches the block's.
// Storages without blocks (the usual case) take a straight slot check; the
// block and generation mapping is kept out of the hot path because every
// typed-ref Get calls this.
func (s *BaseStorage) IsCurrent(id Id) bool {
	if id.IsNull() || !id.IsAllocated() {
		return false
	}
	if len(s.blocks) == 0 {
		i := int(id.GetId()) - 1
		return uint(i) < uint(len(s.States)) && s.States[i] == id
	}
	return s.isCurrentBlock(id)
}

func (s *BaseStorage) isCurrentBlock(id Id) bool {
	if b := s.blockAt(int(id.GetId())); b != nil {
		return !b.free && id == s.blockId(b, int(id.GetId()))
	}
	i := s.slot(id)
	if i < 0 || i >= len(s.States) {
		return false
	}
	return s.States[i] == id
}

// FreeEntity releases id and returns how many consecutive entities, starting
// at id.GetIndex(), were freed: 1 for an ordinary entity, the block length
// when id is the first entity of a block (the whole block is freed), and 0
// when nothing was freed: a stale id, or a block member other than the
// first. Generated storages call it and clear the freed component slots.
func (s *BaseStorage) FreeEntity(id Id) int {
	if !id.IsAllocated() {
		return 0
	}
	if len(s.blocks) != 0 && s.IsBlock(int(id.GetId())) {
		return s.freeBlock(id)
	}
	if s.Free(id).IsAllocated() {
		return 0
	}
	return 1
}

// Free releases id and returns it with the allocate bit cleared. A stale id
// (older generation, already freed, or out of range) is left alone and
// returned unchanged: it must not free the entity that now owns the slot.
//
// The first id of a block frees the whole block; other block members are
// left alone and returned unchanged.
func (s *BaseStorage) Free(id Id) Id {
	if !id.IsAllocated() {
		return id
	}

	if len(s.blocks) != 0 && s.IsBlock(int(id.GetId())) {
		if s.freeBlock(id) == 0 {
			return id
		}
		return id.Free()
	}

	index := s.slot(id)
	if index < 0 || index >= len(s.States) {
		return id
	}

	if s.States[index] != id || !s.States[index].IsAllocated() {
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
	return int64(s.id_last) - int64(len(s.id_pool)) - int64(len(s.delayed)) - int64(s.freedBlockLen)
}

// ComponentStorage is a paged store for one component type. It keeps generated
// code independent of the concrete deque import: generators only need ecs.
type ComponentStorage[T any] struct {
	d *deque.Of[T]
}

// Component pages (D41). A page holds a power-of-two number of components,
// so ComponentStorage.Item splits an index with a shift and a mask. It is
// sized to about componentPageBytes, and holds at least componentPageMin
// components: a page per entity would make Make allocate once per entity
// and scatter the components over the heap. Entities that exist in a few
// copies (ecs:"rare") get small pages instead, see SetRare.
const (
	componentPageBytes = 4 << 10
	componentPageMin   = 8
	componentPageMax   = 1024
)

// componentPageItems returns the number of T in a component page before
// rounding down to a power of two.
func componentPageItems[T any]() int {
	size := int(unsafe.Sizeof(*new(T)))
	if size == 0 {
		return componentPageMax
	}
	return min(componentPageMax, max(componentPageMin, componentPageBytes/size))
}

func newComponentDeque[T any]() *deque.Of[T] {
	d := deque.MakeItems[T](componentPageItems[T]())
	return &d
}

// SetRare sizes the pages for an entity expected in about n copies: the
// smallest power of two of at least n components, but not more than a
// regular page. It must be called before the first Reserve; later it does
// nothing.
func (s *ComponentStorage[T]) SetRare(n int) {
	if s.d != nil && s.d.Len() != 0 {
		return
	}
	items := min(componentPageItems[T](), 1<<bits.Len(uint(max(1, n)-1)))
	d := deque.MakeItems[T](items)
	s.d = &d
}

// PerPage returns the number of components in a page.
func (s *ComponentStorage[T]) PerPage() int {
	return s.ensure().PerPage()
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

// packEntry is one row of a pack table: the current id of a live entity and
// its id number after packing.
type packEntry struct {
	cur Id
	n   uint64
}

// packTable maps every id number of the storage to the number it gets in a
// save: live entities are renumbered 1..n in EntityIds order, the order in
// which a storage writes them, so a save has no free slots. Rows of free
// slots are zero. Save uses it to rewrite the storage's own ids and every
// reference to its entities (SaveFilter).
func (s *BaseStorage) packTable() []packEntry {
	tab := make([]packEntry, s.id_last+1)
	var n uint64
	for id := range s.EntityIds() {
		n++
		if k := id.GetId(); k < uint64(len(tab)) {
			tab[k] = packEntry{cur: id, n: n}
		}
	}
	return tab
}
