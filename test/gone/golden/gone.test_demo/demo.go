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
type DemoLevel uint8
type DemoFlags struct {
	Value uint64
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

type SharedPos struct {
	X int
}
type Alpha struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Pos    *SharedPos
	_store *AlphaStorage
}
type Beta struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Pos    *SharedPos
	_store *BetaStorage
}
type SharedQuery struct {
	ecs.MetaTag `ecs:"query"`
	ecs.Query
	Pos *SharedPos
}
type MultiWorld struct {
	Alpha AlphaStorage
	Beta  BetaStorage
}
type DemoLink struct {
	To DemoEntityRef
}
type Linker struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Link   *DemoLink
	_store *LinkerStorage
}
type LinkWorld struct {
	Linker LinkerStorage
}

const (
	DemoFlagsVisibleBits  = 1
	DemoFlagsVisibleShift = 63
	DemoFlagsVisibleMask  = 0x8000000000000000
)

const (
	DemoFlagsLevelBits  = 4
	DemoFlagsLevelShift = 56
	DemoFlagsLevelMask  = 0xf00000000000000
)

const (
	DemoFlagsCountBits  = 56
	DemoFlagsCountShift = 0
	DemoFlagsCountMask  = 0xffffffffffffff
)

func (x DemoFlags) GetVisible() bool {
	return x.Value&DemoFlagsVisibleMask != 0
}

func (x DemoFlags) SetVisible(v bool) DemoFlags {
	if v {
		x.Value |= DemoFlagsVisibleMask
	} else {
		x.Value &^= DemoFlagsVisibleMask
	}
	return x
}

func (x DemoFlags) GetLevel() DemoLevel {
	return DemoLevel((x.Value & DemoFlagsLevelMask) >> DemoFlagsLevelShift)
}

func (x DemoFlags) SetLevel(v DemoLevel) DemoFlags {
	x.Value = x.Value&^DemoFlagsLevelMask | (uint64(v)<<DemoFlagsLevelShift)&DemoFlagsLevelMask
	return x
}

func (x DemoFlags) GetCount() uint64 {
	return uint64((x.Value & DemoFlagsCountMask) >> DemoFlagsCountShift)
}

func (x DemoFlags) SetCount(v uint64) DemoFlags {
	x.Value = x.Value&^DemoFlagsCountMask | (uint64(v)<<DemoFlagsCountShift)&DemoFlagsCountMask
	return x
}

var _DemoComponentDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoComponent",
	Kind:    ecs.KindComponent,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "Gold",
		Type:  "int",
		Flags: 3,
	}},
}
var _DemoLinkDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoLink",
	Kind:    ecs.KindComponent,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "To",
		Type:  "DemoEntityRef",
		Flags: 0,
	}},
}
var _SharedPosDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.SharedPos",
	Kind:    ecs.KindComponent,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "X",
		Type:  "int",
		Flags: 0,
	}},
}
var _AlphaType = ecs.TypeId{
	Name:    "gone.test/demo.Alpha",
	Version: 3,
}
var _AlphaDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Alpha",
	Kind:    ecs.KindArchetype,
	Version: 3,
	Fields: []ecs.FieldDesc{{
		Name:  "Pos",
		Type:  "*SharedPos",
		Flags: 0,
	}},
}

func (s *AlphaStorage) EcsDesc() *ecs.TypeDesc {
	return _AlphaDesc
}

func (e Alpha) EcsFields() []any {
	return []any{e.Pos}
}

type AlphaStorage struct {
	*ecs.BaseStorage
	world         ecs.WorldT
	compSharedPos ecs.ComponentStorage[SharedPos]
}

func NewAlphaStorage() *AlphaStorage {
	return &AlphaStorage{}
}

func (s *AlphaStorage) initBase() {
	if _AlphaType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_AlphaType.Id, s.world)
		s.BaseStorage = &b
	}
	ecs.RegisterStorage(s.world, s)
}

func (s *AlphaStorage) TypeName() string {
	return _AlphaType.Name
}

func (s *AlphaStorage) SetWorld(world ecs.WorldT) {
	s.world = world
	if s.BaseStorage != nil {
		s.BaseStorage.SetWorld(world)
	}
}

func (s *AlphaStorage) Version() int {
	return _AlphaDesc.Version
}

func (s *AlphaStorage) ClearAll() {
	s.Reset()
}

