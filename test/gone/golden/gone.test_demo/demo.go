package demo

import types "gone.test/demo/types"
import fmt "fmt"
import json "encoding/json"

import (
	"ecs"
	"gone.test/demo/other"
	"lazy"
	"time"
)

type DemoComponent struct {
	Gold int `ecs:"a, dto"`
	Note string
}
type DemoEntity struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Data   *DemoComponent `ecs:"ref, save"`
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
	X int `ecs:"dto"`
}
type Alpha struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Pos    *SharedPos `ecs:"save"`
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
	To   DemoEntityRef         `ecs:"a, dto"`
	Gen  ecs.Ref[DemoEntity]   `ecs:"a, dto"`
	Gens []ecs.Ref[DemoEntity] `ecs:"a"`
}
type Linker struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Link   *DemoLink `ecs:"save"`
	_store *LinkerStorage
}
type LinkWorld struct {
	Linker LinkerStorage
}
type Overlay struct {
	ecs.Archetype
	ecs.MetaTag `ecs:"archetype, rare: 2"`
	Data        *DemoComponent `ecs:"save"`
	_store      *OverlayStorage
}
type OverlayWorld struct {
	Overlay OverlayStorage
}
type ScreenLayout struct {
	W int `ecs:"dto"`
}
type ScreenView struct {
	Title string `ecs:"dto"`
}
type SubScreenView struct {
	ScreenView
	Foreground int `ecs:"dto"`
}
type DeepView struct {
	SubScreenView
	Depth int `ecs:"dto"`
}
type ScreenModel struct {
	Value int `ecs:"dto"`
}
type SubScreenModel struct {
	ScreenModel
	Extra int `ecs:"dto"`
}
type Screen struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Layout *ScreenLayout `ecs:"save"`
	View   *ScreenView   `ecs:"virtual, save"`
	Model  *ScreenModel  `ecs:"abstract, save"`
	_store ScreenStorageI
}
type PlainScreen struct {
	ecs.MetaTag `ecs:"archetype"`
	Screen
	Model  *ScreenModel
	_store *PlainScreenStorage
}
type SubScreen struct {
	ecs.MetaTag `ecs:"archetype"`
	Screen
	View   *SubScreenView `ecs:"virtual"`
	Model  *SubScreenModel
	_store SubScreenStorageI
}
type DeepScreen struct {
	ecs.MetaTag `ecs:"archetype"`
	SubScreen
	View   *DeepView
	_store *DeepScreenStorage
}
type ScreenQuery struct {
	ecs.MetaTag `ecs:"query"`
	ecs.Query
	View  *ScreenView
	Model *ScreenModel
}
type ScreenWorld struct {
	PlainScreen PlainScreenStorage
	SubScreen   SubScreenStorage
	DeepScreen  DeepScreenStorage
}
type FancyLabel struct {
	other.BigLabel
	Color int `ecs:"dto"`
}
type Clicks struct {
	N int `ecs:"dto"`
}
type TempLink struct {
	To ecs.Ref[DemoEntity] `ecs:"reference"`
}
type TempEntity struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Link   *TempLink
	_store *TempEntityStorage
}
type PairA struct {
	X int `ecs:"dto"`
}
type PairB struct {
	Y int `ecs:"dto"`
}
type PairEntity struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	A      *PairA `ecs:"save"`
	B      *PairB `ecs:"save"`
	_store *PairEntityStorage
}
type ImportedData struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Data   *other.AccessComponent
	_store *ImportedDataStorage
}
type Button struct {
	ecs.MetaTag `ecs:"archetype"`
	other.Widget
	Label  *FancyLabel
	Clicks *Clicks `ecs:"save"`
	_store *ButtonStorage
}
type Knob struct {
	ecs.MetaTag `ecs:"archetype"`
	other.Gadget
	Label  *FancyLabel
	_store *KnobStorage
}
type LabelQuery struct {
	ecs.MetaTag `ecs:"query"`
	ecs.Query
	Label *other.Label
}
type WidgetsWorld struct {
	Button ButtonStorage
	Knob   KnobStorage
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

var _ClicksDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Clicks",
	Kind:    ecs.KindComponent,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "N",
		Type:  "int",
		Flags: 2,
	}},
}
var Clicks_Type = &ecs.TypeId{
	Name:    "gone.test/demo.Clicks",
	Version: 2,
}
var _DeepViewDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DeepView",
	Kind:    ecs.KindComponent,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "",
		Type:  "SubScreenView",
		Flags: 0,
	}, {
		Name:  "Depth",
		Type:  "int",
		Flags: 2,
	}},
}
var DeepView_Type = &ecs.TypeId{
	Name:    "gone.test/demo.DeepView",
	Version: 2,
}
var _DemoComponentDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoComponent",
	Kind:    ecs.KindComponent,
	Version: 4,
	Fields: []ecs.FieldDesc{{
		Name:  "Gold",
		Type:  "int",
		Flags: 3,
	}, {
		Name:  "Note",
		Type:  "string",
		Flags: 0,
	}},
}
var DemoComponent_Type = &ecs.TypeId{
	Name:    "gone.test/demo.DemoComponent",
	Version: 4,
}
var _DemoLinkDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoLink",
	Kind:    ecs.KindComponent,
	Version: 3,
	Fields: []ecs.FieldDesc{{
		Name:  "To",
		Type:  "DemoEntityRef",
		Flags: 3,
	}, {
		Name:  "Gen",
		Type:  "ecs.Ref[DemoEntity]",
		Flags: 3,
	}, {
		Name:  "Gens",
		Type:  "[]ecs.Ref[DemoEntity]",
		Flags: 1,
	}},
}
var DemoLink_Type = &ecs.TypeId{
	Name:    "gone.test/demo.DemoLink",
	Version: 3,
}
var _FancyLabelDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.FancyLabel",
	Kind:    ecs.KindComponent,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "",
		Type:  "other.BigLabel",
		Flags: 0,
	}, {
		Name:  "Color",
		Type:  "int",
		Flags: 2,
	}},
}
var FancyLabel_Type = &ecs.TypeId{
	Name:    "gone.test/demo.FancyLabel",
	Version: 2,
}
var _PairADesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.PairA",
	Kind:    ecs.KindComponent,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "X",
		Type:  "int",
		Flags: 2,
	}},
}
var PairA_Type = &ecs.TypeId{
	Name:    "gone.test/demo.PairA",
	Version: 1,
}
var _PairBDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.PairB",
	Kind:    ecs.KindComponent,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "Y",
		Type:  "int",
		Flags: 2,
	}},
}
var PairB_Type = &ecs.TypeId{
	Name:    "gone.test/demo.PairB",
	Version: 1,
}
var _ScreenLayoutDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.ScreenLayout",
	Kind:    ecs.KindComponent,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "W",
		Type:  "int",
		Flags: 2,
	}},
}
var ScreenLayout_Type = &ecs.TypeId{
	Name:    "gone.test/demo.ScreenLayout",
	Version: 2,
}
var _ScreenModelDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.ScreenModel",
	Kind:    ecs.KindComponent,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "Value",
		Type:  "int",
		Flags: 2,
	}},
}
var ScreenModel_Type = &ecs.TypeId{
	Name:    "gone.test/demo.ScreenModel",
	Version: 2,
}
var _ScreenViewDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.ScreenView",
	Kind:    ecs.KindComponent,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "Title",
		Type:  "string",
		Flags: 2,
	}},
}
var ScreenView_Type = &ecs.TypeId{
	Name:    "gone.test/demo.ScreenView",
	Version: 2,
}
var _SharedPosDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.SharedPos",
	Kind:    ecs.KindComponent,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "X",
		Type:  "int",
		Flags: 2,
	}},
}
var SharedPos_Type = &ecs.TypeId{
	Name:    "gone.test/demo.SharedPos",
	Version: 2,
}
var _SubScreenModelDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.SubScreenModel",
	Kind:    ecs.KindComponent,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "",
		Type:  "ScreenModel",
		Flags: 0,
	}, {
		Name:  "Extra",
		Type:  "int",
		Flags: 2,
	}},
}
var SubScreenModel_Type = &ecs.TypeId{
	Name:    "gone.test/demo.SubScreenModel",
	Version: 2,
}
var _SubScreenViewDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.SubScreenView",
	Kind:    ecs.KindComponent,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "",
		Type:  "ScreenView",
		Flags: 0,
	}, {
		Name:  "Foreground",
		Type:  "int",
		Flags: 2,
	}},
}
var SubScreenView_Type = &ecs.TypeId{
	Name:    "gone.test/demo.SubScreenView",
	Version: 2,
}
var _TempLinkDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.TempLink",
	Kind:    ecs.KindComponent,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "To",
		Type:  "ecs.Ref[DemoEntity]",
		Flags: 64,
	}},
}
var TempLink_Type = &ecs.TypeId{
	Name:    "gone.test/demo.TempLink",
	Version: 1,
}

type ClicksDto struct {
	N int
}

func (c *Clicks) Dto() ClicksDto {
	return ClicksDto{
		N: c.N,
	}
}

func (c *Clicks) FromDto(d ClicksDto) {
	c.N = d.N
}

func (d ClicksDto) JSON() ([]byte, error) {
	return json.Marshal(d)
}

func (d ClicksDto) Debug() string {
	return fmt.Sprintf("%+v", d)
}

type DeepViewDto struct {
	SubScreenView SubScreenViewDto
	Depth         int
}

func (c *DeepView) Dto() DeepViewDto {
	return DeepViewDto{
		SubScreenView: c.SubScreenView.Dto(),
		Depth:         c.Depth,
	}
}

func (c *DeepView) FromDto(d DeepViewDto) {
	c.SubScreenView.FromDto(d.SubScreenView)
	c.Depth = d.Depth
}

func (d DeepViewDto) JSON() ([]byte, error) {
	return json.Marshal(d)
}

func (d DeepViewDto) Debug() string {
	return fmt.Sprintf("%+v", d)
}

type DemoComponentDto struct {
	Gold int
}

func (c *DemoComponent) Dto() DemoComponentDto {
	return DemoComponentDto{
		Gold: c.Gold,
	}
}

func (c *DemoComponent) FromDto(d DemoComponentDto) {
	c.Gold = d.Gold
}

func (d DemoComponentDto) JSON() ([]byte, error) {
	return json.Marshal(d)
}

func (d DemoComponentDto) Debug() string {
	return fmt.Sprintf("%+v", d)
}

type DemoLinkDto struct {
	To  DemoEntityRef
	Gen ecs.Ref[DemoEntity]
}

func (c *DemoLink) Dto() DemoLinkDto {
	return DemoLinkDto{
		To:  c.To,
		Gen: c.Gen,
	}
}

func (c *DemoLink) FromDto(d DemoLinkDto) {
	c.To = d.To
	c.Gen = d.Gen
}

func (d DemoLinkDto) JSON() ([]byte, error) {
	return json.Marshal(d)
}

func (d DemoLinkDto) Debug() string {
	return fmt.Sprintf("%+v", d)
}

type FancyLabelDto struct {
	BigLabel other.BigLabelDto
	Color    int
}

func (c *FancyLabel) Dto() FancyLabelDto {
	return FancyLabelDto{
		BigLabel: c.BigLabel.Dto(),
		Color:    c.Color,
	}
}

func (c *FancyLabel) FromDto(d FancyLabelDto) {
	c.BigLabel.FromDto(d.BigLabel)
	c.Color = d.Color
}

func (d FancyLabelDto) JSON() ([]byte, error) {
	return json.Marshal(d)
}

func (d FancyLabelDto) Debug() string {
	return fmt.Sprintf("%+v", d)
}

type PairADto struct {
	X int
}

func (c *PairA) Dto() PairADto {
	return PairADto{
		X: c.X,
	}
}

func (c *PairA) FromDto(d PairADto) {
	c.X = d.X
}

func (d PairADto) JSON() ([]byte, error) {
	return json.Marshal(d)
}

func (d PairADto) Debug() string {
	return fmt.Sprintf("%+v", d)
}

type PairBDto struct {
	Y int
}

func (c *PairB) Dto() PairBDto {
	return PairBDto{
		Y: c.Y,
	}
}

func (c *PairB) FromDto(d PairBDto) {
	c.Y = d.Y
}

func (d PairBDto) JSON() ([]byte, error) {
	return json.Marshal(d)
}

func (d PairBDto) Debug() string {
	return fmt.Sprintf("%+v", d)
}

type ScreenLayoutDto struct {
	W int
}

func (c *ScreenLayout) Dto() ScreenLayoutDto {
	return ScreenLayoutDto{
		W: c.W,
	}
}

func (c *ScreenLayout) FromDto(d ScreenLayoutDto) {
	c.W = d.W
}

func (d ScreenLayoutDto) JSON() ([]byte, error) {
	return json.Marshal(d)
}

func (d ScreenLayoutDto) Debug() string {
	return fmt.Sprintf("%+v", d)
}

type ScreenModelDto struct {
	Value int
}

func (c *ScreenModel) Dto() ScreenModelDto {
	return ScreenModelDto{
		Value: c.Value,
	}
}

func (c *ScreenModel) FromDto(d ScreenModelDto) {
	c.Value = d.Value
}

func (d ScreenModelDto) JSON() ([]byte, error) {
	return json.Marshal(d)
}

func (d ScreenModelDto) Debug() string {
	return fmt.Sprintf("%+v", d)
}

type ScreenViewDto struct {
	Title string
}

func (c *ScreenView) Dto() ScreenViewDto {
	return ScreenViewDto{
		Title: c.Title,
	}
}

func (c *ScreenView) FromDto(d ScreenViewDto) {
	c.Title = d.Title
}

func (d ScreenViewDto) JSON() ([]byte, error) {
	return json.Marshal(d)
}

func (d ScreenViewDto) Debug() string {
	return fmt.Sprintf("%+v", d)
}

type SharedPosDto struct {
	X int
}

func (c *SharedPos) Dto() SharedPosDto {
	return SharedPosDto{
		X: c.X,
	}
}

func (c *SharedPos) FromDto(d SharedPosDto) {
	c.X = d.X
}

func (d SharedPosDto) JSON() ([]byte, error) {
	return json.Marshal(d)
}

func (d SharedPosDto) Debug() string {
	return fmt.Sprintf("%+v", d)
}

type SubScreenModelDto struct {
	ScreenModel ScreenModelDto
	Extra       int
}

func (c *SubScreenModel) Dto() SubScreenModelDto {
	return SubScreenModelDto{
		ScreenModel: c.ScreenModel.Dto(),
		Extra:       c.Extra,
	}
}

func (c *SubScreenModel) FromDto(d SubScreenModelDto) {
	c.ScreenModel.FromDto(d.ScreenModel)
	c.Extra = d.Extra
}

func (d SubScreenModelDto) JSON() ([]byte, error) {
	return json.Marshal(d)
}

func (d SubScreenModelDto) Debug() string {
	return fmt.Sprintf("%+v", d)
}

type SubScreenViewDto struct {
	ScreenView ScreenViewDto
	Foreground int
}

func (c *SubScreenView) Dto() SubScreenViewDto {
	return SubScreenViewDto{
		ScreenView: c.ScreenView.Dto(),
		Foreground: c.Foreground,
	}
}

func (c *SubScreenView) FromDto(d SubScreenViewDto) {
	c.ScreenView.FromDto(d.ScreenView)
	c.Foreground = d.Foreground
}

func (d SubScreenViewDto) JSON() ([]byte, error) {
	return json.Marshal(d)
}

func (d SubScreenViewDto) Debug() string {
	return fmt.Sprintf("%+v", d)
}

var _AlphaType = ecs.TypeId{
	Name:    "gone.test/demo.Alpha",
	Version: 4,
}
var Alpha_Type = &_AlphaType
var _AlphaDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Alpha",
	Kind:    ecs.KindArchetype,
	Version: 4,
	Fields: []ecs.FieldDesc{{
		Name:  "Pos",
		Type:  "*SharedPos",
		Flags: 4,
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
	s := &AlphaStorage{}
	s.initBase()
	return s
}

func (s *AlphaStorage) initBase() {
	if _AlphaType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_AlphaType.Id, s.world)
		s.BaseStorage = &b
	}
}

func (s *AlphaStorage) TypeName() string {
	return _AlphaType.Name
}

func (s *AlphaStorage) SetWorld(world ecs.WorldT) {
	if s.BaseStorage != nil && s.world != world {
		ecs.UnregisterStorage(s.world, s.TypeId(), s)
	}
	s.world = world
	s.initBase()
	s.BaseStorage.SetWorld(world)
	ecs.RegisterStorage(world, s)
}

func (s *AlphaStorage) Version() int {
	return _AlphaDesc.Version
}

func (s *AlphaStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       s.TypeName(),
		Version:    s.Version(),
		Hash:       s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.SharedPos"},
	}
}

func (s *AlphaStorage) ClearAll() {
	s.Reset()
}

func (s *AlphaStorage) Make(size ...int) Alpha {
	if len(size) > 1 {
		panic("ecs: Alpha.Make: at most one block size")
	}
	if len(size) == 1 {
		n := size[0]
		if n <= 0 {
			panic("ecs: Alpha.Make: block size must be positive")
		}
		block := s.ForgeBlock(n)
		index := block.GetIndex()
		s.compSharedPos.Reserve(index + n)
		return s.entityAt(block)
	}
	id := s.ForgeId()
	index := id.GetIndex()
	s.compSharedPos.Reserve(index + 1)
	*s.compSharedPos.Item(index) = *new(SharedPos)
	return s.entityAt(id)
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
	return int(s.EntitiesCount())
}

