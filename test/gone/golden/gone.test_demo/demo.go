package demo

import (
	"ecs"
	"lazy"
	"time"
)

type DemoComponent struct {
	Gold int `ecs:"a, dto"`
}
type DemoEntity struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Data   *DemoComponent `ecs:"ref"`
	When   *time.Time     `ecs:"optional"`
	_store *DemoEntityStorage
}
type DemoQuery struct {
	ecs.MetaTag `ecs:"query"`
	ecs.Query
	Data *DemoComponent `ecs:"ref"`
	When *time.Time     `ecs:"optional"`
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

var _DemoComponentDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoComponent",
	Kind:    ecs.KindComponent,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "Gold",
		Type:  "int",
		Flags: 3,
	}},
}
var _DemoEntityType = ecs.TypeId{
	Name:    "gone.test/demo.DemoEntity",
	Version: 1,
}
var _DemoEntityDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoEntity",
	Kind:    ecs.KindArchetype,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "Data",
		Type:  "*DemoComponent",
		Flags: 1024,
	}, {
		Name:  "When",
		Type:  "*time.Time",
		Flags: 128,
	}},
}

func (s *DemoEntityStorage) EcsDesc() *ecs.TypeDesc {
	return _DemoEntityDesc
}

func (e DemoEntity) EcsFields() []any {
	return []any{e.Data, e.When}
}

type DemoEntityStorage struct {
	*ecs.BaseStorage
	world             ecs.WorldT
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
		b := ecs.MakeBaseStorageWorld(_DemoEntityType.Id, s.world)
		s.BaseStorage = &b
	}
	ecs.RegisterStorage(s.world, s)
}

func (s *DemoEntityStorage) TypeName() string {
	return _DemoEntityType.Name
}

func (s *DemoEntityStorage) SetWorld(world ecs.WorldT) {
	s.world = world
	if s.BaseStorage != nil {
		s.BaseStorage.SetWorld(world)
	}
}

func (s *DemoEntityStorage) Version() int {
	return _DemoEntityDesc.Version
}

func (s *DemoEntityStorage) ClearAll() {
	s.Reset()
}

func (s *DemoEntityStorage) Make() DemoEntity {
	s.initBase()
	e := DemoEntity{}
	e.Id = s.ForgeId()
	e._store = s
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
	e._store = s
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
	if s.BaseStorage == nil {
		return 0
	}
	return int(s.EntitiesCount())
}

func (s *DemoEntityStorage) Each(fn func(DemoEntity)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type DemoEntityRef struct {
	Id    ecs.Id
	store *DemoEntityStorage
}

func (e DemoEntity) Ref() DemoEntityRef {
	return DemoEntityRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r DemoEntityRef) Get() (DemoEntity, bool) {
	if r.store == nil {
		if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*DemoEntityStorage); ok {
			r.store = s
		}
	}
	if r.store == nil {
		return DemoEntity{}, false
	}
	return r.store.load(r.Id)
}

func (r DemoEntityRef) Release() bool {
	if r.store == nil {
		return false
	}
	return r.store.release(r.Id)
}

func (s *DemoEntityStorage) load(id ecs.Id) (DemoEntity, bool) {
	if s.BaseStorage == nil || !s.BaseStorage.IsCurrent(id) {
		return DemoEntity{}, false
	}
	return s.entityAt(id), true
}

func (s *DemoEntityStorage) release(id ecs.Id) bool {
	if s.BaseStorage == nil || !s.BaseStorage.IsCurrent(id) {
		return false
	}
	index := id.GetIndex()
	s.BaseStorage.Free(id)
	*s.compDemoComponent.Item(index) = DemoComponent{}
	*s.compTime.Item(index) = time.Time{}
	return true
}

func (s *DemoEntityStorage) Free(e DemoEntity) bool {
	return s.release(e.Id)
}