func (s *AlphaStorage) Make() Alpha {
	s.initBase()
	e := Alpha{}
	e.Id = s.ForgeId()
	e._store = s
	index := e.Id.GetIndex()
	s.compSharedPos.Reserve(index + 1)
	*s.compSharedPos.Item(index) = *new(SharedPos)
	e.Pos = s.compSharedPos.Item(index)
	return e
}

func (s *AlphaStorage) entityAt(id ecs.Id) Alpha {
	e := Alpha{}
	e.Id = id
	e._store = s
	index := id.GetIndex()
	e.Pos = s.compSharedPos.Item(index)
	return e
}

func (s *AlphaStorage) Enum() func(yield func(Alpha) bool) {
	return func(yield func(Alpha) bool) {
		for id := range s.EntityIds() {
			if !yield(s.entityAt(id)) {
				return
			}
		}
	}
}

func (s *AlphaStorage) Len() int {
	if s.BaseStorage == nil {
		return 0
	}
	return int(s.EntitiesCount())
}

func (s *AlphaStorage) Each(fn func(Alpha)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type AlphaRef struct {
	Id    ecs.Id
	store *AlphaStorage
}

func (e Alpha) Ref() AlphaRef {
	return AlphaRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r AlphaRef) ecsStore() *AlphaStorage {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*AlphaStorage)
	return s
}

func (r AlphaRef) Get() (Alpha, bool) {
	s := r.ecsStore()
	if s == nil {
		return Alpha{}, false
	}
	return s.load(r.Id)
}

func (r AlphaRef) Release() bool {
	s := r.ecsStore()
	if s == nil {
		return false
	}
	return s.release(r.Id)
}

func (s *AlphaStorage) load(id ecs.Id) (Alpha, bool) {
	if s.BaseStorage == nil || !s.BaseStorage.IsCurrent(id) {
		return Alpha{}, false
	}
	return s.entityAt(id), true
}

func (s *AlphaStorage) release(id ecs.Id) bool {
	if s.BaseStorage == nil || !s.BaseStorage.IsCurrent(id) {
		return false
	}
	index := id.GetIndex()
	s.BaseStorage.Free(id)
	*s.compSharedPos.Item(index) = *new(SharedPos)
	return true
}

func (s *AlphaStorage) Free(e Alpha) bool {
	return s.release(e.Id)
}

func (s *AlphaStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *AlphaStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	s.initBase()
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	if err := w.Encode(ids); err != nil {
		return err
	}
	vals0 := make([]SharedPos, len(ids))
	for j, id := range ids {
		vals0[j] = *s.compSharedPos.Item(id.GetIndex())
	}
	filter.Apply(&vals0)
	if err := w.Encode(vals0); err != nil {
		return err
	}
	return nil
}

func (s *AlphaStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *AlphaStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	s.Reset()
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return err
	}
	var vals0 []SharedPos
	if err := w.Decode(&vals0); err != nil {
		return err
	}
	if len(vals0) != len(ids) {
		return ecs.ErrInvalidSave
	}
	remap.Apply(&vals0)
	for i, id := range ids {
		id, err := s.BaseStorage.RestoreID(id)
		if err != nil {
			return err
		}
		index := id.GetIndex()
		s.compSharedPos.Reserve(index + 1)
		*s.compSharedPos.Item(index) = vals0[i]
	}
	s.BaseStorage.FinishRestore()
	return nil
}

func (s *AlphaStorage) Reset() {
	s.initBase()
	s.FreeAll()
	s.compSharedPos.Clear()
}

var _BetaType = ecs.TypeId{
	Name:    "gone.test/demo.Beta",
	Version: 3,
}
var _BetaDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Beta",
	Kind:    ecs.KindArchetype,
	Version: 3,
	Fields: []ecs.FieldDesc{{
		Name:  "Pos",
		Type:  "*SharedPos",
		Flags: 0,
	}},
}

func (s *BetaStorage) EcsDesc() *ecs.TypeDesc {
	return _BetaDesc
}

func (e Beta) EcsFields() []any {
	return []any{e.Pos}
}

type BetaStorage struct {
	*ecs.BaseStorage
	world         ecs.WorldT
	compSharedPos ecs.ComponentStorage[SharedPos]
}

func NewBetaStorage() *BetaStorage {
	return &BetaStorage{}
}

func (s *BetaStorage) initBase() {
	if _BetaType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_BetaType.Id, s.world)
		s.BaseStorage = &b
	}
	ecs.RegisterStorage(s.world, s)
}