func (s *AlphaStorage) Each(fn func(Alpha)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type AlphaStorageI interface {
	AsAlpha(id ecs.Id) (Alpha, bool)
	ReleaseId(id ecs.Id) bool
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
	if s := r.store; s != nil {
		return s.load(r.Id)
	}
	return r.getRegistered()
}

func (r AlphaRef) getRegistered() (Alpha, bool) {
	s := r.ecsStore()
	if s != nil {
		return s.load(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(AlphaStorageI); ok {
		return s.AsAlpha(r.Id)
	}
	return Alpha{}, false
}

func (r AlphaRef) Release() bool {
	if s := r.store; s != nil {
		return s.release(r.Id)
	}
	return r.releaseRegistered()
}

func (r AlphaRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s != nil {
		return s.release(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(AlphaStorageI); ok {
		return s.ReleaseId(r.Id)
	}
	return false
}

func (Alpha) EcsLoad(id ecs.Id) (Alpha, bool) {
	return AlphaRef{
		Id: id,
	}.Get()
}

func (Alpha) EcsRelease(id ecs.Id) bool {
	return AlphaRef{
		Id: id,
	}.Release()
}

func (Alpha) EcsHeldBy(s any) bool {
	_, ok := s.(AlphaStorageI)
	return ok
}

func (s *AlphaStorage) AsAlpha(id ecs.Id) (Alpha, bool) {
	return s.load(id)
}

func (s *AlphaStorage) ReleaseId(id ecs.Id) bool {
	return s.release(id)
}

func (s *AlphaStorage) load(id ecs.Id) (Alpha, bool) {
	if !s.BaseStorage.IsCurrent(id) {
		return Alpha{}, false
	}
	return s.entityAt(id), true
}

func (s *AlphaStorage) release(id ecs.Id) bool {
	n := s.BaseStorage.FreeEntity(id)
	if n == 0 {
		return false
	}
	index := id.GetIndex()
	for i := index; i < index+n; i++ {
		*s.compSharedPos.Item(i) = *new(SharedPos)
	}
	return true
}

func (s *AlphaStorage) Free(e Alpha) bool {
	return s.release(e.Id)
}

func (s *AlphaStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *AlphaStorage) EcsPack(filter *ecs.SaveFilter) {
	filter.Bind(s.BaseStorage)
}

func (s *AlphaStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	if filter == nil {
		filter = ecs.NewSaveFilter()
	}
	s.EcsPack(filter)
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	saved := make([]ecs.Id, len(ids))
	for j, id := range ids {
		saved[j] = filter.Id(id)
	}
	if err := w.Encode(saved); err != nil {
		return err
	}
	if err := w.Encode(s.SavedBlocks()); err != nil {
		return err
	}
	vals0 := make([]SharedPosDto, len(ids))
	for j, id := range ids {
		vals0[j] = s.compSharedPos.Item(id.GetIndex()).Dto()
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
	commit, err := s.EcsLoadPrepare(w, remap)
	if err != nil {
		return err
	}
	commit()
	return nil
}

func (s *AlphaStorage) EcsLoadPrepare(w ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return s.EcsLoadPrepareNamed(w, remap, ecs.SaveStorage{})
}

func (s *AlphaStorage) EcsLoadPrepareNamed(w ecs.Decoder, remap *ecs.IdRemap, saved ecs.SaveStorage) (func(), error) {
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return nil, err
	}
	var blocks []int
	if err := w.Decode(&blocks); err != nil {
		return nil, err
	}
	all := len(saved.Components) == 0
	var vals0 []SharedPosDto
	if all {
		if err := ecs.DecodeMigrated(w, "gone.test/demo.SharedPos", &vals0); err != nil {
			return nil, err
		}
		if len(vals0) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals0)
	} else {
		present0 := false
		for _, name := range saved.Components {
			switch name {
			case "gone.test/demo.SharedPos":
				present0 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.SharedPos", &vals0); err != nil {
					return nil, err
				}
				if len(vals0) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals0)
			default:
				if err := ecs.SkipMigrated(w, name); err != nil {
					return nil, err
				}
			}
		}
		if !present0 {
			vals0 = make([]SharedPosDto, len(ids))
		}
	}
	restored, err := s.BaseStorage.PrepareRestore(ids, blocks)
	if err != nil {
		return nil, err
	}
	return func() {
		s.Reset()
		s.BaseStorage.CommitRestore(restored)
		for i, id := range ids {
			index := id.GetIndex()
			s.compSharedPos.Reserve(index + 1)
			s.compSharedPos.Item(index).FromDto(vals0[i])
		}
	}, nil
}

func (s *AlphaStorage) Reset() {
	s.FreeAll()
	s.compSharedPos.Clear()
}

var _BetaType = ecs.TypeId{
	Name:    "gone.test/demo.Beta",
	Version: 4,
}
var Beta_Type = &_BetaType
var _BetaDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Beta",
	Kind:    ecs.KindArchetype,
	Version: 4,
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
	s := &BetaStorage{}
	s.initBase()
	return s
}

func (s *BetaStorage) initBase() {
	if _BetaType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_BetaType.Id, s.world)
		s.BaseStorage = &b
	}
}

func (s *BetaStorage) TypeName() string {
	return _BetaType.Name
}

func (s *BetaStorage) SetWorld(world ecs.WorldT) {
	if s.BaseStorage != nil && s.world != world {
		ecs.UnregisterStorage(s.world, s.TypeId(), s)
	}
	s.world = world
	s.initBase()
	s.BaseStorage.SetWorld(world)
	ecs.RegisterStorage(world, s)
}

func (s *BetaStorage) Version() int {
	return _BetaDesc.Version
}

func (s *BetaStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       s.TypeName(),
		Version:    s.Version(),
		Hash:       s.EcsDesc().Fingerprint(),
		Components: []string{},
	}
}

func (s *BetaStorage) ClearAll() {
	s.Reset()
}

func (s *BetaStorage) Make(size ...int) Beta {
	if len(size) > 1 {
		panic("ecs: Beta.Make: at most one block size")
	}
	if len(size) == 1 {
		n := size[0]
		if n <= 0 {
			panic("ecs: Beta.Make: block size must be positive")
		}
		block := s.ForgeBlock(n)
		index := block.GetIndex()
		s.compSharedPos.Reserve(index + n)
		return s.entityAt(block)
	}
	id := s.ForgeId()
	index := id.GetIndex()
	s.compSharedPos.Reserve(index + 1)
	*s.compSharedPos.Item(index) = *new(SharedPos)
	return s.entityAt(id)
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
	return int(s.EntitiesCount())
}

func (s *BetaStorage) Each(fn func(Beta)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type BetaStorageI interface {
	AsBeta(id ecs.Id) (Beta, bool)
	ReleaseId(id ecs.Id) bool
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
	if s := r.store; s != nil {
		return s.load(r.Id)
	}
	return r.getRegistered()
}

func (r BetaRef) getRegistered() (Beta, bool) {
	s := r.ecsStore()
	if s != nil {
		return s.load(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(BetaStorageI); ok {
		return s.AsBeta(r.Id)
	}
	return Beta{}, false
}

func (r BetaRef) Release() bool {
	if s := r.store; s != nil {
		return s.release(r.Id)
	}
	return r.releaseRegistered()
}

func (r BetaRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s != nil {
		return s.release(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(BetaStorageI); ok {
		return s.ReleaseId(r.Id)
	}
	return false
}

func (Beta) EcsLoad(id ecs.Id) (Beta, bool) {
	return BetaRef{
		Id: id,
	}.Get()
}

func (Beta) EcsRelease(id ecs.Id) bool {
	return BetaRef{
		Id: id,
	}.Release()
}

func (Beta) EcsHeldBy(s any) bool {
	_, ok := s.(BetaStorageI)
	return ok
}

func (s *BetaStorage) AsBeta(id ecs.Id) (Beta, bool) {
	return s.load(id)
}

func (s *BetaStorage) ReleaseId(id ecs.Id) bool {
	return s.release(id)
}

func (s *BetaStorage) load(id ecs.Id) (Beta, bool) {
	if !s.BaseStorage.IsCurrent(id) {
		return Beta{}, false
	}
	return s.entityAt(id), true
}

func (s *BetaStorage) release(id ecs.Id) bool {
	n := s.BaseStorage.FreeEntity(id)
	if n == 0 {
		return false
	}
	index := id.GetIndex()
	for i := index; i < index+n; i++ {
		*s.compSharedPos.Item(i) = *new(SharedPos)
	}
	return true
}

func (s *BetaStorage) Free(e Beta) bool {
	return s.release(e.Id)
}

func (s *BetaStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *BetaStorage) EcsPack(filter *ecs.SaveFilter) {
	filter.Bind(s.BaseStorage)
}

func (s *BetaStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	if filter == nil {
		filter = ecs.NewSaveFilter()
	}
	s.EcsPack(filter)
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	saved := make([]ecs.Id, len(ids))
	for j, id := range ids {
		saved[j] = filter.Id(id)
	}
	if err := w.Encode(saved); err != nil {
		return err
	}
	if err := w.Encode(s.SavedBlocks()); err != nil {
		return err
	}
	return nil
}

func (s *BetaStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *BetaStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	commit, err := s.EcsLoadPrepare(w, remap)
	if err != nil {
		return err
	}
	commit()
	return nil
}

func (s *BetaStorage) EcsLoadPrepare(w ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return s.EcsLoadPrepareNamed(w, remap, ecs.SaveStorage{})
}

func (s *BetaStorage) EcsLoadPrepareNamed(w ecs.Decoder, remap *ecs.IdRemap, saved ecs.SaveStorage) (func(), error) {
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return nil, err
	}
	var blocks []int
	if err := w.Decode(&blocks); err != nil {
		return nil, err
	}
	restored, err := s.BaseStorage.PrepareRestore(ids, blocks)
	if err != nil {
		return nil, err
	}
	return func() {
		s.Reset()
		s.BaseStorage.CommitRestore(restored)
		for _, id := range ids {
			index := id.GetIndex()
			s.compSharedPos.Reserve(index + 1)
		}
	}, nil
}

func (s *BetaStorage) Reset() {
	s.FreeAll()
	s.compSharedPos.Clear()
}

var _ButtonType = ecs.TypeId{
	Name:    "gone.test/demo.Button",
	Version: 2,
}
var Button_Type = &_ButtonType
var _ButtonDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Button",
	Kind:    ecs.KindArchetype,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "Pos",
		Type:  "*other.Pos",
		Flags: 4,
	}, {
		Name:  "Label",
		Type:  "*FancyLabel",
		Flags: 0,
	}, {
		Name:  "Clicks",
		Type:  "*Clicks",
		Flags: 4,
	}},
	Base: "gone.test/demo/other.Widget",
}

func (s *ButtonStorage) EcsDesc() *ecs.TypeDesc {
	return _ButtonDesc
}

func (e Button) EcsFields() []any {
	return []any{e.Pos, e.Label, e.Clicks}
}

type ButtonStorage struct {
	*ecs.BaseStorage
	world          ecs.WorldT
	compPos        ecs.ComponentStorage[other.Pos]
	compFancyLabel ecs.ComponentStorage[FancyLabel]
	compClicks     ecs.ComponentStorage[Clicks]
}

func NewButtonStorage() *ButtonStorage {
	s := &ButtonStorage{}
	s.initBase()
	return s
}

func (s *ButtonStorage) initBase() {
	if _ButtonType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_ButtonType.Id, s.world)
		s.BaseStorage = &b
	}
}

func (s *ButtonStorage) TypeName() string {
	return _ButtonType.Name
}

func (s *ButtonStorage) SetWorld(world ecs.WorldT) {
	if s.BaseStorage != nil && s.world != world {
		ecs.UnregisterStorage(s.world, s.TypeId(), s)
	}
	s.world = world
	s.initBase()
	s.BaseStorage.SetWorld(world)
	ecs.RegisterStorage(world, s)
}

func (s *ButtonStorage) Version() int {
	return _ButtonDesc.Version
}

func (s *ButtonStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       s.TypeName(),
		Version:    s.Version(),
		Hash:       s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo/other.Pos", "gone.test/demo.FancyLabel", "gone.test/demo.Clicks"},
	}
}

func (s *ButtonStorage) ClearAll() {
	s.Reset()
}

func (s *ButtonStorage) Make(size ...int) Button {
	if len(size) > 1 {
		panic("ecs: Button.Make: at most one block size")
	}
	if len(size) == 1 {
		n := size[0]
		if n <= 0 {
			panic("ecs: Button.Make: block size must be positive")
		}
		block := s.ForgeBlock(n)
		index := block.GetIndex()
		s.compPos.Reserve(index + n)
		s.compFancyLabel.Reserve(index + n)
		s.compClicks.Reserve(index + n)
		return s.entityAt(block)
	}
	id := s.ForgeId()
	index := id.GetIndex()
	s.compPos.Reserve(index + 1)
	*s.compPos.Item(index) = *new(other.Pos)
	s.compFancyLabel.Reserve(index + 1)
	*s.compFancyLabel.Item(index) = *new(FancyLabel)
	s.compClicks.Reserve(index + 1)
	*s.compClicks.Item(index) = *new(Clicks)
	return s.entityAt(id)
}

func (s *ButtonStorage) entityAt(id ecs.Id) Button {
	e := Button{}
	e.Id = id
	e._store = s
	index := id.GetIndex()
	e.Pos = s.compPos.Item(index)
	e.Label = s.compFancyLabel.Item(index)
	e.Clicks = s.compClicks.Item(index)
	e.Widget.Label = &e.Label.BigLabel.Label
	return e
}

func (s *ButtonStorage) Enum() func(yield func(Button) bool) {
	return func(yield func(Button) bool) {
		for id := range s.EntityIds() {
			if !yield(s.entityAt(id)) {
				return
			}
		}
	}
}

func (s *ButtonStorage) Len() int {
	return int(s.EntitiesCount())
}

func (s *ButtonStorage) Each(fn func(Button)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type ButtonStorageI interface {
	other.WidgetStorageI
	AsButton(id ecs.Id) (Button, bool)
	ReleaseId(id ecs.Id) bool
}
type ButtonRef struct {
	Id    ecs.Id
	store *ButtonStorage
}

func (e Button) Ref() ButtonRef {
	return ButtonRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r ButtonRef) ecsStore() *ButtonStorage {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*ButtonStorage)
	return s
}

func (r ButtonRef) Get() (Button, bool) {
	if s := r.store; s != nil {
		return s.load(r.Id)
	}
	return r.getRegistered()
}

func (r ButtonRef) getRegistered() (Button, bool) {
	s := r.ecsStore()
	if s != nil {
		return s.load(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(ButtonStorageI); ok {
		return s.AsButton(r.Id)
	}
	return Button{}, false
}

func (r ButtonRef) Release() bool {
	if s := r.store; s != nil {
		return s.release(r.Id)
	}
	return r.releaseRegistered()
}

func (r ButtonRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s != nil {
		return s.release(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(ButtonStorageI); ok {
		return s.ReleaseId(r.Id)
	}
	return false
}

func (r ButtonRef) WidgetRef() other.WidgetRef {
	return other.WidgetRef{
		Id: r.Id,
	}
}

func (Button) EcsLoad(id ecs.Id) (Button, bool) {
	return ButtonRef{
		Id: id,
	}.Get()
}

func (Button) EcsRelease(id ecs.Id) bool {
	return ButtonRef{
		Id: id,
	}.Release()
}

func (Button) EcsHeldBy(s any) bool {
	_, ok := s.(ButtonStorageI)
	return ok
}

func ButtonRefOf(id ecs.Id) (ButtonRef, bool) {
	if id.IsNull() || id.GetType() != _ButtonType.Id {
		return ButtonRef{}, false
	}
	return ButtonRef{
		Id: id,
	}, true
}

func (s *ButtonStorage) AsButton(id ecs.Id) (Button, bool) {
	return s.load(id)
}

func (s *ButtonStorage) AsWidget(id ecs.Id) (other.Widget, bool) {
	e, ok := s.load(id)
	if !ok {
		return other.Widget{}, false
	}
	return e.Widget, true
}

func (s *ButtonStorage) ReleaseId(id ecs.Id) bool {
	return s.release(id)
}

func (s *ButtonStorage) load(id ecs.Id) (Button, bool) {
	if !s.BaseStorage.IsCurrent(id) {
		return Button{}, false
	}
	return s.entityAt(id), true
}

func (s *ButtonStorage) release(id ecs.Id) bool {
	n := s.BaseStorage.FreeEntity(id)
	if n == 0 {
		return false
	}
	index := id.GetIndex()
	for i := index; i < index+n; i++ {
		*s.compPos.Item(i) = *new(other.Pos)
		*s.compFancyLabel.Item(i) = *new(FancyLabel)
		*s.compClicks.Item(i) = *new(Clicks)
	}
	return true
}

func (s *ButtonStorage) Free(e Button) bool {
	return s.release(e.Id)
}

func (s *ButtonStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *ButtonStorage) EcsPack(filter *ecs.SaveFilter) {
	filter.Bind(s.BaseStorage)
}

func (s *ButtonStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	if filter == nil {
		filter = ecs.NewSaveFilter()
	}
	s.EcsPack(filter)
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	saved := make([]ecs.Id, len(ids))
	for j, id := range ids {
		saved[j] = filter.Id(id)
	}
	if err := w.Encode(saved); err != nil {
		return err
	}
	if err := w.Encode(s.SavedBlocks()); err != nil {
		return err
	}
	vals0 := make([]other.PosDto, len(ids))
	for j, id := range ids {
		vals0[j] = s.compPos.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals0)
	if err := w.Encode(vals0); err != nil {
		return err
	}
	vals1 := make([]FancyLabelDto, len(ids))
	for j, id := range ids {
		vals1[j] = s.compFancyLabel.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals1)
	if err := w.Encode(vals1); err != nil {
		return err
	}
	vals2 := make([]ClicksDto, len(ids))
	for j, id := range ids {
		vals2[j] = s.compClicks.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals2)
	if err := w.Encode(vals2); err != nil {
		return err
	}
	return nil
}

func (s *ButtonStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *ButtonStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	commit, err := s.EcsLoadPrepare(w, remap)
	if err != nil {
		return err
	}
	commit()
	return nil
}

func (s *ButtonStorage) EcsLoadPrepare(w ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return s.EcsLoadPrepareNamed(w, remap, ecs.SaveStorage{})
}

func (s *ButtonStorage) EcsLoadPrepareNamed(w ecs.Decoder, remap *ecs.IdRemap, saved ecs.SaveStorage) (func(), error) {
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return nil, err
	}
	var blocks []int
	if err := w.Decode(&blocks); err != nil {
		return nil, err
	}
	all := len(saved.Components) == 0
	var vals0 []other.PosDto
	var vals1 []FancyLabelDto
	var vals2 []ClicksDto
	if all {
		if err := ecs.DecodeMigrated(w, "gone.test/demo/other.Pos", &vals0); err != nil {
			return nil, err
		}
		if len(vals0) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals0)
		if err := ecs.DecodeMigrated(w, "gone.test/demo.FancyLabel", &vals1); err != nil {
			return nil, err
		}
		if len(vals1) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals1)
		if err := ecs.DecodeMigrated(w, "gone.test/demo.Clicks", &vals2); err != nil {
			return nil, err
		}
		if len(vals2) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals2)
	} else {
		present0 := false
		present1 := false
		present2 := false
		for _, name := range saved.Components {
			switch name {
			case "gone.test/demo/other.Pos":
				present0 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo/other.Pos", &vals0); err != nil {
					return nil, err
				}
				if len(vals0) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals0)
			case "gone.test/demo.FancyLabel":
				present1 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.FancyLabel", &vals1); err != nil {
					return nil, err
				}
				if len(vals1) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals1)
			case "gone.test/demo.Clicks":
				present2 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.Clicks", &vals2); err != nil {
					return nil, err
				}
				if len(vals2) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals2)
			default:
				if err := ecs.SkipMigrated(w, name); err != nil {
					return nil, err
				}
			}
		}
		if !present0 {
			vals0 = make([]other.PosDto, len(ids))
		}
		if !present1 {
			vals1 = make([]FancyLabelDto, len(ids))
		}
		if !present2 {
			vals2 = make([]ClicksDto, len(ids))
		}
	}
	restored, err := s.BaseStorage.PrepareRestore(ids, blocks)
	if err != nil {
		return nil, err
	}
	return func() {
		s.Reset()
		s.BaseStorage.CommitRestore(restored)
		for i, id := range ids {
			index := id.GetIndex()
			s.compPos.Reserve(index + 1)
			s.compPos.Item(index).FromDto(vals0[i])
			s.compFancyLabel.Reserve(index + 1)
			s.compFancyLabel.Item(index).FromDto(vals1[i])
			s.compClicks.Reserve(index + 1)
			s.compClicks.Item(index).FromDto(vals2[i])
		}
	}, nil
}

func (s *ButtonStorage) Reset() {
	s.FreeAll()
	s.compPos.Clear()
	s.compFancyLabel.Clear()
	s.compClicks.Clear()
}

var _DeepScreenType = ecs.TypeId{
	Name:    "gone.test/demo.DeepScreen",
	Version: 2,
}
var DeepScreen_Type = &_DeepScreenType
var _DeepScreenDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DeepScreen",
	Kind:    ecs.KindArchetype,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "Layout",
		Type:  "*ScreenLayout",
		Flags: 4,
	}, {
		Name:  "View",
		Type:  "*DeepView",
		Flags: 0,
	}, {
		Name:  "Model",
		Type:  "*SubScreenModel",
		Flags: 0,
	}},
	Base: "gone.test/demo.SubScreen",
}

func (s *DeepScreenStorage) EcsDesc() *ecs.TypeDesc {
	return _DeepScreenDesc
}

func (e DeepScreen) EcsFields() []any {
	return []any{e.Layout, e.View, e.Model}
}

type DeepScreenStorage struct {
	*ecs.BaseStorage
	world              ecs.WorldT
	compScreenLayout   ecs.ComponentStorage[ScreenLayout]
	compDeepView       ecs.ComponentStorage[DeepView]
	compSubScreenModel ecs.ComponentStorage[SubScreenModel]
}