func (s *DemoEntityStorage) Save(w ecs.Encoder) error {
	s.initBase()
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	if err := w.Encode(ids); err != nil {
		return err
	}
	vals0 := make([]DemoComponent, len(ids))
	for j, id := range ids {
		vals0[j] = *s.compDemoComponent.Item(id.GetIndex())
	}
	if err := w.Encode(vals0); err != nil {
		return err
	}
	vals1 := make([]time.Time, len(ids))
	for j, id := range ids {
		vals1[j] = *s.compTime.Item(id.GetIndex())
	}
	if err := w.Encode(vals1); err != nil {
		return err
	}
	return nil
}

func (s *DemoEntityStorage) Load(w ecs.Decoder) error {
	s.Reset()
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return err
	}
	var vals0 []DemoComponent
	if err := w.Decode(&vals0); err != nil {
		return err
	}
	if len(vals0) != len(ids) {
		return ecs.ErrInvalidSave
	}
	var vals1 []time.Time
	if err := w.Decode(&vals1); err != nil {
		return err
	}
	if len(vals1) != len(ids) {
		return ecs.ErrInvalidSave
	}
	for i, id := range ids {
		index := id.GetIndex()
		s.BaseStorage.RestoreID(id)
		s.compDemoComponent.Reserve(index + 1)
		*s.compDemoComponent.Item(index) = vals0[i]
		s.compTime.Reserve(index + 1)
		*s.compTime.Item(index) = vals1[i]
	}
	return nil
}

func (s *DemoEntityStorage) Reset() {
	s.initBase()
	s.FreeAll()
	s.compDemoComponent.Clear()
	s.compTime.Clear()
}

var _DemoQueryDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoQuery",
	Kind:    ecs.KindQuery,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "Data",
		Type:  "*DemoComponent",
		Flags: 1024,
	}, {
		Name:  "When",
		Type:  "*time.Time",
		Flags: 128,
	}},
}

func (s *DemoQueryStorage) EcsDesc() *ecs.TypeDesc {
	return _DemoQueryDesc
}

func (q DemoQuery) EcsFields() []any {
	return []any{q.Data, q.When}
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

var EcsPackage *ecs.Package

func RegisterWorld() {
	EcsPackage = ecs.RegisterPackage("gone.test/demo", []*ecs.TypeId{&_DemoEntityType}, []*ecs.TypeDesc{_DemoComponentDesc, _DemoEntityDesc, _DemoQueryDesc})
	_DemoWorldId = ecs.RegisterWorld("gone.test/demo.DemoWorld")
}

func init() {
	RegisterWorld()
}

var _DemoWorldId ecs.WorldT

func NewDemoWorld() *DemoWorld {
	w := &DemoWorld{}
	w.DemoEntity.SetWorld(_DemoWorldId)
	return w
}

func (w *DemoWorld) Save(enc ecs.Encoder) error {
	header := ecs.SaveHeader{
		Format: 1,
		Schema: ecs.CurrentSchema().Header(),
		Storages: []ecs.SaveStorage{{
			Name:    w.DemoEntity.TypeName(),
			Version: w.DemoEntity.Version(),
			Hash:    w.DemoEntity.EcsDesc().Fingerprint(),
		}},
	}
	if err := enc.Encode(header); err != nil {
		return err
	}
	if err := w.DemoEntity.Save(enc); err != nil {
		return err
	}
	return nil
}

func (w *DemoWorld) Load(dec ecs.Decoder) error {
	var header ecs.SaveHeader
	if err := dec.Decode(&header); err != nil {
		return err
	}
	if err := ecs.CurrentSchema().Check(header.SavedSchema()); err != nil {
		return err
	}
	if len(header.Storages) != 1 {
		return ecs.ErrInvalidSave
	}
	if header.Storages[0].Name != w.DemoEntity.TypeName() {
		return ecs.ErrInvalidSave
	}
	if err := w.DemoEntity.Load(dec); err != nil {
		return err
	}
	return nil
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
