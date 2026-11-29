package demo

import (
	"ecs"
	"lazy"
	"time"
)

type DemoComponent struct {
	Gold int
}
type DemoEntity struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Data *DemoComponent
	When *time.Time
}
type DemoQuery struct {
	ecs.MetaTag `ecs:"query"`
	ecs.Query
	Data *DemoComponent
	When *time.Time
}
type DemoWorld struct {
	DemoEntity DemoEntityStorage
}
type DemoLazy struct {
	Seed int
	lazy_data_DemoLazy
}

func (d *DemoLazy) lazy_Name() string {
	return "demo"
}

func (d *DemoLazy) lazy_Count() int {
	return d.Seed
}

func (d *DemoLazy) lazy_Items() []string {
	return []string{"a", "b"}
}

func (d *DemoLazy) lazy_Pair() (string, int) {
	return "pair", d.Seed
}

func NewDemoLazy(seed int) *DemoLazy {
	d := &DemoLazy{
		Seed: seed,
	}
	d.lazy_data_init()
	return d
}

var _DemoEntityType = ecs.TypeId{
	Name:    "gone.test/demo.DemoEntity",
	Version: 1,
}

type DemoEntityStorage struct {
	*ecs.BaseStorage
	compDemoComponent ecs.ComponentStorage[DemoComponent]
	compTime          ecs.ComponentStorage[time.Time]
}

func NewDemoEntityStorage() *DemoEntityStorage {
	return &DemoEntityStorage{}
}

func (s *DemoEntityStorage) initBase() {
	if _DemoEntityType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorage(_DemoEntityType.Id)
		s.BaseStorage = &b
	}
}

func (s *DemoEntityStorage) TypeName() string {
	return _DemoEntityType.Name
}

func (s *DemoEntityStorage) Make() DemoEntity {
	s.initBase()
	e := DemoEntity{}
	e.Id = s.ForgeId()
	index := e.Id.GetIndex()
	s.compDemoComponent.Reserve(index + 1)
	*s.compDemoComponent.Item(index) = DemoComponent{}
	s.compTime.Reserve(index + 1)
	*s.compTime.Item(index) = time.Time{}
	e.Data = s.compDemoComponent.Item(index)
	e.When = s.compTime.Item(index)
	return e
}

func (s *DemoEntityStorage) entityAt(id ecs.Id) DemoEntity {
	e := DemoEntity{}
	e.Id = id
	index := id.GetIndex()
	e.Data = s.compDemoComponent.Item(index)
	e.When = s.compTime.Item(index)
	return e
}

func (s *DemoEntityStorage) Enum() func(yield func(DemoEntity) bool) {
	return func(yield func(DemoEntity) bool) {
		for id := range s.EntityIds() {
			if !yield(s.entityAt(id)) {
				return
			}
		}
	}
}

func (s *DemoEntityStorage) Len() int {
	return int(s.EntitiesCount())
}

func (s *DemoEntityStorage) Each(fn func(DemoEntity)) {
	for e := range s.Enum() {
		fn(e)
	}
}

func (s *DemoEntityStorage) IsCurrent(e DemoEntity) bool {
	return s.BaseStorage != nil && s.BaseStorage.IsCurrent(e.Id)
}

func (s *DemoEntityStorage) Ref(e DemoEntity) ecs.Ref[DemoEntity] {
	return ecs.Ref[DemoEntity]{
		Id: e.Id,
	}
}

func (s *DemoEntityStorage) Resolve(r ecs.Ref[DemoEntity]) (DemoEntity, bool) {
	if s.BaseStorage == nil || !s.BaseStorage.IsCurrent(r.Id) {
		return DemoEntity{}, false
	}
	return s.entityAt(r.Id), true
}

func (s *DemoEntityStorage) Load(r ecs.Ref[DemoEntity]) (DemoEntity, bool) {
	return s.Resolve(r)
}

func (s *DemoEntityStorage) Release(r ecs.Ref[DemoEntity]) bool {
	e, ok := s.Resolve(r)
	if !ok {
		return false
	}
	return s.Free(e)
}

func (s *DemoEntityStorage) Free(e DemoEntity) bool {
	if !s.IsCurrent(e) {
		return false
	}
	index := e.Id.GetIndex()
	s.BaseStorage.Free(e.Id)
	*s.compDemoComponent.Item(index) = DemoComponent{}
	*s.compTime.Item(index) = time.Time{}
	return true
}

func (s *DemoEntityStorage) Reset() {
	s.initBase()
	s.FreeAll()
	s.compDemoComponent.Clear()
	s.compTime.Clear()
}

func RegisterWorld() {
	ecs.RegisterPackage("gone.test/demo", []*ecs.TypeId{&_DemoEntityType})
}

func init() {
	RegisterWorld()
}

type DemoQueryStorage struct {
	items []DemoQuery
}

func NewDemoQueryStorage() *DemoQueryStorage {
	return &DemoQueryStorage{}
}

func (q *DemoQueryStorage) Reset() {
	q.items = q.items[:0]
}

func (q *DemoQueryStorage) Len() int {
	return len(q.items)
}

func (q *DemoQueryStorage) Each(fn func(DemoQuery)) {
	for _, row := range q.items {
		fn(row)
	}
}

func (q *DemoQueryStorage) CollectDemoEntity(s DemoEntityStorage) {
	q.items = q.items[:0]
	for e := range s.Enum() {
		if e.Data == nil || e.When == nil {
			continue
		}
		q.items = append(q.items, DemoQuery{
			Query: ecs.Query{
				Id: e.Id,
			},
			Data: e.Data,
			When: e.When,
		})
	}
}

type lazy_data_DemoLazy struct {
	_count lazy.Of[int]
	_items lazy.Of[[]string]
	_name  lazy.Of[string]
	_pair  lazy.Of2[string, int]
}

func (lo *DemoLazy) lazy_data_init() {
	lo._count = lazy.NewRefFn((*DemoLazy).lazy_Count)
	lo._items = lazy.NewRefFn((*DemoLazy).lazy_Items)
	lo._name = lazy.NewRefFn((*DemoLazy).lazy_Name)
	lo._pair = lazy.New2RefFn((*DemoLazy).lazy_Pair)
}

func (lo *DemoLazy) Count() int {
	return lo._count.Value(lo)
}

func (lo *DemoLazy) CountRef() *int {
	return lo._count.ValueRef(lo)
}

func (lo *DemoLazy) SetCount(value int) {
	lo._count.(lazy.OfM[int]).SetValue(value)
}

func (lo *DemoLazy) ResetCount() {
	lo._count.Reset()
}

func (lo *DemoLazy) Items() []string {
	return lo._items.Value(lo)
}

func (lo *DemoLazy) ItemsSeq() func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for _, v := range lo.Items() {
			if !yield(v) {
				return
			}
		}
	}
}

func (lo *DemoLazy) ResetItems() {
	lo._items.Reset()
}

func (lo *DemoLazy) Name() string {
	return lo._name.Value(lo)
}

func (lo *DemoLazy) ResetName() {
	lo._name.Reset()
}

func (lo *DemoLazy) Pair() (string, int) {
	return lo._pair.Value(lo)
}

func (lo *DemoLazy) SetPair(value1 string, value2 int) {
	lo._pair.(lazy.Of2M[string, int]).SetValue(value1, value2)
}

func (lo *DemoLazy) ResetPair() {
	lo._pair.Reset()
}