func NewDeepScreenStorage() *DeepScreenStorage {
	s := &DeepScreenStorage{}
	s.initBase()
	return s
}

func (s *DeepScreenStorage) initBase() {
	if _DeepScreenType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_DeepScreenType.Id, s.world)
		s.BaseStorage = &b
	}
}

func (s *DeepScreenStorage) TypeName() string {
	return _DeepScreenType.Name
}

func (s *DeepScreenStorage) SetWorld(world ecs.WorldT) {
	if s.BaseStorage != nil && s.world != world {
		ecs.UnregisterStorage(s.world, s.TypeId(), s)
	}
	s.world = world
	s.initBase()
	s.BaseStorage.SetWorld(world)
	ecs.RegisterStorage(world, s)
}

func (s *DeepScreenStorage) Version() int {
	return _DeepScreenDesc.Version
}

func (s *DeepScreenStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       s.TypeName(),
		Version:    s.Version(),
		Hash:       s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.ScreenLayout", "gone.test/demo.DeepView", "gone.test/demo.SubScreenModel"},
	}
}

func (s *DeepScreenStorage) ClearAll() {
	s.Reset()
}

func (s *DeepScreenStorage) Make(size ...int) DeepScreen {
	if len(size) > 1 {
		panic("ecs: DeepScreen.Make: at most one block size")
	}
	if len(size) == 1 {
		n := size[0]
		if n <= 0 {
			panic("ecs: DeepScreen.Make: block size must be positive")
		}
		block := s.ForgeBlock(n)
		index := block.GetIndex()
		s.compScreenLayout.Reserve(index + n)
		s.compDeepView.Reserve(index + n)
		s.compSubScreenModel.Reserve(index + n)
		return s.entityAt(block)
	}
	id := s.ForgeId()
	index := id.GetIndex()
	s.compScreenLayout.Reserve(index + 1)
	*s.compScreenLayout.Item(index) = *new(ScreenLayout)
	s.compDeepView.Reserve(index + 1)
	*s.compDeepView.Item(index) = *new(DeepView)
	s.compSubScreenModel.Reserve(index + 1)
	*s.compSubScreenModel.Item(index) = *new(SubScreenModel)
	return s.entityAt(id)
}

func (s *DeepScreenStorage) entityAt(id ecs.Id) DeepScreen {
	e := DeepScreen{}
	e.Id = id
	e._store = s
	index := id.GetIndex()
	e.Layout = s.compScreenLayout.Item(index)
	e.View = s.compDeepView.Item(index)
	e.Model = s.compSubScreenModel.Item(index)
	e.SubScreen._store = s
	e.SubScreen.Screen._store = s
	e.SubScreen.View = &e.View.SubScreenView
	e.SubScreen.Screen.View = &e.View.SubScreenView.ScreenView
	e.SubScreen.Screen.Model = &e.Model.ScreenModel
	return e
}

func (s *DeepScreenStorage) Enum() func(yield func(DeepScreen) bool) {
	return func(yield func(DeepScreen) bool) {
		for id := range s.EntityIds() {
			if !yield(s.entityAt(id)) {
				return
			}
		}
	}
}

func (s *DeepScreenStorage) Len() int {
	return int(s.EntitiesCount())
}

func (s *DeepScreenStorage) Each(fn func(DeepScreen)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type DeepScreenStorageI interface {
	SubScreenStorageI
	AsDeepScreen(id ecs.Id) (DeepScreen, bool)
	ReleaseId(id ecs.Id) bool
}
type DeepScreenRef struct {
	Id    ecs.Id
	store *DeepScreenStorage
}

func (e DeepScreen) Ref() DeepScreenRef {
	return DeepScreenRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r DeepScreenRef) ecsStore() *DeepScreenStorage {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*DeepScreenStorage)
	return s
}

func (r DeepScreenRef) Get() (DeepScreen, bool) {
	if s := r.store; s != nil {
		return s.load(r.Id)
	}
	return r.getRegistered()
}

func (r DeepScreenRef) getRegistered() (DeepScreen, bool) {
	s := r.ecsStore()
	if s != nil {
		return s.load(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(DeepScreenStorageI); ok {
		return s.AsDeepScreen(r.Id)
	}
	return DeepScreen{}, false
}

func (r DeepScreenRef) Release() bool {
	if s := r.store; s != nil {
		return s.release(r.Id)
	}
	return r.releaseRegistered()
}

func (r DeepScreenRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s != nil {
		return s.release(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(DeepScreenStorageI); ok {
		return s.ReleaseId(r.Id)
	}
	return false
}

func (r DeepScreenRef) SubScreenRef() SubScreenRef {
	out := SubScreenRef{
		Id: r.Id,
	}
	if r.store != nil {
		out.store = r.store
	}
	return out
}

func (r DeepScreenRef) ScreenRef() ScreenRef {
	out := ScreenRef{
		Id: r.Id,
	}
	if r.store != nil {
		out.store = r.store
	}
	return out
}

func (DeepScreen) EcsLoad(id ecs.Id) (DeepScreen, bool) {
	return DeepScreenRef{
		Id: id,
	}.Get()
}

func (DeepScreen) EcsRelease(id ecs.Id) bool {
	return DeepScreenRef{
		Id: id,
	}.Release()
}

func (DeepScreen) EcsHeldBy(s any) bool {
	_, ok := s.(DeepScreenStorageI)
	return ok
}

func DeepScreenRefOf(id ecs.Id) (DeepScreenRef, bool) {
	if id.IsNull() || id.GetType() != _DeepScreenType.Id {
		return DeepScreenRef{}, false
	}
	return DeepScreenRef{
		Id: id,
	}, true
}

func (s *DeepScreenStorage) AsDeepScreen(id ecs.Id) (DeepScreen, bool) {
	return s.load(id)
}

func (s *DeepScreenStorage) AsSubScreen(id ecs.Id) (SubScreen, bool) {
	e, ok := s.load(id)
	if !ok {
		return SubScreen{}, false
	}
	return e.SubScreen, true
}

func (s *DeepScreenStorage) AsScreen(id ecs.Id) (Screen, bool) {
	e, ok := s.load(id)
	if !ok {
		return Screen{}, false
	}
	return e.SubScreen.Screen, true
}

func (s *DeepScreenStorage) ReleaseId(id ecs.Id) bool {
	return s.release(id)
}

func (s *DeepScreenStorage) load(id ecs.Id) (DeepScreen, bool) {
	if !s.BaseStorage.IsCurrent(id) {
		return DeepScreen{}, false
	}
	return s.entityAt(id), true
}

func (s *DeepScreenStorage) release(id ecs.Id) bool {
	n := s.BaseStorage.FreeEntity(id)
	if n == 0 {
		return false
	}
	index := id.GetIndex()
	for i := index; i < index+n; i++ {
		*s.compScreenLayout.Item(i) = *new(ScreenLayout)
		*s.compDeepView.Item(i) = *new(DeepView)
		*s.compSubScreenModel.Item(i) = *new(SubScreenModel)
	}
	return true
}

func (s *DeepScreenStorage) Free(e DeepScreen) bool {
	return s.release(e.Id)
}

func (s *DeepScreenStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *DeepScreenStorage) EcsPack(filter *ecs.SaveFilter) {
	filter.Bind(s.BaseStorage)
}

func (s *DeepScreenStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	if filter == nil {
		filter = ecs.NewSaveFilter()
	}
	s.EcsPack(filter)
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	saved := make([]ecs.Id, len(ids))
	for j, id := range ids {
		saved[j] = filter.Id(id)
	}
	if err := w.Encode(saved); err != nil {
		return err
	}
	if err := w.Encode(s.SavedBlocks()); err != nil {
		return err
	}
	vals0 := make([]ScreenLayoutDto, len(ids))
	for j, id := range ids {
		vals0[j] = s.compScreenLayout.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals0)
	if err := w.Encode(vals0); err != nil {
		return err
	}
	vals1 := make([]DeepViewDto, len(ids))
	for j, id := range ids {
		vals1[j] = s.compDeepView.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals1)
	if err := w.Encode(vals1); err != nil {
		return err
	}
	vals2 := make([]SubScreenModelDto, len(ids))
	for j, id := range ids {
		vals2[j] = s.compSubScreenModel.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals2)
	if err := w.Encode(vals2); err != nil {
		return err
	}
	return nil
}

func (s *DeepScreenStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *DeepScreenStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	commit, err := s.EcsLoadPrepare(w, remap)
	if err != nil {
		return err
	}
	commit()
	return nil
}

func (s *DeepScreenStorage) EcsLoadPrepare(w ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return s.EcsLoadPrepareNamed(w, remap, ecs.SaveStorage{})
}

func (s *DeepScreenStorage) EcsLoadPrepareNamed(w ecs.Decoder, remap *ecs.IdRemap, saved ecs.SaveStorage) (func(), error) {
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return nil, err
	}
	var blocks []int
	if err := w.Decode(&blocks); err != nil {
		return nil, err
	}
	all := len(saved.Components) == 0
	var vals0 []ScreenLayoutDto
	var vals1 []DeepViewDto
	var vals2 []SubScreenModelDto
	if all {
		if err := ecs.DecodeMigrated(w, "gone.test/demo.ScreenLayout", &vals0); err != nil {
			return nil, err
		}
		if len(vals0) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals0)
		if err := ecs.DecodeMigrated(w, "gone.test/demo.DeepView", &vals1); err != nil {
			return nil, err
		}
		if len(vals1) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals1)
		if err := ecs.DecodeMigrated(w, "gone.test/demo.SubScreenModel", &vals2); err != nil {
			return nil, err
		}
		if len(vals2) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals2)
	} else {
		present0 := false
		present1 := false
		present2 := false
		for _, name := range saved.Components {
			switch name {
			case "gone.test/demo.ScreenLayout":
				present0 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.ScreenLayout", &vals0); err != nil {
					return nil, err
				}
				if len(vals0) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals0)
			case "gone.test/demo.DeepView":
				present1 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.DeepView", &vals1); err != nil {
					return nil, err
				}
				if len(vals1) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals1)
			case "gone.test/demo.SubScreenModel":
				present2 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.SubScreenModel", &vals2); err != nil {
					return nil, err
				}
				if len(vals2) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals2)
			default:
				if err := ecs.SkipMigrated(w, name); err != nil {
					return nil, err
				}
			}
		}
		if !present0 {
			vals0 = make([]ScreenLayoutDto, len(ids))
		}
		if !present1 {
			vals1 = make([]DeepViewDto, len(ids))
		}
		if !present2 {
			vals2 = make([]SubScreenModelDto, len(ids))
		}
	}
	restored, err := s.BaseStorage.PrepareRestore(ids, blocks)
	if err != nil {
		return nil, err
	}
	return func() {
		s.Reset()
		s.BaseStorage.CommitRestore(restored)
		for i, id := range ids {
			index := id.GetIndex()
			s.compScreenLayout.Reserve(index + 1)
			s.compScreenLayout.Item(index).FromDto(vals0[i])
			s.compDeepView.Reserve(index + 1)
			s.compDeepView.Item(index).FromDto(vals1[i])
			s.compSubScreenModel.Reserve(index + 1)
			s.compSubScreenModel.Item(index).FromDto(vals2[i])
		}
	}, nil
}

func (s *DeepScreenStorage) Reset() {
	s.FreeAll()
	s.compScreenLayout.Clear()
	s.compDeepView.Clear()
	s.compSubScreenModel.Clear()
}

var _DemoEntityType = ecs.TypeId{
	Name:    "gone.test/demo.DemoEntity",
	Version: 5,
}
var DemoEntity_Type = &_DemoEntityType
var _DemoEntityDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoEntity",
	Kind:    ecs.KindArchetype,
	Version: 5,
	Fields: []ecs.FieldDesc{{
		Name:  "Data",
		Type:  "*DemoComponent",
		Flags: 1028,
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
	s := &DemoEntityStorage{}
	s.initBase()
	return s
}

func (s *DemoEntityStorage) initBase() {
	if _DemoEntityType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_DemoEntityType.Id, s.world)
		s.BaseStorage = &b
	}
}

func (s *DemoEntityStorage) TypeName() string {
	return _DemoEntityType.Name
}

func (s *DemoEntityStorage) SetWorld(world ecs.WorldT) {
	if s.BaseStorage != nil && s.world != world {
		ecs.UnregisterStorage(s.world, s.TypeId(), s)
	}
	s.world = world
	s.initBase()
	s.BaseStorage.SetWorld(world)
	ecs.RegisterStorage(world, s)
}

func (s *DemoEntityStorage) Version() int {
	return _DemoEntityDesc.Version
}

func (s *DemoEntityStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       s.TypeName(),
		Version:    s.Version(),
		Hash:       s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.DemoComponent"},
	}
}

func (s *DemoEntityStorage) ClearAll() {
	s.Reset()
}

func (s *DemoEntityStorage) Make(size ...int) DemoEntity {
	if len(size) > 1 {
		panic("ecs: DemoEntity.Make: at most one block size")
	}
	if len(size) == 1 {
		n := size[0]
		if n <= 0 {
			panic("ecs: DemoEntity.Make: block size must be positive")
		}
		block := s.ForgeBlock(n)
		index := block.GetIndex()
		s.compDemoComponent.Reserve(index + n)
		s.compTime.Reserve(index + n)
		return s.entityAt(block)
	}
	id := s.ForgeId()
	index := id.GetIndex()
	s.compDemoComponent.Reserve(index + 1)
	*s.compDemoComponent.Item(index) = *new(DemoComponent)
	s.compTime.Reserve(index + 1)
	*s.compTime.Item(index) = *new(time.Time)
	return s.entityAt(id)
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
	return int(s.EntitiesCount())
}

func (s *DemoEntityStorage) Each(fn func(DemoEntity)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type DemoEntityStorageI interface {
	AsDemoEntity(id ecs.Id) (DemoEntity, bool)
	ReleaseId(id ecs.Id) bool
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
	if s := r.store; s != nil {
		return s.load(r.Id)
	}
	return r.getRegistered()
}

func (r DemoEntityRef) getRegistered() (DemoEntity, bool) {
	s := r.ecsStore()
	if s != nil {
		return s.load(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(DemoEntityStorageI); ok {
		return s.AsDemoEntity(r.Id)
	}
	return DemoEntity{}, false
}

func (r DemoEntityRef) Release() bool {
	if s := r.store; s != nil {
		return s.release(r.Id)
	}
	return r.releaseRegistered()
}

func (r DemoEntityRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s != nil {
		return s.release(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(DemoEntityStorageI); ok {
		return s.ReleaseId(r.Id)
	}
	return false
}

func (DemoEntity) EcsLoad(id ecs.Id) (DemoEntity, bool) {
	return DemoEntityRef{
		Id: id,
	}.Get()
}

func (DemoEntity) EcsRelease(id ecs.Id) bool {
	return DemoEntityRef{
		Id: id,
	}.Release()
}

func (DemoEntity) EcsHeldBy(s any) bool {
	_, ok := s.(DemoEntityStorageI)
	return ok
}

func (s *DemoEntityStorage) AsDemoEntity(id ecs.Id) (DemoEntity, bool) {
	return s.load(id)
}

func (s *DemoEntityStorage) ReleaseId(id ecs.Id) bool {
	return s.release(id)
}

func (s *DemoEntityStorage) load(id ecs.Id) (DemoEntity, bool) {
	if !s.BaseStorage.IsCurrent(id) {
		return DemoEntity{}, false
	}
	return s.entityAt(id), true
}

func (s *DemoEntityStorage) release(id ecs.Id) bool {
	n := s.BaseStorage.FreeEntity(id)
	if n == 0 {
		return false
	}
	index := id.GetIndex()
	for i := index; i < index+n; i++ {
		*s.compDemoComponent.Item(i) = *new(DemoComponent)
		*s.compTime.Item(i) = *new(time.Time)
	}
	return true
}

func (s *DemoEntityStorage) Free(e DemoEntity) bool {
	return s.release(e.Id)
}

func (s *DemoEntityStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *DemoEntityStorage) EcsPack(filter *ecs.SaveFilter) {
	filter.Bind(s.BaseStorage)
}

func (s *DemoEntityStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	if filter == nil {
		filter = ecs.NewSaveFilter()
	}
	s.EcsPack(filter)
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	saved := make([]ecs.Id, len(ids))
	for j, id := range ids {
		saved[j] = filter.Id(id)
	}
	if err := w.Encode(saved); err != nil {
		return err
	}
	if err := w.Encode(s.SavedBlocks()); err != nil {
		return err
	}
	vals0 := make([]DemoComponentDto, len(ids))
	for j, id := range ids {
		vals0[j] = s.compDemoComponent.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals0)
	if err := w.Encode(vals0); err != nil {
		return err
	}
	return nil
}

func (s *DemoEntityStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *DemoEntityStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	commit, err := s.EcsLoadPrepare(w, remap)
	if err != nil {
		return err
	}
	commit()
	return nil
}

func (s *DemoEntityStorage) EcsLoadPrepare(w ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return s.EcsLoadPrepareNamed(w, remap, ecs.SaveStorage{})
}

func (s *DemoEntityStorage) EcsLoadPrepareNamed(w ecs.Decoder, remap *ecs.IdRemap, saved ecs.SaveStorage) (func(), error) {
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return nil, err
	}
	var blocks []int
	if err := w.Decode(&blocks); err != nil {
		return nil, err
	}
	all := len(saved.Components) == 0
	var vals0 []DemoComponentDto
	if all {
		if err := ecs.DecodeMigrated(w, "gone.test/demo.DemoComponent", &vals0); err != nil {
			return nil, err
		}
		if len(vals0) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals0)
	} else {
		present0 := false
		for _, name := range saved.Components {
			switch name {
			case "gone.test/demo.DemoComponent":
				present0 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.DemoComponent", &vals0); err != nil {
					return nil, err
				}
				if len(vals0) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals0)
			default:
				if err := ecs.SkipMigrated(w, name); err != nil {
					return nil, err
				}
			}
		}
		if !present0 {
			vals0 = make([]DemoComponentDto, len(ids))
		}
	}
	restored, err := s.BaseStorage.PrepareRestore(ids, blocks)
	if err != nil {
		return nil, err
	}
	return func() {
		s.Reset()
		s.BaseStorage.CommitRestore(restored)
		for i, id := range ids {
			index := id.GetIndex()
			s.compDemoComponent.Reserve(index + 1)
			s.compDemoComponent.Item(index).FromDto(vals0[i])
			s.compTime.Reserve(index + 1)
		}
	}, nil
}

func (s *DemoEntityStorage) Reset() {
	s.FreeAll()
	s.compDemoComponent.Clear()
	s.compTime.Clear()
}

var _ImportedDataType = ecs.TypeId{
	Name:    "gone.test/demo.ImportedData",
	Version: 1,
}
var ImportedData_Type = &_ImportedDataType
var _ImportedDataDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.ImportedData",
	Kind:    ecs.KindArchetype,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "Data",
		Type:  "*other.AccessComponent",
		Flags: 0,
	}},
}

func (s *ImportedDataStorage) EcsDesc() *ecs.TypeDesc {
	return _ImportedDataDesc
}

func (e ImportedData) EcsFields() []any {
	return []any{e.Data}
}

type ImportedDataStorage struct {
	*ecs.BaseStorage
	world               ecs.WorldT
	compAccessComponent ecs.ComponentStorage[other.AccessComponent]
}

func NewImportedDataStorage() *ImportedDataStorage {
	s := &ImportedDataStorage{}
	s.initBase()
	return s
}

func (s *ImportedDataStorage) initBase() {
	if _ImportedDataType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_ImportedDataType.Id, s.world)
		s.BaseStorage = &b
	}
}

func (s *ImportedDataStorage) TypeName() string {
	return _ImportedDataType.Name
}