func (s *BetaStorage) TypeName() string {
	return _BetaType.Name
}

func (s *BetaStorage) SetWorld(world ecs.WorldT) {
	s.world = world
	if s.BaseStorage != nil {
		s.BaseStorage.SetWorld(world)
	}
}

func (s *BetaStorage) Version() int {
	return _BetaDesc.Version
}

func (s *BetaStorage) ClearAll() {
	s.Reset()
}

func (s *BetaStorage) Make() Beta {
	s.initBase()
	e := Beta{}
	e.Id = s.ForgeId()
	e._store = s
	index := e.Id.GetIndex()
	s.compSharedPos.Reserve(index + 1)
	*s.compSharedPos.Item(index) = *new(SharedPos)
	e.Pos = s.compSharedPos.Item(index)
	return e
}

func (s *BetaStorage) entityAt(id ecs.Id) Beta {
	e := Beta{}
	e.Id = id
	e._store = s
	index := id.GetIndex()
	e.Pos = s.compSharedPos.Item(index)
	return e
}

func (s *BetaStorage) Enum() func(yield func(Beta) bool) {
	return func(yield func(Beta) bool) {
		for id := range s.EntityIds() {
			if !yield(s.entityAt(id)) {
				return
			}
		}
	}
}

func (s *BetaStorage) Len() int {
	if s.BaseStorage == nil {
		return 0
	}
	return int(s.EntitiesCount())
}

func (s *BetaStorage) Each(fn func(Beta)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type BetaRef struct {
	Id    ecs.Id
	store *BetaStorage
}

func (e Beta) Ref() BetaRef {
	return BetaRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r BetaRef) ecsStore() *BetaStorage {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*BetaStorage)
	return s
}

func (r BetaRef) Get() (Beta, bool) {
	s := r.ecsStore()
	if s == nil {
		return Beta{}, false
	}
	return s.load(r.Id)
}

func (r BetaRef) Release() bool {
	s := r.ecsStore()
	if s == nil {
		return false
	}
	return s.release(r.Id)
}

func (s *BetaStorage) load(id ecs.Id) (Beta, bool) {
	if s.BaseStorage == nil || !s.BaseStorage.IsCurrent(id) {
		return Beta{}, false
	}
	return s.entityAt(id), true
}

func (s *BetaStorage) release(id ecs.Id) bool {
	if s.BaseStorage == nil || !s.BaseStorage.IsCurrent(id) {
		return false
	}
	index := id.GetIndex()
	s.BaseStorage.Free(id)
	*s.compSharedPos.Item(index) = *new(SharedPos)
	return true
}

func (s *BetaStorage) Free(e Beta) bool {
	return s.release(e.Id)
}

func (s *BetaStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *BetaStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	s.initBase()
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	if err := w.Encode(ids); err != nil {
		return err
	}
	vals0 := make([]SharedPos, len(ids))
	for j, id := range ids {
		vals0[j] = *s.compSharedPos.Item(id.GetIndex())
	}
	filter.Apply(&vals0)
	if err := w.Encode(vals0); err != nil {
		return err
	}
	return nil
}

func (s *BetaStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *BetaStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	s.Reset()
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return err
	}
	var vals0 []SharedPos
	if err := w.Decode(&vals0); err != nil {
		return err
	}
	if len(vals0) != len(ids) {
		return ecs.ErrInvalidSave
	}
	remap.Apply(&vals0)
	for i, id := range ids {
		id, err := s.BaseStorage.RestoreID(id)
		if err != nil {
			return err
		}
		index := id.GetIndex()
		s.compSharedPos.Reserve(index + 1)
		*s.compSharedPos.Item(index) = vals0[i]
	}
	s.BaseStorage.FinishRestore()
	return nil
}

func (s *BetaStorage) Reset() {
	s.initBase()
	s.FreeAll()
	s.compSharedPos.Clear()
}

var _DemoEntityType = ecs.TypeId{
	Name:    "gone.test/demo.DemoEntity",
	Version: 2,
}
var _DemoEntityDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoEntity",
	Kind:    ecs.KindArchetype,
	Version: 2,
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
	*s.compDemoComponent.Item(index) = *new(DemoComponent)
	s.compTime.Reserve(index + 1)
	*s.compTime.Item(index) = *new(time.Time)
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

func (r DemoEntityRef) ecsStore() *DemoEntityStorage {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*DemoEntityStorage)
	return s
}