func (s *ImportedDataStorage) SetWorld(world ecs.WorldT) {
	if s.BaseStorage != nil && s.world != world {
		ecs.UnregisterStorage(s.world, s.TypeId(), s)
	}
	s.world = world
	s.initBase()
	s.BaseStorage.SetWorld(world)
	ecs.RegisterStorage(world, s)
}

func (s *ImportedDataStorage) Version() int {
	return _ImportedDataDesc.Version
}

func (s *ImportedDataStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       s.TypeName(),
		Version:    s.Version(),
		Hash:       s.EcsDesc().Fingerprint(),
		Components: []string{},
	}
}

func (s *ImportedDataStorage) ClearAll() {
	s.Reset()
}

func (s *ImportedDataStorage) Make(size ...int) ImportedData {
	if len(size) > 1 {
		panic("ecs: ImportedData.Make: at most one block size")
	}
	if len(size) == 1 {
		n := size[0]
		if n <= 0 {
			panic("ecs: ImportedData.Make: block size must be positive")
		}
		block := s.ForgeBlock(n)
		index := block.GetIndex()
		s.compAccessComponent.Reserve(index + n)
		return s.entityAt(block)
	}
	id := s.ForgeId()
	index := id.GetIndex()
	s.compAccessComponent.Reserve(index + 1)
	*s.compAccessComponent.Item(index) = *new(other.AccessComponent)
	return s.entityAt(id)
}

func (s *ImportedDataStorage) entityAt(id ecs.Id) ImportedData {
	e := ImportedData{}
	e.Id = id
	e._store = s
	index := id.GetIndex()
	e.Data = s.compAccessComponent.Item(index)
	return e
}

func (s *ImportedDataStorage) Enum() func(yield func(ImportedData) bool) {
	return func(yield func(ImportedData) bool) {
		for id := range s.EntityIds() {
			if !yield(s.entityAt(id)) {
				return
			}
		}
	}
}

func (s *ImportedDataStorage) Len() int {
	return int(s.EntitiesCount())
}

func (s *ImportedDataStorage) Each(fn func(ImportedData)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type ImportedDataStorageI interface {
	AsImportedData(id ecs.Id) (ImportedData, bool)
	ReleaseId(id ecs.Id) bool
}
type ImportedDataRef struct {
	Id    ecs.Id
	store *ImportedDataStorage
}

func (e ImportedData) Ref() ImportedDataRef {
	return ImportedDataRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r ImportedDataRef) ecsStore() *ImportedDataStorage {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*ImportedDataStorage)
	return s
}

func (r ImportedDataRef) Get() (ImportedData, bool) {
	if s := r.store; s != nil {
		return s.load(r.Id)
	}
	return r.getRegistered()
}

func (r ImportedDataRef) getRegistered() (ImportedData, bool) {
	s := r.ecsStore()
	if s != nil {
		return s.load(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(ImportedDataStorageI); ok {
		return s.AsImportedData(r.Id)
	}
	return ImportedData{}, false
}

func (r ImportedDataRef) Release() bool {
	if s := r.store; s != nil {
		return s.release(r.Id)
	}
	return r.releaseRegistered()
}

func (r ImportedDataRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s != nil {
		return s.release(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(ImportedDataStorageI); ok {
		return s.ReleaseId(r.Id)
	}
	return false
}

func (ImportedData) EcsLoad(id ecs.Id) (ImportedData, bool) {
	return ImportedDataRef{
		Id: id,
	}.Get()
}

func (ImportedData) EcsRelease(id ecs.Id) bool {
	return ImportedDataRef{
		Id: id,
	}.Release()
}

func (ImportedData) EcsHeldBy(s any) bool {
	_, ok := s.(ImportedDataStorageI)
	return ok
}

func (s *ImportedDataStorage) AsImportedData(id ecs.Id) (ImportedData, bool) {
	return s.load(id)
}

func (s *ImportedDataStorage) ReleaseId(id ecs.Id) bool {
	return s.release(id)
}

func (s *ImportedDataStorage) load(id ecs.Id) (ImportedData, bool) {
	if !s.BaseStorage.IsCurrent(id) {
		return ImportedData{}, false
	}
	return s.entityAt(id), true
}

func (s *ImportedDataStorage) release(id ecs.Id) bool {
	n := s.BaseStorage.FreeEntity(id)
	if n == 0 {
		return false
	}
	index := id.GetIndex()
	for i := index; i < index+n; i++ {
		*s.compAccessComponent.Item(i) = *new(other.AccessComponent)
	}
	return true
}

func (s *ImportedDataStorage) Free(e ImportedData) bool {
	return s.release(e.Id)
}

func (s *ImportedDataStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *ImportedDataStorage) EcsPack(filter *ecs.SaveFilter) {
	filter.Bind(s.BaseStorage)
}

func (s *ImportedDataStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	if filter == nil {
		filter = ecs.NewSaveFilter()
	}
	s.EcsPack(filter)
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	saved := make([]ecs.Id, len(ids))
	for j, id := range ids {
		saved[j] = filter.Id(id)
	}
	if err := w.Encode(saved); err != nil {
		return err
	}
	if err := w.Encode(s.SavedBlocks()); err != nil {
		return err
	}
	return nil
}

func (s *ImportedDataStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *ImportedDataStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	commit, err := s.EcsLoadPrepare(w, remap)
	if err != nil {
		return err
	}
	commit()
	return nil
}

func (s *ImportedDataStorage) EcsLoadPrepare(w ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return s.EcsLoadPrepareNamed(w, remap, ecs.SaveStorage{})
}

func (s *ImportedDataStorage) EcsLoadPrepareNamed(w ecs.Decoder, remap *ecs.IdRemap, saved ecs.SaveStorage) (func(), error) {
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return nil, err
	}
	var blocks []int
	if err := w.Decode(&blocks); err != nil {
		return nil, err
	}
	restored, err := s.BaseStorage.PrepareRestore(ids, blocks)
	if err != nil {
		return nil, err
	}
	return func() {
		s.Reset()
		s.BaseStorage.CommitRestore(restored)
		for _, id := range ids {
			index := id.GetIndex()
			s.compAccessComponent.Reserve(index + 1)
		}
	}, nil
}

func (s *ImportedDataStorage) Reset() {
	s.FreeAll()
	s.compAccessComponent.Clear()
}

var _KnobType = ecs.TypeId{
	Name:    "gone.test/demo.Knob",
	Version: 2,
}
var Knob_Type = &_KnobType
var _KnobDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Knob",
	Kind:    ecs.KindArchetype,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "Pos",
		Type:  "*other.Pos",
		Flags: 4,
	}, {
		Name:  "Label",
		Type:  "*FancyLabel",
		Flags: 0,
	}, {
		Name:  "Power",
		Type:  "*other.Data",
		Flags: 4,
	}},
	Base: "gone.test/demo/other.Gadget",
}

func (s *KnobStorage) EcsDesc() *ecs.TypeDesc {
	return _KnobDesc
}

func (e Knob) EcsFields() []any {
	return []any{e.Pos, e.Label, e.Power}
}

type KnobStorage struct {
	*ecs.BaseStorage
	world          ecs.WorldT
	compPos        ecs.ComponentStorage[other.Pos]
	compFancyLabel ecs.ComponentStorage[FancyLabel]
	compData       ecs.ComponentStorage[other.Data]
}

func NewKnobStorage() *KnobStorage {
	s := &KnobStorage{}
	s.initBase()
	return s
}

func (s *KnobStorage) initBase() {
	if _KnobType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_KnobType.Id, s.world)
		s.BaseStorage = &b
	}
}

func (s *KnobStorage) TypeName() string {
	return _KnobType.Name
}

func (s *KnobStorage) SetWorld(world ecs.WorldT) {
	if s.BaseStorage != nil && s.world != world {
		ecs.UnregisterStorage(s.world, s.TypeId(), s)
	}
	s.world = world
	s.initBase()
	s.BaseStorage.SetWorld(world)
	ecs.RegisterStorage(world, s)
}

func (s *KnobStorage) Version() int {
	return _KnobDesc.Version
}

func (s *KnobStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       s.TypeName(),
		Version:    s.Version(),
		Hash:       s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo/other.Pos", "gone.test/demo.FancyLabel", "gone.test/demo/other.Data"},
	}
}

func (s *KnobStorage) ClearAll() {
	s.Reset()
}

func (s *KnobStorage) Make(size ...int) Knob {
	if len(size) > 1 {
		panic("ecs: Knob.Make: at most one block size")
	}
	if len(size) == 1 {
		n := size[0]
		if n <= 0 {
			panic("ecs: Knob.Make: block size must be positive")
		}
		block := s.ForgeBlock(n)
		index := block.GetIndex()
		s.compPos.Reserve(index + n)
		s.compFancyLabel.Reserve(index + n)
		s.compData.Reserve(index + n)
		return s.entityAt(block)
	}
	id := s.ForgeId()
	index := id.GetIndex()
	s.compPos.Reserve(index + 1)
	*s.compPos.Item(index) = *new(other.Pos)
	s.compFancyLabel.Reserve(index + 1)
	*s.compFancyLabel.Item(index) = *new(FancyLabel)
	s.compData.Reserve(index + 1)
	*s.compData.Item(index) = *new(other.Data)
	return s.entityAt(id)
}

func (s *KnobStorage) entityAt(id ecs.Id) Knob {
	e := Knob{}
	e.Id = id
	e._store = s
	index := id.GetIndex()
	e.Pos = s.compPos.Item(index)
	e.Label = s.compFancyLabel.Item(index)
	e.Power = s.compData.Item(index)
	e.Gadget.Label = &e.Label.BigLabel
	e.Gadget.Widget.Label = &e.Label.BigLabel.Label
	return e
}

func (s *KnobStorage) Enum() func(yield func(Knob) bool) {
	return func(yield func(Knob) bool) {
		for id := range s.EntityIds() {
			if !yield(s.entityAt(id)) {
				return
			}
		}
	}
}

func (s *KnobStorage) Len() int {
	return int(s.EntitiesCount())
}

func (s *KnobStorage) Each(fn func(Knob)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type KnobStorageI interface {
	other.GadgetStorageI
	AsKnob(id ecs.Id) (Knob, bool)
	ReleaseId(id ecs.Id) bool
}
type KnobRef struct {
	Id    ecs.Id
	store *KnobStorage
}

func (e Knob) Ref() KnobRef {
	return KnobRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r KnobRef) ecsStore() *KnobStorage {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*KnobStorage)
	return s
}

func (r KnobRef) Get() (Knob, bool) {
	if s := r.store; s != nil {
		return s.load(r.Id)
	}
	return r.getRegistered()
}

func (r KnobRef) getRegistered() (Knob, bool) {
	s := r.ecsStore()
	if s != nil {
		return s.load(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(KnobStorageI); ok {
		return s.AsKnob(r.Id)
	}
	return Knob{}, false
}

func (r KnobRef) Release() bool {
	if s := r.store; s != nil {
		return s.release(r.Id)
	}
	return r.releaseRegistered()
}

func (r KnobRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s != nil {
		return s.release(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(KnobStorageI); ok {
		return s.ReleaseId(r.Id)
	}
	return false
}

func (r KnobRef) GadgetRef() other.GadgetRef {
	return other.GadgetRef{
		Id: r.Id,
	}
}

func (r KnobRef) WidgetRef() other.WidgetRef {
	return other.WidgetRef{
		Id: r.Id,
	}
}

func (Knob) EcsLoad(id ecs.Id) (Knob, bool) {
	return KnobRef{
		Id: id,
	}.Get()
}

func (Knob) EcsRelease(id ecs.Id) bool {
	return KnobRef{
		Id: id,
	}.Release()
}

func (Knob) EcsHeldBy(s any) bool {
	_, ok := s.(KnobStorageI)
	return ok
}

func KnobRefOf(id ecs.Id) (KnobRef, bool) {
	if id.IsNull() || id.GetType() != _KnobType.Id {
		return KnobRef{}, false
	}
	return KnobRef{
		Id: id,
	}, true
}

func (s *KnobStorage) AsKnob(id ecs.Id) (Knob, bool) {
	return s.load(id)
}

func (s *KnobStorage) AsGadget(id ecs.Id) (other.Gadget, bool) {
	e, ok := s.load(id)
	if !ok {
		return other.Gadget{}, false
	}
	return e.Gadget, true
}

func (s *KnobStorage) AsWidget(id ecs.Id) (other.Widget, bool) {
	e, ok := s.load(id)
	if !ok {
		return other.Widget{}, false
	}
	return e.Gadget.Widget, true
}

func (s *KnobStorage) ReleaseId(id ecs.Id) bool {
	return s.release(id)
}

func (s *KnobStorage) load(id ecs.Id) (Knob, bool) {
	if !s.BaseStorage.IsCurrent(id) {
		return Knob{}, false
	}
	return s.entityAt(id), true
}

func (s *KnobStorage) release(id ecs.Id) bool {
	n := s.BaseStorage.FreeEntity(id)
	if n == 0 {
		return false
	}
	index := id.GetIndex()
	for i := index; i < index+n; i++ {
		*s.compPos.Item(i) = *new(other.Pos)
		*s.compFancyLabel.Item(i) = *new(FancyLabel)
		*s.compData.Item(i) = *new(other.Data)
	}
	return true
}

func (s *KnobStorage) Free(e Knob) bool {
	return s.release(e.Id)
}

func (s *KnobStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *KnobStorage) EcsPack(filter *ecs.SaveFilter) {
	filter.Bind(s.BaseStorage)
}

func (s *KnobStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	if filter == nil {
		filter = ecs.NewSaveFilter()
	}
	s.EcsPack(filter)
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	saved := make([]ecs.Id, len(ids))
	for j, id := range ids {
		saved[j] = filter.Id(id)
	}
	if err := w.Encode(saved); err != nil {
		return err
	}
	if err := w.Encode(s.SavedBlocks()); err != nil {
		return err
	}
	vals0 := make([]other.PosDto, len(ids))
	for j, id := range ids {
		vals0[j] = s.compPos.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals0)
	if err := w.Encode(vals0); err != nil {
		return err
	}
	vals1 := make([]FancyLabelDto, len(ids))
	for j, id := range ids {
		vals1[j] = s.compFancyLabel.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals1)
	if err := w.Encode(vals1); err != nil {
		return err
	}
	vals2 := make([]other.DataDto, len(ids))
	for j, id := range ids {
		vals2[j] = s.compData.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals2)
	if err := w.Encode(vals2); err != nil {
		return err
	}
	return nil
}

func (s *KnobStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *KnobStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	commit, err := s.EcsLoadPrepare(w, remap)
	if err != nil {
		return err
	}
	commit()
	return nil
}

func (s *KnobStorage) EcsLoadPrepare(w ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return s.EcsLoadPrepareNamed(w, remap, ecs.SaveStorage{})
}

func (s *KnobStorage) EcsLoadPrepareNamed(w ecs.Decoder, remap *ecs.IdRemap, saved ecs.SaveStorage) (func(), error) {
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return nil, err
	}
	var blocks []int
	if err := w.Decode(&blocks); err != nil {
		return nil, err
	}
	all := len(saved.Components) == 0
	var vals0 []other.PosDto
	var vals1 []FancyLabelDto
	var vals2 []other.DataDto
	if all {
		if err := ecs.DecodeMigrated(w, "gone.test/demo/other.Pos", &vals0); err != nil {
			return nil, err
		}
		if len(vals0) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals0)
		if err := ecs.DecodeMigrated(w, "gone.test/demo.FancyLabel", &vals1); err != nil {
			return nil, err
		}
		if len(vals1) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals1)
		if err := ecs.DecodeMigrated(w, "gone.test/demo/other.Data", &vals2); err != nil {
			return nil, err
		}
		if len(vals2) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals2)
	} else {
		present0 := false
		present1 := false
		present2 := false
		for _, name := range saved.Components {
			switch name {
			case "gone.test/demo/other.Pos":
				present0 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo/other.Pos", &vals0); err != nil {
					return nil, err
				}
				if len(vals0) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals0)
			case "gone.test/demo.FancyLabel":
				present1 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.FancyLabel", &vals1); err != nil {
					return nil, err
				}
				if len(vals1) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals1)
			case "gone.test/demo/other.Data":
				present2 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo/other.Data", &vals2); err != nil {
					return nil, err
				}
				if len(vals2) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals2)
			default:
				if err := ecs.SkipMigrated(w, name); err != nil {
					return nil, err
				}
			}
		}
		if !present0 {
			vals0 = make([]other.PosDto, len(ids))
		}
		if !present1 {
			vals1 = make([]FancyLabelDto, len(ids))
		}
		if !present2 {
			vals2 = make([]other.DataDto, len(ids))
		}
	}
	restored, err := s.BaseStorage.PrepareRestore(ids, blocks)
	if err != nil {
		return nil, err
	}
	return func() {
		s.Reset()
		s.BaseStorage.CommitRestore(restored)
		for i, id := range ids {
			index := id.GetIndex()
			s.compPos.Reserve(index + 1)
			s.compPos.Item(index).FromDto(vals0[i])
			s.compFancyLabel.Reserve(index + 1)
			s.compFancyLabel.Item(index).FromDto(vals1[i])
			s.compData.Reserve(index + 1)
			s.compData.Item(index).FromDto(vals2[i])
		}
	}, nil
}

func (s *KnobStorage) Reset() {
	s.FreeAll()
	s.compPos.Clear()
	s.compFancyLabel.Clear()
	s.compData.Clear()
}

var _LinkerType = ecs.TypeId{
	Name:    "gone.test/demo.Linker",
	Version: 3,
}
var Linker_Type = &_LinkerType
var _LinkerDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Linker",
	Kind:    ecs.KindArchetype,
	Version: 3,
	Fields: []ecs.FieldDesc{{
		Name:  "Link",
		Type:  "*DemoLink",
		Flags: 4,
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
	s := &LinkerStorage{}
	s.initBase()
	return s
}

func (s *LinkerStorage) initBase() {
	if _LinkerType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_LinkerType.Id, s.world)
		s.BaseStorage = &b
	}
}

func (s *LinkerStorage) TypeName() string {
	return _LinkerType.Name
}

func (s *LinkerStorage) SetWorld(world ecs.WorldT) {
	if s.BaseStorage != nil && s.world != world {
		ecs.UnregisterStorage(s.world, s.TypeId(), s)
	}
	s.world = world
	s.initBase()
	s.BaseStorage.SetWorld(world)
	ecs.RegisterStorage(world, s)
}

func (s *LinkerStorage) Version() int {
	return _LinkerDesc.Version
}

func (s *LinkerStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       s.TypeName(),
		Version:    s.Version(),
		Hash:       s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.DemoLink"},
	}
}

func (s *LinkerStorage) ClearAll() {
	s.Reset()
}

func (s *LinkerStorage) Make(size ...int) Linker {
	if len(size) > 1 {
		panic("ecs: Linker.Make: at most one block size")
	}
	if len(size) == 1 {
		n := size[0]
		if n <= 0 {
			panic("ecs: Linker.Make: block size must be positive")
		}
		block := s.ForgeBlock(n)
		index := block.GetIndex()
		s.compDemoLink.Reserve(index + n)
		return s.entityAt(block)
	}
	id := s.ForgeId()
	index := id.GetIndex()
	s.compDemoLink.Reserve(index + 1)
	*s.compDemoLink.Item(index) = *new(DemoLink)
	return s.entityAt(id)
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
	return int(s.EntitiesCount())
}

func (s *LinkerStorage) Each(fn func(Linker)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type LinkerStorageI interface {
	AsLinker(id ecs.Id) (Linker, bool)
	ReleaseId(id ecs.Id) bool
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
	if s := r.store; s != nil {
		return s.load(r.Id)
	}
	return r.getRegistered()
}

func (r LinkerRef) getRegistered() (Linker, bool) {
	s := r.ecsStore()
	if s != nil {
		return s.load(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(LinkerStorageI); ok {
		return s.AsLinker(r.Id)
	}
	return Linker{}, false
}

func (r LinkerRef) Release() bool {
	if s := r.store; s != nil {
		return s.release(r.Id)
	}
	return r.releaseRegistered()
}

func (r LinkerRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s != nil {
		return s.release(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(LinkerStorageI); ok {
		return s.ReleaseId(r.Id)
	}
	return false
}

func (Linker) EcsLoad(id ecs.Id) (Linker, bool) {
	return LinkerRef{
		Id: id,
	}.Get()
}

func (Linker) EcsRelease(id ecs.Id) bool {
	return LinkerRef{
		Id: id,
	}.Release()
}

func (Linker) EcsHeldBy(s any) bool {
	_, ok := s.(LinkerStorageI)
	return ok
}

func (s *LinkerStorage) AsLinker(id ecs.Id) (Linker, bool) {
	return s.load(id)
}

func (s *LinkerStorage) ReleaseId(id ecs.Id) bool {
	return s.release(id)
}

func (s *LinkerStorage) load(id ecs.Id) (Linker, bool) {
	if !s.BaseStorage.IsCurrent(id) {
		return Linker{}, false
	}
	return s.entityAt(id), true
}

func (s *LinkerStorage) release(id ecs.Id) bool {
	n := s.BaseStorage.FreeEntity(id)
	if n == 0 {
		return false
	}
	index := id.GetIndex()
	for i := index; i < index+n; i++ {
		*s.compDemoLink.Item(i) = *new(DemoLink)
	}
	return true
}

func (s *LinkerStorage) Free(e Linker) bool {
	return s.release(e.Id)
}

func (s *LinkerStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *LinkerStorage) EcsPack(filter *ecs.SaveFilter) {
	filter.Bind(s.BaseStorage)
}

func (s *LinkerStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	if filter == nil {
		filter = ecs.NewSaveFilter()
	}
	s.EcsPack(filter)
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	saved := make([]ecs.Id, len(ids))
	for j, id := range ids {
		saved[j] = filter.Id(id)
	}
	if err := w.Encode(saved); err != nil {
		return err
	}
	if err := w.Encode(s.SavedBlocks()); err != nil {
		return err
	}
	vals0 := make([]DemoLinkDto, len(ids))
	for j, id := range ids {
		vals0[j] = s.compDemoLink.Item(id.GetIndex()).Dto()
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
	commit, err := s.EcsLoadPrepare(w, remap)
	if err != nil {
		return err
	}
	commit()
	return nil
}

func (s *LinkerStorage) EcsLoadPrepare(w ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return s.EcsLoadPrepareNamed(w, remap, ecs.SaveStorage{})
}

func (s *LinkerStorage) EcsLoadPrepareNamed(w ecs.Decoder, remap *ecs.IdRemap, saved ecs.SaveStorage) (func(), error) {
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return nil, err
	}
	var blocks []int
	if err := w.Decode(&blocks); err != nil {
		return nil, err
	}
	all := len(saved.Components) == 0
	var vals0 []DemoLinkDto
	if all {
		if err := ecs.DecodeMigrated(w, "gone.test/demo.DemoLink", &vals0); err != nil {
			return nil, err
		}
		if len(vals0) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals0)
	} else {
		present0 := false
		for _, name := range saved.Components {
			switch name {
			case "gone.test/demo.DemoLink":
				present0 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.DemoLink", &vals0); err != nil {
					return nil, err
				}
				if len(vals0) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals0)
			default:
				if err := ecs.SkipMigrated(w, name); err != nil {
					return nil, err
				}
			}
		}
		if !present0 {
			vals0 = make([]DemoLinkDto, len(ids))
		}
	}
	restored, err := s.BaseStorage.PrepareRestore(ids, blocks)
	if err != nil {
		return nil, err
	}
	return func() {
		s.Reset()
		s.BaseStorage.CommitRestore(restored)
		for i, id := range ids {
			index := id.GetIndex()
			s.compDemoLink.Reserve(index + 1)
			s.compDemoLink.Item(index).FromDto(vals0[i])
		}
	}, nil
}

func (s *LinkerStorage) Reset() {
	s.FreeAll()
	s.compDemoLink.Clear()
}

var _OverlayType = ecs.TypeId{
	Name:    "gone.test/demo.Overlay",
	Version: 1,
}
var Overlay_Type = &_OverlayType
var _OverlayDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Overlay",
	Kind:    ecs.KindArchetype,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "Data",
		Type:  "*DemoComponent",
		Flags: 4,
	}},
}

func (s *OverlayStorage) EcsDesc() *ecs.TypeDesc {
	return _OverlayDesc
}

func (e Overlay) EcsFields() []any {
	return []any{e.Data}
}

type OverlayStorage struct {
	*ecs.BaseStorage
	world             ecs.WorldT
	compDemoComponent ecs.ComponentStorage[DemoComponent]
}

func NewOverlayStorage() *OverlayStorage {
	s := &OverlayStorage{}
	s.initBase()
	return s
}

func (s *OverlayStorage) initBase() {
	if _OverlayType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_OverlayType.Id, s.world)
		s.BaseStorage = &b
		s.compDemoComponent.SetRare(2)
	}
}

func (s *OverlayStorage) TypeName() string {
	return _OverlayType.Name
}

func (s *OverlayStorage) SetWorld(world ecs.WorldT) {
	if s.BaseStorage != nil && s.world != world {
		ecs.UnregisterStorage(s.world, s.TypeId(), s)
	}
	s.world = world
	s.initBase()
	s.BaseStorage.SetWorld(world)
	ecs.RegisterStorage(world, s)
}

func (s *OverlayStorage) Version() int {
	return _OverlayDesc.Version
}

func (s *OverlayStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       s.TypeName(),
		Version:    s.Version(),
		Hash:       s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.DemoComponent"},
	}
}

func (s *OverlayStorage) ClearAll() {
	s.Reset()
}

func (s *OverlayStorage) Make(size ...int) Overlay {
	if len(size) > 1 {
		panic("ecs: Overlay.Make: at most one block size")
	}
	if len(size) == 1 {
		n := size[0]
		if n <= 0 {
			panic("ecs: Overlay.Make: block size must be positive")
		}
		block := s.ForgeBlock(n)
		index := block.GetIndex()
		s.compDemoComponent.Reserve(index + n)
		return s.entityAt(block)
	}
	id := s.ForgeId()
	index := id.GetIndex()
	s.compDemoComponent.Reserve(index + 1)
	*s.compDemoComponent.Item(index) = *new(DemoComponent)
	return s.entityAt(id)
}

func (s *OverlayStorage) entityAt(id ecs.Id) Overlay {
	e := Overlay{}
	e.Id = id
	e._store = s
	index := id.GetIndex()
	e.Data = s.compDemoComponent.Item(index)
	return e
}

func (s *OverlayStorage) Enum() func(yield func(Overlay) bool) {
	return func(yield func(Overlay) bool) {
		for id := range s.EntityIds() {
			if !yield(s.entityAt(id)) {
				return
			}
		}
	}
}

func (s *OverlayStorage) Len() int {
	return int(s.EntitiesCount())
}

func (s *OverlayStorage) Each(fn func(Overlay)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type OverlayStorageI interface {
	AsOverlay(id ecs.Id) (Overlay, bool)
	ReleaseId(id ecs.Id) bool
}
type OverlayRef struct {
	Id    ecs.Id
	store *OverlayStorage
}

func (e Overlay) Ref() OverlayRef {
	return OverlayRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r OverlayRef) ecsStore() *OverlayStorage {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*OverlayStorage)
	return s
}

func (r OverlayRef) Get() (Overlay, bool) {
	if s := r.store; s != nil {
		return s.load(r.Id)
	}
	return r.getRegistered()
}

func (r OverlayRef) getRegistered() (Overlay, bool) {
	s := r.ecsStore()
	if s != nil {
		return s.load(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(OverlayStorageI); ok {
		return s.AsOverlay(r.Id)
	}
	return Overlay{}, false
}

func (r OverlayRef) Release() bool {
	if s := r.store; s != nil {
		return s.release(r.Id)
	}
	return r.releaseRegistered()
}

func (r OverlayRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s != nil {
		return s.release(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(OverlayStorageI); ok {
		return s.ReleaseId(r.Id)
	}
	return false
}

func (Overlay) EcsLoad(id ecs.Id) (Overlay, bool) {
	return OverlayRef{
		Id: id,
	}.Get()
}

func (Overlay) EcsRelease(id ecs.Id) bool {
	return OverlayRef{
		Id: id,
	}.Release()
}

func (Overlay) EcsHeldBy(s any) bool {
	_, ok := s.(OverlayStorageI)
	return ok
}

func (s *OverlayStorage) AsOverlay(id ecs.Id) (Overlay, bool) {
	return s.load(id)
}

func (s *OverlayStorage) ReleaseId(id ecs.Id) bool {
	return s.release(id)
}

func (s *OverlayStorage) load(id ecs.Id) (Overlay, bool) {
	if !s.BaseStorage.IsCurrent(id) {
		return Overlay{}, false
	}
	return s.entityAt(id), true
}

func (s *OverlayStorage) release(id ecs.Id) bool {
	n := s.BaseStorage.FreeEntity(id)
	if n == 0 {
		return false
	}
	index := id.GetIndex()
	for i := index; i < index+n; i++ {
		*s.compDemoComponent.Item(i) = *new(DemoComponent)
	}
	return true
}

func (s *OverlayStorage) Free(e Overlay) bool {
	return s.release(e.Id)
}

func (s *OverlayStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *OverlayStorage) EcsPack(filter *ecs.SaveFilter) {
	filter.Bind(s.BaseStorage)
}

func (s *OverlayStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	if filter == nil {
		filter = ecs.NewSaveFilter()
	}
	s.EcsPack(filter)
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	saved := make([]ecs.Id, len(ids))
	for j, id := range ids {
		saved[j] = filter.Id(id)
	}
	if err := w.Encode(saved); err != nil {
		return err
	}
	if err := w.Encode(s.SavedBlocks()); err != nil {
		return err
	}
	vals0 := make([]DemoComponentDto, len(ids))
	for j, id := range ids {
		vals0[j] = s.compDemoComponent.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals0)
	if err := w.Encode(vals0); err != nil {
		return err
	}
	return nil
}

func (s *OverlayStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *OverlayStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	commit, err := s.EcsLoadPrepare(w, remap)
	if err != nil {
		return err
	}
	commit()
	return nil
}

func (s *OverlayStorage) EcsLoadPrepare(w ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return s.EcsLoadPrepareNamed(w, remap, ecs.SaveStorage{})
}

func (s *OverlayStorage) EcsLoadPrepareNamed(w ecs.Decoder, remap *ecs.IdRemap, saved ecs.SaveStorage) (func(), error) {
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return nil, err
	}
	var blocks []int
	if err := w.Decode(&blocks); err != nil {
		return nil, err
	}
	all := len(saved.Components) == 0
	var vals0 []DemoComponentDto
	if all {
		if err := ecs.DecodeMigrated(w, "gone.test/demo.DemoComponent", &vals0); err != nil {
			return nil, err
		}
		if len(vals0) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals0)
	} else {
		present0 := false
		for _, name := range saved.Components {
			switch name {
			case "gone.test/demo.DemoComponent":
				present0 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.DemoComponent", &vals0); err != nil {
					return nil, err
				}
				if len(vals0) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals0)
			default:
				if err := ecs.SkipMigrated(w, name); err != nil {
					return nil, err
				}
			}
		}
		if !present0 {
			vals0 = make([]DemoComponentDto, len(ids))
		}
	}
	restored, err := s.BaseStorage.PrepareRestore(ids, blocks)
	if err != nil {
		return nil, err
	}
	return func() {
		s.Reset()
		s.BaseStorage.CommitRestore(restored)
		for i, id := range ids {
			index := id.GetIndex()
			s.compDemoComponent.Reserve(index + 1)
			s.compDemoComponent.Item(index).FromDto(vals0[i])
		}
	}, nil
}

func (s *OverlayStorage) Reset() {
	s.FreeAll()
	s.compDemoComponent.Clear()
}

var _PairEntityType = ecs.TypeId{
	Name:    "gone.test/demo.PairEntity",
	Version: 1,
}
var PairEntity_Type = &_PairEntityType
var _PairEntityDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.PairEntity",
	Kind:    ecs.KindArchetype,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "A",
		Type:  "*PairA",
		Flags: 4,
	}, {
		Name:  "B",
		Type:  "*PairB",
		Flags: 4,
	}},
}

func (s *PairEntityStorage) EcsDesc() *ecs.TypeDesc {
	return _PairEntityDesc
}

func (e PairEntity) EcsFields() []any {
	return []any{e.A, e.B}
}

type PairEntityStorage struct {
	*ecs.BaseStorage
	world     ecs.WorldT
	compPairA ecs.ComponentStorage[PairA]
	compPairB ecs.ComponentStorage[PairB]
}

func NewPairEntityStorage() *PairEntityStorage {
	s := &PairEntityStorage{}
	s.initBase()
	return s
}

func (s *PairEntityStorage) initBase() {
	if _PairEntityType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_PairEntityType.Id, s.world)
		s.BaseStorage = &b
	}
}

func (s *PairEntityStorage) TypeName() string {
	return _PairEntityType.Name
}

func (s *PairEntityStorage) SetWorld(world ecs.WorldT) {
	if s.BaseStorage != nil && s.world != world {
		ecs.UnregisterStorage(s.world, s.TypeId(), s)
	}
	s.world = world
	s.initBase()
	s.BaseStorage.SetWorld(world)
	ecs.RegisterStorage(world, s)
}

func (s *PairEntityStorage) Version() int {
	return _PairEntityDesc.Version
}

func (s *PairEntityStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       s.TypeName(),
		Version:    s.Version(),
		Hash:       s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.PairA", "gone.test/demo.PairB"},
	}
}

func (s *PairEntityStorage) ClearAll() {
	s.Reset()
}

func (s *PairEntityStorage) Make(size ...int) PairEntity {
	if len(size) > 1 {
		panic("ecs: PairEntity.Make: at most one block size")
	}
	if len(size) == 1 {
		n := size[0]
		if n <= 0 {
			panic("ecs: PairEntity.Make: block size must be positive")
		}
		block := s.ForgeBlock(n)
		index := block.GetIndex()
		s.compPairA.Reserve(index + n)
		s.compPairB.Reserve(index + n)
		return s.entityAt(block)
	}
	id := s.ForgeId()
	index := id.GetIndex()
	s.compPairA.Reserve(index + 1)
	*s.compPairA.Item(index) = *new(PairA)
	s.compPairB.Reserve(index + 1)
	*s.compPairB.Item(index) = *new(PairB)
	return s.entityAt(id)
}

func (s *PairEntityStorage) entityAt(id ecs.Id) PairEntity {
	e := PairEntity{}
	e.Id = id
	e._store = s
	index := id.GetIndex()
	e.A = s.compPairA.Item(index)
	e.B = s.compPairB.Item(index)
	return e
}

func (s *PairEntityStorage) Enum() func(yield func(PairEntity) bool) {
	return func(yield func(PairEntity) bool) {
		for id := range s.EntityIds() {
			if !yield(s.entityAt(id)) {
				return
			}
		}
	}
}

func (s *PairEntityStorage) Len() int {
	return int(s.EntitiesCount())
}

func (s *PairEntityStorage) Each(fn func(PairEntity)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type PairEntityStorageI interface {
	AsPairEntity(id ecs.Id) (PairEntity, bool)
	ReleaseId(id ecs.Id) bool
}
type PairEntityRef struct {
	Id    ecs.Id
	store *PairEntityStorage
}

func (e PairEntity) Ref() PairEntityRef {
	return PairEntityRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r PairEntityRef) ecsStore() *PairEntityStorage {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*PairEntityStorage)
	return s
}

func (r PairEntityRef) Get() (PairEntity, bool) {
	if s := r.store; s != nil {
		return s.load(r.Id)
	}
	return r.getRegistered()
}

func (r PairEntityRef) getRegistered() (PairEntity, bool) {
	s := r.ecsStore()
	if s != nil {
		return s.load(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(PairEntityStorageI); ok {
		return s.AsPairEntity(r.Id)
	}
	return PairEntity{}, false
}

func (r PairEntityRef) Release() bool {
	if s := r.store; s != nil {
		return s.release(r.Id)
	}
	return r.releaseRegistered()
}

func (r PairEntityRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s != nil {
		return s.release(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(PairEntityStorageI); ok {
		return s.ReleaseId(r.Id)
	}
	return false
}

func (PairEntity) EcsLoad(id ecs.Id) (PairEntity, bool) {
	return PairEntityRef{
		Id: id,
	}.Get()
}

func (PairEntity) EcsRelease(id ecs.Id) bool {
	return PairEntityRef{
		Id: id,
	}.Release()
}

func (PairEntity) EcsHeldBy(s any) bool {
	_, ok := s.(PairEntityStorageI)
	return ok
}

func (s *PairEntityStorage) AsPairEntity(id ecs.Id) (PairEntity, bool) {
	return s.load(id)
}

func (s *PairEntityStorage) ReleaseId(id ecs.Id) bool {
	return s.release(id)
}

func (s *PairEntityStorage) load(id ecs.Id) (PairEntity, bool) {
	if !s.BaseStorage.IsCurrent(id) {
		return PairEntity{}, false
	}
	return s.entityAt(id), true
}

func (s *PairEntityStorage) release(id ecs.Id) bool {
	n := s.BaseStorage.FreeEntity(id)
	if n == 0 {
		return false
	}
	index := id.GetIndex()
	for i := index; i < index+n; i++ {
		*s.compPairA.Item(i) = *new(PairA)
		*s.compPairB.Item(i) = *new(PairB)
	}
	return true
}

func (s *PairEntityStorage) Free(e PairEntity) bool {
	return s.release(e.Id)
}

func (s *PairEntityStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *PairEntityStorage) EcsPack(filter *ecs.SaveFilter) {
	filter.Bind(s.BaseStorage)
}

func (s *PairEntityStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	if filter == nil {
		filter = ecs.NewSaveFilter()
	}
	s.EcsPack(filter)
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	saved := make([]ecs.Id, len(ids))
	for j, id := range ids {
		saved[j] = filter.Id(id)
	}
	if err := w.Encode(saved); err != nil {
		return err
	}
	if err := w.Encode(s.SavedBlocks()); err != nil {
		return err
	}
	vals0 := make([]PairADto, len(ids))
	for j, id := range ids {
		vals0[j] = s.compPairA.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals0)
	if err := w.Encode(vals0); err != nil {
		return err
	}
	vals1 := make([]PairBDto, len(ids))
	for j, id := range ids {
		vals1[j] = s.compPairB.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals1)
	if err := w.Encode(vals1); err != nil {
		return err
	}
	return nil
}

func (s *PairEntityStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *PairEntityStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	commit, err := s.EcsLoadPrepare(w, remap)
	if err != nil {
		return err
	}
	commit()
	return nil
}

func (s *PairEntityStorage) EcsLoadPrepare(w ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return s.EcsLoadPrepareNamed(w, remap, ecs.SaveStorage{})
}

func (s *PairEntityStorage) EcsLoadPrepareNamed(w ecs.Decoder, remap *ecs.IdRemap, saved ecs.SaveStorage) (func(), error) {
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return nil, err
	}
	var blocks []int
	if err := w.Decode(&blocks); err != nil {
		return nil, err
	}
	all := len(saved.Components) == 0
	var vals0 []PairADto
	var vals1 []PairBDto
	if all {
		if err := ecs.DecodeMigrated(w, "gone.test/demo.PairA", &vals0); err != nil {
			return nil, err
		}
		if len(vals0) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals0)
		if err := ecs.DecodeMigrated(w, "gone.test/demo.PairB", &vals1); err != nil {
			return nil, err
		}
		if len(vals1) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals1)
	} else {
		present0 := false
		present1 := false
		for _, name := range saved.Components {
			switch name {
			case "gone.test/demo.PairA":
				present0 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.PairA", &vals0); err != nil {
					return nil, err
				}
				if len(vals0) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals0)
			case "gone.test/demo.PairB":
				present1 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.PairB", &vals1); err != nil {
					return nil, err
				}
				if len(vals1) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals1)
			default:
				if err := ecs.SkipMigrated(w, name); err != nil {
					return nil, err
				}
			}
		}
		if !present0 {
			vals0 = make([]PairADto, len(ids))
		}
		if !present1 {
			vals1 = make([]PairBDto, len(ids))
		}
	}
	restored, err := s.BaseStorage.PrepareRestore(ids, blocks)
	if err != nil {
		return nil, err
	}
	return func() {
		s.Reset()
		s.BaseStorage.CommitRestore(restored)
		for i, id := range ids {
			index := id.GetIndex()
			s.compPairA.Reserve(index + 1)
			s.compPairA.Item(index).FromDto(vals0[i])
			s.compPairB.Reserve(index + 1)
			s.compPairB.Item(index).FromDto(vals1[i])
		}
	}, nil
}