func (r DemoEntityRef) Get() (DemoEntity, bool) {
	s := r.ecsStore()
	if s == nil {
		return DemoEntity{}, false
	}
	return s.load(r.Id)
}

func (r DemoEntityRef) Release() bool {
	s := r.ecsStore()
	if s == nil {
		return false
	}
	return s.release(r.Id)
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
	*s.compDemoComponent.Item(index) = *new(DemoComponent)
	*s.compTime.Item(index) = *new(time.Time)
	return true
}

func (s *DemoEntityStorage) Free(e DemoEntity) bool {
	return s.release(e.Id)
}

func (s *DemoEntityStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *DemoEntityStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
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
	filter.Apply(&vals0)
	if err := w.Encode(vals0); err != nil {
		return err
	}
	vals1 := make([]time.Time, len(ids))
	for j, id := range ids {
		vals1[j] = *s.compTime.Item(id.GetIndex())
	}
	filter.Apply(&vals1)
	if err := w.Encode(vals1); err != nil {
		return err
	}
	return nil
}

func (s *DemoEntityStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *DemoEntityStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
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
	remap.Apply(&vals0)
	var vals1 []time.Time
	if err := w.Decode(&vals1); err != nil {
		return err
	}
	if len(vals1) != len(ids) {
		return ecs.ErrInvalidSave
	}
	remap.Apply(&vals1)
	for i, id := range ids {
		id, err := s.BaseStorage.RestoreID(id)
		if err != nil {
			return err
		}
		index := id.GetIndex()
		s.compDemoComponent.Reserve(index + 1)
		*s.compDemoComponent.Item(index) = vals0[i]
		s.compTime.Reserve(index + 1)
		*s.compTime.Item(index) = vals1[i]
	}
	s.BaseStorage.FinishRestore()
	return nil
}

func (s *DemoEntityStorage) Reset() {
	s.initBase()
	s.FreeAll()
	s.compDemoComponent.Clear()
	s.compTime.Clear()
}

var _LinkerType = ecs.TypeId{
	Name:    "gone.test/demo.Linker",
	Version: 1,
}
var _LinkerDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Linker",
	Kind:    ecs.KindArchetype,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "Link",
		Type:  "*DemoLink",
		Flags: 0,
	}},
}

func (s *LinkerStorage) EcsDesc() *ecs.TypeDesc {
	return _LinkerDesc
}

func (e Linker) EcsFields() []any {
	return []any{e.Link}
}

type LinkerStorage struct {
	*ecs.BaseStorage
	world        ecs.WorldT
	compDemoLink ecs.ComponentStorage[DemoLink]
}

func NewLinkerStorage() *LinkerStorage {
	return &LinkerStorage{}
}

func (s *LinkerStorage) initBase() {
	if _LinkerType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_LinkerType.Id, s.world)
		s.BaseStorage = &b
	}
	ecs.RegisterStorage(s.world, s)
}

func (s *LinkerStorage) TypeName() string {
	return _LinkerType.Name
}

func (s *LinkerStorage) SetWorld(world ecs.WorldT) {
	s.world = world
	if s.BaseStorage != nil {
		s.BaseStorage.SetWorld(world)
	}
}

func (s *LinkerStorage) Version() int {
	return _LinkerDesc.Version
}

func (s *LinkerStorage) ClearAll() {
	s.Reset()
}

func (s *LinkerStorage) Make() Linker {
	s.initBase()
	e := Linker{}
	e.Id = s.ForgeId()
	e._store = s
	index := e.Id.GetIndex()
	s.compDemoLink.Reserve(index + 1)
	*s.compDemoLink.Item(index) = *new(DemoLink)
	e.Link = s.compDemoLink.Item(index)
	return e
}

func (s *LinkerStorage) entityAt(id ecs.Id) Linker {
	e := Linker{}
	e.Id = id
	e._store = s
	index := id.GetIndex()
	e.Link = s.compDemoLink.Item(index)
	return e
}

func (s *LinkerStorage) Enum() func(yield func(Linker) bool) {
	return func(yield func(Linker) bool) {
		for id := range s.EntityIds() {
			if !yield(s.entityAt(id)) {
				return
			}
		}
	}
}

func (s *LinkerStorage) Len() int {
	if s.BaseStorage == nil {
		return 0
	}
	return int(s.EntitiesCount())
}