func (s *PairEntityStorage) Reset() {
	s.FreeAll()
	s.compPairA.Clear()
	s.compPairB.Clear()
}

var _PlainScreenType = ecs.TypeId{
	Name:    "gone.test/demo.PlainScreen",
	Version: 2,
}
var PlainScreen_Type = &_PlainScreenType
var _PlainScreenDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.PlainScreen",
	Kind:    ecs.KindArchetype,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "Layout",
		Type:  "*ScreenLayout",
		Flags: 4,
	}, {
		Name:  "View",
		Type:  "*ScreenView",
		Flags: 12,
	}, {
		Name:  "Model",
		Type:  "*ScreenModel",
		Flags: 0,
	}},
	Base: "gone.test/demo.Screen",
}

func (s *PlainScreenStorage) EcsDesc() *ecs.TypeDesc {
	return _PlainScreenDesc
}

func (e PlainScreen) EcsFields() []any {
	return []any{e.Layout, e.View, e.Model}
}

type PlainScreenStorage struct {
	*ecs.BaseStorage
	world            ecs.WorldT
	compScreenLayout ecs.ComponentStorage[ScreenLayout]
	compScreenView   ecs.ComponentStorage[ScreenView]
	compScreenModel  ecs.ComponentStorage[ScreenModel]
}

func NewPlainScreenStorage() *PlainScreenStorage {
	s := &PlainScreenStorage{}
	s.initBase()
	return s
}

func (s *PlainScreenStorage) initBase() {
	if _PlainScreenType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_PlainScreenType.Id, s.world)
		s.BaseStorage = &b
	}
}

func (s *PlainScreenStorage) TypeName() string {
	return _PlainScreenType.Name
}

func (s *PlainScreenStorage) SetWorld(world ecs.WorldT) {
	if s.BaseStorage != nil && s.world != world {
		ecs.UnregisterStorage(s.world, s.TypeId(), s)
	}
	s.world = world
	s.initBase()
	s.BaseStorage.SetWorld(world)
	ecs.RegisterStorage(world, s)
}

func (s *PlainScreenStorage) Version() int {
	return _PlainScreenDesc.Version
}

func (s *PlainScreenStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       s.TypeName(),
		Version:    s.Version(),
		Hash:       s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.ScreenLayout", "gone.test/demo.ScreenView", "gone.test/demo.ScreenModel"},
	}
}

func (s *PlainScreenStorage) ClearAll() {
	s.Reset()
}

func (s *PlainScreenStorage) Make(size ...int) PlainScreen {
	if len(size) > 1 {
		panic("ecs: PlainScreen.Make: at most one block size")
	}
	if len(size) == 1 {
		n := size[0]
		if n <= 0 {
			panic("ecs: PlainScreen.Make: block size must be positive")
		}
		block := s.ForgeBlock(n)
		index := block.GetIndex()
		s.compScreenLayout.Reserve(index + n)
		s.compScreenView.Reserve(index + n)
		s.compScreenModel.Reserve(index + n)
		return s.entityAt(block)
	}
	id := s.ForgeId()
	index := id.GetIndex()
	s.compScreenLayout.Reserve(index + 1)
	*s.compScreenLayout.Item(index) = *new(ScreenLayout)
	s.compScreenView.Reserve(index + 1)
	*s.compScreenView.Item(index) = *new(ScreenView)
	s.compScreenModel.Reserve(index + 1)
	*s.compScreenModel.Item(index) = *new(ScreenModel)
	return s.entityAt(id)
}

func (s *PlainScreenStorage) entityAt(id ecs.Id) PlainScreen {
	e := PlainScreen{}
	e.Id = id
	e._store = s
	index := id.GetIndex()
	e.Layout = s.compScreenLayout.Item(index)
	e.View = s.compScreenView.Item(index)
	e.Model = s.compScreenModel.Item(index)
	e.Screen._store = s
	e.Screen.Model = e.Model
	return e
}

func (s *PlainScreenStorage) Enum() func(yield func(PlainScreen) bool) {
	return func(yield func(PlainScreen) bool) {
		for id := range s.EntityIds() {
			if !yield(s.entityAt(id)) {
				return
			}
		}
	}
}

func (s *PlainScreenStorage) Len() int {
	return int(s.EntitiesCount())
}

func (s *PlainScreenStorage) Each(fn func(PlainScreen)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type PlainScreenStorageI interface {
	ScreenStorageI
	AsPlainScreen(id ecs.Id) (PlainScreen, bool)
	ReleaseId(id ecs.Id) bool
}
type PlainScreenRef struct {
	Id    ecs.Id
	store *PlainScreenStorage
}

func (e PlainScreen) Ref() PlainScreenRef {
	return PlainScreenRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r PlainScreenRef) ecsStore() *PlainScreenStorage {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*PlainScreenStorage)
	return s
}

func (r PlainScreenRef) Get() (PlainScreen, bool) {
	if s := r.store; s != nil {
		return s.load(r.Id)
	}
	return r.getRegistered()
}

func (r PlainScreenRef) getRegistered() (PlainScreen, bool) {
	s := r.ecsStore()
	if s != nil {
		return s.load(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(PlainScreenStorageI); ok {
		return s.AsPlainScreen(r.Id)
	}
	return PlainScreen{}, false
}

func (r PlainScreenRef) Release() bool {
	if s := r.store; s != nil {
		return s.release(r.Id)
	}
	return r.releaseRegistered()
}

func (r PlainScreenRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s != nil {
		return s.release(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(PlainScreenStorageI); ok {
		return s.ReleaseId(r.Id)
	}
	return false
}

func (r PlainScreenRef) ScreenRef() ScreenRef {
	out := ScreenRef{
		Id: r.Id,
	}
	if r.store != nil {
		out.store = r.store
	}
	return out
}

func (PlainScreen) EcsLoad(id ecs.Id) (PlainScreen, bool) {
	return PlainScreenRef{
		Id: id,
	}.Get()
}

func (PlainScreen) EcsRelease(id ecs.Id) bool {
	return PlainScreenRef{
		Id: id,
	}.Release()
}

func (PlainScreen) EcsHeldBy(s any) bool {
	_, ok := s.(PlainScreenStorageI)
	return ok
}

func PlainScreenRefOf(id ecs.Id) (PlainScreenRef, bool) {
	if id.IsNull() || id.GetType() != _PlainScreenType.Id {
		return PlainScreenRef{}, false
	}
	return PlainScreenRef{
		Id: id,
	}, true
}

func (s *PlainScreenStorage) AsPlainScreen(id ecs.Id) (PlainScreen, bool) {
	return s.load(id)
}

func (s *PlainScreenStorage) AsScreen(id ecs.Id) (Screen, bool) {
	e, ok := s.load(id)
	if !ok {
		return Screen{}, false
	}
	return e.Screen, true
}

func (s *PlainScreenStorage) ReleaseId(id ecs.Id) bool {
	return s.release(id)
}

func (s *PlainScreenStorage) load(id ecs.Id) (PlainScreen, bool) {
	if !s.BaseStorage.IsCurrent(id) {
		return PlainScreen{}, false
	}
	return s.entityAt(id), true
}

func (s *PlainScreenStorage) release(id ecs.Id) bool {
	n := s.BaseStorage.FreeEntity(id)
	if n == 0 {
		return false
	}
	index := id.GetIndex()
	for i := index; i < index+n; i++ {
		*s.compScreenLayout.Item(i) = *new(ScreenLayout)
		*s.compScreenView.Item(i) = *new(ScreenView)
		*s.compScreenModel.Item(i) = *new(ScreenModel)
	}
	return true
}

func (s *PlainScreenStorage) Free(e PlainScreen) bool {
	return s.release(e.Id)
}

func (s *PlainScreenStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *PlainScreenStorage) EcsPack(filter *ecs.SaveFilter) {
	filter.Bind(s.BaseStorage)
}

func (s *PlainScreenStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	if filter == nil {
		filter = ecs.NewSaveFilter()
	}
	s.EcsPack(filter)
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	saved := make([]ecs.Id, len(ids))
	for j, id := range ids {
		saved[j] = filter.Id(id)
	}
	if err := w.Encode(saved); err != nil {
		return err
	}
	if err := w.Encode(s.SavedBlocks()); err != nil {
		return err
	}
	vals0 := make([]ScreenLayoutDto, len(ids))
	for j, id := range ids {
		vals0[j] = s.compScreenLayout.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals0)
	if err := w.Encode(vals0); err != nil {
		return err
	}
	vals1 := make([]ScreenViewDto, len(ids))
	for j, id := range ids {
		vals1[j] = s.compScreenView.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals1)
	if err := w.Encode(vals1); err != nil {
		return err
	}
	vals2 := make([]ScreenModelDto, len(ids))
	for j, id := range ids {
		vals2[j] = s.compScreenModel.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals2)
	if err := w.Encode(vals2); err != nil {
		return err
	}
	return nil
}

func (s *PlainScreenStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *PlainScreenStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	commit, err := s.EcsLoadPrepare(w, remap)
	if err != nil {
		return err
	}
	commit()
	return nil
}

func (s *PlainScreenStorage) EcsLoadPrepare(w ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return s.EcsLoadPrepareNamed(w, remap, ecs.SaveStorage{})
}

func (s *PlainScreenStorage) EcsLoadPrepareNamed(w ecs.Decoder, remap *ecs.IdRemap, saved ecs.SaveStorage) (func(), error) {
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return nil, err
	}
	var blocks []int
	if err := w.Decode(&blocks); err != nil {
		return nil, err
	}
	all := len(saved.Components) == 0
	var vals0 []ScreenLayoutDto
	var vals1 []ScreenViewDto
	var vals2 []ScreenModelDto
	if all {
		if err := ecs.DecodeMigrated(w, "gone.test/demo.ScreenLayout", &vals0); err != nil {
			return nil, err
		}
		if len(vals0) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals0)
		if err := ecs.DecodeMigrated(w, "gone.test/demo.ScreenView", &vals1); err != nil {
			return nil, err
		}
		if len(vals1) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals1)
		if err := ecs.DecodeMigrated(w, "gone.test/demo.ScreenModel", &vals2); err != nil {
			return nil, err
		}
		if len(vals2) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals2)
	} else {
		present0 := false
		present1 := false
		present2 := false
		for _, name := range saved.Components {
			switch name {
			case "gone.test/demo.ScreenLayout":
				present0 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.ScreenLayout", &vals0); err != nil {
					return nil, err
				}
				if len(vals0) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals0)
			case "gone.test/demo.ScreenView":
				present1 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.ScreenView", &vals1); err != nil {
					return nil, err
				}
				if len(vals1) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals1)
			case "gone.test/demo.ScreenModel":
				present2 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.ScreenModel", &vals2); err != nil {
					return nil, err
				}
				if len(vals2) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals2)
			default:
				if err := ecs.SkipMigrated(w, name); err != nil {
					return nil, err
				}
			}
		}
		if !present0 {
			vals0 = make([]ScreenLayoutDto, len(ids))
		}
		if !present1 {
			vals1 = make([]ScreenViewDto, len(ids))
		}
		if !present2 {
			vals2 = make([]ScreenModelDto, len(ids))
		}
	}
	restored, err := s.BaseStorage.PrepareRestore(ids, blocks)
	if err != nil {
		return nil, err
	}
	return func() {
		s.Reset()
		s.BaseStorage.CommitRestore(restored)
		for i, id := range ids {
			index := id.GetIndex()
			s.compScreenLayout.Reserve(index + 1)
			s.compScreenLayout.Item(index).FromDto(vals0[i])
			s.compScreenView.Reserve(index + 1)
			s.compScreenView.Item(index).FromDto(vals1[i])
			s.compScreenModel.Reserve(index + 1)
			s.compScreenModel.Item(index).FromDto(vals2[i])
		}
	}, nil
}

func (s *PlainScreenStorage) Reset() {
	s.FreeAll()
	s.compScreenLayout.Clear()
	s.compScreenView.Clear()
	s.compScreenModel.Clear()
}

type ScreenStorageI interface {
	AsScreen(id ecs.Id) (Screen, bool)
	ReleaseId(id ecs.Id) bool
}
type ScreenRef struct {
	Id    ecs.Id
	store ScreenStorageI
}

func (e Screen) Ref() ScreenRef {
	return ScreenRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r ScreenRef) ecsStore() ScreenStorageI {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(ScreenStorageI)
	return s
}

func (r ScreenRef) Get() (Screen, bool) {
	if s := r.store; s != nil {
		return s.AsScreen(r.Id)
	}
	return r.getRegistered()
}

func (r ScreenRef) getRegistered() (Screen, bool) {
	s := r.ecsStore()
	if s == nil {
		return Screen{}, false
	}
	return s.AsScreen(r.Id)
}

func (r ScreenRef) Release() bool {
	if s := r.store; s != nil {
		return s.ReleaseId(r.Id)
	}
	return r.releaseRegistered()
}

func (r ScreenRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s == nil {
		return false
	}
	return s.ReleaseId(r.Id)
}

func (Screen) EcsLoad(id ecs.Id) (Screen, bool) {
	return ScreenRef{
		Id: id,
	}.Get()
}

func (Screen) EcsRelease(id ecs.Id) bool {
	return ScreenRef{
		Id: id,
	}.Release()
}

func (Screen) EcsHeldBy(s any) bool {
	_, ok := s.(ScreenStorageI)
	return ok
}

var _SubScreenType = ecs.TypeId{
	Name:    "gone.test/demo.SubScreen",
	Version: 2,
}
var SubScreen_Type = &_SubScreenType
var _SubScreenDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.SubScreen",
	Kind:    ecs.KindArchetype,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "Layout",
		Type:  "*ScreenLayout",
		Flags: 4,
	}, {
		Name:  "View",
		Type:  "*SubScreenView",
		Flags: 8,
	}, {
		Name:  "Model",
		Type:  "*SubScreenModel",
		Flags: 0,
	}},
	Base: "gone.test/demo.Screen",
}

func (s *SubScreenStorage) EcsDesc() *ecs.TypeDesc {
	return _SubScreenDesc
}

func (e SubScreen) EcsFields() []any {
	return []any{e.Layout, e.View, e.Model}
}

type SubScreenStorage struct {
	*ecs.BaseStorage
	world              ecs.WorldT
	compScreenLayout   ecs.ComponentStorage[ScreenLayout]
	compSubScreenView  ecs.ComponentStorage[SubScreenView]
	compSubScreenModel ecs.ComponentStorage[SubScreenModel]
}

func NewSubScreenStorage() *SubScreenStorage {
	s := &SubScreenStorage{}
	s.initBase()
	return s
}

func (s *SubScreenStorage) initBase() {
	if _SubScreenType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_SubScreenType.Id, s.world)
		s.BaseStorage = &b
	}
}

func (s *SubScreenStorage) TypeName() string {
	return _SubScreenType.Name
}

func (s *SubScreenStorage) SetWorld(world ecs.WorldT) {
	if s.BaseStorage != nil && s.world != world {
		ecs.UnregisterStorage(s.world, s.TypeId(), s)
	}
	s.world = world
	s.initBase()
	s.BaseStorage.SetWorld(world)
	ecs.RegisterStorage(world, s)
}

func (s *SubScreenStorage) Version() int {
	return _SubScreenDesc.Version
}

func (s *SubScreenStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       s.TypeName(),
		Version:    s.Version(),
		Hash:       s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.ScreenLayout", "gone.test/demo.SubScreenView", "gone.test/demo.SubScreenModel"},
	}
}

func (s *SubScreenStorage) ClearAll() {
	s.Reset()
}

func (s *SubScreenStorage) Make(size ...int) SubScreen {
	if len(size) > 1 {
		panic("ecs: SubScreen.Make: at most one block size")
	}
	if len(size) == 1 {
		n := size[0]
		if n <= 0 {
			panic("ecs: SubScreen.Make: block size must be positive")
		}
		block := s.ForgeBlock(n)
		index := block.GetIndex()
		s.compScreenLayout.Reserve(index + n)
		s.compSubScreenView.Reserve(index + n)
		s.compSubScreenModel.Reserve(index + n)
		return s.entityAt(block)
	}
	id := s.ForgeId()
	index := id.GetIndex()
	s.compScreenLayout.Reserve(index + 1)
	*s.compScreenLayout.Item(index) = *new(ScreenLayout)
	s.compSubScreenView.Reserve(index + 1)
	*s.compSubScreenView.Item(index) = *new(SubScreenView)
	s.compSubScreenModel.Reserve(index + 1)
	*s.compSubScreenModel.Item(index) = *new(SubScreenModel)
	return s.entityAt(id)
}

func (s *SubScreenStorage) entityAt(id ecs.Id) SubScreen {
	e := SubScreen{}
	e.Id = id
	e._store = s
	index := id.GetIndex()
	e.Layout = s.compScreenLayout.Item(index)
	e.View = s.compSubScreenView.Item(index)
	e.Model = s.compSubScreenModel.Item(index)
	e.Screen._store = s
	e.Screen.View = &e.View.ScreenView
	e.Screen.Model = &e.Model.ScreenModel
	return e
}

func (s *SubScreenStorage) Enum() func(yield func(SubScreen) bool) {
	return func(yield func(SubScreen) bool) {
		for id := range s.EntityIds() {
			if !yield(s.entityAt(id)) {
				return
			}
		}
	}
}

func (s *SubScreenStorage) Len() int {
	return int(s.EntitiesCount())
}

func (s *SubScreenStorage) Each(fn func(SubScreen)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type SubScreenStorageI interface {
	ScreenStorageI
	AsSubScreen(id ecs.Id) (SubScreen, bool)
	ReleaseId(id ecs.Id) bool
}
type SubScreenRef struct {
	Id    ecs.Id
	store SubScreenStorageI
}

func (e SubScreen) Ref() SubScreenRef {
	return SubScreenRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r SubScreenRef) ecsStore() SubScreenStorageI {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(SubScreenStorageI)
	return s
}

func (r SubScreenRef) Get() (SubScreen, bool) {
	if s := r.store; s != nil {
		return s.AsSubScreen(r.Id)
	}
	return r.getRegistered()
}

func (r SubScreenRef) getRegistered() (SubScreen, bool) {
	s := r.ecsStore()
	if s == nil {
		return SubScreen{}, false
	}
	return s.AsSubScreen(r.Id)
}

func (r SubScreenRef) Release() bool {
	if s := r.store; s != nil {
		return s.ReleaseId(r.Id)
	}
	return r.releaseRegistered()
}

func (r SubScreenRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s == nil {
		return false
	}
	return s.ReleaseId(r.Id)
}

func (r SubScreenRef) ScreenRef() ScreenRef {
	out := ScreenRef{
		Id: r.Id,
	}
	if r.store != nil {
		out.store = r.store
	}
	return out
}

func (SubScreen) EcsLoad(id ecs.Id) (SubScreen, bool) {
	return SubScreenRef{
		Id: id,
	}.Get()
}

func (SubScreen) EcsRelease(id ecs.Id) bool {
	return SubScreenRef{
		Id: id,
	}.Release()
}

func (SubScreen) EcsHeldBy(s any) bool {
	_, ok := s.(SubScreenStorageI)
	return ok
}

func SubScreenRefOf(id ecs.Id) (SubScreenRef, bool) {
	if id.IsNull() || id.GetType() != _SubScreenType.Id {
		return SubScreenRef{}, false
	}
	return SubScreenRef{
		Id: id,
	}, true
}

func (s *SubScreenStorage) AsSubScreen(id ecs.Id) (SubScreen, bool) {
	return s.load(id)
}

func (s *SubScreenStorage) AsScreen(id ecs.Id) (Screen, bool) {
	e, ok := s.load(id)
	if !ok {
		return Screen{}, false
	}
	return e.Screen, true
}

func (s *SubScreenStorage) ReleaseId(id ecs.Id) bool {
	return s.release(id)
}

func (s *SubScreenStorage) load(id ecs.Id) (SubScreen, bool) {
	if !s.BaseStorage.IsCurrent(id) {
		return SubScreen{}, false
	}
	return s.entityAt(id), true
}

func (s *SubScreenStorage) release(id ecs.Id) bool {
	n := s.BaseStorage.FreeEntity(id)
	if n == 0 {
		return false
	}
	index := id.GetIndex()
	for i := index; i < index+n; i++ {
		*s.compScreenLayout.Item(i) = *new(ScreenLayout)
		*s.compSubScreenView.Item(i) = *new(SubScreenView)
		*s.compSubScreenModel.Item(i) = *new(SubScreenModel)
	}
	return true
}

func (s *SubScreenStorage) Free(e SubScreen) bool {
	return s.release(e.Id)
}

func (s *SubScreenStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *SubScreenStorage) EcsPack(filter *ecs.SaveFilter) {
	filter.Bind(s.BaseStorage)
}

func (s *SubScreenStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	if filter == nil {
		filter = ecs.NewSaveFilter()
	}
	s.EcsPack(filter)
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	saved := make([]ecs.Id, len(ids))
	for j, id := range ids {
		saved[j] = filter.Id(id)
	}
	if err := w.Encode(saved); err != nil {
		return err
	}
	if err := w.Encode(s.SavedBlocks()); err != nil {
		return err
	}
	vals0 := make([]ScreenLayoutDto, len(ids))
	for j, id := range ids {
		vals0[j] = s.compScreenLayout.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals0)
	if err := w.Encode(vals0); err != nil {
		return err
	}
	vals1 := make([]SubScreenViewDto, len(ids))
	for j, id := range ids {
		vals1[j] = s.compSubScreenView.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals1)
	if err := w.Encode(vals1); err != nil {
		return err
	}
	vals2 := make([]SubScreenModelDto, len(ids))
	for j, id := range ids {
		vals2[j] = s.compSubScreenModel.Item(id.GetIndex()).Dto()
	}
	filter.Apply(&vals2)
	if err := w.Encode(vals2); err != nil {
		return err
	}
	return nil
}

func (s *SubScreenStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *SubScreenStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	commit, err := s.EcsLoadPrepare(w, remap)
	if err != nil {
		return err
	}
	commit()
	return nil
}

func (s *SubScreenStorage) EcsLoadPrepare(w ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return s.EcsLoadPrepareNamed(w, remap, ecs.SaveStorage{})
}

func (s *SubScreenStorage) EcsLoadPrepareNamed(w ecs.Decoder, remap *ecs.IdRemap, saved ecs.SaveStorage) (func(), error) {
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return nil, err
	}
	var blocks []int
	if err := w.Decode(&blocks); err != nil {
		return nil, err
	}
	all := len(saved.Components) == 0
	var vals0 []ScreenLayoutDto
	var vals1 []SubScreenViewDto
	var vals2 []SubScreenModelDto
	if all {
		if err := ecs.DecodeMigrated(w, "gone.test/demo.ScreenLayout", &vals0); err != nil {
			return nil, err
		}
		if len(vals0) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals0)
		if err := ecs.DecodeMigrated(w, "gone.test/demo.SubScreenView", &vals1); err != nil {
			return nil, err
		}
		if len(vals1) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals1)
		if err := ecs.DecodeMigrated(w, "gone.test/demo.SubScreenModel", &vals2); err != nil {
			return nil, err
		}
		if len(vals2) != len(ids) {
			return nil, ecs.ErrInvalidSave
		}
		remap.Apply(&vals2)
	} else {
		present0 := false
		present1 := false
		present2 := false
		for _, name := range saved.Components {
			switch name {
			case "gone.test/demo.ScreenLayout":
				present0 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.ScreenLayout", &vals0); err != nil {
					return nil, err
				}
				if len(vals0) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals0)
			case "gone.test/demo.SubScreenView":
				present1 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.SubScreenView", &vals1); err != nil {
					return nil, err
				}
				if len(vals1) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals1)
			case "gone.test/demo.SubScreenModel":
				present2 = true
				if err := ecs.DecodeMigrated(w, "gone.test/demo.SubScreenModel", &vals2); err != nil {
					return nil, err
				}
				if len(vals2) != len(ids) {
					return nil, ecs.ErrInvalidSave
				}
				remap.Apply(&vals2)
			default:
				if err := ecs.SkipMigrated(w, name); err != nil {
					return nil, err
				}
			}
		}
		if !present0 {
			vals0 = make([]ScreenLayoutDto, len(ids))
		}
		if !present1 {
			vals1 = make([]SubScreenViewDto, len(ids))
		}
		if !present2 {
			vals2 = make([]SubScreenModelDto, len(ids))
		}
	}
	restored, err := s.BaseStorage.PrepareRestore(ids, blocks)
	if err != nil {
		return nil, err
	}
	return func() {
		s.Reset()
		s.BaseStorage.CommitRestore(restored)
		for i, id := range ids {
			index := id.GetIndex()
			s.compScreenLayout.Reserve(index + 1)
			s.compScreenLayout.Item(index).FromDto(vals0[i])
			s.compSubScreenView.Reserve(index + 1)
			s.compSubScreenView.Item(index).FromDto(vals1[i])
			s.compSubScreenModel.Reserve(index + 1)
			s.compSubScreenModel.Item(index).FromDto(vals2[i])
		}
	}, nil
}

func (s *SubScreenStorage) Reset() {
	s.FreeAll()
	s.compScreenLayout.Clear()
	s.compSubScreenView.Clear()
	s.compSubScreenModel.Clear()
}

var _TempEntityType = ecs.TypeId{
	Name:    "gone.test/demo.TempEntity",
	Version: 2,
}
var TempEntity_Type = &_TempEntityType
var _TempEntityDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.TempEntity",
	Kind:    ecs.KindArchetype,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "Link",
		Type:  "*TempLink",
		Flags: 0,
	}},
}

func (s *TempEntityStorage) EcsDesc() *ecs.TypeDesc {
	return _TempEntityDesc
}

func (e TempEntity) EcsFields() []any {
	return []any{e.Link}
}

type TempEntityStorage struct {
	*ecs.BaseStorage
	world        ecs.WorldT
	compTempLink ecs.ComponentStorage[TempLink]
}

func NewTempEntityStorage() *TempEntityStorage {
	s := &TempEntityStorage{}
	s.initBase()
	return s
}

func (s *TempEntityStorage) initBase() {
	if _TempEntityType.Id == 0 {
		RegisterWorld()
	}
	if s.BaseStorage == nil {
		b := ecs.MakeBaseStorageWorld(_TempEntityType.Id, s.world)
		s.BaseStorage = &b
	}
}

func (s *TempEntityStorage) TypeName() string {
	return _TempEntityType.Name
}

func (s *TempEntityStorage) SetWorld(world ecs.WorldT) {
	if s.BaseStorage != nil && s.world != world {
		ecs.UnregisterStorage(s.world, s.TypeId(), s)
	}
	s.world = world
	s.initBase()
	s.BaseStorage.SetWorld(world)
	ecs.RegisterStorage(world, s)
}

func (s *TempEntityStorage) Version() int {
	return _TempEntityDesc.Version
}

func (s *TempEntityStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       s.TypeName(),
		Version:    s.Version(),
		Hash:       s.EcsDesc().Fingerprint(),
		Components: []string{},
	}
}

func (s *TempEntityStorage) ClearAll() {
	s.Reset()
}

func (s *TempEntityStorage) Make(size ...int) TempEntity {
	if len(size) > 1 {
		panic("ecs: TempEntity.Make: at most one block size")
	}
	if len(size) == 1 {
		n := size[0]
		if n <= 0 {
			panic("ecs: TempEntity.Make: block size must be positive")
		}
		block := s.ForgeBlock(n)
		index := block.GetIndex()
		s.compTempLink.Reserve(index + n)
		return s.entityAt(block)
	}
	id := s.ForgeId()
	index := id.GetIndex()
	s.compTempLink.Reserve(index + 1)
	*s.compTempLink.Item(index) = *new(TempLink)
	return s.entityAt(id)
}

func (s *TempEntityStorage) entityAt(id ecs.Id) TempEntity {
	e := TempEntity{}
	e.Id = id
	e._store = s
	index := id.GetIndex()
	e.Link = s.compTempLink.Item(index)
	return e
}

func (s *TempEntityStorage) Enum() func(yield func(TempEntity) bool) {
	return func(yield func(TempEntity) bool) {
		for id := range s.EntityIds() {
			if !yield(s.entityAt(id)) {
				return
			}
		}
	}
}

func (s *TempEntityStorage) Len() int {
	return int(s.EntitiesCount())
}

func (s *TempEntityStorage) Each(fn func(TempEntity)) {
	for e := range s.Enum() {
		fn(e)
	}
}

type TempEntityStorageI interface {
	AsTempEntity(id ecs.Id) (TempEntity, bool)
	ReleaseId(id ecs.Id) bool
}
type TempEntityRef struct {
	Id    ecs.Id
	store *TempEntityStorage
}

func (e TempEntity) Ref() TempEntityRef {
	return TempEntityRef{
		Id:    e.Id,
		store: e._store,
	}
}

func (r TempEntityRef) ecsStore() *TempEntityStorage {
	if r.store != nil {
		return r.store
	}
	s, _ := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(*TempEntityStorage)
	return s
}

func (r TempEntityRef) Get() (TempEntity, bool) {
	if s := r.store; s != nil {
		return s.load(r.Id)
	}
	return r.getRegistered()
}

func (r TempEntityRef) getRegistered() (TempEntity, bool) {
	s := r.ecsStore()
	if s != nil {
		return s.load(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(TempEntityStorageI); ok {
		return s.AsTempEntity(r.Id)
	}
	return TempEntity{}, false
}

func (r TempEntityRef) Release() bool {
	if s := r.store; s != nil {
		return s.release(r.Id)
	}
	return r.releaseRegistered()
}

func (r TempEntityRef) releaseRegistered() bool {
	s := r.ecsStore()
	if s != nil {
		return s.release(r.Id)
	}
	if s, ok := ecs.StorageFor(r.Id.GetWorld(), r.Id.GetType()).(TempEntityStorageI); ok {
		return s.ReleaseId(r.Id)
	}
	return false
}

func (TempEntity) EcsLoad(id ecs.Id) (TempEntity, bool) {
	return TempEntityRef{
		Id: id,
	}.Get()
}

func (TempEntity) EcsRelease(id ecs.Id) bool {
	return TempEntityRef{
		Id: id,
	}.Release()
}

func (TempEntity) EcsHeldBy(s any) bool {
	_, ok := s.(TempEntityStorageI)
	return ok
}

func (s *TempEntityStorage) AsTempEntity(id ecs.Id) (TempEntity, bool) {
	return s.load(id)
}

func (s *TempEntityStorage) ReleaseId(id ecs.Id) bool {
	return s.release(id)
}

func (s *TempEntityStorage) load(id ecs.Id) (TempEntity, bool) {
	if !s.BaseStorage.IsCurrent(id) {
		return TempEntity{}, false
	}
	return s.entityAt(id), true
}

func (s *TempEntityStorage) release(id ecs.Id) bool {
	n := s.BaseStorage.FreeEntity(id)
	if n == 0 {
		return false
	}
	index := id.GetIndex()
	for i := index; i < index+n; i++ {
		*s.compTempLink.Item(i) = *new(TempLink)
	}
	return true
}

func (s *TempEntityStorage) Free(e TempEntity) bool {
	return s.release(e.Id)
}

func (s *TempEntityStorage) Save(w ecs.Encoder) error {
	return s.SaveFiltered(w, nil)
}

func (s *TempEntityStorage) EcsPack(filter *ecs.SaveFilter) {
	filter.Bind(s.BaseStorage)
}

func (s *TempEntityStorage) SaveFiltered(w ecs.Encoder, filter *ecs.SaveFilter) error {
	if filter == nil {
		filter = ecs.NewSaveFilter()
	}
	s.EcsPack(filter)
	ids := make([]ecs.Id, 0, s.Len())
	for id := range s.EntityIds() {
		ids = append(ids, id)
	}
	saved := make([]ecs.Id, len(ids))
	for j, id := range ids {
		saved[j] = filter.Id(id)
	}
	if err := w.Encode(saved); err != nil {
		return err
	}
	if err := w.Encode(s.SavedBlocks()); err != nil {
		return err
	}
	return nil
}

func (s *TempEntityStorage) Load(w ecs.Decoder) error {
	return s.LoadRemap(w, nil)
}

func (s *TempEntityStorage) LoadRemap(w ecs.Decoder, remap *ecs.IdRemap) error {
	commit, err := s.EcsLoadPrepare(w, remap)
	if err != nil {
		return err
	}
	commit()
	return nil
}

func (s *TempEntityStorage) EcsLoadPrepare(w ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return s.EcsLoadPrepareNamed(w, remap, ecs.SaveStorage{})
}

func (s *TempEntityStorage) EcsLoadPrepareNamed(w ecs.Decoder, remap *ecs.IdRemap, saved ecs.SaveStorage) (func(), error) {
	var ids []ecs.Id
	if err := w.Decode(&ids); err != nil {
		return nil, err
	}
	var blocks []int
	if err := w.Decode(&blocks); err != nil {
		return nil, err
	}
	restored, err := s.BaseStorage.PrepareRestore(ids, blocks)
	if err != nil {
		return nil, err
	}
	return func() {
		s.Reset()
		s.BaseStorage.CommitRestore(restored)
		for _, id := range ids {
			index := id.GetIndex()
			s.compTempLink.Reserve(index + 1)
		}
	}, nil
}

func (s *TempEntityStorage) Reset() {
	s.FreeAll()
	s.compTempLink.Clear()
}

var _DemoQueryDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoQuery",
	Kind:    ecs.KindQuery,
	Version: 4,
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

var _LabelQueryDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.LabelQuery",
	Kind:    ecs.KindQuery,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "Label",
		Type:  "*other.Label",
		Flags: 0,
	}},
}

func (q LabelQuery) EcsDesc() *ecs.TypeDesc {
	return _LabelQueryDesc
}

func (q LabelQuery) EcsFields() []any {
	return []any{q.Label}
}

func EachLabelQuery(s0 *ButtonStorage, s1 *KnobStorage) ecs.Seq[LabelQuery] {
	return func(yield func(LabelQuery) bool) {
		if s0 != nil {
			for e := range s0.Enum() {
				if !(e.Label == nil) {
					if !yield(LabelQuery{
						Query: ecs.Query{
							Id: e.Id,
						},
						Label: &e.Label.BigLabel.Label,
					}) {
						return
					}
				}
			}
		}
		if s1 != nil {
			for e := range s1.Enum() {
				if !(e.Label == nil) {
					if !yield(LabelQuery{
						Query: ecs.Query{
							Id: e.Id,
						},
						Label: &e.Label.BigLabel.Label,
					}) {
						return
					}
				}
			}
		}
	}
}

var _ScreenQueryDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.ScreenQuery",
	Kind:    ecs.KindQuery,
	Version: 2,
	Fields: []ecs.FieldDesc{{
		Name:  "View",
		Type:  "*ScreenView",
		Flags: 0,
	}, {
		Name:  "Model",
		Type:  "*ScreenModel",
		Flags: 0,
	}},
}

func (q ScreenQuery) EcsDesc() *ecs.TypeDesc {
	return _ScreenQueryDesc
}

func (q ScreenQuery) EcsFields() []any {
	return []any{q.View, q.Model}
}