func (s *LinkerStorage) Each(fn func(Linker)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type LinkerRef struct {
	Id    ecs.Id
	store *LinkerStorage
}

func (e Linker) Ref() LinkerRef {
	return LinkerRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r LinkerRef) ecsStore() *LinkerStorage {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*LinkerStorage)
	return s
}

func (r LinkerRef) Get() (Linker, bool) {
	s := r.ecsStore()
	if s == nil {
		return Linker{}, false
	}
	return s.load(r.Id)
}

func (r LinkerRef) Release() bool {
	s := r.ecsStore()
	if s == nil {
		return false
	}
	return s.release(r.Id)
}

func (s *LinkerStorage) load(id ecs.Id) (Linker, bool) {
	if s.BaseStorage == nil || !s.BaseStorage.IsCurrent(id) {
		return Linker{}, false
	}
	return s.entityAt(id), true
}

func (s *LinkerStorage) release(id ecs.Id) bool {
	if s.BaseStorage == nil || !s.BaseStorage.IsCurrent(id) {
		return false
	}
	index := id.GetIndex()
	s.BaseStorage.Free(id)
	*s.compDemoLink.Item(index) = *new(DemoLink)
	return true
}

func (s *LinkerStorage) Free(e Linker) bool {
	return s.release(e.Id)
}

func (s *LinkerStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *LinkerStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	s.initBase()
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	if err := w.Encode(ids); err != nil {
		return err
	}
	vals0 := make([]DemoLink, len(ids))
	for j, id := range ids {
		vals0[j] = *s.compDemoLink.Item(id.GetIndex())
	}
	filter.Apply(&vals0)
	if err := w.Encode(vals0); err != nil {
		return err
	}
	return nil
}

func (s *LinkerStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *LinkerStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	s.Reset()
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return err
	}
	var vals0 []DemoLink
	if err := w.Decode(&vals0); err != nil {
		return err
	}
	if len(vals0) != len(ids) {
		return ecs.ErrInvalidSave
	}
	remap.Apply(&vals0)
	for i, id := range ids {
		id, err := s.BaseStorage.RestoreID(id)
		if err != nil {
			return err
		}
		index := id.GetIndex()
		s.compDemoLink.Reserve(index + 1)
		*s.compDemoLink.Item(index) = vals0[i]
	}
	s.BaseStorage.FinishRestore()
	return nil
}

func (s *LinkerStorage) Reset() {
	s.initBase()
	s.FreeAll()
	s.compDemoLink.Clear()
}

var _DemoQueryDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoQuery",
	Kind:    ecs.KindQuery,
	Version: 2,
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

func (q DemoQuery) EcsDesc() *ecs.TypeDesc {
	return _DemoQueryDesc
}

func (q DemoQuery) EcsFields() []any {
	return []any{q.Data, q.When}
}

func EachDemoQuery(s0 *DemoEntityStorage) ecs.Seq[DemoQuery] {
	return func(yield func(DemoQuery) bool) {
		if s0 != nil {
			for e := range s0.Enum() {
				if !(e.Data == nil || e.When == nil) {
					if !yield(DemoQuery{
						Query: ecs.Query{
							Id: e.Id,
						},
						Data: e.Data,
						When: e.When,
					}) {
						return
					}
				}
			}
		}
	}
}

var _SharedQueryDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.SharedQuery",
	Kind:    ecs.KindQuery,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "Pos",
		Type:  "*SharedPos",
		Flags: 0,
	}},
}

func (q SharedQuery) EcsDesc() *ecs.TypeDesc {
	return _SharedQueryDesc
}

func (q SharedQuery) EcsFields() []any {
	return []any{q.Pos}
}

func EachSharedQuery(s0 *AlphaStorage, s1 *BetaStorage) ecs.Seq[SharedQuery] {
	return func(yield func(SharedQuery) bool) {
		if s0 != nil {
			for e := range s0.Enum() {
				if !(e.Pos == nil) {
					if !yield(SharedQuery{
						Query: ecs.Query{
							Id: e.Id,
						},
						Pos: e.Pos,
					}) {
						return
					}
				}
			}
		}
		if s1 != nil {
			for e := range s1.Enum() {
				if !(e.Pos == nil) {
					if !yield(SharedQuery{
						Query: ecs.Query{
							Id: e.Id,
						},
						Pos: e.Pos,
					}) {
						return
					}
				}
			}
		}
	}
}

var EcsPackage *ecs.Package