func EachScreenQuery(s0 *DeepScreenStorage, s1 *PlainScreenStorage, s2 *SubScreenStorage) ecs.Seq[ScreenQuery] {
	return func(yield func(ScreenQuery) bool) {
		if s0 != nil {
			for e := range s0.Enum() {
				if !(e.View == nil || e.Model == nil) {
					if !yield(ScreenQuery{
						Query: ecs.Query{
							Id: e.Id,
						},
						View:  &e.View.SubScreenView.ScreenView,
						Model: &e.Model.ScreenModel,
					}) {
						return
					}
				}
			}
		}
		if s1 != nil {
			for e := range s1.Enum() {
				if !(e.View == nil || e.Model == nil) {
					if !yield(ScreenQuery{
						Query: ecs.Query{
							Id: e.Id,
						},
						View:  e.View,
						Model: e.Model,
					}) {
						return
					}
				}
			}
		}
		if s2 != nil {
			for e := range s2.Enum() {
				if !(e.View == nil || e.Model == nil) {
					if !yield(ScreenQuery{
						Query: ecs.Query{
							Id: e.Id,
						},
						View:  &e.View.ScreenView,
						Model: &e.Model.ScreenModel,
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
	Version: 2,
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
	EcsPackage = ecs.RegisterPackage("gone.test/demo", []*ecs.TypeId{&_AlphaType, &_BetaType, &_ButtonType, &_DeepScreenType, &_DemoEntityType, &_ImportedDataType, &_KnobType, &_LinkerType, &_OverlayType, &_PairEntityType, &_PlainScreenType, &_SubScreenType, &_TempEntityType}, []*ecs.TypeDesc{_ClicksDesc, _DeepViewDesc, _DemoComponentDesc, _DemoLinkDesc, _FancyLabelDesc, _PairADesc, _PairBDesc, _ScreenLayoutDesc, _ScreenModelDesc, _ScreenViewDesc, _SharedPosDesc, _SubScreenModelDesc, _SubScreenViewDesc, _TempLinkDesc, _AlphaDesc, _BetaDesc, _ButtonDesc, _DeepScreenDesc, _DemoEntityDesc, _ImportedDataDesc, _KnobDesc, _LinkerDesc, _OverlayDesc, _PairEntityDesc, _PlainScreenDesc, _SubScreenDesc, _TempEntityDesc, _DemoQueryDesc, _LabelQueryDesc, _ScreenQueryDesc, _SharedQueryDesc})
	ecs.RegisterComponents(EcsPackage, []*ecs.TypeId{Clicks_Type, DeepView_Type, DemoComponent_Type, DemoLink_Type, FancyLabel_Type, PairA_Type, PairB_Type, ScreenLayout_Type, ScreenModel_Type, ScreenView_Type, SharedPos_Type, SubScreenModel_Type, SubScreenView_Type, TempLink_Type})
	_DemoWorldId = ecs.RegisterWorld("gone.test/demo.DemoWorld")
	_LinkWorldId = ecs.RegisterWorld("gone.test/demo.LinkWorld")
	_MultiWorldId = ecs.RegisterWorld("gone.test/demo.MultiWorld")
	_OverlayWorldId = ecs.RegisterWorld("gone.test/demo.OverlayWorld")
	_ScreenWorldId = ecs.RegisterWorld("gone.test/demo.ScreenWorld")
	_WidgetsWorldId = ecs.RegisterWorld("gone.test/demo.WidgetsWorld")
}

func init() {
	RegisterWorld()
}

var _DemoWorldId ecs.WorldT

func NewDemoWorld() *DemoWorld {
	w := &DemoWorld{}
	ecs.ClaimWorld(_DemoWorldId, w)
	w.DemoEntity.SetWorld(_DemoWorldId)
	return w
}

func (w *DemoWorld) Destroy() {
	if !ecs.ReleaseWorld(_DemoWorldId, w) {
		return
	}
	w.DemoEntity.Reset()
	ecs.UnregisterStorage(_DemoWorldId, w.DemoEntity.TypeId(), &w.DemoEntity)
}

func (w *DemoWorld) EcsWorldId() ecs.WorldT {
	return _DemoWorldId
}

func (w *DemoWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{w.DemoEntity.EcsSaveStorage()}
}

func (w *DemoWorld) EcsPack(filter *ecs.SaveFilter) {
	w.DemoEntity.EcsPack(filter)
}

func (w *DemoWorld) EcsSave(enc ecs.Encoder, filter *ecs.SaveFilter) error {
	if err := w.DemoEntity.SaveFiltered(enc, filter); err != nil {
		return err
	}
	return nil
}

func (w *DemoWorld) EcsLoad(dec ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return w.EcsLoadNamed(dec, remap, w.EcsStorages())
}

func (w *DemoWorld) EcsLoadNamed(dec ecs.Decoder, remap *ecs.IdRemap, saved []ecs.SaveStorage) (func(), error) {
	seen := map[string]bool{}
	var commits []func()
	for _, st := range saved {
		if seen[st.Name] {
			return nil, ecs.ErrInvalidSave
		}
		seen[st.Name] = true
		switch st.Name {
		case "gone.test/demo.DemoEntity":
			commit, err := w.DemoEntity.EcsLoadPrepareNamed(dec, remap, st)
			if err != nil {
				return nil, err
			}
			commits = append(commits, commit)
		default:
			return nil, ecs.ErrInvalidSave
		}
	}
	if !seen["gone.test/demo.DemoEntity"] {
		commits = append(commits, func() {
			w.DemoEntity.Reset()
		})
	}
	return func() {
		for _, commit := range commits {
			commit()
		}
	}, nil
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
	ecs.ClaimWorld(_LinkWorldId, w)
	w.Linker.SetWorld(_LinkWorldId)
	return w
}

func (w *LinkWorld) Destroy() {
	if !ecs.ReleaseWorld(_LinkWorldId, w) {
		return
	}
	w.Linker.Reset()
	ecs.UnregisterStorage(_LinkWorldId, w.Linker.TypeId(), &w.Linker)
}

func (w *LinkWorld) EcsWorldId() ecs.WorldT {
	return _LinkWorldId
}

func (w *LinkWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{w.Linker.EcsSaveStorage()}
}

func (w *LinkWorld) EcsPack(filter *ecs.SaveFilter) {
	w.Linker.EcsPack(filter)
}

func (w *LinkWorld) EcsSave(enc ecs.Encoder, filter *ecs.SaveFilter) error {
	if err := w.Linker.SaveFiltered(enc, filter); err != nil {
		return err
	}
	return nil
}

func (w *LinkWorld) EcsLoad(dec ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return w.EcsLoadNamed(dec, remap, w.EcsStorages())
}

func (w *LinkWorld) EcsLoadNamed(dec ecs.Decoder, remap *ecs.IdRemap, saved []ecs.SaveStorage) (func(), error) {
	seen := map[string]bool{}
	var commits []func()
	for _, st := range saved {
		if seen[st.Name] {
			return nil, ecs.ErrInvalidSave
		}
		seen[st.Name] = true
		switch st.Name {
		case "gone.test/demo.Linker":
			commit, err := w.Linker.EcsLoadPrepareNamed(dec, remap, st)
			if err != nil {
				return nil, err
			}
			commits = append(commits, commit)
		default:
			return nil, ecs.ErrInvalidSave
		}
	}
	if !seen["gone.test/demo.Linker"] {
		commits = append(commits, func() {
			w.Linker.Reset()
		})
	}
	return func() {
		for _, commit := range commits {
			commit()
		}
	}, nil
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
	ecs.ClaimWorld(_MultiWorldId, w)
	w.Alpha.SetWorld(_MultiWorldId)
	w.Beta.SetWorld(_MultiWorldId)
	return w
}

func (w *MultiWorld) Destroy() {
	if !ecs.ReleaseWorld(_MultiWorldId, w) {
		return
	}
	w.Alpha.Reset()
	ecs.UnregisterStorage(_MultiWorldId, w.Alpha.TypeId(), &w.Alpha)
	w.Beta.Reset()
	ecs.UnregisterStorage(_MultiWorldId, w.Beta.TypeId(), &w.Beta)
}

func (w *MultiWorld) EcsWorldId() ecs.WorldT {
	return _MultiWorldId
}

func (w *MultiWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{w.Alpha.EcsSaveStorage(), w.Beta.EcsSaveStorage()}
}

func (w *MultiWorld) EcsPack(filter *ecs.SaveFilter) {
	w.Alpha.EcsPack(filter)
	w.Beta.EcsPack(filter)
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

func (w *MultiWorld) EcsLoad(dec ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return w.EcsLoadNamed(dec, remap, w.EcsStorages())
}

func (w *MultiWorld) EcsLoadNamed(dec ecs.Decoder, remap *ecs.IdRemap, saved []ecs.SaveStorage) (func(), error) {
	seen := map[string]bool{}
	var commits []func()
	for _, st := range saved {
		if seen[st.Name] {
			return nil, ecs.ErrInvalidSave
		}
		seen[st.Name] = true
		switch st.Name {
		case "gone.test/demo.Alpha":
			commit, err := w.Alpha.EcsLoadPrepareNamed(dec, remap, st)
			if err != nil {
				return nil, err
			}
			commits = append(commits, commit)
		case "gone.test/demo.Beta":
			commit, err := w.Beta.EcsLoadPrepareNamed(dec, remap, st)
			if err != nil {
				return nil, err
			}
			commits = append(commits, commit)
		default:
			return nil, ecs.ErrInvalidSave
		}
	}
	if !seen["gone.test/demo.Alpha"] {
		commits = append(commits, func() {
			w.Alpha.Reset()
		})
	}
	if !seen["gone.test/demo.Beta"] {
		commits = append(commits, func() {
			w.Beta.Reset()
		})
	}
	return func() {
		for _, commit := range commits {
			commit()
		}
	}, nil
}

func (w *MultiWorld) Save(enc ecs.Encoder) error {
	return ecs.Save(enc, w)
}

func (w *MultiWorld) Load(dec ecs.Decoder) error {
	return ecs.Load(dec, w)
}

var _OverlayWorldId ecs.WorldT

func NewOverlayWorld() *OverlayWorld {
	w := &OverlayWorld{}
	ecs.ClaimWorld(_OverlayWorldId, w)
	w.Overlay.SetWorld(_OverlayWorldId)
	return w
}

func (w *OverlayWorld) Destroy() {
	if !ecs.ReleaseWorld(_OverlayWorldId, w) {
		return
	}
	w.Overlay.Reset()
	ecs.UnregisterStorage(_OverlayWorldId, w.Overlay.TypeId(), &w.Overlay)
}

func (w *OverlayWorld) EcsWorldId() ecs.WorldT {
	return _OverlayWorldId
}

func (w *OverlayWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{w.Overlay.EcsSaveStorage()}
}

func (w *OverlayWorld) EcsPack(filter *ecs.SaveFilter) {
	w.Overlay.EcsPack(filter)
}

func (w *OverlayWorld) EcsSave(enc ecs.Encoder, filter *ecs.SaveFilter) error {
	if err := w.Overlay.SaveFiltered(enc, filter); err != nil {
		return err
	}
	return nil
}

func (w *OverlayWorld) EcsLoad(dec ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return w.EcsLoadNamed(dec, remap, w.EcsStorages())
}

func (w *OverlayWorld) EcsLoadNamed(dec ecs.Decoder, remap *ecs.IdRemap, saved []ecs.SaveStorage) (func(), error) {
	seen := map[string]bool{}
	var commits []func()
	for _, st := range saved {
		if seen[st.Name] {
			return nil, ecs.ErrInvalidSave
		}
		seen[st.Name] = true
		switch st.Name {
		case "gone.test/demo.Overlay":
			commit, err := w.Overlay.EcsLoadPrepareNamed(dec, remap, st)
			if err != nil {
				return nil, err
			}
			commits = append(commits, commit)
		default:
			return nil, ecs.ErrInvalidSave
		}
	}
	if !seen["gone.test/demo.Overlay"] {
		commits = append(commits, func() {
			w.Overlay.Reset()
		})
	}
	return func() {
		for _, commit := range commits {
			commit()
		}
	}, nil
}

func (w *OverlayWorld) Save(enc ecs.Encoder) error {
	return ecs.Save(enc, w)
}

func (w *OverlayWorld) Load(dec ecs.Decoder) error {
	return ecs.Load(dec, w)
}

var _ScreenWorldId ecs.WorldT

func NewScreenWorld() *ScreenWorld {
	w := &ScreenWorld{}
	ecs.ClaimWorld(_ScreenWorldId, w)
	w.PlainScreen.SetWorld(_ScreenWorldId)
	w.SubScreen.SetWorld(_ScreenWorldId)
	w.DeepScreen.SetWorld(_ScreenWorldId)
	return w
}

func (w *ScreenWorld) Destroy() {
	if !ecs.ReleaseWorld(_ScreenWorldId, w) {
		return
	}
	w.PlainScreen.Reset()
	ecs.UnregisterStorage(_ScreenWorldId, w.PlainScreen.TypeId(), &w.PlainScreen)
	w.SubScreen.Reset()
	ecs.UnregisterStorage(_ScreenWorldId, w.SubScreen.TypeId(), &w.SubScreen)
	w.DeepScreen.Reset()
	ecs.UnregisterStorage(_ScreenWorldId, w.DeepScreen.TypeId(), &w.DeepScreen)
}

func (w *ScreenWorld) EcsWorldId() ecs.WorldT {
	return _ScreenWorldId
}

func (w *ScreenWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{w.PlainScreen.EcsSaveStorage(), w.SubScreen.EcsSaveStorage(), w.DeepScreen.EcsSaveStorage()}
}

func (w *ScreenWorld) EcsPack(filter *ecs.SaveFilter) {
	w.PlainScreen.EcsPack(filter)
	w.SubScreen.EcsPack(filter)
	w.DeepScreen.EcsPack(filter)
}

func (w *ScreenWorld) EcsSave(enc ecs.Encoder, filter *ecs.SaveFilter) error {
	if err := w.PlainScreen.SaveFiltered(enc, filter); err != nil {
		return err
	}
	if err := w.SubScreen.SaveFiltered(enc, filter); err != nil {
		return err
	}
	if err := w.DeepScreen.SaveFiltered(enc, filter); err != nil {
		return err
	}
	return nil
}

func (w *ScreenWorld) EcsLoad(dec ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return w.EcsLoadNamed(dec, remap, w.EcsStorages())
}

func (w *ScreenWorld) EcsLoadNamed(dec ecs.Decoder, remap *ecs.IdRemap, saved []ecs.SaveStorage) (func(), error) {
	seen := map[string]bool{}
	var commits []func()
	for _, st := range saved {
		if seen[st.Name] {
			return nil, ecs.ErrInvalidSave
		}
		seen[st.Name] = true
		switch st.Name {
		case "gone.test/demo.PlainScreen":
			commit, err := w.PlainScreen.EcsLoadPrepareNamed(dec, remap, st)
			if err != nil {
				return nil, err
			}
			commits = append(commits, commit)
		case "gone.test/demo.SubScreen":
			commit, err := w.SubScreen.EcsLoadPrepareNamed(dec, remap, st)
			if err != nil {
				return nil, err
			}
			commits = append(commits, commit)
		case "gone.test/demo.DeepScreen":
			commit, err := w.DeepScreen.EcsLoadPrepareNamed(dec, remap, st)
			if err != nil {
				return nil, err
			}
			commits = append(commits, commit)
		default:
			return nil, ecs.ErrInvalidSave
		}
	}
	if !seen["gone.test/demo.PlainScreen"] {
		commits = append(commits, func() {
			w.PlainScreen.Reset()
		})
	}
	if !seen["gone.test/demo.SubScreen"] {
		commits = append(commits, func() {
			w.SubScreen.Reset()
		})
	}
	if !seen["gone.test/demo.DeepScreen"] {
		commits = append(commits, func() {
			w.DeepScreen.Reset()
		})
	}
	return func() {
		for _, commit := range commits {
			commit()
		}
	}, nil
}

func (w *ScreenWorld) Save(enc ecs.Encoder) error {
	return ecs.Save(enc, w)
}

func (w *ScreenWorld) Load(dec ecs.Decoder) error {
	return ecs.Load(dec, w)
}

var _WidgetsWorldId ecs.WorldT

func NewWidgetsWorld() *WidgetsWorld {
	w := &WidgetsWorld{}
	ecs.ClaimWorld(_WidgetsWorldId, w)
	w.Button.SetWorld(_WidgetsWorldId)
	w.Knob.SetWorld(_WidgetsWorldId)
	return w
}

func (w *WidgetsWorld) Destroy() {
	if !ecs.ReleaseWorld(_WidgetsWorldId, w) {
		return
	}
	w.Button.Reset()
	ecs.UnregisterStorage(_WidgetsWorldId, w.Button.TypeId(), &w.Button)
	w.Knob.Reset()
	ecs.UnregisterStorage(_WidgetsWorldId, w.Knob.TypeId(), &w.Knob)
}

func (w *WidgetsWorld) EcsWorldId() ecs.WorldT {
	return _WidgetsWorldId
}

func (w *WidgetsWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{w.Button.EcsSaveStorage(), w.Knob.EcsSaveStorage()}
}

func (w *WidgetsWorld) EcsPack(filter *ecs.SaveFilter) {
	w.Button.EcsPack(filter)
	w.Knob.EcsPack(filter)
}

func (w *WidgetsWorld) EcsSave(enc ecs.Encoder, filter *ecs.SaveFilter) error {
	if err := w.Button.SaveFiltered(enc, filter); err != nil {
		return err
	}
	if err := w.Knob.SaveFiltered(enc, filter); err != nil {
		return err
	}
	return nil
}

func (w *WidgetsWorld) EcsLoad(dec ecs.Decoder, remap *ecs.IdRemap) (func(), error) {
	return w.EcsLoadNamed(dec, remap, w.EcsStorages())
}

func (w *WidgetsWorld) EcsLoadNamed(dec ecs.Decoder, remap *ecs.IdRemap, saved []ecs.SaveStorage) (func(), error) {
	seen := map[string]bool{}
	var commits []func()
	for _, st := range saved {
		if seen[st.Name] {
			return nil, ecs.ErrInvalidSave
		}
		seen[st.Name] = true
		switch st.Name {
		case "gone.test/demo.Button":
			commit, err := w.Button.EcsLoadPrepareNamed(dec, remap, st)
			if err != nil {
				return nil, err
			}
			commits = append(commits, commit)
		case "gone.test/demo.Knob":
			commit, err := w.Knob.EcsLoadPrepareNamed(dec, remap, st)
			if err != nil {
				return nil, err
			}
			commits = append(commits, commit)
		default:
			return nil, ecs.ErrInvalidSave
		}
	}
	if !seen["gone.test/demo.Button"] {
		commits = append(commits, func() {
			w.Button.Reset()
		})
	}
	if !seen["gone.test/demo.Knob"] {
		commits = append(commits, func() {
			w.Knob.Reset()
		})
	}
	return func() {
		for _, commit := range commits {
			commit()
		}
	}, nil
}

func (w *WidgetsWorld) Save(enc ecs.Encoder) error {
	return ecs.Save(enc, w)
}

func (w *WidgetsWorld) Load(dec ecs.Decoder) error {
	return ecs.Load(dec, w)
}

func (e DemoEntity) Gold() int {
	return e.Data.Gold
}

func (e DemoEntity) SetGold(v int) {
	e.Data.Gold = v
}

func (e ImportedData) Value() int {
	return e.Data.Value
}

func (e ImportedData) SetValue(v int) {
	e.Data.Value = v
}

func (e ImportedData) Kind() types.Kind {
	return e.Data.Kind
}

func (e ImportedData) SetKind(v types.Kind) {
	e.Data.Kind = v
}

func (e Linker) To() (DemoEntity, bool) {
	return e.Link.To.Get()
}

func (e Linker) ToRef() DemoEntityRef {
	return e.Link.To
}

func (e Linker) WithTo(fn func(DemoEntity)) bool {
	if v, ok := e.Link.To.Get(); ok {
		fn(v)
		return true
	}
	return false
}

func (e Linker) SetTo(v DemoEntityRef) {
	e.Link.To = v
}

func (e *Linker) DeferTo() {
	e.Link.To.Release()
	e.Link.To = DemoEntityRef{}
}

func (e Linker) ResetTo() {
	e.Link.To = DemoEntityRef{}
}

func (e Linker) Gen() DemoEntity {
	return e.Link.Gen.Get()
}

func (e Linker) GenRef() ecs.Ref[DemoEntity] {
	return e.Link.Gen
}

func (e Linker) WithGen(fn func(DemoEntity)) bool {
	return e.Link.Gen.With(fn)
}

func (e Linker) SetGen(v ecs.Ref[DemoEntity]) {
	e.Link.Gen = v
}

func (e *Linker) DeferGen() {
	e.Link.Gen = e.Link.Gen.Defer()
}

func (e Linker) ResetGen() {
	e.Link.Gen.Id = ecs.InvalidId
}

func (e Linker) Gens() []ecs.Ref[DemoEntity] {
	return e.Link.Gens
}

func (e Linker) GensSeq() ecs.Seq[DemoEntity] {
	return func(yield func(DemoEntity) bool) {
		for _, u := range e.Link.Gens {
			if !yield(u.Get()) {
				return
			}
		}
	}
}

func (e Linker) GetGens(i int) DemoEntity {
	return e.Link.Gens[i].Get()
}

func (e Linker) GetGensRef(i int) ecs.Ref[DemoEntity] {
	return e.Link.Gens[i]
}

func (e Linker) SetGens(i int, v ecs.Ref[DemoEntity]) {
	e.Link.Gens[i] = v
}

func (e Linker) AppendGens(v ecs.Ref[DemoEntity]) {
	e.Link.Gens = append(e.Link.Gens, v)
}

func (e Linker) DeleteGens(v ecs.Ref[DemoEntity]) bool {
	r := e.Link.Gens
	for i := range r {
		if r[i].Id == v.Id {
			e.Link.Gens = append(r[:i], r[i+1:]...)
			return true
		}
	}
	return false
}

func (e Linker) ResetGens(v []ecs.Ref[DemoEntity]) {
	e.Link.Gens = v
}

func (e Overlay) Gold() int {
	return e.Data.Gold
}

func (e Overlay) SetGold(v int) {
	e.Data.Gold = v
}

func (q DemoQuery) Gold() int {
	return q.Data.Gold
}

func (q DemoQuery) SetGold(v int) {
	q.Data.Gold = v
}

func (e *TempLink) ClearSaveRefs() {
	e.To = ecs.Ref[DemoEntity]{}
}

func (e TempEntity) ClearSaveRefs() {
	if e.Link != nil {
		e.Link.ClearSaveRefs()
	}
}

func (s *TempEntityStorage) ClearSaveRefs() {
	for e := range s.Enum() {
		e.ClearSaveRefs()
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