func RegisterWorld() {
	EcsPackage = ecs.RegisterPackage("gone.test/demo", []*ecs.TypeId{&_AlphaType, &_BetaType, &_DemoEntityType, &_LinkerType}, []*ecs.TypeDesc{_DemoComponentDesc, _DemoLinkDesc, _SharedPosDesc, _AlphaDesc, _BetaDesc, _DemoEntityDesc, _LinkerDesc, _DemoQueryDesc, _SharedQueryDesc})
	_DemoWorldId = ecs.RegisterWorld("gone.test/demo.DemoWorld")
	_LinkWorldId = ecs.RegisterWorld("gone.test/demo.LinkWorld")
	_MultiWorldId = ecs.RegisterWorld("gone.test/demo.MultiWorld")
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

func (w *DemoWorld) EcsWorldId() ecs.WorldT {
	return _DemoWorldId
}

func (w *DemoWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{{
		Name:    w.DemoEntity.TypeName(),
		Version: w.DemoEntity.Version(),
		Hash:    w.DemoEntity.EcsDesc().Fingerprint(),
	}}
}

func (w *DemoWorld) EcsSave(enc ecs.Encoder, filter *ecs.SaveFilter) error {
	if err := w.DemoEntity.SaveFiltered(enc, filter); err != nil {
		return err
	}
	return nil
}

func (w *DemoWorld) EcsLoad(dec ecs.Decoder, remap *ecs.IdRemap) error {
	if err := w.DemoEntity.LoadRemap(dec, remap); err != nil {
		return err
	}
	return nil
}

func (w *DemoWorld) Save(enc ecs.Encoder) error {
	return ecs.Save(enc, w)
}

func (w *DemoWorld) Load(dec ecs.Decoder) error {
	return ecs.Load(dec, w)
}

var _LinkWorldId ecs.WorldT

func NewLinkWorld() *LinkWorld {
	w := &LinkWorld{}
	w.Linker.SetWorld(_LinkWorldId)
	return w
}

func (w *LinkWorld) EcsWorldId() ecs.WorldT {
	return _LinkWorldId
}

func (w *LinkWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{{
		Name:    w.Linker.TypeName(),
		Version: w.Linker.Version(),
		Hash:    w.Linker.EcsDesc().Fingerprint(),
	}}
}

func (w *LinkWorld) EcsSave(enc ecs.Encoder, filter *ecs.SaveFilter) error {
	if err := w.Linker.SaveFiltered(enc, filter); err != nil {
		return err
	}
	return nil
}

func (w *LinkWorld) EcsLoad(dec ecs.Decoder, remap *ecs.IdRemap) error {
	if err := w.Linker.LoadRemap(dec, remap); err != nil {
		return err
	}
	return nil
}

func (w *LinkWorld) Save(enc ecs.Encoder) error {
	return ecs.Save(enc, w)
}

func (w *LinkWorld) Load(dec ecs.Decoder) error {
	return ecs.Load(dec, w)
}

var _MultiWorldId ecs.WorldT

func NewMultiWorld() *MultiWorld {
	w := &MultiWorld{}
	w.Alpha.SetWorld(_MultiWorldId)
	w.Beta.SetWorld(_MultiWorldId)
	return w
}

func (w *MultiWorld) EcsWorldId() ecs.WorldT {
	return _MultiWorldId
}

func (w *MultiWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{{
		Name:    w.Alpha.TypeName(),
		Version: w.Alpha.Version(),
		Hash:    w.Alpha.EcsDesc().Fingerprint(),
	}, {
		Name:    w.Beta.TypeName(),
		Version: w.Beta.Version(),
		Hash:    w.Beta.EcsDesc().Fingerprint(),
	}}
}

func (w *MultiWorld) EcsSave(enc ecs.Encoder, filter *ecs.SaveFilter) error {
	if err := w.Alpha.SaveFiltered(enc, filter); err != nil {
		return err
	}
	if err := w.Beta.SaveFiltered(enc, filter); err != nil {
		return err
	}
	return nil
}

func (w *MultiWorld) EcsLoad(dec ecs.Decoder, remap *ecs.IdRemap) error {
	if err := w.Alpha.LoadRemap(dec, remap); err != nil {
		return err
	}
	if err := w.Beta.LoadRemap(dec, remap); err != nil {
		return err
	}
	return nil
}

func (w *MultiWorld) Save(enc ecs.Encoder) error {
	return ecs.Save(enc, w)
}

func (w *MultiWorld) Load(dec ecs.Decoder) error {
	return ecs.Load(dec, w)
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
