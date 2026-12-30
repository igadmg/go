package demo

import _gone__types "gone.test/demo/types"
import _gone__fmt "fmt"
import _gone__json "encoding/json"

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
	Data *DemoComponent `ecs:"ref, save"`
	When *time.Time
}
type DemoQuery struct {
	ecs.MetaTag `ecs:"query"`
	ecs.Query
	Data *DemoComponent `ecs:"ref"`
	When *time.Time     `ecs:"optional"`
}
type DemoWorld struct {
	DemoEntity DemoEntityStorage
	Watcher    WatcherStorage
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
	Pos *SharedPos `ecs:"save"`
}
type Beta struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Pos *SharedPos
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
	To   ecs.Ref[DemoEntity]   `ecs:"a, dto"`
	Gen  ecs.Ref[DemoEntity]   `ecs:"a, dto"`
	Gens []ecs.Ref[DemoEntity] `ecs:"a"`
}
type Linker struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Link *DemoLink `ecs:"save"`
}
type LinkWorld struct {
	Linker   LinkerStorage
	Squaddie SquaddieStorage
}
type Overlay struct {
	ecs.Archetype
	ecs.MetaTag `ecs:"archetype, rare: 2"`
	Data        *DemoComponent `ecs:"save"`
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
}
type PlainScreen struct {
	ecs.MetaTag `ecs:"archetype"`
	Screen
	Model *ScreenModel
}
type SubScreen struct {
	ecs.MetaTag `ecs:"archetype"`
	Screen
	View  *SubScreenView `ecs:"virtual"`
	Model *SubScreenModel
}
type DeepScreen struct {
	ecs.MetaTag `ecs:"archetype"`
	SubScreen
	View *DeepView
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
	Link *TempLink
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
	A *PairA `ecs:"save"`
	B *PairB `ecs:"save"`
}
type ImportedData struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	Data *other.AccessComponent
}
type Button struct {
	ecs.MetaTag `ecs:"archetype"`
	other.Widget
	Label  *FancyLabel
	Clicks *Clicks `ecs:"save"`
}
type Knob struct {
	ecs.MetaTag `ecs:"archetype"`
	other.Gadget
	Label *FancyLabel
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
type Watched struct {
	Things other.Things
	Fn     other.ThingFunc
}
type Watcher struct {
	ecs.MetaTag `ecs:"archetype"`
	ecs.Archetype
	W *Watched
}

const (
	DemoFlags_Visible_Bits  = 1
	DemoFlags_Visible_Shift = 63
	DemoFlags_Visible_Mask  = 0x8000000000000000
)

const (
	DemoFlags_Level_Bits  = 4
	DemoFlags_Level_Shift = 56
	DemoFlags_Level_Mask  = 0xf00000000000000
)

const (
	DemoFlags_Count_Bits  = 56
	DemoFlags_Count_Shift = 0
	DemoFlags_Count_Mask  = 0xffffffffffffff
)

func (_gone_bits_x DemoFlags) GetVisible() bool {
	return _gone_bits_x.Value&DemoFlags_Visible_Mask != 0
}

func (_gone_bits_x DemoFlags) SetVisible(_gone_bits_v bool) DemoFlags {
	if _gone_bits_v {
		_gone_bits_x.Value |= DemoFlags_Visible_Mask
	} else {
		_gone_bits_x.Value &^= DemoFlags_Visible_Mask
	}
	return _gone_bits_x
}

func (_gone_bits_x DemoFlags) GetLevel() DemoLevel {
	return DemoLevel((_gone_bits_x.Value & DemoFlags_Level_Mask) >> DemoFlags_Level_Shift)
}

func (_gone_bits_x DemoFlags) SetLevel(_gone_bits_v DemoLevel) DemoFlags {
	_gone_bits_x.Value = _gone_bits_x.Value&^DemoFlags_Level_Mask | (uint64(_gone_bits_v)<<DemoFlags_Level_Shift)&DemoFlags_Level_Mask
	return _gone_bits_x
}

func (_gone_bits_x DemoFlags) GetCount() uint64 {
	return uint64((_gone_bits_x.Value & DemoFlags_Count_Mask) >> DemoFlags_Count_Shift)
}

func (_gone_bits_x DemoFlags) SetCount(_gone_bits_v uint64) DemoFlags {
	_gone_bits_x.Value = _gone_bits_x.Value&^DemoFlags_Count_Mask | (uint64(_gone_bits_v)<<DemoFlags_Count_Shift)&DemoFlags_Count_Mask
	return _gone_bits_x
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
	Hash:    "7a72c1efc896771f6aa97afb0d9bb85c",
	OldHash: "7a72c1efc896771f6aa97afb0d9bb85c",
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
	Hash:    "d6d2f61bfdd5042903549f16ffc39646",
	OldHash: "e19ea81ade317b529af79c38ae5a6c0e",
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
	Hash:    "cdf2ba183603f3ea9d110cdba2abb9b2",
	OldHash: "cdf2ba183603f3ea9d110cdba2abb9b2",
}
var DemoComponent_Type = &ecs.TypeId{
	Name:    "gone.test/demo.DemoComponent",
	Version: 4,
}
var _DemoLinkDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoLink",
	Kind:    ecs.KindComponent,
	Version: 4,
	Fields: []ecs.FieldDesc{{
		Name:  "To",
		Type:  "ecs.Ref[DemoEntity]",
		Flags: 1027,
	}, {
		Name:  "Gen",
		Type:  "ecs.Ref[DemoEntity]",
		Flags: 1027,
	}, {
		Name:  "Gens",
		Type:  "[]ecs.Ref[DemoEntity]",
		Flags: 1,
	}},
	Hash:    "582659c17207e556a2d892df1484ecca",
	OldHash: "c025ed7aeff2224acaf01b7a8b8277fd",
}
var DemoLink_Type = &ecs.TypeId{
	Name:    "gone.test/demo.DemoLink",
	Version: 4,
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
	Hash:    "2f66c477d30a89632085adf379f93f77",
	OldHash: "fb83bbace7deab2ef91b324f0a8a5c65",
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
	Hash:    "17e31329ba629430d03f7321232eb6ab",
	OldHash: "17e31329ba629430d03f7321232eb6ab",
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
	Hash:    "fe50d80351ab42ab743e1058e32b7c90",
	OldHash: "fe50d80351ab42ab743e1058e32b7c90",
}
var PairB_Type = &ecs.TypeId{
	Name:    "gone.test/demo.PairB",
	Version: 1,
}
var _RosterDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Roster",
	Kind:    ecs.KindComponent,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "Things",
		Type:  "other.ThingRefs",
		Flags: 0,
	}, {
		Name:  "Pair",
		Type:  "other.ThingPair",
		Flags: 0,
	}},
	Hash:    "56ef97cb751c654babadad200d93fd9b",
	OldHash: "0d567995ad168425ba387efa5d3940cc",
}
var Roster_Type = &ecs.TypeId{
	Name:    "gone.test/demo.Roster",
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
	Hash:    "5a4900eeddd90e4dfe66f535d06b6494",
	OldHash: "5a4900eeddd90e4dfe66f535d06b6494",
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
	Hash:    "1e55af085184c325645cf243574ff6ba",
	OldHash: "1e55af085184c325645cf243574ff6ba",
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
	Hash:    "cbe94bf4fbaf8efe32f5a790feed070e",
	OldHash: "cbe94bf4fbaf8efe32f5a790feed070e",
}
var ScreenView_Type = &ecs.TypeId{
	Name:    "gone.test/demo.ScreenView",
	Version: 2,
}
var _ShadowedDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Shadowed",
	Kind:    ecs.KindComponent,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "At",
		Type:  "loc",
		Flags: 0,
	}, {
		Name:  "ByRef",
		Type:  "map[c.Ref[DemoEntity]]int",
		Flags: 0,
	}, {
		Name:  "To",
		Type:  "c.Ref[DemoEntity]",
		Flags: 1024,
	}},
	Hash:    "b1f8dc2e1ab39422240fa6e7ced27b11",
	OldHash: "03958b2f7f851241616a02edce7b0a79",
}
var Shadowed_Type = &ecs.TypeId{
	Name:    "gone.test/demo.Shadowed",
	Version: 1,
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
	Hash:    "cb04ac595a245ba29a7d83ee85222981",
	OldHash: "cb04ac595a245ba29a7d83ee85222981",
}
var SharedPos_Type = &ecs.TypeId{
	Name:    "gone.test/demo.SharedPos",
	Version: 2,
}
var _SquadDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Squad",
	Kind:    ecs.KindComponent,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "Members",
		Type:  "[]ecs.Ref[DemoEntity]",
		Flags: 0,
	}},
	Hash:    "6670dbe21cd8985e77cbaeba9d80fa31",
	OldHash: "14fde3a34a1dbf95e2a8a868a4fd8ccb",
}
var Squad_Type = &ecs.TypeId{
	Name:    "gone.test/demo.Squad",
	Version: 1,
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
	Hash:    "c49442c7c8fa7d32724ab50055c1fd0a",
	OldHash: "9a97e5b025b3158a9444d2e8b599b88c",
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
	Hash:    "c6ca7fea0d0f569329dad26b330b4da6",
	OldHash: "78bf0317c08cf80bee76465349510acd",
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
		Flags: 1088,
	}},
	Hash:    "fc784c4f9082acc99c336559cbd0e7dc",
	OldHash: "8657cdd86c9af75959e079413b4b5ed1",
}
var TempLink_Type = &ecs.TypeId{
	Name:    "gone.test/demo.TempLink",
	Version: 1,
}
var _TrailDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Trail",
	Kind:    ecs.KindComponent,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "To",
		Type:  "ecs.Ref[DemoEntity]",
		Flags: 1024,
	}, {
		Name:  "Next",
		Type:  "*Trail",
		Flags: 0,
	}, {
		Name:  "Repacked",
		Type:  "int",
		Flags: 0,
	}},
	Hash:    "fc2fa20aad280f61886aa4f7adfd0cba",
	OldHash: "ab194aed8c2258406cc49132d42f5aff",
}
var Trail_Type = &ecs.TypeId{
	Name:    "gone.test/demo.Trail",
	Version: 1,
}
var _WatchedDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Watched",
	Kind:    ecs.KindComponent,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "Things",
		Type:  "other.Things",
		Flags: 0,
	}, {
		Name:  "Fn",
		Type:  "other.ThingFunc",
		Flags: 0,
	}},
	Hash:    "33c75f4c994d9adc4e3773d84151c224",
	OldHash: "353a27320a628105d05446e8282989d2",
}
var Watched_Type = &ecs.TypeId{
	Name:    "gone.test/demo.Watched",
	Version: 1,
}

type ClicksDto struct {
	N int
}

func (_gone_ecs_c *Clicks) Dto() ClicksDto {
	return ClicksDto{
		N: _gone_ecs_c.N,
	}
}

func (_gone_ecs_c *Clicks) FromDto(_gone_ecs_d ClicksDto) {
	_gone_ecs_c.N = _gone_ecs_d.N
}

func (_gone_ecs_d ClicksDto) JSON() ([]byte, error) {
	return _gone__json.Marshal(_gone_ecs_d)
}

func (_gone_ecs_d ClicksDto) Debug() string {
	return _gone__fmt.Sprintf("%+v", _gone_ecs_d)
}

type DeepViewDto struct {
	SubScreenView SubScreenViewDto
	Depth         int
}

func (_gone_ecs_c *DeepView) Dto() DeepViewDto {
	return DeepViewDto{
		SubScreenView: _gone_ecs_c.SubScreenView.Dto(),
		Depth:         _gone_ecs_c.Depth,
	}
}

func (_gone_ecs_c *DeepView) FromDto(_gone_ecs_d DeepViewDto) {
	_gone_ecs_c.SubScreenView.FromDto(_gone_ecs_d.SubScreenView)
	_gone_ecs_c.Depth = _gone_ecs_d.Depth
}

func (_gone_ecs_d DeepViewDto) JSON() ([]byte, error) {
	return _gone__json.Marshal(_gone_ecs_d)
}

func (_gone_ecs_d DeepViewDto) Debug() string {
	return _gone__fmt.Sprintf("%+v", _gone_ecs_d)
}

type DemoComponentDto struct {
	Gold int
}

func (_gone_ecs_c *DemoComponent) Dto() DemoComponentDto {
	return DemoComponentDto{
		Gold: _gone_ecs_c.Gold,
	}
}

func (_gone_ecs_c *DemoComponent) FromDto(_gone_ecs_d DemoComponentDto) {
	_gone_ecs_c.Gold = _gone_ecs_d.Gold
}

func (_gone_ecs_d DemoComponentDto) JSON() ([]byte, error) {
	return _gone__json.Marshal(_gone_ecs_d)
}

func (_gone_ecs_d DemoComponentDto) Debug() string {
	return _gone__fmt.Sprintf("%+v", _gone_ecs_d)
}

type DemoLinkDto struct {
	To  ecs.Ref[DemoEntity]
	Gen ecs.Ref[DemoEntity]
}

func (_gone_ecs_c *DemoLink) Dto() DemoLinkDto {
	return DemoLinkDto{
		To:  _gone_ecs_c.To,
		Gen: _gone_ecs_c.Gen,
	}
}

func (_gone_ecs_c *DemoLink) FromDto(_gone_ecs_d DemoLinkDto) {
	_gone_ecs_c.To = _gone_ecs_d.To
	_gone_ecs_c.Gen = _gone_ecs_d.Gen
}

func (_gone_ecs_d DemoLinkDto) JSON() ([]byte, error) {
	return _gone__json.Marshal(_gone_ecs_d)
}

func (_gone_ecs_d DemoLinkDto) Debug() string {
	return _gone__fmt.Sprintf("%+v", _gone_ecs_d)
}

type FancyLabelDto struct {
	BigLabel other.BigLabelDto
	Color    int
}

func (_gone_ecs_c *FancyLabel) Dto() FancyLabelDto {
	return FancyLabelDto{
		BigLabel: _gone_ecs_c.BigLabel.Dto(),
		Color:    _gone_ecs_c.Color,
	}
}

func (_gone_ecs_c *FancyLabel) FromDto(_gone_ecs_d FancyLabelDto) {
	_gone_ecs_c.BigLabel.FromDto(_gone_ecs_d.BigLabel)
	_gone_ecs_c.Color = _gone_ecs_d.Color
}

func (_gone_ecs_d FancyLabelDto) JSON() ([]byte, error) {
	return _gone__json.Marshal(_gone_ecs_d)
}

func (_gone_ecs_d FancyLabelDto) Debug() string {
	return _gone__fmt.Sprintf("%+v", _gone_ecs_d)
}

type PairADto struct {
	X int
}

func (_gone_ecs_c *PairA) Dto() PairADto {
	return PairADto{
		X: _gone_ecs_c.X,
	}
}

func (_gone_ecs_c *PairA) FromDto(_gone_ecs_d PairADto) {
	_gone_ecs_c.X = _gone_ecs_d.X
}

func (_gone_ecs_d PairADto) JSON() ([]byte, error) {
	return _gone__json.Marshal(_gone_ecs_d)
}

func (_gone_ecs_d PairADto) Debug() string {
	return _gone__fmt.Sprintf("%+v", _gone_ecs_d)
}

type PairBDto struct {
	Y int
}

func (_gone_ecs_c *PairB) Dto() PairBDto {
	return PairBDto{
		Y: _gone_ecs_c.Y,
	}
}

func (_gone_ecs_c *PairB) FromDto(_gone_ecs_d PairBDto) {
	_gone_ecs_c.Y = _gone_ecs_d.Y
}

func (_gone_ecs_d PairBDto) JSON() ([]byte, error) {
	return _gone__json.Marshal(_gone_ecs_d)
}

func (_gone_ecs_d PairBDto) Debug() string {
	return _gone__fmt.Sprintf("%+v", _gone_ecs_d)
}

type ScreenLayoutDto struct {
	W int
}

func (_gone_ecs_c *ScreenLayout) Dto() ScreenLayoutDto {
	return ScreenLayoutDto{
		W: _gone_ecs_c.W,
	}
}

func (_gone_ecs_c *ScreenLayout) FromDto(_gone_ecs_d ScreenLayoutDto) {
	_gone_ecs_c.W = _gone_ecs_d.W
}

func (_gone_ecs_d ScreenLayoutDto) JSON() ([]byte, error) {
	return _gone__json.Marshal(_gone_ecs_d)
}

func (_gone_ecs_d ScreenLayoutDto) Debug() string {
	return _gone__fmt.Sprintf("%+v", _gone_ecs_d)
}

type ScreenModelDto struct {
	Value int
}

func (_gone_ecs_c *ScreenModel) Dto() ScreenModelDto {
	return ScreenModelDto{
		Value: _gone_ecs_c.Value,
	}
}

func (_gone_ecs_c *ScreenModel) FromDto(_gone_ecs_d ScreenModelDto) {
	_gone_ecs_c.Value = _gone_ecs_d.Value
}

func (_gone_ecs_d ScreenModelDto) JSON() ([]byte, error) {
	return _gone__json.Marshal(_gone_ecs_d)
}

func (_gone_ecs_d ScreenModelDto) Debug() string {
	return _gone__fmt.Sprintf("%+v", _gone_ecs_d)
}

type ScreenViewDto struct {
	Title string
}

func (_gone_ecs_c *ScreenView) Dto() ScreenViewDto {
	return ScreenViewDto{
		Title: _gone_ecs_c.Title,
	}
}

func (_gone_ecs_c *ScreenView) FromDto(_gone_ecs_d ScreenViewDto) {
	_gone_ecs_c.Title = _gone_ecs_d.Title
}

func (_gone_ecs_d ScreenViewDto) JSON() ([]byte, error) {
	return _gone__json.Marshal(_gone_ecs_d)
}

func (_gone_ecs_d ScreenViewDto) Debug() string {
	return _gone__fmt.Sprintf("%+v", _gone_ecs_d)
}

type SharedPosDto struct {
	X int
}

func (_gone_ecs_c *SharedPos) Dto() SharedPosDto {
	return SharedPosDto{
		X: _gone_ecs_c.X,
	}
}

func (_gone_ecs_c *SharedPos) FromDto(_gone_ecs_d SharedPosDto) {
	_gone_ecs_c.X = _gone_ecs_d.X
}

func (_gone_ecs_d SharedPosDto) JSON() ([]byte, error) {
	return _gone__json.Marshal(_gone_ecs_d)
}

func (_gone_ecs_d SharedPosDto) Debug() string {
	return _gone__fmt.Sprintf("%+v", _gone_ecs_d)
}

type SubScreenModelDto struct {
	ScreenModel ScreenModelDto
	Extra       int
}

func (_gone_ecs_c *SubScreenModel) Dto() SubScreenModelDto {
	return SubScreenModelDto{
		ScreenModel: _gone_ecs_c.ScreenModel.Dto(),
		Extra:       _gone_ecs_c.Extra,
	}
}

func (_gone_ecs_c *SubScreenModel) FromDto(_gone_ecs_d SubScreenModelDto) {
	_gone_ecs_c.ScreenModel.FromDto(_gone_ecs_d.ScreenModel)
	_gone_ecs_c.Extra = _gone_ecs_d.Extra
}

func (_gone_ecs_d SubScreenModelDto) JSON() ([]byte, error) {
	return _gone__json.Marshal(_gone_ecs_d)
}

func (_gone_ecs_d SubScreenModelDto) Debug() string {
	return _gone__fmt.Sprintf("%+v", _gone_ecs_d)
}

type SubScreenViewDto struct {
	ScreenView ScreenViewDto
	Foreground int
}

func (_gone_ecs_c *SubScreenView) Dto() SubScreenViewDto {
	return SubScreenViewDto{
		ScreenView: _gone_ecs_c.ScreenView.Dto(),
		Foreground: _gone_ecs_c.Foreground,
	}
}

func (_gone_ecs_c *SubScreenView) FromDto(_gone_ecs_d SubScreenViewDto) {
	_gone_ecs_c.ScreenView.FromDto(_gone_ecs_d.ScreenView)
	_gone_ecs_c.Foreground = _gone_ecs_d.Foreground
}

func (_gone_ecs_d SubScreenViewDto) JSON() ([]byte, error) {
	return _gone__json.Marshal(_gone_ecs_d)
}

func (_gone_ecs_d SubScreenViewDto) Debug() string {
	return _gone__fmt.Sprintf("%+v", _gone_ecs_d)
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
	Components: []ecs.Access{{
		Component: "gone.test/demo.SharedPos",
		Write:     true,
		Part:      false,
	}},
	Hash:    "28640535a1a2fa7656f2caaee29af8cf",
	OldHash: "394c40088e4747cba4558b33839433fc",
}

func (_gone_ecs_s *AlphaStorage) EcsDesc() *ecs.TypeDesc {
	return _AlphaDesc
}

func (_gone_ecs_e Alpha) EcsFields() []any {
	return []any{_gone_ecs_e.Pos}
}

type AlphaStorage struct {
	*ecs.BaseStorage
	world         ecs.WorldT
	compSharedPos ecs.ComponentStorage[SharedPos]
}

func NewAlphaStorage() *AlphaStorage {
	_gone_ecs_s := &AlphaStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *AlphaStorage) initBase() {
	if _AlphaType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_AlphaType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func AlphaStorageIn(_gone_ecs_w ecs.WorldT) *AlphaStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, Alpha_Type.Id).(*AlphaStorage)
	return _gone_ecs_s
}

func AlphaStorageInOrCreate(_gone_ecs_w ecs.WorldT) *AlphaStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, Alpha_Type.Id).(*AlphaStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewAlphaStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *AlphaStorage) TypeName() string {
	return _AlphaType.Name
}

func (_gone_ecs_s *AlphaStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *AlphaStorage) Version() int {
	return _AlphaDesc.Version
}

func (_gone_ecs_s *AlphaStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.SharedPos"},
	}
}

func (_gone_ecs_s *AlphaStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *AlphaStorage) Make(_gone_ecs_size ...int) Alpha {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: Alpha.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: Alpha.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compSharedPos.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compSharedPos.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compSharedPos.At(_gone_ecs_loc) = *new(SharedPos)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *AlphaStorage) entityAt(_gone_ecs_id ecs.Id) Alpha {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return Alpha{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Pos: _gone_ecs_s.compSharedPos.At(_gone_ecs_loc),
	}
}

func (_gone_ecs_s *AlphaStorage) Enum() func(yield func(Alpha) bool) {
	return func(_gone_ecs_yield func(Alpha) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(Alpha{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Pos: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *AlphaStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []SharedPos) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compSharedPos.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	return _gone_ecs_n, _gone_ecs_c0
}

func (_gone_ecs_s *AlphaStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(Alpha) bool) {
	return func(_gone_ecs_yield func(Alpha) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(Alpha{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Pos: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *AlphaStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *AlphaStorage) Each(_gone_ecs_fn func(Alpha)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *AlphaStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *AlphaStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type AlphaStorageI interface {
	AsAlpha(id ecs.Id) (Alpha, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e Alpha) Ref() ecs.Ref[Alpha] {
	return ecs.MakeRef[Alpha](_gone_ecs_e.Id)
}

func (_gone_ecs_e Alpha) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[Alpha] {
	return ecs.MakeRef[Alpha](_gone_ecs_id)
}

func (_gone_ecs_e Alpha) Dispose() {
	ecs.MakeRef[Alpha](_gone_ecs_e.Id).Dispose()
}

func (Alpha) EcsLoad(_gone_ecs_id ecs.Id) (Alpha, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *AlphaStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return Alpha{}, false
		}
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		return Alpha{
			Archetype: ecs.Archetype{
				Id: _gone_ecs_id,
			},
			Pos: _gone_ecs_s.compSharedPos.At(_gone_ecs_loc),
		}, true
	case AlphaStorageI:
		return _gone_ecs_s.AsAlpha(_gone_ecs_id)
	}
	return Alpha{}, false
}

func (Alpha) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *AlphaStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case AlphaStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (Alpha) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(AlphaStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *AlphaStorage) AsAlpha(_gone_ecs_id ecs.Id) (Alpha, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *AlphaStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *AlphaStorage) load(_gone_ecs_id ecs.Id) (Alpha, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return Alpha{}, false
	}
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return Alpha{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Pos: _gone_ecs_s.compSharedPos.At(_gone_ecs_loc),
	}, true
}

func (_gone_ecs_s *AlphaStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compSharedPos.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *AlphaStorage) Free(_gone_ecs_e Alpha) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *AlphaStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compSharedPos, _gone_ecs_perm)
}

func (_gone_ecs_s *AlphaStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals0 := make([]SharedPosDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals0[_gone_ecs_j] = _gone_ecs_s.compSharedPos.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals0, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals0); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *AlphaStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_vals0 []SharedPosDto
	_gone_ecs_present0 := false
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		case "gone.test/demo.SharedPos":
			_gone_ecs_present0 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.SharedPos", &_gone_ecs_vals0); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals0) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_present0 {
		_gone_ecs_vals0 = make([]SharedPosDto, len(_gone_ecs_ids))
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		ecs.RemapLoaded(_gone_ecs_vals0, _gone_ecs_remap)
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _gone_ecs_i, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compSharedPos.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compSharedPos.At(_gone_ecs_loc).FromDto(_gone_ecs_vals0[_gone_ecs_i])
		}
	}, nil
}

func (_gone_ecs_s *AlphaStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compSharedPos.Clear()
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
	Components: []ecs.Access{{
		Component: "gone.test/demo.SharedPos",
		Write:     true,
		Part:      false,
	}},
	Hash:    "ec76ce5f74aadcd7a789469c8a4bdef8",
	OldHash: "99ff29e65fc8a3d5e59ab0ebce85ec94",
}

func (_gone_ecs_s *BetaStorage) EcsDesc() *ecs.TypeDesc {
	return _BetaDesc
}

func (_gone_ecs_e Beta) EcsFields() []any {
	return []any{_gone_ecs_e.Pos}
}

type BetaStorage struct {
	*ecs.BaseStorage
	world         ecs.WorldT
	compSharedPos ecs.ComponentStorage[SharedPos]
}

func NewBetaStorage() *BetaStorage {
	_gone_ecs_s := &BetaStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *BetaStorage) initBase() {
	if _BetaType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_BetaType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func BetaStorageIn(_gone_ecs_w ecs.WorldT) *BetaStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, Beta_Type.Id).(*BetaStorage)
	return _gone_ecs_s
}

func BetaStorageInOrCreate(_gone_ecs_w ecs.WorldT) *BetaStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, Beta_Type.Id).(*BetaStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewBetaStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *BetaStorage) TypeName() string {
	return _BetaType.Name
}

func (_gone_ecs_s *BetaStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *BetaStorage) Version() int {
	return _BetaDesc.Version
}

func (_gone_ecs_s *BetaStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{},
	}
}

func (_gone_ecs_s *BetaStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *BetaStorage) Make(_gone_ecs_size ...int) Beta {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: Beta.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: Beta.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compSharedPos.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compSharedPos.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compSharedPos.At(_gone_ecs_loc) = *new(SharedPos)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *BetaStorage) entityAt(_gone_ecs_id ecs.Id) Beta {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return Beta{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Pos: _gone_ecs_s.compSharedPos.At(_gone_ecs_loc),
	}
}

func (_gone_ecs_s *BetaStorage) Enum() func(yield func(Beta) bool) {
	return func(_gone_ecs_yield func(Beta) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(Beta{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Pos: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *BetaStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []SharedPos) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compSharedPos.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	return _gone_ecs_n, _gone_ecs_c0
}

func (_gone_ecs_s *BetaStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(Beta) bool) {
	return func(_gone_ecs_yield func(Beta) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(Beta{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Pos: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *BetaStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *BetaStorage) Each(_gone_ecs_fn func(Beta)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *BetaStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *BetaStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type BetaStorageI interface {
	AsBeta(id ecs.Id) (Beta, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e Beta) Ref() ecs.Ref[Beta] {
	return ecs.MakeRef[Beta](_gone_ecs_e.Id)
}

func (_gone_ecs_e Beta) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[Beta] {
	return ecs.MakeRef[Beta](_gone_ecs_id)
}

func (_gone_ecs_e Beta) Dispose() {
	ecs.MakeRef[Beta](_gone_ecs_e.Id).Dispose()
}

func (Beta) EcsLoad(_gone_ecs_id ecs.Id) (Beta, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *BetaStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return Beta{}, false
		}
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		return Beta{
			Archetype: ecs.Archetype{
				Id: _gone_ecs_id,
			},
			Pos: _gone_ecs_s.compSharedPos.At(_gone_ecs_loc),
		}, true
	case BetaStorageI:
		return _gone_ecs_s.AsBeta(_gone_ecs_id)
	}
	return Beta{}, false
}

func (Beta) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *BetaStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case BetaStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (Beta) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(BetaStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *BetaStorage) AsBeta(_gone_ecs_id ecs.Id) (Beta, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *BetaStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *BetaStorage) load(_gone_ecs_id ecs.Id) (Beta, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return Beta{}, false
	}
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return Beta{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Pos: _gone_ecs_s.compSharedPos.At(_gone_ecs_loc),
	}, true
}

func (_gone_ecs_s *BetaStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compSharedPos.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *BetaStorage) Free(_gone_ecs_e Beta) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *BetaStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compSharedPos, _gone_ecs_perm)
}

func (_gone_ecs_s *BetaStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *BetaStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compSharedPos.ReserveAt(_gone_ecs_loc)
		}
	}, nil
}

func (_gone_ecs_s *BetaStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compSharedPos.Clear()
}

var _ButtonType = ecs.TypeId{
	Name:    "gone.test/demo.Button",
	Version: 4,
}
var Button_Type = &_ButtonType
var _ButtonDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Button",
	Kind:    ecs.KindArchetype,
	Version: 4,
	Fields: []ecs.FieldDesc{{
		Name:  "Pos",
		Type:  "*other.Pos",
		Flags: 4,
	}, {
		Name:  "Label",
		Type:  "*FancyLabel",
		Flags: 4,
	}, {
		Name:  "Clicks",
		Type:  "*Clicks",
		Flags: 4,
	}},
	Base: "gone.test/demo/other.Widget",
	Components: []ecs.Access{{
		Component: "gone.test/demo/other.Pos",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.FancyLabel",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo/other.BigLabel",
		Write:     true,
		Part:      true,
	}, {
		Component: "gone.test/demo/other.Label",
		Write:     true,
		Part:      true,
	}, {
		Component: "gone.test/demo.Clicks",
		Write:     true,
		Part:      false,
	}},
	Hash:    "a9e72c45a2bbbae7458056d0bd8c4f25",
	OldHash: "d3ca3148eaee63e064a0afafa181f400",
}

func (_gone_ecs_s *ButtonStorage) EcsDesc() *ecs.TypeDesc {
	return _ButtonDesc
}

func (_gone_ecs_e Button) EcsFields() []any {
	return []any{_gone_ecs_e.Pos, _gone_ecs_e.Label, _gone_ecs_e.Clicks}
}

type ButtonStorage struct {
	*ecs.BaseStorage
	world          ecs.WorldT
	compPos        ecs.ComponentStorage[other.Pos]
	compFancyLabel ecs.ComponentStorage[FancyLabel]
	compClicks     ecs.ComponentStorage[Clicks]
}

func NewButtonStorage() *ButtonStorage {
	_gone_ecs_s := &ButtonStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *ButtonStorage) initBase() {
	if _ButtonType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_ButtonType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func ButtonStorageIn(_gone_ecs_w ecs.WorldT) *ButtonStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, Button_Type.Id).(*ButtonStorage)
	return _gone_ecs_s
}

func ButtonStorageInOrCreate(_gone_ecs_w ecs.WorldT) *ButtonStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, Button_Type.Id).(*ButtonStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewButtonStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *ButtonStorage) TypeName() string {
	return _ButtonType.Name
}

func (_gone_ecs_s *ButtonStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *ButtonStorage) Version() int {
	return _ButtonDesc.Version
}

func (_gone_ecs_s *ButtonStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo/other.Pos", "gone.test/demo.FancyLabel", "gone.test/demo.Clicks"},
	}
}

func (_gone_ecs_s *ButtonStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *ButtonStorage) Make(_gone_ecs_size ...int) Button {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: Button.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: Button.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compPos.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compFancyLabel.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compClicks.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compPos.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compPos.At(_gone_ecs_loc) = *new(other.Pos)
	_gone_ecs_s.compFancyLabel.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compFancyLabel.At(_gone_ecs_loc) = *new(FancyLabel)
	_gone_ecs_s.compClicks.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compClicks.At(_gone_ecs_loc) = *new(Clicks)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *ButtonStorage) entityAt(_gone_ecs_id ecs.Id) Button {
	_gone_ecs_e := Button{}
	_gone_ecs_e.Id = _gone_ecs_id
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_e.Pos = _gone_ecs_s.compPos.At(_gone_ecs_loc)
	_gone_ecs_e.Label = _gone_ecs_s.compFancyLabel.At(_gone_ecs_loc)
	_gone_ecs_e.Clicks = _gone_ecs_s.compClicks.At(_gone_ecs_loc)
	_gone_ecs_e.Widget.Label = &_gone_ecs_e.Label.BigLabel.Label
	return _gone_ecs_e
}

func (_gone_ecs_s *ButtonStorage) Enum() func(yield func(Button) bool) {
	return func(_gone_ecs_yield func(Button) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				_gone_ecs_e := Button{}
				_gone_ecs_e.Id = _gone_ecs_id
				_gone_ecs_e.Pos = ecs.PageItem(_gone_ecs_c0, _gone_ecs_j)
				_gone_ecs_e.Label = ecs.PageItem(_gone_ecs_c1, _gone_ecs_j)
				_gone_ecs_e.Clicks = ecs.PageItem(_gone_ecs_c2, _gone_ecs_j)
				_gone_ecs_e.Widget.Label = &_gone_ecs_e.Label.BigLabel.Label
				if !_gone_ecs_yield(_gone_ecs_e) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *ButtonStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []other.Pos, _gone_ecs_c1 []FancyLabel, _gone_ecs_c2 []Clicks) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compPos.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	_gone_ecs_c1 = _gone_ecs_s.compFancyLabel.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c1))
	_gone_ecs_c2 = _gone_ecs_s.compClicks.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c2))
	return _gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2
}

func (_gone_ecs_s *ButtonStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(Button) bool) {
	return func(_gone_ecs_yield func(Button) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				_gone_ecs_e := Button{}
				_gone_ecs_e.Id = _gone_ecs_id
				_gone_ecs_e.Pos = ecs.PageItem(_gone_ecs_c0, _gone_ecs_j)
				_gone_ecs_e.Label = ecs.PageItem(_gone_ecs_c1, _gone_ecs_j)
				_gone_ecs_e.Clicks = ecs.PageItem(_gone_ecs_c2, _gone_ecs_j)
				_gone_ecs_e.Widget.Label = &_gone_ecs_e.Label.BigLabel.Label
				if !_gone_ecs_yield(_gone_ecs_e) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *ButtonStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *ButtonStorage) Each(_gone_ecs_fn func(Button)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *ButtonStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *ButtonStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type ButtonStorageI interface {
	other.WidgetStorageI
	AsButton(id ecs.Id) (Button, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e Button) Ref() ecs.Ref[Button] {
	return ecs.MakeRef[Button](_gone_ecs_e.Id)
}

func (_gone_ecs_e Button) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[Button] {
	return ecs.MakeRef[Button](_gone_ecs_id)
}

func (_gone_ecs_e Button) Dispose() {
	ecs.MakeRef[Button](_gone_ecs_e.Id).Dispose()
}

func (Button) EcsLoad(_gone_ecs_id ecs.Id) (Button, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *ButtonStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return Button{}, false
		}
		_gone_ecs_e := Button{}
		_gone_ecs_e.Id = _gone_ecs_id
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		_gone_ecs_e.Pos = _gone_ecs_s.compPos.At(_gone_ecs_loc)
		_gone_ecs_e.Label = _gone_ecs_s.compFancyLabel.At(_gone_ecs_loc)
		_gone_ecs_e.Clicks = _gone_ecs_s.compClicks.At(_gone_ecs_loc)
		_gone_ecs_e.Widget.Label = &_gone_ecs_e.Label.BigLabel.Label
		return _gone_ecs_e, true
	case ButtonStorageI:
		return _gone_ecs_s.AsButton(_gone_ecs_id)
	}
	return Button{}, false
}

func (Button) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *ButtonStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case ButtonStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (Button) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(ButtonStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *ButtonStorage) AsButton(_gone_ecs_id ecs.Id) (Button, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *ButtonStorage) AsWidget(_gone_ecs_id ecs.Id) (other.Widget, bool) {
	_gone_ecs_e, _gone_ecs_ok := _gone_ecs_s.load(_gone_ecs_id)
	if !_gone_ecs_ok {
		return other.Widget{}, false
	}
	return _gone_ecs_e.Widget, true
}

func (_gone_ecs_s *ButtonStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *ButtonStorage) load(_gone_ecs_id ecs.Id) (Button, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return Button{}, false
	}
	_gone_ecs_e := Button{}
	_gone_ecs_e.Id = _gone_ecs_id
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_e.Pos = _gone_ecs_s.compPos.At(_gone_ecs_loc)
	_gone_ecs_e.Label = _gone_ecs_s.compFancyLabel.At(_gone_ecs_loc)
	_gone_ecs_e.Clicks = _gone_ecs_s.compClicks.At(_gone_ecs_loc)
	_gone_ecs_e.Widget.Label = &_gone_ecs_e.Label.BigLabel.Label
	return _gone_ecs_e, true
}

func (_gone_ecs_s *ButtonStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compPos.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compFancyLabel.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compClicks.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *ButtonStorage) Free(_gone_ecs_e Button) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *ButtonStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compPos, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compFancyLabel, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compClicks, _gone_ecs_perm)
}

func (_gone_ecs_s *ButtonStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals0 := make([]other.PosDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals0[_gone_ecs_j] = _gone_ecs_s.compPos.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals0, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals0); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals1 := make([]FancyLabelDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals1[_gone_ecs_j] = _gone_ecs_s.compFancyLabel.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals1, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals1); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals2 := make([]ClicksDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals2[_gone_ecs_j] = _gone_ecs_s.compClicks.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals2, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals2); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *ButtonStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_vals0 []other.PosDto
	_gone_ecs_present0 := false
	var _gone_ecs_vals1 []FancyLabelDto
	_gone_ecs_present1 := false
	var _gone_ecs_vals2 []ClicksDto
	_gone_ecs_present2 := false
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		case "gone.test/demo/other.Pos":
			_gone_ecs_present0 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo/other.Pos", &_gone_ecs_vals0); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals0) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		case "gone.test/demo.FancyLabel":
			_gone_ecs_present1 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.FancyLabel", &_gone_ecs_vals1); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals1) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		case "gone.test/demo.Clicks":
			_gone_ecs_present2 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.Clicks", &_gone_ecs_vals2); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals2) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_present0 {
		_gone_ecs_vals0 = make([]other.PosDto, len(_gone_ecs_ids))
	}
	if !_gone_ecs_present1 {
		_gone_ecs_vals1 = make([]FancyLabelDto, len(_gone_ecs_ids))
	}
	if !_gone_ecs_present2 {
		_gone_ecs_vals2 = make([]ClicksDto, len(_gone_ecs_ids))
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		ecs.RemapLoaded(_gone_ecs_vals0, _gone_ecs_remap)
		ecs.RemapLoaded(_gone_ecs_vals1, _gone_ecs_remap)
		ecs.RemapLoaded(_gone_ecs_vals2, _gone_ecs_remap)
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _gone_ecs_i, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compPos.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compPos.At(_gone_ecs_loc).FromDto(_gone_ecs_vals0[_gone_ecs_i])
			_gone_ecs_s.compFancyLabel.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compFancyLabel.At(_gone_ecs_loc).FromDto(_gone_ecs_vals1[_gone_ecs_i])
			_gone_ecs_s.compClicks.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compClicks.At(_gone_ecs_loc).FromDto(_gone_ecs_vals2[_gone_ecs_i])
		}
	}, nil
}

func (_gone_ecs_s *ButtonStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compPos.Clear()
	_gone_ecs_s.compFancyLabel.Clear()
	_gone_ecs_s.compClicks.Clear()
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
		Flags: 4,
	}, {
		Name:  "Model",
		Type:  "*SubScreenModel",
		Flags: 4,
	}},
	Base: "gone.test/demo.SubScreen",
	Components: []ecs.Access{{
		Component: "gone.test/demo.ScreenLayout",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.DeepView",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.SubScreenView",
		Write:     true,
		Part:      true,
	}, {
		Component: "gone.test/demo.ScreenView",
		Write:     true,
		Part:      true,
	}, {
		Component: "gone.test/demo.SubScreenModel",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.ScreenModel",
		Write:     true,
		Part:      true,
	}},
	Hash:    "4d37000a631473537f10bca77621d7b1",
	OldHash: "1989e9de7f6a8a24c2ea1cf73ab4a8d4",
}

func (_gone_ecs_s *DeepScreenStorage) EcsDesc() *ecs.TypeDesc {
	return _DeepScreenDesc
}

func (_gone_ecs_e DeepScreen) EcsFields() []any {
	return []any{_gone_ecs_e.Layout, _gone_ecs_e.View, _gone_ecs_e.Model}
}

type DeepScreenStorage struct {
	*ecs.BaseStorage
	world              ecs.WorldT
	compScreenLayout   ecs.ComponentStorage[ScreenLayout]
	compDeepView       ecs.ComponentStorage[DeepView]
	compSubScreenModel ecs.ComponentStorage[SubScreenModel]
}

func NewDeepScreenStorage() *DeepScreenStorage {
	_gone_ecs_s := &DeepScreenStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *DeepScreenStorage) initBase() {
	if _DeepScreenType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_DeepScreenType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func DeepScreenStorageIn(_gone_ecs_w ecs.WorldT) *DeepScreenStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, DeepScreen_Type.Id).(*DeepScreenStorage)
	return _gone_ecs_s
}

func DeepScreenStorageInOrCreate(_gone_ecs_w ecs.WorldT) *DeepScreenStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, DeepScreen_Type.Id).(*DeepScreenStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewDeepScreenStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *DeepScreenStorage) TypeName() string {
	return _DeepScreenType.Name
}

func (_gone_ecs_s *DeepScreenStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *DeepScreenStorage) Version() int {
	return _DeepScreenDesc.Version
}

func (_gone_ecs_s *DeepScreenStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.ScreenLayout", "gone.test/demo.DeepView", "gone.test/demo.SubScreenModel"},
	}
}

func (_gone_ecs_s *DeepScreenStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *DeepScreenStorage) Make(_gone_ecs_size ...int) DeepScreen {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: DeepScreen.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: DeepScreen.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compScreenLayout.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compDeepView.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compSubScreenModel.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compScreenLayout.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compScreenLayout.At(_gone_ecs_loc) = *new(ScreenLayout)
	_gone_ecs_s.compDeepView.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compDeepView.At(_gone_ecs_loc) = *new(DeepView)
	_gone_ecs_s.compSubScreenModel.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compSubScreenModel.At(_gone_ecs_loc) = *new(SubScreenModel)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *DeepScreenStorage) entityAt(_gone_ecs_id ecs.Id) DeepScreen {
	_gone_ecs_e := DeepScreen{}
	_gone_ecs_e.Id = _gone_ecs_id
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_e.Layout = _gone_ecs_s.compScreenLayout.At(_gone_ecs_loc)
	_gone_ecs_e.View = _gone_ecs_s.compDeepView.At(_gone_ecs_loc)
	_gone_ecs_e.Model = _gone_ecs_s.compSubScreenModel.At(_gone_ecs_loc)
	_gone_ecs_e.SubScreen.View = &_gone_ecs_e.View.SubScreenView
	_gone_ecs_e.SubScreen.Screen.View = &_gone_ecs_e.View.SubScreenView.ScreenView
	_gone_ecs_e.SubScreen.Screen.Model = &_gone_ecs_e.Model.ScreenModel
	return _gone_ecs_e
}

func (_gone_ecs_s *DeepScreenStorage) Enum() func(yield func(DeepScreen) bool) {
	return func(_gone_ecs_yield func(DeepScreen) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				_gone_ecs_e := DeepScreen{}
				_gone_ecs_e.Id = _gone_ecs_id
				_gone_ecs_e.Layout = ecs.PageItem(_gone_ecs_c0, _gone_ecs_j)
				_gone_ecs_e.View = ecs.PageItem(_gone_ecs_c1, _gone_ecs_j)
				_gone_ecs_e.Model = ecs.PageItem(_gone_ecs_c2, _gone_ecs_j)
				_gone_ecs_e.SubScreen.View = &_gone_ecs_e.View.SubScreenView
				_gone_ecs_e.SubScreen.Screen.View = &_gone_ecs_e.View.SubScreenView.ScreenView
				_gone_ecs_e.SubScreen.Screen.Model = &_gone_ecs_e.Model.ScreenModel
				if !_gone_ecs_yield(_gone_ecs_e) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *DeepScreenStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []ScreenLayout, _gone_ecs_c1 []DeepView, _gone_ecs_c2 []SubScreenModel) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compScreenLayout.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	_gone_ecs_c1 = _gone_ecs_s.compDeepView.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c1))
	_gone_ecs_c2 = _gone_ecs_s.compSubScreenModel.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c2))
	return _gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2
}

func (_gone_ecs_s *DeepScreenStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(DeepScreen) bool) {
	return func(_gone_ecs_yield func(DeepScreen) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				_gone_ecs_e := DeepScreen{}
				_gone_ecs_e.Id = _gone_ecs_id
				_gone_ecs_e.Layout = ecs.PageItem(_gone_ecs_c0, _gone_ecs_j)
				_gone_ecs_e.View = ecs.PageItem(_gone_ecs_c1, _gone_ecs_j)
				_gone_ecs_e.Model = ecs.PageItem(_gone_ecs_c2, _gone_ecs_j)
				_gone_ecs_e.SubScreen.View = &_gone_ecs_e.View.SubScreenView
				_gone_ecs_e.SubScreen.Screen.View = &_gone_ecs_e.View.SubScreenView.ScreenView
				_gone_ecs_e.SubScreen.Screen.Model = &_gone_ecs_e.Model.ScreenModel
				if !_gone_ecs_yield(_gone_ecs_e) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *DeepScreenStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *DeepScreenStorage) Each(_gone_ecs_fn func(DeepScreen)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *DeepScreenStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *DeepScreenStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type DeepScreenStorageI interface {
	SubScreenStorageI
	AsDeepScreen(id ecs.Id) (DeepScreen, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e DeepScreen) Ref() ecs.Ref[DeepScreen] {
	return ecs.MakeRef[DeepScreen](_gone_ecs_e.Id)
}

func (_gone_ecs_e DeepScreen) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[DeepScreen] {
	return ecs.MakeRef[DeepScreen](_gone_ecs_id)
}

func (_gone_ecs_e DeepScreen) Dispose() {
	ecs.MakeRef[DeepScreen](_gone_ecs_e.Id).Dispose()
}

func (DeepScreen) EcsLoad(_gone_ecs_id ecs.Id) (DeepScreen, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *DeepScreenStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return DeepScreen{}, false
		}
		_gone_ecs_e := DeepScreen{}
		_gone_ecs_e.Id = _gone_ecs_id
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		_gone_ecs_e.Layout = _gone_ecs_s.compScreenLayout.At(_gone_ecs_loc)
		_gone_ecs_e.View = _gone_ecs_s.compDeepView.At(_gone_ecs_loc)
		_gone_ecs_e.Model = _gone_ecs_s.compSubScreenModel.At(_gone_ecs_loc)
		_gone_ecs_e.SubScreen.View = &_gone_ecs_e.View.SubScreenView
		_gone_ecs_e.SubScreen.Screen.View = &_gone_ecs_e.View.SubScreenView.ScreenView
		_gone_ecs_e.SubScreen.Screen.Model = &_gone_ecs_e.Model.ScreenModel
		return _gone_ecs_e, true
	case DeepScreenStorageI:
		return _gone_ecs_s.AsDeepScreen(_gone_ecs_id)
	}
	return DeepScreen{}, false
}

func (DeepScreen) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *DeepScreenStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case DeepScreenStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (DeepScreen) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(DeepScreenStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *DeepScreenStorage) AsDeepScreen(_gone_ecs_id ecs.Id) (DeepScreen, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *DeepScreenStorage) AsSubScreen(_gone_ecs_id ecs.Id) (SubScreen, bool) {
	_gone_ecs_e, _gone_ecs_ok := _gone_ecs_s.load(_gone_ecs_id)
	if !_gone_ecs_ok {
		return SubScreen{}, false
	}
	return _gone_ecs_e.SubScreen, true
}

func (_gone_ecs_s *DeepScreenStorage) AsScreen(_gone_ecs_id ecs.Id) (Screen, bool) {
	_gone_ecs_e, _gone_ecs_ok := _gone_ecs_s.load(_gone_ecs_id)
	if !_gone_ecs_ok {
		return Screen{}, false
	}
	return _gone_ecs_e.SubScreen.Screen, true
}

func (_gone_ecs_s *DeepScreenStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *DeepScreenStorage) load(_gone_ecs_id ecs.Id) (DeepScreen, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return DeepScreen{}, false
	}
	_gone_ecs_e := DeepScreen{}
	_gone_ecs_e.Id = _gone_ecs_id
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_e.Layout = _gone_ecs_s.compScreenLayout.At(_gone_ecs_loc)
	_gone_ecs_e.View = _gone_ecs_s.compDeepView.At(_gone_ecs_loc)
	_gone_ecs_e.Model = _gone_ecs_s.compSubScreenModel.At(_gone_ecs_loc)
	_gone_ecs_e.SubScreen.View = &_gone_ecs_e.View.SubScreenView
	_gone_ecs_e.SubScreen.Screen.View = &_gone_ecs_e.View.SubScreenView.ScreenView
	_gone_ecs_e.SubScreen.Screen.Model = &_gone_ecs_e.Model.ScreenModel
	return _gone_ecs_e, true
}

func (_gone_ecs_s *DeepScreenStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compScreenLayout.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compDeepView.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compSubScreenModel.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *DeepScreenStorage) Free(_gone_ecs_e DeepScreen) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *DeepScreenStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compScreenLayout, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compDeepView, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compSubScreenModel, _gone_ecs_perm)
}

func (_gone_ecs_s *DeepScreenStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals0 := make([]ScreenLayoutDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals0[_gone_ecs_j] = _gone_ecs_s.compScreenLayout.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals0, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals0); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals1 := make([]DeepViewDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals1[_gone_ecs_j] = _gone_ecs_s.compDeepView.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals1, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals1); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals2 := make([]SubScreenModelDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals2[_gone_ecs_j] = _gone_ecs_s.compSubScreenModel.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals2, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals2); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *DeepScreenStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_vals0 []ScreenLayoutDto
	_gone_ecs_present0 := false
	var _gone_ecs_vals1 []DeepViewDto
	_gone_ecs_present1 := false
	var _gone_ecs_vals2 []SubScreenModelDto
	_gone_ecs_present2 := false
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		case "gone.test/demo.ScreenLayout":
			_gone_ecs_present0 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.ScreenLayout", &_gone_ecs_vals0); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals0) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		case "gone.test/demo.DeepView":
			_gone_ecs_present1 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.DeepView", &_gone_ecs_vals1); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals1) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		case "gone.test/demo.SubScreenModel":
			_gone_ecs_present2 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.SubScreenModel", &_gone_ecs_vals2); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals2) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_present0 {
		_gone_ecs_vals0 = make([]ScreenLayoutDto, len(_gone_ecs_ids))
	}
	if !_gone_ecs_present1 {
		_gone_ecs_vals1 = make([]DeepViewDto, len(_gone_ecs_ids))
	}
	if !_gone_ecs_present2 {
		_gone_ecs_vals2 = make([]SubScreenModelDto, len(_gone_ecs_ids))
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		ecs.RemapLoaded(_gone_ecs_vals0, _gone_ecs_remap)
		ecs.RemapLoaded(_gone_ecs_vals1, _gone_ecs_remap)
		ecs.RemapLoaded(_gone_ecs_vals2, _gone_ecs_remap)
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _gone_ecs_i, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compScreenLayout.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compScreenLayout.At(_gone_ecs_loc).FromDto(_gone_ecs_vals0[_gone_ecs_i])
			_gone_ecs_s.compDeepView.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compDeepView.At(_gone_ecs_loc).FromDto(_gone_ecs_vals1[_gone_ecs_i])
			_gone_ecs_s.compSubScreenModel.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compSubScreenModel.At(_gone_ecs_loc).FromDto(_gone_ecs_vals2[_gone_ecs_i])
		}
	}, nil
}

func (_gone_ecs_s *DeepScreenStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compScreenLayout.Clear()
	_gone_ecs_s.compDeepView.Clear()
	_gone_ecs_s.compSubScreenModel.Clear()
}

var _DemoEntityType = ecs.TypeId{
	Name:    "gone.test/demo.DemoEntity",
	Version: 7,
}
var DemoEntity_Type = &_DemoEntityType
var _DemoEntityDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoEntity",
	Kind:    ecs.KindArchetype,
	Version: 7,
	Fields: []ecs.FieldDesc{{
		Name:  "Data",
		Type:  "*DemoComponent",
		Flags: 1028,
	}, {
		Name:  "When",
		Type:  "*time.Time",
		Flags: 0,
	}},
	Components: []ecs.Access{{
		Component: "gone.test/demo.DemoComponent",
		Write:     true,
		Part:      false,
	}, {
		Component: "time.Time",
		Write:     true,
		Part:      false,
	}},
	Hash: "1f1097ac6555293e34d40f0d3e143ccb",
}

func (_gone_ecs_s *DemoEntityStorage) EcsDesc() *ecs.TypeDesc {
	return _DemoEntityDesc
}

func (_gone_ecs_e DemoEntity) EcsFields() []any {
	return []any{_gone_ecs_e.Data, _gone_ecs_e.When}
}

type DemoEntityStorage struct {
	*ecs.BaseStorage
	world             ecs.WorldT
	compDemoComponent ecs.ComponentStorage[DemoComponent]
	compTime          ecs.ComponentStorage[time.Time]
}

func NewDemoEntityStorage() *DemoEntityStorage {
	_gone_ecs_s := &DemoEntityStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *DemoEntityStorage) initBase() {
	if _DemoEntityType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_DemoEntityType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func DemoEntityStorageIn(_gone_ecs_w ecs.WorldT) *DemoEntityStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, DemoEntity_Type.Id).(*DemoEntityStorage)
	return _gone_ecs_s
}

func DemoEntityStorageInOrCreate(_gone_ecs_w ecs.WorldT) *DemoEntityStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, DemoEntity_Type.Id).(*DemoEntityStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewDemoEntityStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *DemoEntityStorage) TypeName() string {
	return _DemoEntityType.Name
}

func (_gone_ecs_s *DemoEntityStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *DemoEntityStorage) Version() int {
	return _DemoEntityDesc.Version
}

func (_gone_ecs_s *DemoEntityStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.DemoComponent"},
	}
}

func (_gone_ecs_s *DemoEntityStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *DemoEntityStorage) Make(_gone_ecs_size ...int) DemoEntity {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: DemoEntity.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: DemoEntity.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compDemoComponent.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compTime.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compDemoComponent.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compDemoComponent.At(_gone_ecs_loc) = *new(DemoComponent)
	_gone_ecs_s.compTime.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compTime.At(_gone_ecs_loc) = *new(time.Time)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *DemoEntityStorage) entityAt(_gone_ecs_id ecs.Id) DemoEntity {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return DemoEntity{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Data: _gone_ecs_s.compDemoComponent.At(_gone_ecs_loc),
		When: _gone_ecs_s.compTime.At(_gone_ecs_loc),
	}
}

func (_gone_ecs_s *DemoEntityStorage) Enum() func(yield func(DemoEntity) bool) {
	return func(_gone_ecs_yield func(DemoEntity) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(DemoEntity{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Data: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
					When: ecs.PageItem(_gone_ecs_c1, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *DemoEntityStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []DemoComponent, _gone_ecs_c1 []time.Time) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compDemoComponent.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	_gone_ecs_c1 = _gone_ecs_s.compTime.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c1))
	return _gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1
}

func (_gone_ecs_s *DemoEntityStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(DemoEntity) bool) {
	return func(_gone_ecs_yield func(DemoEntity) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(DemoEntity{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Data: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
					When: ecs.PageItem(_gone_ecs_c1, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *DemoEntityStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *DemoEntityStorage) Each(_gone_ecs_fn func(DemoEntity)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *DemoEntityStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *DemoEntityStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type DemoEntityStorageI interface {
	AsDemoEntity(id ecs.Id) (DemoEntity, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e DemoEntity) Ref() ecs.Ref[DemoEntity] {
	return ecs.MakeRef[DemoEntity](_gone_ecs_e.Id)
}

func (_gone_ecs_e DemoEntity) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[DemoEntity] {
	return ecs.MakeRef[DemoEntity](_gone_ecs_id)
}

func (_gone_ecs_e DemoEntity) Dispose() {
	ecs.MakeRef[DemoEntity](_gone_ecs_e.Id).Dispose()
}

func (DemoEntity) EcsLoad(_gone_ecs_id ecs.Id) (DemoEntity, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *DemoEntityStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return DemoEntity{}, false
		}
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		return DemoEntity{
			Archetype: ecs.Archetype{
				Id: _gone_ecs_id,
			},
			Data: _gone_ecs_s.compDemoComponent.At(_gone_ecs_loc),
			When: _gone_ecs_s.compTime.At(_gone_ecs_loc),
		}, true
	case DemoEntityStorageI:
		return _gone_ecs_s.AsDemoEntity(_gone_ecs_id)
	}
	return DemoEntity{}, false
}

func (DemoEntity) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *DemoEntityStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case DemoEntityStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (DemoEntity) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(DemoEntityStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *DemoEntityStorage) AsDemoEntity(_gone_ecs_id ecs.Id) (DemoEntity, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *DemoEntityStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *DemoEntityStorage) load(_gone_ecs_id ecs.Id) (DemoEntity, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return DemoEntity{}, false
	}
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return DemoEntity{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Data: _gone_ecs_s.compDemoComponent.At(_gone_ecs_loc),
		When: _gone_ecs_s.compTime.At(_gone_ecs_loc),
	}, true
}

func (_gone_ecs_s *DemoEntityStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compDemoComponent.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compTime.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *DemoEntityStorage) Free(_gone_ecs_e DemoEntity) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *DemoEntityStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compDemoComponent, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compTime, _gone_ecs_perm)
}

func (_gone_ecs_s *DemoEntityStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals0 := make([]DemoComponentDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals0[_gone_ecs_j] = _gone_ecs_s.compDemoComponent.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals0, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals0); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *DemoEntityStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_vals0 []DemoComponentDto
	_gone_ecs_present0 := false
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		case "gone.test/demo.DemoComponent":
			_gone_ecs_present0 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.DemoComponent", &_gone_ecs_vals0); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals0) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_present0 {
		_gone_ecs_vals0 = make([]DemoComponentDto, len(_gone_ecs_ids))
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		ecs.RemapLoaded(_gone_ecs_vals0, _gone_ecs_remap)
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _gone_ecs_i, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compDemoComponent.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compDemoComponent.At(_gone_ecs_loc).FromDto(_gone_ecs_vals0[_gone_ecs_i])
			_gone_ecs_s.compTime.ReserveAt(_gone_ecs_loc)
		}
	}, nil
}

func (_gone_ecs_s *DemoEntityStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compDemoComponent.Clear()
	_gone_ecs_s.compTime.Clear()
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
	Components: []ecs.Access{{
		Component: "gone.test/demo/other.AccessComponent",
		Write:     true,
		Part:      false,
	}},
	Hash:    "61fcad74959815affcc60ced998f0fa9",
	OldHash: "a79f891e04d9b3d46ec46e9fcf23d1c8",
}

func (_gone_ecs_s *ImportedDataStorage) EcsDesc() *ecs.TypeDesc {
	return _ImportedDataDesc
}

func (_gone_ecs_e ImportedData) EcsFields() []any {
	return []any{_gone_ecs_e.Data}
}

type ImportedDataStorage struct {
	*ecs.BaseStorage
	world               ecs.WorldT
	compAccessComponent ecs.ComponentStorage[other.AccessComponent]
}

func NewImportedDataStorage() *ImportedDataStorage {
	_gone_ecs_s := &ImportedDataStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *ImportedDataStorage) initBase() {
	if _ImportedDataType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_ImportedDataType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func ImportedDataStorageIn(_gone_ecs_w ecs.WorldT) *ImportedDataStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, ImportedData_Type.Id).(*ImportedDataStorage)
	return _gone_ecs_s
}

func ImportedDataStorageInOrCreate(_gone_ecs_w ecs.WorldT) *ImportedDataStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, ImportedData_Type.Id).(*ImportedDataStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewImportedDataStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *ImportedDataStorage) TypeName() string {
	return _ImportedDataType.Name
}

func (_gone_ecs_s *ImportedDataStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *ImportedDataStorage) Version() int {
	return _ImportedDataDesc.Version
}

func (_gone_ecs_s *ImportedDataStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{},
	}
}

func (_gone_ecs_s *ImportedDataStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *ImportedDataStorage) Make(_gone_ecs_size ...int) ImportedData {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: ImportedData.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: ImportedData.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compAccessComponent.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compAccessComponent.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compAccessComponent.At(_gone_ecs_loc) = *new(other.AccessComponent)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *ImportedDataStorage) entityAt(_gone_ecs_id ecs.Id) ImportedData {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return ImportedData{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Data: _gone_ecs_s.compAccessComponent.At(_gone_ecs_loc),
	}
}

func (_gone_ecs_s *ImportedDataStorage) Enum() func(yield func(ImportedData) bool) {
	return func(_gone_ecs_yield func(ImportedData) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(ImportedData{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Data: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *ImportedDataStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []other.AccessComponent) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compAccessComponent.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	return _gone_ecs_n, _gone_ecs_c0
}

func (_gone_ecs_s *ImportedDataStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(ImportedData) bool) {
	return func(_gone_ecs_yield func(ImportedData) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(ImportedData{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Data: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *ImportedDataStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *ImportedDataStorage) Each(_gone_ecs_fn func(ImportedData)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *ImportedDataStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *ImportedDataStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type ImportedDataStorageI interface {
	AsImportedData(id ecs.Id) (ImportedData, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e ImportedData) Ref() ecs.Ref[ImportedData] {
	return ecs.MakeRef[ImportedData](_gone_ecs_e.Id)
}

func (_gone_ecs_e ImportedData) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[ImportedData] {
	return ecs.MakeRef[ImportedData](_gone_ecs_id)
}

func (_gone_ecs_e ImportedData) Dispose() {
	ecs.MakeRef[ImportedData](_gone_ecs_e.Id).Dispose()
}

func (ImportedData) EcsLoad(_gone_ecs_id ecs.Id) (ImportedData, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *ImportedDataStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return ImportedData{}, false
		}
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		return ImportedData{
			Archetype: ecs.Archetype{
				Id: _gone_ecs_id,
			},
			Data: _gone_ecs_s.compAccessComponent.At(_gone_ecs_loc),
		}, true
	case ImportedDataStorageI:
		return _gone_ecs_s.AsImportedData(_gone_ecs_id)
	}
	return ImportedData{}, false
}

func (ImportedData) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *ImportedDataStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case ImportedDataStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (ImportedData) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(ImportedDataStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *ImportedDataStorage) AsImportedData(_gone_ecs_id ecs.Id) (ImportedData, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *ImportedDataStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *ImportedDataStorage) load(_gone_ecs_id ecs.Id) (ImportedData, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return ImportedData{}, false
	}
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return ImportedData{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Data: _gone_ecs_s.compAccessComponent.At(_gone_ecs_loc),
	}, true
}

func (_gone_ecs_s *ImportedDataStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compAccessComponent.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *ImportedDataStorage) Free(_gone_ecs_e ImportedData) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *ImportedDataStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compAccessComponent, _gone_ecs_perm)
}

func (_gone_ecs_s *ImportedDataStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *ImportedDataStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compAccessComponent.ReserveAt(_gone_ecs_loc)
		}
	}, nil
}

func (_gone_ecs_s *ImportedDataStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compAccessComponent.Clear()
}

var _KnobType = ecs.TypeId{
	Name:    "gone.test/demo.Knob",
	Version: 4,
}
var Knob_Type = &_KnobType
var _KnobDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Knob",
	Kind:    ecs.KindArchetype,
	Version: 4,
	Fields: []ecs.FieldDesc{{
		Name:  "Pos",
		Type:  "*other.Pos",
		Flags: 4,
	}, {
		Name:  "Label",
		Type:  "*FancyLabel",
		Flags: 4,
	}, {
		Name:  "Power",
		Type:  "*other.Data",
		Flags: 4,
	}},
	Base: "gone.test/demo/other.Gadget",
	Components: []ecs.Access{{
		Component: "gone.test/demo/other.Pos",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.FancyLabel",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo/other.BigLabel",
		Write:     true,
		Part:      true,
	}, {
		Component: "gone.test/demo/other.Label",
		Write:     true,
		Part:      true,
	}, {
		Component: "gone.test/demo/other.Data",
		Write:     true,
		Part:      false,
	}},
	Hash:    "2829700fbd3f6de43299f74526742eea",
	OldHash: "f94cfdde039b581fb73b0113652d0b21",
}

func (_gone_ecs_s *KnobStorage) EcsDesc() *ecs.TypeDesc {
	return _KnobDesc
}

func (_gone_ecs_e Knob) EcsFields() []any {
	return []any{_gone_ecs_e.Pos, _gone_ecs_e.Label, _gone_ecs_e.Power}
}

type KnobStorage struct {
	*ecs.BaseStorage
	world          ecs.WorldT
	compPos        ecs.ComponentStorage[other.Pos]
	compFancyLabel ecs.ComponentStorage[FancyLabel]
	compData       ecs.ComponentStorage[other.Data]
}

func NewKnobStorage() *KnobStorage {
	_gone_ecs_s := &KnobStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *KnobStorage) initBase() {
	if _KnobType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_KnobType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func KnobStorageIn(_gone_ecs_w ecs.WorldT) *KnobStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, Knob_Type.Id).(*KnobStorage)
	return _gone_ecs_s
}

func KnobStorageInOrCreate(_gone_ecs_w ecs.WorldT) *KnobStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, Knob_Type.Id).(*KnobStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewKnobStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *KnobStorage) TypeName() string {
	return _KnobType.Name
}

func (_gone_ecs_s *KnobStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *KnobStorage) Version() int {
	return _KnobDesc.Version
}

func (_gone_ecs_s *KnobStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo/other.Pos", "gone.test/demo.FancyLabel", "gone.test/demo/other.Data"},
	}
}

func (_gone_ecs_s *KnobStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *KnobStorage) Make(_gone_ecs_size ...int) Knob {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: Knob.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: Knob.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compPos.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compFancyLabel.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compData.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compPos.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compPos.At(_gone_ecs_loc) = *new(other.Pos)
	_gone_ecs_s.compFancyLabel.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compFancyLabel.At(_gone_ecs_loc) = *new(FancyLabel)
	_gone_ecs_s.compData.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compData.At(_gone_ecs_loc) = *new(other.Data)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *KnobStorage) entityAt(_gone_ecs_id ecs.Id) Knob {
	_gone_ecs_e := Knob{}
	_gone_ecs_e.Id = _gone_ecs_id
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_e.Pos = _gone_ecs_s.compPos.At(_gone_ecs_loc)
	_gone_ecs_e.Label = _gone_ecs_s.compFancyLabel.At(_gone_ecs_loc)
	_gone_ecs_e.Power = _gone_ecs_s.compData.At(_gone_ecs_loc)
	_gone_ecs_e.Gadget.Label = &_gone_ecs_e.Label.BigLabel
	_gone_ecs_e.Gadget.Widget.Label = &_gone_ecs_e.Label.BigLabel.Label
	return _gone_ecs_e
}

func (_gone_ecs_s *KnobStorage) Enum() func(yield func(Knob) bool) {
	return func(_gone_ecs_yield func(Knob) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				_gone_ecs_e := Knob{}
				_gone_ecs_e.Id = _gone_ecs_id
				_gone_ecs_e.Pos = ecs.PageItem(_gone_ecs_c0, _gone_ecs_j)
				_gone_ecs_e.Label = ecs.PageItem(_gone_ecs_c1, _gone_ecs_j)
				_gone_ecs_e.Power = ecs.PageItem(_gone_ecs_c2, _gone_ecs_j)
				_gone_ecs_e.Gadget.Label = &_gone_ecs_e.Label.BigLabel
				_gone_ecs_e.Gadget.Widget.Label = &_gone_ecs_e.Label.BigLabel.Label
				if !_gone_ecs_yield(_gone_ecs_e) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *KnobStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []other.Pos, _gone_ecs_c1 []FancyLabel, _gone_ecs_c2 []other.Data) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compPos.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	_gone_ecs_c1 = _gone_ecs_s.compFancyLabel.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c1))
	_gone_ecs_c2 = _gone_ecs_s.compData.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c2))
	return _gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2
}

func (_gone_ecs_s *KnobStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(Knob) bool) {
	return func(_gone_ecs_yield func(Knob) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				_gone_ecs_e := Knob{}
				_gone_ecs_e.Id = _gone_ecs_id
				_gone_ecs_e.Pos = ecs.PageItem(_gone_ecs_c0, _gone_ecs_j)
				_gone_ecs_e.Label = ecs.PageItem(_gone_ecs_c1, _gone_ecs_j)
				_gone_ecs_e.Power = ecs.PageItem(_gone_ecs_c2, _gone_ecs_j)
				_gone_ecs_e.Gadget.Label = &_gone_ecs_e.Label.BigLabel
				_gone_ecs_e.Gadget.Widget.Label = &_gone_ecs_e.Label.BigLabel.Label
				if !_gone_ecs_yield(_gone_ecs_e) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *KnobStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *KnobStorage) Each(_gone_ecs_fn func(Knob)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *KnobStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *KnobStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type KnobStorageI interface {
	other.GadgetStorageI
	AsKnob(id ecs.Id) (Knob, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e Knob) Ref() ecs.Ref[Knob] {
	return ecs.MakeRef[Knob](_gone_ecs_e.Id)
}

func (_gone_ecs_e Knob) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[Knob] {
	return ecs.MakeRef[Knob](_gone_ecs_id)
}

func (_gone_ecs_e Knob) Dispose() {
	ecs.MakeRef[Knob](_gone_ecs_e.Id).Dispose()
}

func (Knob) EcsLoad(_gone_ecs_id ecs.Id) (Knob, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *KnobStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return Knob{}, false
		}
		_gone_ecs_e := Knob{}
		_gone_ecs_e.Id = _gone_ecs_id
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		_gone_ecs_e.Pos = _gone_ecs_s.compPos.At(_gone_ecs_loc)
		_gone_ecs_e.Label = _gone_ecs_s.compFancyLabel.At(_gone_ecs_loc)
		_gone_ecs_e.Power = _gone_ecs_s.compData.At(_gone_ecs_loc)
		_gone_ecs_e.Gadget.Label = &_gone_ecs_e.Label.BigLabel
		_gone_ecs_e.Gadget.Widget.Label = &_gone_ecs_e.Label.BigLabel.Label
		return _gone_ecs_e, true
	case KnobStorageI:
		return _gone_ecs_s.AsKnob(_gone_ecs_id)
	}
	return Knob{}, false
}

func (Knob) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *KnobStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case KnobStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (Knob) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(KnobStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *KnobStorage) AsKnob(_gone_ecs_id ecs.Id) (Knob, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *KnobStorage) AsGadget(_gone_ecs_id ecs.Id) (other.Gadget, bool) {
	_gone_ecs_e, _gone_ecs_ok := _gone_ecs_s.load(_gone_ecs_id)
	if !_gone_ecs_ok {
		return other.Gadget{}, false
	}
	return _gone_ecs_e.Gadget, true
}

func (_gone_ecs_s *KnobStorage) AsWidget(_gone_ecs_id ecs.Id) (other.Widget, bool) {
	_gone_ecs_e, _gone_ecs_ok := _gone_ecs_s.load(_gone_ecs_id)
	if !_gone_ecs_ok {
		return other.Widget{}, false
	}
	return _gone_ecs_e.Gadget.Widget, true
}

func (_gone_ecs_s *KnobStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *KnobStorage) load(_gone_ecs_id ecs.Id) (Knob, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return Knob{}, false
	}
	_gone_ecs_e := Knob{}
	_gone_ecs_e.Id = _gone_ecs_id
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_e.Pos = _gone_ecs_s.compPos.At(_gone_ecs_loc)
	_gone_ecs_e.Label = _gone_ecs_s.compFancyLabel.At(_gone_ecs_loc)
	_gone_ecs_e.Power = _gone_ecs_s.compData.At(_gone_ecs_loc)
	_gone_ecs_e.Gadget.Label = &_gone_ecs_e.Label.BigLabel
	_gone_ecs_e.Gadget.Widget.Label = &_gone_ecs_e.Label.BigLabel.Label
	return _gone_ecs_e, true
}

func (_gone_ecs_s *KnobStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compPos.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compFancyLabel.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compData.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *KnobStorage) Free(_gone_ecs_e Knob) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *KnobStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compPos, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compFancyLabel, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compData, _gone_ecs_perm)
}

func (_gone_ecs_s *KnobStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals0 := make([]other.PosDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals0[_gone_ecs_j] = _gone_ecs_s.compPos.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals0, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals0); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals1 := make([]FancyLabelDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals1[_gone_ecs_j] = _gone_ecs_s.compFancyLabel.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals1, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals1); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals2 := make([]other.DataDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals2[_gone_ecs_j] = _gone_ecs_s.compData.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals2, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals2); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *KnobStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_vals0 []other.PosDto
	_gone_ecs_present0 := false
	var _gone_ecs_vals1 []FancyLabelDto
	_gone_ecs_present1 := false
	var _gone_ecs_vals2 []other.DataDto
	_gone_ecs_present2 := false
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		case "gone.test/demo/other.Pos":
			_gone_ecs_present0 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo/other.Pos", &_gone_ecs_vals0); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals0) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		case "gone.test/demo.FancyLabel":
			_gone_ecs_present1 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.FancyLabel", &_gone_ecs_vals1); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals1) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		case "gone.test/demo/other.Data":
			_gone_ecs_present2 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo/other.Data", &_gone_ecs_vals2); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals2) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_present0 {
		_gone_ecs_vals0 = make([]other.PosDto, len(_gone_ecs_ids))
	}
	if !_gone_ecs_present1 {
		_gone_ecs_vals1 = make([]FancyLabelDto, len(_gone_ecs_ids))
	}
	if !_gone_ecs_present2 {
		_gone_ecs_vals2 = make([]other.DataDto, len(_gone_ecs_ids))
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		ecs.RemapLoaded(_gone_ecs_vals0, _gone_ecs_remap)
		ecs.RemapLoaded(_gone_ecs_vals1, _gone_ecs_remap)
		ecs.RemapLoaded(_gone_ecs_vals2, _gone_ecs_remap)
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _gone_ecs_i, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compPos.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compPos.At(_gone_ecs_loc).FromDto(_gone_ecs_vals0[_gone_ecs_i])
			_gone_ecs_s.compFancyLabel.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compFancyLabel.At(_gone_ecs_loc).FromDto(_gone_ecs_vals1[_gone_ecs_i])
			_gone_ecs_s.compData.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compData.At(_gone_ecs_loc).FromDto(_gone_ecs_vals2[_gone_ecs_i])
		}
	}, nil
}

func (_gone_ecs_s *KnobStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compPos.Clear()
	_gone_ecs_s.compFancyLabel.Clear()
	_gone_ecs_s.compData.Clear()
}

var _LinkerType = ecs.TypeId{
	Name:    "gone.test/demo.Linker",
	Version: 4,
}
var Linker_Type = &_LinkerType
var _LinkerDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Linker",
	Kind:    ecs.KindArchetype,
	Version: 4,
	Fields: []ecs.FieldDesc{{
		Name:  "Link",
		Type:  "*DemoLink",
		Flags: 4,
	}},
	Components: []ecs.Access{{
		Component: "gone.test/demo.DemoLink",
		Write:     true,
		Part:      false,
	}},
	Hash:    "f480dcbd63fa34492fa9d5d73126d8d6",
	OldHash: "3638352c5a7ba93a3421ee03526d285f",
}

func (_gone_ecs_s *LinkerStorage) EcsDesc() *ecs.TypeDesc {
	return _LinkerDesc
}

func (_gone_ecs_e Linker) EcsFields() []any {
	return []any{_gone_ecs_e.Link}
}

type LinkerStorage struct {
	*ecs.BaseStorage
	world        ecs.WorldT
	compDemoLink ecs.ComponentStorage[DemoLink]
}

func NewLinkerStorage() *LinkerStorage {
	_gone_ecs_s := &LinkerStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *LinkerStorage) initBase() {
	if _LinkerType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_LinkerType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func LinkerStorageIn(_gone_ecs_w ecs.WorldT) *LinkerStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, Linker_Type.Id).(*LinkerStorage)
	return _gone_ecs_s
}

func LinkerStorageInOrCreate(_gone_ecs_w ecs.WorldT) *LinkerStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, Linker_Type.Id).(*LinkerStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewLinkerStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *LinkerStorage) TypeName() string {
	return _LinkerType.Name
}

func (_gone_ecs_s *LinkerStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *LinkerStorage) Version() int {
	return _LinkerDesc.Version
}

func (_gone_ecs_s *LinkerStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.DemoLink"},
	}
}

func (_gone_ecs_s *LinkerStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *LinkerStorage) Make(_gone_ecs_size ...int) Linker {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: Linker.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: Linker.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compDemoLink.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compDemoLink.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compDemoLink.At(_gone_ecs_loc) = *new(DemoLink)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *LinkerStorage) entityAt(_gone_ecs_id ecs.Id) Linker {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return Linker{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Link: _gone_ecs_s.compDemoLink.At(_gone_ecs_loc),
	}
}

func (_gone_ecs_s *LinkerStorage) Enum() func(yield func(Linker) bool) {
	return func(_gone_ecs_yield func(Linker) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(Linker{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Link: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *LinkerStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []DemoLink) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compDemoLink.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	return _gone_ecs_n, _gone_ecs_c0
}

func (_gone_ecs_s *LinkerStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(Linker) bool) {
	return func(_gone_ecs_yield func(Linker) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(Linker{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Link: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *LinkerStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *LinkerStorage) Each(_gone_ecs_fn func(Linker)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *LinkerStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *LinkerStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type LinkerStorageI interface {
	AsLinker(id ecs.Id) (Linker, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e Linker) Ref() ecs.Ref[Linker] {
	return ecs.MakeRef[Linker](_gone_ecs_e.Id)
}

func (_gone_ecs_e Linker) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[Linker] {
	return ecs.MakeRef[Linker](_gone_ecs_id)
}

func (_gone_ecs_e Linker) Dispose() {
	ecs.MakeRef[Linker](_gone_ecs_e.Id).Dispose()
}

func (Linker) EcsLoad(_gone_ecs_id ecs.Id) (Linker, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *LinkerStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return Linker{}, false
		}
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		return Linker{
			Archetype: ecs.Archetype{
				Id: _gone_ecs_id,
			},
			Link: _gone_ecs_s.compDemoLink.At(_gone_ecs_loc),
		}, true
	case LinkerStorageI:
		return _gone_ecs_s.AsLinker(_gone_ecs_id)
	}
	return Linker{}, false
}

func (Linker) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *LinkerStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case LinkerStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (Linker) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(LinkerStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *LinkerStorage) AsLinker(_gone_ecs_id ecs.Id) (Linker, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *LinkerStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *LinkerStorage) load(_gone_ecs_id ecs.Id) (Linker, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return Linker{}, false
	}
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return Linker{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Link: _gone_ecs_s.compDemoLink.At(_gone_ecs_loc),
	}, true
}

func (_gone_ecs_s *LinkerStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compDemoLink.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *LinkerStorage) Free(_gone_ecs_e Linker) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *LinkerStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compDemoLink, _gone_ecs_perm)
}

func (_gone_ecs_s *LinkerStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals0 := make([]DemoLinkDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals0[_gone_ecs_j] = _gone_ecs_s.compDemoLink.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals0, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals0); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *LinkerStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_vals0 []DemoLinkDto
	_gone_ecs_present0 := false
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		case "gone.test/demo.DemoLink":
			_gone_ecs_present0 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.DemoLink", &_gone_ecs_vals0); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals0) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_present0 {
		_gone_ecs_vals0 = make([]DemoLinkDto, len(_gone_ecs_ids))
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		ecs.RemapLoaded(_gone_ecs_vals0, _gone_ecs_remap)
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _gone_ecs_i, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compDemoLink.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compDemoLink.At(_gone_ecs_loc).FromDto(_gone_ecs_vals0[_gone_ecs_i])
		}
	}, nil
}

func (_gone_ecs_s *LinkerStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compDemoLink.Clear()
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
	Components: []ecs.Access{{
		Component: "gone.test/demo.DemoComponent",
		Write:     true,
		Part:      false,
	}},
	Hash:    "e0f3a4352fd5d99564b3d81e15ec7caf",
	OldHash: "32d9a6ed83866eeb053d47f46fc68ad2",
}

func (_gone_ecs_s *OverlayStorage) EcsDesc() *ecs.TypeDesc {
	return _OverlayDesc
}

func (_gone_ecs_e Overlay) EcsFields() []any {
	return []any{_gone_ecs_e.Data}
}

type OverlayStorage struct {
	*ecs.BaseStorage
	world             ecs.WorldT
	compDemoComponent ecs.ComponentStorage[DemoComponent]
}

func NewOverlayStorage() *OverlayStorage {
	_gone_ecs_s := &OverlayStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *OverlayStorage) initBase() {
	if _OverlayType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_OverlayType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
		_gone_ecs_s.compDemoComponent.SetRare(2)
	}
}

func OverlayStorageIn(_gone_ecs_w ecs.WorldT) *OverlayStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, Overlay_Type.Id).(*OverlayStorage)
	return _gone_ecs_s
}

func OverlayStorageInOrCreate(_gone_ecs_w ecs.WorldT) *OverlayStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, Overlay_Type.Id).(*OverlayStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewOverlayStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *OverlayStorage) TypeName() string {
	return _OverlayType.Name
}

func (_gone_ecs_s *OverlayStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *OverlayStorage) Version() int {
	return _OverlayDesc.Version
}

func (_gone_ecs_s *OverlayStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.DemoComponent"},
	}
}

func (_gone_ecs_s *OverlayStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *OverlayStorage) Make(_gone_ecs_size ...int) Overlay {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: Overlay.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: Overlay.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compDemoComponent.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compDemoComponent.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compDemoComponent.At(_gone_ecs_loc) = *new(DemoComponent)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *OverlayStorage) entityAt(_gone_ecs_id ecs.Id) Overlay {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return Overlay{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Data: _gone_ecs_s.compDemoComponent.At(_gone_ecs_loc),
	}
}

func (_gone_ecs_s *OverlayStorage) Enum() func(yield func(Overlay) bool) {
	return func(_gone_ecs_yield func(Overlay) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(Overlay{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Data: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *OverlayStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []DemoComponent) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compDemoComponent.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	return _gone_ecs_n, _gone_ecs_c0
}

func (_gone_ecs_s *OverlayStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(Overlay) bool) {
	return func(_gone_ecs_yield func(Overlay) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(Overlay{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Data: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *OverlayStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *OverlayStorage) Each(_gone_ecs_fn func(Overlay)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *OverlayStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *OverlayStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type OverlayStorageI interface {
	AsOverlay(id ecs.Id) (Overlay, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e Overlay) Ref() ecs.Ref[Overlay] {
	return ecs.MakeRef[Overlay](_gone_ecs_e.Id)
}

func (_gone_ecs_e Overlay) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[Overlay] {
	return ecs.MakeRef[Overlay](_gone_ecs_id)
}

func (_gone_ecs_e Overlay) Dispose() {
	ecs.MakeRef[Overlay](_gone_ecs_e.Id).Dispose()
}

func (Overlay) EcsLoad(_gone_ecs_id ecs.Id) (Overlay, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *OverlayStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return Overlay{}, false
		}
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		return Overlay{
			Archetype: ecs.Archetype{
				Id: _gone_ecs_id,
			},
			Data: _gone_ecs_s.compDemoComponent.At(_gone_ecs_loc),
		}, true
	case OverlayStorageI:
		return _gone_ecs_s.AsOverlay(_gone_ecs_id)
	}
	return Overlay{}, false
}

func (Overlay) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *OverlayStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case OverlayStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (Overlay) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(OverlayStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *OverlayStorage) AsOverlay(_gone_ecs_id ecs.Id) (Overlay, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *OverlayStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *OverlayStorage) load(_gone_ecs_id ecs.Id) (Overlay, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return Overlay{}, false
	}
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return Overlay{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Data: _gone_ecs_s.compDemoComponent.At(_gone_ecs_loc),
	}, true
}

func (_gone_ecs_s *OverlayStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compDemoComponent.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *OverlayStorage) Free(_gone_ecs_e Overlay) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *OverlayStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compDemoComponent, _gone_ecs_perm)
}

func (_gone_ecs_s *OverlayStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals0 := make([]DemoComponentDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals0[_gone_ecs_j] = _gone_ecs_s.compDemoComponent.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals0, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals0); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *OverlayStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_vals0 []DemoComponentDto
	_gone_ecs_present0 := false
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		case "gone.test/demo.DemoComponent":
			_gone_ecs_present0 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.DemoComponent", &_gone_ecs_vals0); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals0) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_present0 {
		_gone_ecs_vals0 = make([]DemoComponentDto, len(_gone_ecs_ids))
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		ecs.RemapLoaded(_gone_ecs_vals0, _gone_ecs_remap)
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _gone_ecs_i, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compDemoComponent.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compDemoComponent.At(_gone_ecs_loc).FromDto(_gone_ecs_vals0[_gone_ecs_i])
		}
	}, nil
}

func (_gone_ecs_s *OverlayStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compDemoComponent.Clear()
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
	Components: []ecs.Access{{
		Component: "gone.test/demo.PairA",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.PairB",
		Write:     true,
		Part:      false,
	}},
	Hash:    "338759cbe6f5bea2e735d305dd9d68d1",
	OldHash: "09e7fbcb7bace0111adcc0e293825097",
}

func (_gone_ecs_s *PairEntityStorage) EcsDesc() *ecs.TypeDesc {
	return _PairEntityDesc
}

func (_gone_ecs_e PairEntity) EcsFields() []any {
	return []any{_gone_ecs_e.A, _gone_ecs_e.B}
}

type PairEntityStorage struct {
	*ecs.BaseStorage
	world     ecs.WorldT
	compPairA ecs.ComponentStorage[PairA]
	compPairB ecs.ComponentStorage[PairB]
}

func NewPairEntityStorage() *PairEntityStorage {
	_gone_ecs_s := &PairEntityStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *PairEntityStorage) initBase() {
	if _PairEntityType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_PairEntityType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func PairEntityStorageIn(_gone_ecs_w ecs.WorldT) *PairEntityStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, PairEntity_Type.Id).(*PairEntityStorage)
	return _gone_ecs_s
}

func PairEntityStorageInOrCreate(_gone_ecs_w ecs.WorldT) *PairEntityStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, PairEntity_Type.Id).(*PairEntityStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewPairEntityStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *PairEntityStorage) TypeName() string {
	return _PairEntityType.Name
}

func (_gone_ecs_s *PairEntityStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *PairEntityStorage) Version() int {
	return _PairEntityDesc.Version
}

func (_gone_ecs_s *PairEntityStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.PairA", "gone.test/demo.PairB"},
	}
}

func (_gone_ecs_s *PairEntityStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *PairEntityStorage) Make(_gone_ecs_size ...int) PairEntity {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: PairEntity.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: PairEntity.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compPairA.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compPairB.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compPairA.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compPairA.At(_gone_ecs_loc) = *new(PairA)
	_gone_ecs_s.compPairB.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compPairB.At(_gone_ecs_loc) = *new(PairB)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *PairEntityStorage) entityAt(_gone_ecs_id ecs.Id) PairEntity {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return PairEntity{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		A: _gone_ecs_s.compPairA.At(_gone_ecs_loc),
		B: _gone_ecs_s.compPairB.At(_gone_ecs_loc),
	}
}

func (_gone_ecs_s *PairEntityStorage) Enum() func(yield func(PairEntity) bool) {
	return func(_gone_ecs_yield func(PairEntity) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(PairEntity{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					A: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
					B: ecs.PageItem(_gone_ecs_c1, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *PairEntityStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []PairA, _gone_ecs_c1 []PairB) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compPairA.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	_gone_ecs_c1 = _gone_ecs_s.compPairB.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c1))
	return _gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1
}

func (_gone_ecs_s *PairEntityStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(PairEntity) bool) {
	return func(_gone_ecs_yield func(PairEntity) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(PairEntity{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					A: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
					B: ecs.PageItem(_gone_ecs_c1, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *PairEntityStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *PairEntityStorage) Each(_gone_ecs_fn func(PairEntity)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *PairEntityStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *PairEntityStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type PairEntityStorageI interface {
	AsPairEntity(id ecs.Id) (PairEntity, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e PairEntity) Ref() ecs.Ref[PairEntity] {
	return ecs.MakeRef[PairEntity](_gone_ecs_e.Id)
}

func (_gone_ecs_e PairEntity) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[PairEntity] {
	return ecs.MakeRef[PairEntity](_gone_ecs_id)
}

func (_gone_ecs_e PairEntity) Dispose() {
	ecs.MakeRef[PairEntity](_gone_ecs_e.Id).Dispose()
}

func (PairEntity) EcsLoad(_gone_ecs_id ecs.Id) (PairEntity, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *PairEntityStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return PairEntity{}, false
		}
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		return PairEntity{
			Archetype: ecs.Archetype{
				Id: _gone_ecs_id,
			},
			A: _gone_ecs_s.compPairA.At(_gone_ecs_loc),
			B: _gone_ecs_s.compPairB.At(_gone_ecs_loc),
		}, true
	case PairEntityStorageI:
		return _gone_ecs_s.AsPairEntity(_gone_ecs_id)
	}
	return PairEntity{}, false
}

func (PairEntity) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *PairEntityStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case PairEntityStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (PairEntity) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(PairEntityStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *PairEntityStorage) AsPairEntity(_gone_ecs_id ecs.Id) (PairEntity, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *PairEntityStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *PairEntityStorage) load(_gone_ecs_id ecs.Id) (PairEntity, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return PairEntity{}, false
	}
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return PairEntity{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		A: _gone_ecs_s.compPairA.At(_gone_ecs_loc),
		B: _gone_ecs_s.compPairB.At(_gone_ecs_loc),
	}, true
}

func (_gone_ecs_s *PairEntityStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compPairA.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compPairB.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *PairEntityStorage) Free(_gone_ecs_e PairEntity) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *PairEntityStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compPairA, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compPairB, _gone_ecs_perm)
}

func (_gone_ecs_s *PairEntityStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals0 := make([]PairADto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals0[_gone_ecs_j] = _gone_ecs_s.compPairA.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals0, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals0); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals1 := make([]PairBDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals1[_gone_ecs_j] = _gone_ecs_s.compPairB.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals1, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals1); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *PairEntityStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_vals0 []PairADto
	_gone_ecs_present0 := false
	var _gone_ecs_vals1 []PairBDto
	_gone_ecs_present1 := false
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		case "gone.test/demo.PairA":
			_gone_ecs_present0 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.PairA", &_gone_ecs_vals0); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals0) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		case "gone.test/demo.PairB":
			_gone_ecs_present1 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.PairB", &_gone_ecs_vals1); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals1) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_present0 {
		_gone_ecs_vals0 = make([]PairADto, len(_gone_ecs_ids))
	}
	if !_gone_ecs_present1 {
		_gone_ecs_vals1 = make([]PairBDto, len(_gone_ecs_ids))
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		ecs.RemapLoaded(_gone_ecs_vals0, _gone_ecs_remap)
		ecs.RemapLoaded(_gone_ecs_vals1, _gone_ecs_remap)
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _gone_ecs_i, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compPairA.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compPairA.At(_gone_ecs_loc).FromDto(_gone_ecs_vals0[_gone_ecs_i])
			_gone_ecs_s.compPairB.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compPairB.At(_gone_ecs_loc).FromDto(_gone_ecs_vals1[_gone_ecs_i])
		}
	}, nil
}

func (_gone_ecs_s *PairEntityStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compPairA.Clear()
	_gone_ecs_s.compPairB.Clear()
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
		Flags: 4,
	}},
	Base: "gone.test/demo.Screen",
	Components: []ecs.Access{{
		Component: "gone.test/demo.ScreenLayout",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.ScreenView",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.ScreenModel",
		Write:     true,
		Part:      false,
	}},
	Hash:    "55af518c3416fa1f6d65d16a9e082c0b",
	OldHash: "301bccbe7b9c75f0f05192cfc66e69ac",
}

func (_gone_ecs_s *PlainScreenStorage) EcsDesc() *ecs.TypeDesc {
	return _PlainScreenDesc
}

func (_gone_ecs_e PlainScreen) EcsFields() []any {
	return []any{_gone_ecs_e.Layout, _gone_ecs_e.View, _gone_ecs_e.Model}
}

type PlainScreenStorage struct {
	*ecs.BaseStorage
	world            ecs.WorldT
	compScreenLayout ecs.ComponentStorage[ScreenLayout]
	compScreenView   ecs.ComponentStorage[ScreenView]
	compScreenModel  ecs.ComponentStorage[ScreenModel]
}

func NewPlainScreenStorage() *PlainScreenStorage {
	_gone_ecs_s := &PlainScreenStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *PlainScreenStorage) initBase() {
	if _PlainScreenType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_PlainScreenType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func PlainScreenStorageIn(_gone_ecs_w ecs.WorldT) *PlainScreenStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, PlainScreen_Type.Id).(*PlainScreenStorage)
	return _gone_ecs_s
}

func PlainScreenStorageInOrCreate(_gone_ecs_w ecs.WorldT) *PlainScreenStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, PlainScreen_Type.Id).(*PlainScreenStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewPlainScreenStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *PlainScreenStorage) TypeName() string {
	return _PlainScreenType.Name
}

func (_gone_ecs_s *PlainScreenStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *PlainScreenStorage) Version() int {
	return _PlainScreenDesc.Version
}

func (_gone_ecs_s *PlainScreenStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.ScreenLayout", "gone.test/demo.ScreenView", "gone.test/demo.ScreenModel"},
	}
}

func (_gone_ecs_s *PlainScreenStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *PlainScreenStorage) Make(_gone_ecs_size ...int) PlainScreen {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: PlainScreen.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: PlainScreen.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compScreenLayout.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compScreenView.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compScreenModel.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compScreenLayout.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compScreenLayout.At(_gone_ecs_loc) = *new(ScreenLayout)
	_gone_ecs_s.compScreenView.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compScreenView.At(_gone_ecs_loc) = *new(ScreenView)
	_gone_ecs_s.compScreenModel.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compScreenModel.At(_gone_ecs_loc) = *new(ScreenModel)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *PlainScreenStorage) entityAt(_gone_ecs_id ecs.Id) PlainScreen {
	_gone_ecs_e := PlainScreen{}
	_gone_ecs_e.Id = _gone_ecs_id
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_e.Layout = _gone_ecs_s.compScreenLayout.At(_gone_ecs_loc)
	_gone_ecs_e.View = _gone_ecs_s.compScreenView.At(_gone_ecs_loc)
	_gone_ecs_e.Model = _gone_ecs_s.compScreenModel.At(_gone_ecs_loc)
	_gone_ecs_e.Screen.Model = _gone_ecs_e.Model
	return _gone_ecs_e
}

func (_gone_ecs_s *PlainScreenStorage) Enum() func(yield func(PlainScreen) bool) {
	return func(_gone_ecs_yield func(PlainScreen) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				_gone_ecs_e := PlainScreen{}
				_gone_ecs_e.Id = _gone_ecs_id
				_gone_ecs_e.Layout = ecs.PageItem(_gone_ecs_c0, _gone_ecs_j)
				_gone_ecs_e.View = ecs.PageItem(_gone_ecs_c1, _gone_ecs_j)
				_gone_ecs_e.Model = ecs.PageItem(_gone_ecs_c2, _gone_ecs_j)
				_gone_ecs_e.Screen.Model = _gone_ecs_e.Model
				if !_gone_ecs_yield(_gone_ecs_e) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *PlainScreenStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []ScreenLayout, _gone_ecs_c1 []ScreenView, _gone_ecs_c2 []ScreenModel) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compScreenLayout.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	_gone_ecs_c1 = _gone_ecs_s.compScreenView.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c1))
	_gone_ecs_c2 = _gone_ecs_s.compScreenModel.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c2))
	return _gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2
}

func (_gone_ecs_s *PlainScreenStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(PlainScreen) bool) {
	return func(_gone_ecs_yield func(PlainScreen) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				_gone_ecs_e := PlainScreen{}
				_gone_ecs_e.Id = _gone_ecs_id
				_gone_ecs_e.Layout = ecs.PageItem(_gone_ecs_c0, _gone_ecs_j)
				_gone_ecs_e.View = ecs.PageItem(_gone_ecs_c1, _gone_ecs_j)
				_gone_ecs_e.Model = ecs.PageItem(_gone_ecs_c2, _gone_ecs_j)
				_gone_ecs_e.Screen.Model = _gone_ecs_e.Model
				if !_gone_ecs_yield(_gone_ecs_e) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *PlainScreenStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *PlainScreenStorage) Each(_gone_ecs_fn func(PlainScreen)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *PlainScreenStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *PlainScreenStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type PlainScreenStorageI interface {
	ScreenStorageI
	AsPlainScreen(id ecs.Id) (PlainScreen, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e PlainScreen) Ref() ecs.Ref[PlainScreen] {
	return ecs.MakeRef[PlainScreen](_gone_ecs_e.Id)
}

func (_gone_ecs_e PlainScreen) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[PlainScreen] {
	return ecs.MakeRef[PlainScreen](_gone_ecs_id)
}

func (_gone_ecs_e PlainScreen) Dispose() {
	ecs.MakeRef[PlainScreen](_gone_ecs_e.Id).Dispose()
}

func (PlainScreen) EcsLoad(_gone_ecs_id ecs.Id) (PlainScreen, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *PlainScreenStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return PlainScreen{}, false
		}
		_gone_ecs_e := PlainScreen{}
		_gone_ecs_e.Id = _gone_ecs_id
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		_gone_ecs_e.Layout = _gone_ecs_s.compScreenLayout.At(_gone_ecs_loc)
		_gone_ecs_e.View = _gone_ecs_s.compScreenView.At(_gone_ecs_loc)
		_gone_ecs_e.Model = _gone_ecs_s.compScreenModel.At(_gone_ecs_loc)
		_gone_ecs_e.Screen.Model = _gone_ecs_e.Model
		return _gone_ecs_e, true
	case PlainScreenStorageI:
		return _gone_ecs_s.AsPlainScreen(_gone_ecs_id)
	}
	return PlainScreen{}, false
}

func (PlainScreen) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *PlainScreenStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case PlainScreenStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (PlainScreen) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(PlainScreenStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *PlainScreenStorage) AsPlainScreen(_gone_ecs_id ecs.Id) (PlainScreen, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *PlainScreenStorage) AsScreen(_gone_ecs_id ecs.Id) (Screen, bool) {
	_gone_ecs_e, _gone_ecs_ok := _gone_ecs_s.load(_gone_ecs_id)
	if !_gone_ecs_ok {
		return Screen{}, false
	}
	return _gone_ecs_e.Screen, true
}

func (_gone_ecs_s *PlainScreenStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *PlainScreenStorage) load(_gone_ecs_id ecs.Id) (PlainScreen, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return PlainScreen{}, false
	}
	_gone_ecs_e := PlainScreen{}
	_gone_ecs_e.Id = _gone_ecs_id
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_e.Layout = _gone_ecs_s.compScreenLayout.At(_gone_ecs_loc)
	_gone_ecs_e.View = _gone_ecs_s.compScreenView.At(_gone_ecs_loc)
	_gone_ecs_e.Model = _gone_ecs_s.compScreenModel.At(_gone_ecs_loc)
	_gone_ecs_e.Screen.Model = _gone_ecs_e.Model
	return _gone_ecs_e, true
}

func (_gone_ecs_s *PlainScreenStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compScreenLayout.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compScreenView.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compScreenModel.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *PlainScreenStorage) Free(_gone_ecs_e PlainScreen) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *PlainScreenStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compScreenLayout, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compScreenView, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compScreenModel, _gone_ecs_perm)
}

func (_gone_ecs_s *PlainScreenStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals0 := make([]ScreenLayoutDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals0[_gone_ecs_j] = _gone_ecs_s.compScreenLayout.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals0, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals0); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals1 := make([]ScreenViewDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals1[_gone_ecs_j] = _gone_ecs_s.compScreenView.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals1, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals1); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals2 := make([]ScreenModelDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals2[_gone_ecs_j] = _gone_ecs_s.compScreenModel.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals2, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals2); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *PlainScreenStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_vals0 []ScreenLayoutDto
	_gone_ecs_present0 := false
	var _gone_ecs_vals1 []ScreenViewDto
	_gone_ecs_present1 := false
	var _gone_ecs_vals2 []ScreenModelDto
	_gone_ecs_present2 := false
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		case "gone.test/demo.ScreenLayout":
			_gone_ecs_present0 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.ScreenLayout", &_gone_ecs_vals0); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals0) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		case "gone.test/demo.ScreenView":
			_gone_ecs_present1 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.ScreenView", &_gone_ecs_vals1); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals1) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		case "gone.test/demo.ScreenModel":
			_gone_ecs_present2 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.ScreenModel", &_gone_ecs_vals2); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals2) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_present0 {
		_gone_ecs_vals0 = make([]ScreenLayoutDto, len(_gone_ecs_ids))
	}
	if !_gone_ecs_present1 {
		_gone_ecs_vals1 = make([]ScreenViewDto, len(_gone_ecs_ids))
	}
	if !_gone_ecs_present2 {
		_gone_ecs_vals2 = make([]ScreenModelDto, len(_gone_ecs_ids))
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		ecs.RemapLoaded(_gone_ecs_vals0, _gone_ecs_remap)
		ecs.RemapLoaded(_gone_ecs_vals1, _gone_ecs_remap)
		ecs.RemapLoaded(_gone_ecs_vals2, _gone_ecs_remap)
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _gone_ecs_i, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compScreenLayout.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compScreenLayout.At(_gone_ecs_loc).FromDto(_gone_ecs_vals0[_gone_ecs_i])
			_gone_ecs_s.compScreenView.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compScreenView.At(_gone_ecs_loc).FromDto(_gone_ecs_vals1[_gone_ecs_i])
			_gone_ecs_s.compScreenModel.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compScreenModel.At(_gone_ecs_loc).FromDto(_gone_ecs_vals2[_gone_ecs_i])
		}
	}, nil
}

func (_gone_ecs_s *PlainScreenStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compScreenLayout.Clear()
	_gone_ecs_s.compScreenView.Clear()
	_gone_ecs_s.compScreenModel.Clear()
}

type ScreenStorageI interface {
	AsScreen(id ecs.Id) (Screen, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e Screen) Ref() ecs.Ref[Screen] {
	return ecs.MakeRef[Screen](_gone_ecs_e.Id)
}

func (_gone_ecs_e Screen) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[Screen] {
	return ecs.MakeRef[Screen](_gone_ecs_id)
}

func (_gone_ecs_e Screen) Dispose() {
	ecs.MakeRef[Screen](_gone_ecs_e.Id).Dispose()
}

func (Screen) EcsLoad(_gone_ecs_id ecs.Id) (Screen, bool) {
	_gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(ScreenStorageI)
	if !_gone_ecs_ok {
		return Screen{}, false
	}
	return _gone_ecs_s.AsScreen(_gone_ecs_id)
}

func (Screen) EcsRelease(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(ScreenStorageI)
	if !_gone_ecs_ok {
		return false
	}
	return _gone_ecs_s.ReleaseId(_gone_ecs_id)
}

func (Screen) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(ScreenStorageI)
	return _gone_ecs_ok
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
		Flags: 12,
	}, {
		Name:  "Model",
		Type:  "*SubScreenModel",
		Flags: 4,
	}},
	Base: "gone.test/demo.Screen",
	Components: []ecs.Access{{
		Component: "gone.test/demo.ScreenLayout",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.SubScreenView",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.ScreenView",
		Write:     true,
		Part:      true,
	}, {
		Component: "gone.test/demo.SubScreenModel",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.ScreenModel",
		Write:     true,
		Part:      true,
	}},
	Hash:    "590c5a5b560588fe990075ac0b9f28f6",
	OldHash: "97b393925f29c12e45c375fc0d0468ff",
}

func (_gone_ecs_s *SubScreenStorage) EcsDesc() *ecs.TypeDesc {
	return _SubScreenDesc
}

func (_gone_ecs_e SubScreen) EcsFields() []any {
	return []any{_gone_ecs_e.Layout, _gone_ecs_e.View, _gone_ecs_e.Model}
}

type SubScreenStorage struct {
	*ecs.BaseStorage
	world              ecs.WorldT
	compScreenLayout   ecs.ComponentStorage[ScreenLayout]
	compSubScreenView  ecs.ComponentStorage[SubScreenView]
	compSubScreenModel ecs.ComponentStorage[SubScreenModel]
}

func NewSubScreenStorage() *SubScreenStorage {
	_gone_ecs_s := &SubScreenStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *SubScreenStorage) initBase() {
	if _SubScreenType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_SubScreenType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func SubScreenStorageIn(_gone_ecs_w ecs.WorldT) *SubScreenStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, SubScreen_Type.Id).(*SubScreenStorage)
	return _gone_ecs_s
}

func SubScreenStorageInOrCreate(_gone_ecs_w ecs.WorldT) *SubScreenStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, SubScreen_Type.Id).(*SubScreenStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewSubScreenStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *SubScreenStorage) TypeName() string {
	return _SubScreenType.Name
}

func (_gone_ecs_s *SubScreenStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *SubScreenStorage) Version() int {
	return _SubScreenDesc.Version
}

func (_gone_ecs_s *SubScreenStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{"gone.test/demo.ScreenLayout", "gone.test/demo.SubScreenView", "gone.test/demo.SubScreenModel"},
	}
}

func (_gone_ecs_s *SubScreenStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *SubScreenStorage) Make(_gone_ecs_size ...int) SubScreen {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: SubScreen.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: SubScreen.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compScreenLayout.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compSubScreenView.NewBlock(_gone_ecs_loc)
		_gone_ecs_s.compSubScreenModel.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compScreenLayout.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compScreenLayout.At(_gone_ecs_loc) = *new(ScreenLayout)
	_gone_ecs_s.compSubScreenView.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compSubScreenView.At(_gone_ecs_loc) = *new(SubScreenView)
	_gone_ecs_s.compSubScreenModel.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compSubScreenModel.At(_gone_ecs_loc) = *new(SubScreenModel)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *SubScreenStorage) entityAt(_gone_ecs_id ecs.Id) SubScreen {
	_gone_ecs_e := SubScreen{}
	_gone_ecs_e.Id = _gone_ecs_id
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_e.Layout = _gone_ecs_s.compScreenLayout.At(_gone_ecs_loc)
	_gone_ecs_e.View = _gone_ecs_s.compSubScreenView.At(_gone_ecs_loc)
	_gone_ecs_e.Model = _gone_ecs_s.compSubScreenModel.At(_gone_ecs_loc)
	_gone_ecs_e.Screen.View = &_gone_ecs_e.View.ScreenView
	_gone_ecs_e.Screen.Model = &_gone_ecs_e.Model.ScreenModel
	return _gone_ecs_e
}

func (_gone_ecs_s *SubScreenStorage) Enum() func(yield func(SubScreen) bool) {
	return func(_gone_ecs_yield func(SubScreen) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				_gone_ecs_e := SubScreen{}
				_gone_ecs_e.Id = _gone_ecs_id
				_gone_ecs_e.Layout = ecs.PageItem(_gone_ecs_c0, _gone_ecs_j)
				_gone_ecs_e.View = ecs.PageItem(_gone_ecs_c1, _gone_ecs_j)
				_gone_ecs_e.Model = ecs.PageItem(_gone_ecs_c2, _gone_ecs_j)
				_gone_ecs_e.Screen.View = &_gone_ecs_e.View.ScreenView
				_gone_ecs_e.Screen.Model = &_gone_ecs_e.Model.ScreenModel
				if !_gone_ecs_yield(_gone_ecs_e) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *SubScreenStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []ScreenLayout, _gone_ecs_c1 []SubScreenView, _gone_ecs_c2 []SubScreenModel) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compScreenLayout.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	_gone_ecs_c1 = _gone_ecs_s.compSubScreenView.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c1))
	_gone_ecs_c2 = _gone_ecs_s.compSubScreenModel.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c2))
	return _gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2
}

func (_gone_ecs_s *SubScreenStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(SubScreen) bool) {
	return func(_gone_ecs_yield func(SubScreen) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0, _gone_ecs_c1, _gone_ecs_c2 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				_gone_ecs_e := SubScreen{}
				_gone_ecs_e.Id = _gone_ecs_id
				_gone_ecs_e.Layout = ecs.PageItem(_gone_ecs_c0, _gone_ecs_j)
				_gone_ecs_e.View = ecs.PageItem(_gone_ecs_c1, _gone_ecs_j)
				_gone_ecs_e.Model = ecs.PageItem(_gone_ecs_c2, _gone_ecs_j)
				_gone_ecs_e.Screen.View = &_gone_ecs_e.View.ScreenView
				_gone_ecs_e.Screen.Model = &_gone_ecs_e.Model.ScreenModel
				if !_gone_ecs_yield(_gone_ecs_e) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *SubScreenStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *SubScreenStorage) Each(_gone_ecs_fn func(SubScreen)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *SubScreenStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *SubScreenStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type SubScreenStorageI interface {
	ScreenStorageI
	AsSubScreen(id ecs.Id) (SubScreen, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e SubScreen) Ref() ecs.Ref[SubScreen] {
	return ecs.MakeRef[SubScreen](_gone_ecs_e.Id)
}

func (_gone_ecs_e SubScreen) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[SubScreen] {
	return ecs.MakeRef[SubScreen](_gone_ecs_id)
}

func (_gone_ecs_e SubScreen) Dispose() {
	ecs.MakeRef[SubScreen](_gone_ecs_e.Id).Dispose()
}

func (SubScreen) EcsLoad(_gone_ecs_id ecs.Id) (SubScreen, bool) {
	_gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(SubScreenStorageI)
	if !_gone_ecs_ok {
		return SubScreen{}, false
	}
	return _gone_ecs_s.AsSubScreen(_gone_ecs_id)
}

func (SubScreen) EcsRelease(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(SubScreenStorageI)
	if !_gone_ecs_ok {
		return false
	}
	return _gone_ecs_s.ReleaseId(_gone_ecs_id)
}

func (SubScreen) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(SubScreenStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *SubScreenStorage) AsSubScreen(_gone_ecs_id ecs.Id) (SubScreen, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *SubScreenStorage) AsScreen(_gone_ecs_id ecs.Id) (Screen, bool) {
	_gone_ecs_e, _gone_ecs_ok := _gone_ecs_s.load(_gone_ecs_id)
	if !_gone_ecs_ok {
		return Screen{}, false
	}
	return _gone_ecs_e.Screen, true
}

func (_gone_ecs_s *SubScreenStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *SubScreenStorage) load(_gone_ecs_id ecs.Id) (SubScreen, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return SubScreen{}, false
	}
	_gone_ecs_e := SubScreen{}
	_gone_ecs_e.Id = _gone_ecs_id
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_e.Layout = _gone_ecs_s.compScreenLayout.At(_gone_ecs_loc)
	_gone_ecs_e.View = _gone_ecs_s.compSubScreenView.At(_gone_ecs_loc)
	_gone_ecs_e.Model = _gone_ecs_s.compSubScreenModel.At(_gone_ecs_loc)
	_gone_ecs_e.Screen.View = &_gone_ecs_e.View.ScreenView
	_gone_ecs_e.Screen.Model = &_gone_ecs_e.Model.ScreenModel
	return _gone_ecs_e, true
}

func (_gone_ecs_s *SubScreenStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compScreenLayout.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compSubScreenView.FreeAt(_gone_ecs_loc)
	_gone_ecs_s.compSubScreenModel.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *SubScreenStorage) Free(_gone_ecs_e SubScreen) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *SubScreenStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compScreenLayout, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compSubScreenView, _gone_ecs_perm)
	ecs.CompactColumn(&_gone_ecs_s.compSubScreenModel, _gone_ecs_perm)
}

func (_gone_ecs_s *SubScreenStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals0 := make([]ScreenLayoutDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals0[_gone_ecs_j] = _gone_ecs_s.compScreenLayout.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals0, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals0); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals1 := make([]SubScreenViewDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals1[_gone_ecs_j] = _gone_ecs_s.compSubScreenView.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals1, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals1); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	_gone_ecs_vals2 := make([]SubScreenModelDto, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_vals2[_gone_ecs_j] = _gone_ecs_s.compSubScreenModel.At(_gone_ecs_s.Loc(_gone_ecs_id)).Dto()
	}
	ecs.FilterSaved(_gone_ecs_vals2, _gone_ecs_filter)
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_vals2); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *SubScreenStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_vals0 []ScreenLayoutDto
	_gone_ecs_present0 := false
	var _gone_ecs_vals1 []SubScreenViewDto
	_gone_ecs_present1 := false
	var _gone_ecs_vals2 []SubScreenModelDto
	_gone_ecs_present2 := false
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		case "gone.test/demo.ScreenLayout":
			_gone_ecs_present0 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.ScreenLayout", &_gone_ecs_vals0); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals0) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		case "gone.test/demo.SubScreenView":
			_gone_ecs_present1 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.SubScreenView", &_gone_ecs_vals1); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals1) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		case "gone.test/demo.SubScreenModel":
			_gone_ecs_present2 = true
			if _gone_ecs_err := ecs.DecodeMigrated(_gone_ecs_w, "gone.test/demo.SubScreenModel", &_gone_ecs_vals2); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			if len(_gone_ecs_vals2) != len(_gone_ecs_ids) {
				return nil, ecs.ErrInvalidSave
			}
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_present0 {
		_gone_ecs_vals0 = make([]ScreenLayoutDto, len(_gone_ecs_ids))
	}
	if !_gone_ecs_present1 {
		_gone_ecs_vals1 = make([]SubScreenViewDto, len(_gone_ecs_ids))
	}
	if !_gone_ecs_present2 {
		_gone_ecs_vals2 = make([]SubScreenModelDto, len(_gone_ecs_ids))
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		ecs.RemapLoaded(_gone_ecs_vals0, _gone_ecs_remap)
		ecs.RemapLoaded(_gone_ecs_vals1, _gone_ecs_remap)
		ecs.RemapLoaded(_gone_ecs_vals2, _gone_ecs_remap)
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _gone_ecs_i, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compScreenLayout.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compScreenLayout.At(_gone_ecs_loc).FromDto(_gone_ecs_vals0[_gone_ecs_i])
			_gone_ecs_s.compSubScreenView.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compSubScreenView.At(_gone_ecs_loc).FromDto(_gone_ecs_vals1[_gone_ecs_i])
			_gone_ecs_s.compSubScreenModel.ReserveAt(_gone_ecs_loc)
			_gone_ecs_s.compSubScreenModel.At(_gone_ecs_loc).FromDto(_gone_ecs_vals2[_gone_ecs_i])
		}
	}, nil
}

func (_gone_ecs_s *SubScreenStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compScreenLayout.Clear()
	_gone_ecs_s.compSubScreenView.Clear()
	_gone_ecs_s.compSubScreenModel.Clear()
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
	Components: []ecs.Access{{
		Component: "gone.test/demo.TempLink",
		Write:     true,
		Part:      false,
	}},
	Hash:    "83995b8e4240961d4fbcf511943b2c72",
	OldHash: "26978895f29d04d7e588392b190265f4",
}

func (_gone_ecs_s *TempEntityStorage) EcsDesc() *ecs.TypeDesc {
	return _TempEntityDesc
}

func (_gone_ecs_e TempEntity) EcsFields() []any {
	return []any{_gone_ecs_e.Link}
}

type TempEntityStorage struct {
	*ecs.BaseStorage
	world        ecs.WorldT
	compTempLink ecs.ComponentStorage[TempLink]
}

func NewTempEntityStorage() *TempEntityStorage {
	_gone_ecs_s := &TempEntityStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *TempEntityStorage) initBase() {
	if _TempEntityType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_TempEntityType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func TempEntityStorageIn(_gone_ecs_w ecs.WorldT) *TempEntityStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, TempEntity_Type.Id).(*TempEntityStorage)
	return _gone_ecs_s
}

func TempEntityStorageInOrCreate(_gone_ecs_w ecs.WorldT) *TempEntityStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, TempEntity_Type.Id).(*TempEntityStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewTempEntityStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *TempEntityStorage) TypeName() string {
	return _TempEntityType.Name
}

func (_gone_ecs_s *TempEntityStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *TempEntityStorage) Version() int {
	return _TempEntityDesc.Version
}

func (_gone_ecs_s *TempEntityStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{},
	}
}

func (_gone_ecs_s *TempEntityStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *TempEntityStorage) Make(_gone_ecs_size ...int) TempEntity {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: TempEntity.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: TempEntity.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compTempLink.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compTempLink.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compTempLink.At(_gone_ecs_loc) = *new(TempLink)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *TempEntityStorage) entityAt(_gone_ecs_id ecs.Id) TempEntity {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return TempEntity{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Link: _gone_ecs_s.compTempLink.At(_gone_ecs_loc),
	}
}

func (_gone_ecs_s *TempEntityStorage) Enum() func(yield func(TempEntity) bool) {
	return func(_gone_ecs_yield func(TempEntity) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(TempEntity{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Link: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *TempEntityStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []TempLink) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compTempLink.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	return _gone_ecs_n, _gone_ecs_c0
}

func (_gone_ecs_s *TempEntityStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(TempEntity) bool) {
	return func(_gone_ecs_yield func(TempEntity) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(TempEntity{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					Link: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *TempEntityStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *TempEntityStorage) Each(_gone_ecs_fn func(TempEntity)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *TempEntityStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *TempEntityStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type TempEntityStorageI interface {
	AsTempEntity(id ecs.Id) (TempEntity, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e TempEntity) Ref() ecs.Ref[TempEntity] {
	return ecs.MakeRef[TempEntity](_gone_ecs_e.Id)
}

func (_gone_ecs_e TempEntity) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[TempEntity] {
	return ecs.MakeRef[TempEntity](_gone_ecs_id)
}

func (_gone_ecs_e TempEntity) Dispose() {
	ecs.MakeRef[TempEntity](_gone_ecs_e.Id).Dispose()
}

func (TempEntity) EcsLoad(_gone_ecs_id ecs.Id) (TempEntity, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *TempEntityStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return TempEntity{}, false
		}
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		return TempEntity{
			Archetype: ecs.Archetype{
				Id: _gone_ecs_id,
			},
			Link: _gone_ecs_s.compTempLink.At(_gone_ecs_loc),
		}, true
	case TempEntityStorageI:
		return _gone_ecs_s.AsTempEntity(_gone_ecs_id)
	}
	return TempEntity{}, false
}

func (TempEntity) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *TempEntityStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case TempEntityStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (TempEntity) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(TempEntityStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *TempEntityStorage) AsTempEntity(_gone_ecs_id ecs.Id) (TempEntity, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *TempEntityStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *TempEntityStorage) load(_gone_ecs_id ecs.Id) (TempEntity, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return TempEntity{}, false
	}
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return TempEntity{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		Link: _gone_ecs_s.compTempLink.At(_gone_ecs_loc),
	}, true
}

func (_gone_ecs_s *TempEntityStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compTempLink.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *TempEntityStorage) Free(_gone_ecs_e TempEntity) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *TempEntityStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compTempLink, _gone_ecs_perm)
}

func (_gone_ecs_s *TempEntityStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *TempEntityStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compTempLink.ReserveAt(_gone_ecs_loc)
		}
	}, nil
}

func (_gone_ecs_s *TempEntityStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compTempLink.Clear()
}

var _WatcherType = ecs.TypeId{
	Name:    "gone.test/demo.Watcher",
	Version: 1,
}
var Watcher_Type = &_WatcherType
var _WatcherDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.Watcher",
	Kind:    ecs.KindArchetype,
	Version: 1,
	Fields: []ecs.FieldDesc{{
		Name:  "W",
		Type:  "*Watched",
		Flags: 0,
	}},
	Components: []ecs.Access{{
		Component: "gone.test/demo.Watched",
		Write:     true,
		Part:      false,
	}},
	Hash:    "3aac2023188d7ad4cb74ac21fc3c9561",
	OldHash: "afc1fe6a9bcae157e1642cc709686815",
}

func (_gone_ecs_s *WatcherStorage) EcsDesc() *ecs.TypeDesc {
	return _WatcherDesc
}

func (_gone_ecs_e Watcher) EcsFields() []any {
	return []any{_gone_ecs_e.W}
}

type WatcherStorage struct {
	*ecs.BaseStorage
	world       ecs.WorldT
	compWatched ecs.ComponentStorage[Watched]
}

func NewWatcherStorage() *WatcherStorage {
	_gone_ecs_s := &WatcherStorage{}
	_gone_ecs_s.initBase()
	return _gone_ecs_s
}

func (_gone_ecs_s *WatcherStorage) initBase() {
	if _WatcherType.Id == 0 {
		RegisterWorld()
	}
	if _gone_ecs_s.BaseStorage == nil {
		_gone_ecs_b := ecs.MakeBaseStorageWorld(_WatcherType.Id, _gone_ecs_s.world)
		_gone_ecs_s.BaseStorage = &_gone_ecs_b
	}
}

func WatcherStorageIn(_gone_ecs_w ecs.WorldT) *WatcherStorage {
	_gone_ecs_s, _ := ecs.StorageFor(_gone_ecs_w, Watcher_Type.Id).(*WatcherStorage)
	return _gone_ecs_s
}

func WatcherStorageInOrCreate(_gone_ecs_w ecs.WorldT) *WatcherStorage {
	if _gone_ecs_s, _gone_ecs_ok := ecs.StorageFor(_gone_ecs_w, Watcher_Type.Id).(*WatcherStorage); _gone_ecs_ok {
		return _gone_ecs_s
	}
	_gone_ecs_s := NewWatcherStorage()
	_gone_ecs_s.SetWorld(_gone_ecs_w)
	return _gone_ecs_s
}

func (_gone_ecs_s *WatcherStorage) TypeName() string {
	return _WatcherType.Name
}

func (_gone_ecs_s *WatcherStorage) SetWorld(_gone_ecs_world ecs.WorldT) {
	if _gone_ecs_s.BaseStorage != nil && _gone_ecs_s.world != _gone_ecs_world {
		ecs.UnregisterStorage(_gone_ecs_s.world, _gone_ecs_s.TypeId(), _gone_ecs_s)
	}
	_gone_ecs_s.world = _gone_ecs_world
	_gone_ecs_s.initBase()
	_gone_ecs_s.BaseStorage.SetWorld(_gone_ecs_world)
	ecs.RegisterStorage(_gone_ecs_world, _gone_ecs_s)
}

func (_gone_ecs_s *WatcherStorage) Version() int {
	return _WatcherDesc.Version
}

func (_gone_ecs_s *WatcherStorage) EcsSaveStorage() ecs.SaveStorage {
	return ecs.SaveStorage{
		Name:       _gone_ecs_s.TypeName(),
		Version:    _gone_ecs_s.Version(),
		Hash:       _gone_ecs_s.EcsDesc().Fingerprint(),
		Components: []string{},
	}
}

func (_gone_ecs_s *WatcherStorage) ClearAll() {
	_gone_ecs_s.Reset()
}

func (_gone_ecs_s *WatcherStorage) Make(_gone_ecs_size ...int) Watcher {
	if len(_gone_ecs_size) > 1 {
		panic("ecs: Watcher.Make: at most one block size")
	}
	if len(_gone_ecs_size) == 1 {
		_gone_ecs_n := _gone_ecs_size[0]
		if _gone_ecs_n <= 0 {
			panic("ecs: Watcher.Make: block size must be positive")
		}
		_gone_ecs_block := _gone_ecs_s.ForgeBlock(_gone_ecs_n)
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_block)
		_gone_ecs_s.compWatched.NewBlock(_gone_ecs_loc)
		return _gone_ecs_s.entityAt(_gone_ecs_block)
	}
	_gone_ecs_id := _gone_ecs_s.ForgeId()
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	_gone_ecs_s.compWatched.ReserveAt(_gone_ecs_loc)
	*_gone_ecs_s.compWatched.At(_gone_ecs_loc) = *new(Watched)
	return _gone_ecs_s.entityAt(_gone_ecs_id)
}

func (_gone_ecs_s *WatcherStorage) entityAt(_gone_ecs_id ecs.Id) Watcher {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return Watcher{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		W: _gone_ecs_s.compWatched.At(_gone_ecs_loc),
	}
}

func (_gone_ecs_s *WatcherStorage) Enum() func(yield func(Watcher) bool) {
	return func(_gone_ecs_yield func(Watcher) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRuns(); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(Watcher{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					W: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *WatcherStorage) pagesAt(_gone_ecs_l ecs.Loc) (_gone_ecs_n int, _gone_ecs_c0 []Watched) {
	_gone_ecs_n = _gone_ecs_l.Len
	_gone_ecs_c0 = _gone_ecs_s.compWatched.Page(_gone_ecs_l)
	_gone_ecs_n = min(_gone_ecs_n, len(_gone_ecs_c0))
	return _gone_ecs_n, _gone_ecs_c0
}

func (_gone_ecs_s *WatcherStorage) EnumPart(_gone_ecs_part ecs.Part) func(yield func(Watcher) bool) {
	return func(_gone_ecs_yield func(Watcher) bool) {
		for _gone_ecs_r := _gone_ecs_s.EntityRunsOf(_gone_ecs_part); _gone_ecs_r.Next(); {
			_gone_ecs_n, _gone_ecs_c0 := _gone_ecs_s.pagesAt(_gone_ecs_r.Loc())
			for _gone_ecs_j := range _gone_ecs_r.Take(_gone_ecs_n) {
				_gone_ecs_id := _gone_ecs_r.Id(_gone_ecs_j)
				if _gone_ecs_id.IsNull() {
					continue
				}
				if !_gone_ecs_yield(Watcher{
					Archetype: ecs.Archetype{
						Id: _gone_ecs_id,
					},
					W: ecs.PageItem(_gone_ecs_c0, _gone_ecs_j),
				}) {
					_gone_ecs_r.Stop()
					return
				}
			}
		}
	}
}

func (_gone_ecs_s *WatcherStorage) Len() int {
	return int(_gone_ecs_s.EntitiesCount())
}

func (_gone_ecs_s *WatcherStorage) Each(_gone_ecs_fn func(Watcher)) {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_fn(_gone_ecs_e)
	}
}

func (_gone_ecs_s *WatcherStorage) EcsItems() func(yield func(ecs.Id, any) bool) {
	return func(_gone_ecs_yield func(ecs.Id, any) bool) {
		for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
			if !_gone_ecs_yield(_gone_ecs_id, _gone_ecs_s.entityAt(_gone_ecs_id)) {
				return
			}
		}
	}
}

func (_gone_ecs_s *WatcherStorage) EcsItem(_gone_ecs_id ecs.Id) (any, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

type WatcherStorageI interface {
	AsWatcher(id ecs.Id) (Watcher, bool)
	ReleaseId(id ecs.Id) bool
}

func (_gone_ecs_e Watcher) Ref() ecs.Ref[Watcher] {
	return ecs.MakeRef[Watcher](_gone_ecs_e.Id)
}

func (_gone_ecs_e Watcher) RefFromId(_gone_ecs_id ecs.Id) ecs.Ref[Watcher] {
	return ecs.MakeRef[Watcher](_gone_ecs_id)
}

func (_gone_ecs_e Watcher) Dispose() {
	ecs.MakeRef[Watcher](_gone_ecs_e.Id).Dispose()
}

func (Watcher) EcsLoad(_gone_ecs_id ecs.Id) (Watcher, bool) {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *WatcherStorage:
		if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
			return Watcher{}, false
		}
		_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
		return Watcher{
			Archetype: ecs.Archetype{
				Id: _gone_ecs_id,
			},
			W: _gone_ecs_s.compWatched.At(_gone_ecs_loc),
		}, true
	case WatcherStorageI:
		return _gone_ecs_s.AsWatcher(_gone_ecs_id)
	}
	return Watcher{}, false
}

func (Watcher) EcsRelease(_gone_ecs_id ecs.Id) bool {
	switch _gone_ecs_s := ecs.StorageFor(_gone_ecs_id.GetWorld(), _gone_ecs_id.GetType()).(type) {
	case *WatcherStorage:
		return _gone_ecs_s.release(_gone_ecs_id)
	case WatcherStorageI:
		return _gone_ecs_s.ReleaseId(_gone_ecs_id)
	}
	return false
}

func (Watcher) EcsHeldBy(_gone_ecs_s any) bool {
	_, _gone_ecs_ok := _gone_ecs_s.(WatcherStorageI)
	return _gone_ecs_ok
}

func (_gone_ecs_s *WatcherStorage) AsWatcher(_gone_ecs_id ecs.Id) (Watcher, bool) {
	return _gone_ecs_s.load(_gone_ecs_id)
}

func (_gone_ecs_s *WatcherStorage) ReleaseId(_gone_ecs_id ecs.Id) bool {
	return _gone_ecs_s.release(_gone_ecs_id)
}

func (_gone_ecs_s *WatcherStorage) load(_gone_ecs_id ecs.Id) (Watcher, bool) {
	if !_gone_ecs_s.BaseStorage.IsCurrent(_gone_ecs_id) {
		return Watcher{}, false
	}
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	return Watcher{
		Archetype: ecs.Archetype{
			Id: _gone_ecs_id,
		},
		W: _gone_ecs_s.compWatched.At(_gone_ecs_loc),
	}, true
}

func (_gone_ecs_s *WatcherStorage) release(_gone_ecs_id ecs.Id) bool {
	_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
	if _gone_ecs_s.BaseStorage.FreeEntity(_gone_ecs_id) == 0 {
		return false
	}
	_gone_ecs_s.compWatched.FreeAt(_gone_ecs_loc)
	return true
}

func (_gone_ecs_s *WatcherStorage) Free(_gone_ecs_e Watcher) bool {
	return _gone_ecs_s.release(_gone_ecs_e.Id)
}

func (_gone_ecs_s *WatcherStorage) EcsCompact(_gone_ecs_perm []int) {
	ecs.CompactColumn(&_gone_ecs_s.compWatched, _gone_ecs_perm)
}

func (_gone_ecs_s *WatcherStorage) SaveFiltered(_gone_ecs_w ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	_gone_ecs_ids := make([]ecs.Id, 0, _gone_ecs_s.Len())
	for _gone_ecs_id := range _gone_ecs_s.EntityIds() {
		_gone_ecs_ids = append(_gone_ecs_ids, _gone_ecs_id)
	}
	_gone_ecs_saved := make([]ecs.Id, len(_gone_ecs_ids))
	for _gone_ecs_j, _gone_ecs_id := range _gone_ecs_ids {
		_gone_ecs_saved[_gone_ecs_j] = _gone_ecs_filter.Id(_gone_ecs_id)
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_saved); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Encode(_gone_ecs_s.SavedBlocks()); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_s *WatcherStorage) EcsLoadPrepareNamed(_gone_ecs_w ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved ecs.SaveStorage) (func(), error) {
	_gone_ecs_remap = _gone_ecs_remap.OrLocal()
	var _gone_ecs_ids []ecs.Id
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_ids); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	var _gone_ecs_blocks []int
	if _gone_ecs_err := _gone_ecs_w.Decode(&_gone_ecs_blocks); _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	for _, _gone_ecs_name := range _gone_ecs_saved.Components {
		switch _gone_ecs_name {
		default:
			if _gone_ecs_err := ecs.SkipMigrated(_gone_ecs_w, _gone_ecs_name); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	_gone_ecs_restored, _gone_ecs_err := _gone_ecs_s.BaseStorage.PrepareRestore(_gone_ecs_ids, _gone_ecs_blocks, _gone_ecs_remap)
	if _gone_ecs_err != nil {
		return nil, _gone_ecs_err
	}
	return func() {
		_gone_ecs_s.Reset()
		_gone_ecs_s.BaseStorage.CommitRestore(_gone_ecs_restored)
		for _, _gone_ecs_id := range _gone_ecs_ids {
			_gone_ecs_loc := _gone_ecs_s.Loc(_gone_ecs_id)
			_gone_ecs_s.compWatched.ReserveAt(_gone_ecs_loc)
		}
	}, nil
}

func (_gone_ecs_s *WatcherStorage) Reset() {
	_gone_ecs_s.FreeAll()
	_gone_ecs_s.compWatched.Clear()
}

var _DemoQueryDesc = &ecs.TypeDesc{
	Name:    "gone.test/demo.DemoQuery",
	Kind:    ecs.KindQuery,
	Version: 5,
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

func (_gone_ecs_q DemoQuery) EcsDesc() *ecs.TypeDesc {
	return _DemoQueryDesc
}

func (_gone_ecs_q DemoQuery) EcsFields() []any {
	return []any{_gone_ecs_q.Data, _gone_ecs_q.When}
}

func (_gone_ecs_q DemoQuery) EcsAccess() []ecs.Access {
	return []ecs.Access{{
		Component: "gone.test/demo.DemoComponent",
		Write:     true,
		Part:      false,
	}, {
		Component: "time.Time",
		Write:     true,
		Part:      false,
	}}
}

func EachDemoQuery(_gone_ecs_s0 *DemoEntityStorage, _gone_ecs_s1 *OverlayStorage) ecs.Seq[DemoQuery] {
	return func(_gone_ecs_yield func(DemoQuery) bool) {
		if _gone_ecs_s0 != nil {
			for _gone_ecs_e := range _gone_ecs_s0.Enum() {
				if !(_gone_ecs_e.Data == nil || _gone_ecs_e.When == nil) {
					if !_gone_ecs_yield(DemoQuery{
						Query: ecs.Query{
							Id: _gone_ecs_e.Id,
						},
						Data: _gone_ecs_e.Data,
						When: _gone_ecs_e.When,
					}) {
						return
					}
				}
			}
		}
		if _gone_ecs_s1 != nil {
			for _gone_ecs_e := range _gone_ecs_s1.Enum() {
				if !(_gone_ecs_e.Data == nil) {
					if !_gone_ecs_yield(DemoQuery{
						Query: ecs.Query{
							Id: _gone_ecs_e.Id,
						},
						Data: _gone_ecs_e.Data,
						When: nil,
					}) {
						return
					}
				}
			}
		}
	}
}

func EachDemoQueryIn(_gone_ecs_w ecs.WorldT) ecs.Seq[DemoQuery] {
	_gone_ecs_s0, _ := ecs.StorageFor(_gone_ecs_w, DemoEntity_Type.Id).(*DemoEntityStorage)
	_gone_ecs_s1, _ := ecs.StorageFor(_gone_ecs_w, Overlay_Type.Id).(*OverlayStorage)
	return EachDemoQuery(_gone_ecs_s0, _gone_ecs_s1)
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

func (_gone_ecs_q LabelQuery) EcsDesc() *ecs.TypeDesc {
	return _LabelQueryDesc
}

func (_gone_ecs_q LabelQuery) EcsFields() []any {
	return []any{_gone_ecs_q.Label}
}

func (_gone_ecs_q LabelQuery) EcsAccess() []ecs.Access {
	return []ecs.Access{{
		Component: "gone.test/demo/other.Label",
		Write:     true,
		Part:      false,
	}}
}

func EachLabelQuery(_gone_ecs_s0 *ButtonStorage, _gone_ecs_s1 *KnobStorage) ecs.Seq[LabelQuery] {
	return func(_gone_ecs_yield func(LabelQuery) bool) {
		if _gone_ecs_s0 != nil {
			for _gone_ecs_e := range _gone_ecs_s0.Enum() {
				if !(_gone_ecs_e.Label == nil) {
					if !_gone_ecs_yield(LabelQuery{
						Query: ecs.Query{
							Id: _gone_ecs_e.Id,
						},
						Label: &_gone_ecs_e.Label.BigLabel.Label,
					}) {
						return
					}
				}
			}
		}
		if _gone_ecs_s1 != nil {
			for _gone_ecs_e := range _gone_ecs_s1.Enum() {
				if !(_gone_ecs_e.Label == nil) {
					if !_gone_ecs_yield(LabelQuery{
						Query: ecs.Query{
							Id: _gone_ecs_e.Id,
						},
						Label: &_gone_ecs_e.Label.BigLabel.Label,
					}) {
						return
					}
				}
			}
		}
	}
}

func EachLabelQueryIn(_gone_ecs_w ecs.WorldT) ecs.Seq[LabelQuery] {
	_gone_ecs_s0, _ := ecs.StorageFor(_gone_ecs_w, Button_Type.Id).(*ButtonStorage)
	_gone_ecs_s1, _ := ecs.StorageFor(_gone_ecs_w, Knob_Type.Id).(*KnobStorage)
	return EachLabelQuery(_gone_ecs_s0, _gone_ecs_s1)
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

func (_gone_ecs_q ScreenQuery) EcsDesc() *ecs.TypeDesc {
	return _ScreenQueryDesc
}

func (_gone_ecs_q ScreenQuery) EcsFields() []any {
	return []any{_gone_ecs_q.View, _gone_ecs_q.Model}
}

func (_gone_ecs_q ScreenQuery) EcsAccess() []ecs.Access {
	return []ecs.Access{{
		Component: "gone.test/demo.ScreenView",
		Write:     true,
		Part:      false,
	}, {
		Component: "gone.test/demo.ScreenModel",
		Write:     true,
		Part:      false,
	}}
}

func EachScreenQuery(_gone_ecs_s0 *DeepScreenStorage, _gone_ecs_s1 *PlainScreenStorage, _gone_ecs_s2 *SubScreenStorage) ecs.Seq[ScreenQuery] {
	return func(_gone_ecs_yield func(ScreenQuery) bool) {
		if _gone_ecs_s0 != nil {
			for _gone_ecs_e := range _gone_ecs_s0.Enum() {
				if !(_gone_ecs_e.View == nil || _gone_ecs_e.Model == nil) {
					if !_gone_ecs_yield(ScreenQuery{
						Query: ecs.Query{
							Id: _gone_ecs_e.Id,
						},
						View:  &_gone_ecs_e.View.SubScreenView.ScreenView,
						Model: &_gone_ecs_e.Model.ScreenModel,
					}) {
						return
					}
				}
			}
		}
		if _gone_ecs_s1 != nil {
			for _gone_ecs_e := range _gone_ecs_s1.Enum() {
				if !(_gone_ecs_e.View == nil || _gone_ecs_e.Model == nil) {
					if !_gone_ecs_yield(ScreenQuery{
						Query: ecs.Query{
							Id: _gone_ecs_e.Id,
						},
						View:  _gone_ecs_e.View,
						Model: _gone_ecs_e.Model,
					}) {
						return
					}
				}
			}
		}
		if _gone_ecs_s2 != nil {
			for _gone_ecs_e := range _gone_ecs_s2.Enum() {
				if !(_gone_ecs_e.View == nil || _gone_ecs_e.Model == nil) {
					if !_gone_ecs_yield(ScreenQuery{
						Query: ecs.Query{
							Id: _gone_ecs_e.Id,
						},
						View:  &_gone_ecs_e.View.ScreenView,
						Model: &_gone_ecs_e.Model.ScreenModel,
					}) {
						return
					}
				}
			}
		}
	}
}

func EachScreenQueryIn(_gone_ecs_w ecs.WorldT) ecs.Seq[ScreenQuery] {
	_gone_ecs_s0, _ := ecs.StorageFor(_gone_ecs_w, DeepScreen_Type.Id).(*DeepScreenStorage)
	_gone_ecs_s1, _ := ecs.StorageFor(_gone_ecs_w, PlainScreen_Type.Id).(*PlainScreenStorage)
	_gone_ecs_s2, _ := ecs.StorageFor(_gone_ecs_w, SubScreen_Type.Id).(*SubScreenStorage)
	return EachScreenQuery(_gone_ecs_s0, _gone_ecs_s1, _gone_ecs_s2)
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

func (_gone_ecs_q SharedQuery) EcsDesc() *ecs.TypeDesc {
	return _SharedQueryDesc
}

func (_gone_ecs_q SharedQuery) EcsFields() []any {
	return []any{_gone_ecs_q.Pos}
}

func (_gone_ecs_q SharedQuery) EcsAccess() []ecs.Access {
	return []ecs.Access{{
		Component: "gone.test/demo.SharedPos",
		Write:     true,
		Part:      false,
	}}
}

func EachSharedQuery(_gone_ecs_s0 *AlphaStorage, _gone_ecs_s1 *BetaStorage) ecs.Seq[SharedQuery] {
	return func(_gone_ecs_yield func(SharedQuery) bool) {
		if _gone_ecs_s0 != nil {
			for _gone_ecs_e := range _gone_ecs_s0.Enum() {
				if !(_gone_ecs_e.Pos == nil) {
					if !_gone_ecs_yield(SharedQuery{
						Query: ecs.Query{
							Id: _gone_ecs_e.Id,
						},
						Pos: _gone_ecs_e.Pos,
					}) {
						return
					}
				}
			}
		}
		if _gone_ecs_s1 != nil {
			for _gone_ecs_e := range _gone_ecs_s1.Enum() {
				if !(_gone_ecs_e.Pos == nil) {
					if !_gone_ecs_yield(SharedQuery{
						Query: ecs.Query{
							Id: _gone_ecs_e.Id,
						},
						Pos: _gone_ecs_e.Pos,
					}) {
						return
					}
				}
			}
		}
	}
}

func EachSharedQueryIn(_gone_ecs_w ecs.WorldT) ecs.Seq[SharedQuery] {
	_gone_ecs_s0, _ := ecs.StorageFor(_gone_ecs_w, Alpha_Type.Id).(*AlphaStorage)
	_gone_ecs_s1, _ := ecs.StorageFor(_gone_ecs_w, Beta_Type.Id).(*BetaStorage)
	return EachSharedQuery(_gone_ecs_s0, _gone_ecs_s1)
}

var EcsPackage *ecs.Package

func RegisterWorld() {
	EcsPackage = ecs.RegisterPackage("gone.test/demo", []*ecs.TypeId{&_AlphaType, &_BetaType, &_ButtonType, &_DeepScreenType, &_DemoEntityType, &_ImportedDataType, &_KnobType, &_LinkerType, &_OverlayType, &_PairEntityType, &_PlainScreenType, &_ShadowEntityType, &_SquaddieType, &_SubScreenType, &_TempEntityType, &_WatcherType}, []*ecs.TypeDesc{_ClicksDesc, _DeepViewDesc, _DemoComponentDesc, _DemoLinkDesc, _FancyLabelDesc, _PairADesc, _PairBDesc, _RosterDesc, _ScreenLayoutDesc, _ScreenModelDesc, _ScreenViewDesc, _ShadowedDesc, _SharedPosDesc, _SquadDesc, _SubScreenModelDesc, _SubScreenViewDesc, _TempLinkDesc, _TrailDesc, _WatchedDesc, _AlphaDesc, _BetaDesc, _ButtonDesc, _DeepScreenDesc, _DemoEntityDesc, _ImportedDataDesc, _KnobDesc, _LinkerDesc, _OverlayDesc, _PairEntityDesc, _PlainScreenDesc, _ShadowEntityDesc, _SquaddieDesc, _SubScreenDesc, _TempEntityDesc, _WatcherDesc, _DemoQueryDesc, _LabelQueryDesc, _ScreenQueryDesc, _SharedQueryDesc})
	ecs.RegisterComponents(EcsPackage, []*ecs.TypeId{Clicks_Type, DeepView_Type, DemoComponent_Type, DemoLink_Type, FancyLabel_Type, PairA_Type, PairB_Type, Roster_Type, ScreenLayout_Type, ScreenModel_Type, ScreenView_Type, Shadowed_Type, SharedPos_Type, Squad_Type, SubScreenModel_Type, SubScreenView_Type, TempLink_Type, Trail_Type, Watched_Type})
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
	_gone_ecs_w := &DemoWorld{}
	ecs.ClaimWorld(_DemoWorldId, _gone_ecs_w)
	_gone_ecs_w.DemoEntity.SetWorld(_DemoWorldId)
	_gone_ecs_w.Watcher.SetWorld(_DemoWorldId)
	return _gone_ecs_w
}

func (_gone_ecs_w *DemoWorld) Destroy() {
	if !ecs.ReleaseWorld(_DemoWorldId, _gone_ecs_w) {
		return
	}
	_gone_ecs_w.DemoEntity.Reset()
	ecs.UnregisterStorage(_DemoWorldId, _gone_ecs_w.DemoEntity.TypeId(), &_gone_ecs_w.DemoEntity)
	_gone_ecs_w.Watcher.Reset()
	ecs.UnregisterStorage(_DemoWorldId, _gone_ecs_w.Watcher.TypeId(), &_gone_ecs_w.Watcher)
	ecs.DestroyStorages(_DemoWorldId)
}

func (_gone_ecs_w *DemoWorld) EcsWorldId() ecs.WorldT {
	return _DemoWorldId
}

func (_gone_ecs_w *DemoWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{_gone_ecs_w.DemoEntity.EcsSaveStorage(), _gone_ecs_w.Watcher.EcsSaveStorage()}
}

func (_gone_ecs_w *DemoWorld) EcsRemapEvents(_gone_ecs_fn func(ecs.Id) ecs.Id) {}

func (_gone_ecs_w *DemoWorld) EcsSave(_gone_ecs_enc ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	if _gone_ecs_err := _gone_ecs_w.DemoEntity.SaveFiltered(_gone_ecs_enc, _gone_ecs_filter); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Watcher.SaveFiltered(_gone_ecs_enc, _gone_ecs_filter); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_w *DemoWorld) EcsLoadNamed(_gone_ecs_dec ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved []ecs.SaveStorage) (func(), error) {
	_gone_ecs_seen := map[string]bool{}
	var _gone_ecs_commits []func()
	for _, _gone_ecs_st := range _gone_ecs_saved {
		if _gone_ecs_seen[_gone_ecs_st.Name] {
			return nil, ecs.ErrInvalidSave
		}
		_gone_ecs_seen[_gone_ecs_st.Name] = true
		switch _gone_ecs_st.Name {
		case "gone.test/demo.DemoEntity":
			_gone_ecs_commit, _gone_ecs_err := _gone_ecs_w.DemoEntity.EcsLoadPrepareNamed(_gone_ecs_dec, _gone_ecs_remap, _gone_ecs_st)
			if _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			_gone_ecs_commits = append(_gone_ecs_commits, _gone_ecs_commit)
		case "gone.test/demo.Watcher":
			_gone_ecs_commit, _gone_ecs_err := _gone_ecs_w.Watcher.EcsLoadPrepareNamed(_gone_ecs_dec, _gone_ecs_remap, _gone_ecs_st)
			if _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			_gone_ecs_commits = append(_gone_ecs_commits, _gone_ecs_commit)
		default:
			if _gone_ecs_err := ecs.SkipStorage(_gone_ecs_dec, _DemoWorldId, _gone_ecs_st); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_seen["gone.test/demo.DemoEntity"] {
		_gone_ecs_commits = append(_gone_ecs_commits, func() {
			_gone_ecs_w.DemoEntity.Reset()
		})
	}
	if !_gone_ecs_seen["gone.test/demo.Watcher"] {
		_gone_ecs_commits = append(_gone_ecs_commits, func() {
			_gone_ecs_w.Watcher.Reset()
		})
	}
	return func() {
		for _, _gone_ecs_commit := range _gone_ecs_commits {
			_gone_ecs_commit()
		}
	}, nil
}

func (_gone_ecs_w *DemoWorld) Save(_gone_ecs_enc ecs.Encoder) error {
	return ecs.Save(_gone_ecs_enc, _gone_ecs_w)
}

func (_gone_ecs_w *DemoWorld) Load(_gone_ecs_dec ecs.Decoder) error {
	return ecs.Load(_gone_ecs_dec, _gone_ecs_w)
}

var _LinkWorldId ecs.WorldT

func NewLinkWorld() *LinkWorld {
	_gone_ecs_w := &LinkWorld{}
	ecs.ClaimWorld(_LinkWorldId, _gone_ecs_w)
	_gone_ecs_w.Linker.SetWorld(_LinkWorldId)
	_gone_ecs_w.Squaddie.SetWorld(_LinkWorldId)
	return _gone_ecs_w
}

func (_gone_ecs_w *LinkWorld) Destroy() {
	if !ecs.ReleaseWorld(_LinkWorldId, _gone_ecs_w) {
		return
	}
	_gone_ecs_w.Linker.Reset()
	ecs.UnregisterStorage(_LinkWorldId, _gone_ecs_w.Linker.TypeId(), &_gone_ecs_w.Linker)
	_gone_ecs_w.Squaddie.Reset()
	ecs.UnregisterStorage(_LinkWorldId, _gone_ecs_w.Squaddie.TypeId(), &_gone_ecs_w.Squaddie)
	ecs.DestroyStorages(_LinkWorldId)
}

func (_gone_ecs_w *LinkWorld) EcsWorldId() ecs.WorldT {
	return _LinkWorldId
}

func (_gone_ecs_w *LinkWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{_gone_ecs_w.Linker.EcsSaveStorage(), _gone_ecs_w.Squaddie.EcsSaveStorage()}
}

func (_gone_ecs_w *LinkWorld) EcsRemapEvents(_gone_ecs_fn func(ecs.Id) ecs.Id) {}

func (_gone_ecs_w *LinkWorld) EcsSave(_gone_ecs_enc ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	if _gone_ecs_err := _gone_ecs_w.Linker.SaveFiltered(_gone_ecs_enc, _gone_ecs_filter); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Squaddie.SaveFiltered(_gone_ecs_enc, _gone_ecs_filter); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_w *LinkWorld) EcsLoadNamed(_gone_ecs_dec ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved []ecs.SaveStorage) (func(), error) {
	_gone_ecs_seen := map[string]bool{}
	var _gone_ecs_commits []func()
	for _, _gone_ecs_st := range _gone_ecs_saved {
		if _gone_ecs_seen[_gone_ecs_st.Name] {
			return nil, ecs.ErrInvalidSave
		}
		_gone_ecs_seen[_gone_ecs_st.Name] = true
		switch _gone_ecs_st.Name {
		case "gone.test/demo.Linker":
			_gone_ecs_commit, _gone_ecs_err := _gone_ecs_w.Linker.EcsLoadPrepareNamed(_gone_ecs_dec, _gone_ecs_remap, _gone_ecs_st)
			if _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			_gone_ecs_commits = append(_gone_ecs_commits, _gone_ecs_commit)
		case "gone.test/demo.Squaddie":
			_gone_ecs_commit, _gone_ecs_err := _gone_ecs_w.Squaddie.EcsLoadPrepareNamed(_gone_ecs_dec, _gone_ecs_remap, _gone_ecs_st)
			if _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			_gone_ecs_commits = append(_gone_ecs_commits, _gone_ecs_commit)
		default:
			if _gone_ecs_err := ecs.SkipStorage(_gone_ecs_dec, _LinkWorldId, _gone_ecs_st); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_seen["gone.test/demo.Linker"] {
		_gone_ecs_commits = append(_gone_ecs_commits, func() {
			_gone_ecs_w.Linker.Reset()
		})
	}
	if !_gone_ecs_seen["gone.test/demo.Squaddie"] {
		_gone_ecs_commits = append(_gone_ecs_commits, func() {
			_gone_ecs_w.Squaddie.Reset()
		})
	}
	return func() {
		for _, _gone_ecs_commit := range _gone_ecs_commits {
			_gone_ecs_commit()
		}
	}, nil
}

func (_gone_ecs_w *LinkWorld) Save(_gone_ecs_enc ecs.Encoder) error {
	return ecs.Save(_gone_ecs_enc, _gone_ecs_w)
}

func (_gone_ecs_w *LinkWorld) Load(_gone_ecs_dec ecs.Decoder) error {
	return ecs.Load(_gone_ecs_dec, _gone_ecs_w)
}

var _MultiWorldId ecs.WorldT

func NewMultiWorld() *MultiWorld {
	_gone_ecs_w := &MultiWorld{}
	ecs.ClaimWorld(_MultiWorldId, _gone_ecs_w)
	_gone_ecs_w.Alpha.SetWorld(_MultiWorldId)
	_gone_ecs_w.Beta.SetWorld(_MultiWorldId)
	return _gone_ecs_w
}

func (_gone_ecs_w *MultiWorld) Destroy() {
	if !ecs.ReleaseWorld(_MultiWorldId, _gone_ecs_w) {
		return
	}
	_gone_ecs_w.Alpha.Reset()
	ecs.UnregisterStorage(_MultiWorldId, _gone_ecs_w.Alpha.TypeId(), &_gone_ecs_w.Alpha)
	_gone_ecs_w.Beta.Reset()
	ecs.UnregisterStorage(_MultiWorldId, _gone_ecs_w.Beta.TypeId(), &_gone_ecs_w.Beta)
	ecs.DestroyStorages(_MultiWorldId)
}

func (_gone_ecs_w *MultiWorld) EcsWorldId() ecs.WorldT {
	return _MultiWorldId
}

func (_gone_ecs_w *MultiWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{_gone_ecs_w.Alpha.EcsSaveStorage(), _gone_ecs_w.Beta.EcsSaveStorage()}
}

func (_gone_ecs_w *MultiWorld) EcsRemapEvents(_gone_ecs_fn func(ecs.Id) ecs.Id) {}

func (_gone_ecs_w *MultiWorld) EcsSave(_gone_ecs_enc ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	if _gone_ecs_err := _gone_ecs_w.Alpha.SaveFiltered(_gone_ecs_enc, _gone_ecs_filter); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Beta.SaveFiltered(_gone_ecs_enc, _gone_ecs_filter); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_w *MultiWorld) EcsLoadNamed(_gone_ecs_dec ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved []ecs.SaveStorage) (func(), error) {
	_gone_ecs_seen := map[string]bool{}
	var _gone_ecs_commits []func()
	for _, _gone_ecs_st := range _gone_ecs_saved {
		if _gone_ecs_seen[_gone_ecs_st.Name] {
			return nil, ecs.ErrInvalidSave
		}
		_gone_ecs_seen[_gone_ecs_st.Name] = true
		switch _gone_ecs_st.Name {
		case "gone.test/demo.Alpha":
			_gone_ecs_commit, _gone_ecs_err := _gone_ecs_w.Alpha.EcsLoadPrepareNamed(_gone_ecs_dec, _gone_ecs_remap, _gone_ecs_st)
			if _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			_gone_ecs_commits = append(_gone_ecs_commits, _gone_ecs_commit)
		case "gone.test/demo.Beta":
			_gone_ecs_commit, _gone_ecs_err := _gone_ecs_w.Beta.EcsLoadPrepareNamed(_gone_ecs_dec, _gone_ecs_remap, _gone_ecs_st)
			if _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			_gone_ecs_commits = append(_gone_ecs_commits, _gone_ecs_commit)
		default:
			if _gone_ecs_err := ecs.SkipStorage(_gone_ecs_dec, _MultiWorldId, _gone_ecs_st); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_seen["gone.test/demo.Alpha"] {
		_gone_ecs_commits = append(_gone_ecs_commits, func() {
			_gone_ecs_w.Alpha.Reset()
		})
	}
	if !_gone_ecs_seen["gone.test/demo.Beta"] {
		_gone_ecs_commits = append(_gone_ecs_commits, func() {
			_gone_ecs_w.Beta.Reset()
		})
	}
	return func() {
		for _, _gone_ecs_commit := range _gone_ecs_commits {
			_gone_ecs_commit()
		}
	}, nil
}

func (_gone_ecs_w *MultiWorld) Save(_gone_ecs_enc ecs.Encoder) error {
	return ecs.Save(_gone_ecs_enc, _gone_ecs_w)
}

func (_gone_ecs_w *MultiWorld) Load(_gone_ecs_dec ecs.Decoder) error {
	return ecs.Load(_gone_ecs_dec, _gone_ecs_w)
}

var _OverlayWorldId ecs.WorldT

func NewOverlayWorld() *OverlayWorld {
	_gone_ecs_w := &OverlayWorld{}
	ecs.ClaimWorld(_OverlayWorldId, _gone_ecs_w)
	_gone_ecs_w.Overlay.SetWorld(_OverlayWorldId)
	return _gone_ecs_w
}

func (_gone_ecs_w *OverlayWorld) Destroy() {
	if !ecs.ReleaseWorld(_OverlayWorldId, _gone_ecs_w) {
		return
	}
	_gone_ecs_w.Overlay.Reset()
	ecs.UnregisterStorage(_OverlayWorldId, _gone_ecs_w.Overlay.TypeId(), &_gone_ecs_w.Overlay)
	ecs.DestroyStorages(_OverlayWorldId)
}

func (_gone_ecs_w *OverlayWorld) EcsWorldId() ecs.WorldT {
	return _OverlayWorldId
}

func (_gone_ecs_w *OverlayWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{_gone_ecs_w.Overlay.EcsSaveStorage()}
}

func (_gone_ecs_w *OverlayWorld) EcsRemapEvents(_gone_ecs_fn func(ecs.Id) ecs.Id) {}

func (_gone_ecs_w *OverlayWorld) EcsSave(_gone_ecs_enc ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	if _gone_ecs_err := _gone_ecs_w.Overlay.SaveFiltered(_gone_ecs_enc, _gone_ecs_filter); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_w *OverlayWorld) EcsLoadNamed(_gone_ecs_dec ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved []ecs.SaveStorage) (func(), error) {
	_gone_ecs_seen := map[string]bool{}
	var _gone_ecs_commits []func()
	for _, _gone_ecs_st := range _gone_ecs_saved {
		if _gone_ecs_seen[_gone_ecs_st.Name] {
			return nil, ecs.ErrInvalidSave
		}
		_gone_ecs_seen[_gone_ecs_st.Name] = true
		switch _gone_ecs_st.Name {
		case "gone.test/demo.Overlay":
			_gone_ecs_commit, _gone_ecs_err := _gone_ecs_w.Overlay.EcsLoadPrepareNamed(_gone_ecs_dec, _gone_ecs_remap, _gone_ecs_st)
			if _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			_gone_ecs_commits = append(_gone_ecs_commits, _gone_ecs_commit)
		default:
			if _gone_ecs_err := ecs.SkipStorage(_gone_ecs_dec, _OverlayWorldId, _gone_ecs_st); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_seen["gone.test/demo.Overlay"] {
		_gone_ecs_commits = append(_gone_ecs_commits, func() {
			_gone_ecs_w.Overlay.Reset()
		})
	}
	return func() {
		for _, _gone_ecs_commit := range _gone_ecs_commits {
			_gone_ecs_commit()
		}
	}, nil
}

func (_gone_ecs_w *OverlayWorld) Save(_gone_ecs_enc ecs.Encoder) error {
	return ecs.Save(_gone_ecs_enc, _gone_ecs_w)
}

func (_gone_ecs_w *OverlayWorld) Load(_gone_ecs_dec ecs.Decoder) error {
	return ecs.Load(_gone_ecs_dec, _gone_ecs_w)
}

var _ScreenWorldId ecs.WorldT

func NewScreenWorld() *ScreenWorld {
	_gone_ecs_w := &ScreenWorld{}
	ecs.ClaimWorld(_ScreenWorldId, _gone_ecs_w)
	_gone_ecs_w.PlainScreen.SetWorld(_ScreenWorldId)
	_gone_ecs_w.SubScreen.SetWorld(_ScreenWorldId)
	_gone_ecs_w.DeepScreen.SetWorld(_ScreenWorldId)
	return _gone_ecs_w
}

func (_gone_ecs_w *ScreenWorld) Destroy() {
	if !ecs.ReleaseWorld(_ScreenWorldId, _gone_ecs_w) {
		return
	}
	_gone_ecs_w.PlainScreen.Reset()
	ecs.UnregisterStorage(_ScreenWorldId, _gone_ecs_w.PlainScreen.TypeId(), &_gone_ecs_w.PlainScreen)
	_gone_ecs_w.SubScreen.Reset()
	ecs.UnregisterStorage(_ScreenWorldId, _gone_ecs_w.SubScreen.TypeId(), &_gone_ecs_w.SubScreen)
	_gone_ecs_w.DeepScreen.Reset()
	ecs.UnregisterStorage(_ScreenWorldId, _gone_ecs_w.DeepScreen.TypeId(), &_gone_ecs_w.DeepScreen)
	ecs.DestroyStorages(_ScreenWorldId)
}

func (_gone_ecs_w *ScreenWorld) EcsWorldId() ecs.WorldT {
	return _ScreenWorldId
}

func (_gone_ecs_w *ScreenWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{_gone_ecs_w.PlainScreen.EcsSaveStorage(), _gone_ecs_w.SubScreen.EcsSaveStorage(), _gone_ecs_w.DeepScreen.EcsSaveStorage()}
}

func (_gone_ecs_w *ScreenWorld) EcsRemapEvents(_gone_ecs_fn func(ecs.Id) ecs.Id) {}

func (_gone_ecs_w *ScreenWorld) EcsSave(_gone_ecs_enc ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	if _gone_ecs_err := _gone_ecs_w.PlainScreen.SaveFiltered(_gone_ecs_enc, _gone_ecs_filter); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.SubScreen.SaveFiltered(_gone_ecs_enc, _gone_ecs_filter); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.DeepScreen.SaveFiltered(_gone_ecs_enc, _gone_ecs_filter); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_w *ScreenWorld) EcsLoadNamed(_gone_ecs_dec ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved []ecs.SaveStorage) (func(), error) {
	_gone_ecs_seen := map[string]bool{}
	var _gone_ecs_commits []func()
	for _, _gone_ecs_st := range _gone_ecs_saved {
		if _gone_ecs_seen[_gone_ecs_st.Name] {
			return nil, ecs.ErrInvalidSave
		}
		_gone_ecs_seen[_gone_ecs_st.Name] = true
		switch _gone_ecs_st.Name {
		case "gone.test/demo.PlainScreen":
			_gone_ecs_commit, _gone_ecs_err := _gone_ecs_w.PlainScreen.EcsLoadPrepareNamed(_gone_ecs_dec, _gone_ecs_remap, _gone_ecs_st)
			if _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			_gone_ecs_commits = append(_gone_ecs_commits, _gone_ecs_commit)
		case "gone.test/demo.SubScreen":
			_gone_ecs_commit, _gone_ecs_err := _gone_ecs_w.SubScreen.EcsLoadPrepareNamed(_gone_ecs_dec, _gone_ecs_remap, _gone_ecs_st)
			if _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			_gone_ecs_commits = append(_gone_ecs_commits, _gone_ecs_commit)
		case "gone.test/demo.DeepScreen":
			_gone_ecs_commit, _gone_ecs_err := _gone_ecs_w.DeepScreen.EcsLoadPrepareNamed(_gone_ecs_dec, _gone_ecs_remap, _gone_ecs_st)
			if _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			_gone_ecs_commits = append(_gone_ecs_commits, _gone_ecs_commit)
		default:
			if _gone_ecs_err := ecs.SkipStorage(_gone_ecs_dec, _ScreenWorldId, _gone_ecs_st); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_seen["gone.test/demo.PlainScreen"] {
		_gone_ecs_commits = append(_gone_ecs_commits, func() {
			_gone_ecs_w.PlainScreen.Reset()
		})
	}
	if !_gone_ecs_seen["gone.test/demo.SubScreen"] {
		_gone_ecs_commits = append(_gone_ecs_commits, func() {
			_gone_ecs_w.SubScreen.Reset()
		})
	}
	if !_gone_ecs_seen["gone.test/demo.DeepScreen"] {
		_gone_ecs_commits = append(_gone_ecs_commits, func() {
			_gone_ecs_w.DeepScreen.Reset()
		})
	}
	return func() {
		for _, _gone_ecs_commit := range _gone_ecs_commits {
			_gone_ecs_commit()
		}
	}, nil
}

func (_gone_ecs_w *ScreenWorld) Save(_gone_ecs_enc ecs.Encoder) error {
	return ecs.Save(_gone_ecs_enc, _gone_ecs_w)
}

func (_gone_ecs_w *ScreenWorld) Load(_gone_ecs_dec ecs.Decoder) error {
	return ecs.Load(_gone_ecs_dec, _gone_ecs_w)
}

var _WidgetsWorldId ecs.WorldT

func NewWidgetsWorld() *WidgetsWorld {
	_gone_ecs_w := &WidgetsWorld{}
	ecs.ClaimWorld(_WidgetsWorldId, _gone_ecs_w)
	_gone_ecs_w.Button.SetWorld(_WidgetsWorldId)
	_gone_ecs_w.Knob.SetWorld(_WidgetsWorldId)
	return _gone_ecs_w
}

func (_gone_ecs_w *WidgetsWorld) Destroy() {
	if !ecs.ReleaseWorld(_WidgetsWorldId, _gone_ecs_w) {
		return
	}
	_gone_ecs_w.Button.Reset()
	ecs.UnregisterStorage(_WidgetsWorldId, _gone_ecs_w.Button.TypeId(), &_gone_ecs_w.Button)
	_gone_ecs_w.Knob.Reset()
	ecs.UnregisterStorage(_WidgetsWorldId, _gone_ecs_w.Knob.TypeId(), &_gone_ecs_w.Knob)
	ecs.DestroyStorages(_WidgetsWorldId)
}

func (_gone_ecs_w *WidgetsWorld) EcsWorldId() ecs.WorldT {
	return _WidgetsWorldId
}

func (_gone_ecs_w *WidgetsWorld) EcsStorages() []ecs.SaveStorage {
	return []ecs.SaveStorage{_gone_ecs_w.Button.EcsSaveStorage(), _gone_ecs_w.Knob.EcsSaveStorage()}
}

func (_gone_ecs_w *WidgetsWorld) EcsRemapEvents(_gone_ecs_fn func(ecs.Id) ecs.Id) {}

func (_gone_ecs_w *WidgetsWorld) EcsSave(_gone_ecs_enc ecs.Encoder, _gone_ecs_filter *ecs.SaveFilter) error {
	if _gone_ecs_err := _gone_ecs_w.Button.SaveFiltered(_gone_ecs_enc, _gone_ecs_filter); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	if _gone_ecs_err := _gone_ecs_w.Knob.SaveFiltered(_gone_ecs_enc, _gone_ecs_filter); _gone_ecs_err != nil {
		return _gone_ecs_err
	}
	return nil
}

func (_gone_ecs_w *WidgetsWorld) EcsLoadNamed(_gone_ecs_dec ecs.Decoder, _gone_ecs_remap *ecs.IdRemap, _gone_ecs_saved []ecs.SaveStorage) (func(), error) {
	_gone_ecs_seen := map[string]bool{}
	var _gone_ecs_commits []func()
	for _, _gone_ecs_st := range _gone_ecs_saved {
		if _gone_ecs_seen[_gone_ecs_st.Name] {
			return nil, ecs.ErrInvalidSave
		}
		_gone_ecs_seen[_gone_ecs_st.Name] = true
		switch _gone_ecs_st.Name {
		case "gone.test/demo.Button":
			_gone_ecs_commit, _gone_ecs_err := _gone_ecs_w.Button.EcsLoadPrepareNamed(_gone_ecs_dec, _gone_ecs_remap, _gone_ecs_st)
			if _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			_gone_ecs_commits = append(_gone_ecs_commits, _gone_ecs_commit)
		case "gone.test/demo.Knob":
			_gone_ecs_commit, _gone_ecs_err := _gone_ecs_w.Knob.EcsLoadPrepareNamed(_gone_ecs_dec, _gone_ecs_remap, _gone_ecs_st)
			if _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
			_gone_ecs_commits = append(_gone_ecs_commits, _gone_ecs_commit)
		default:
			if _gone_ecs_err := ecs.SkipStorage(_gone_ecs_dec, _WidgetsWorldId, _gone_ecs_st); _gone_ecs_err != nil {
				return nil, _gone_ecs_err
			}
		}
	}
	if !_gone_ecs_seen["gone.test/demo.Button"] {
		_gone_ecs_commits = append(_gone_ecs_commits, func() {
			_gone_ecs_w.Button.Reset()
		})
	}
	if !_gone_ecs_seen["gone.test/demo.Knob"] {
		_gone_ecs_commits = append(_gone_ecs_commits, func() {
			_gone_ecs_w.Knob.Reset()
		})
	}
	return func() {
		for _, _gone_ecs_commit := range _gone_ecs_commits {
			_gone_ecs_commit()
		}
	}, nil
}

func (_gone_ecs_w *WidgetsWorld) Save(_gone_ecs_enc ecs.Encoder) error {
	return ecs.Save(_gone_ecs_enc, _gone_ecs_w)
}

func (_gone_ecs_w *WidgetsWorld) Load(_gone_ecs_dec ecs.Decoder) error {
	return ecs.Load(_gone_ecs_dec, _gone_ecs_w)
}

func (_gone_ecs_e DemoEntity) Gold() int {
	return _gone_ecs_e.Data.Gold
}

func (_gone_ecs_e DemoEntity) SetGold(_gone_ecs_v int) {
	_gone_ecs_e.Data.Gold = _gone_ecs_v
}

func (_gone_ecs_e ImportedData) Value() int {
	return _gone_ecs_e.Data.Value
}

func (_gone_ecs_e ImportedData) SetValue(_gone_ecs_v int) {
	_gone_ecs_e.Data.Value = _gone_ecs_v
}

func (_gone_ecs_e ImportedData) Kind() _gone__types.Kind {
	return _gone_ecs_e.Data.Kind
}

func (_gone_ecs_e ImportedData) SetKind(_gone_ecs_v _gone__types.Kind) {
	_gone_ecs_e.Data.Kind = _gone_ecs_v
}

func (_gone_ecs_e Linker) To() DemoEntity {
	return _gone_ecs_e.Link.To.Get()
}

func (_gone_ecs_e Linker) ToRef() ecs.Ref[DemoEntity] {
	return _gone_ecs_e.Link.To
}

func (_gone_ecs_e Linker) WithTo(_gone_ecs_fn func(DemoEntity)) bool {
	return _gone_ecs_e.Link.To.With(_gone_ecs_fn)
}

func (_gone_ecs_e Linker) SetTo(_gone_ecs_v ecs.Ref[DemoEntity]) {
	_gone_ecs_e.Link.To = _gone_ecs_v
}

func (_gone_ecs_e *Linker) DisposeTo() {
	_gone_ecs_e.Link.To = _gone_ecs_e.Link.To.Dispose()
}

func (_gone_ecs_e Linker) ResetTo() {
	_gone_ecs_e.Link.To.Id = ecs.InvalidId
}

func (_gone_ecs_e Linker) Gen() DemoEntity {
	return _gone_ecs_e.Link.Gen.Get()
}

func (_gone_ecs_e Linker) GenRef() ecs.Ref[DemoEntity] {
	return _gone_ecs_e.Link.Gen
}

func (_gone_ecs_e Linker) WithGen(_gone_ecs_fn func(DemoEntity)) bool {
	return _gone_ecs_e.Link.Gen.With(_gone_ecs_fn)
}

func (_gone_ecs_e Linker) SetGen(_gone_ecs_v ecs.Ref[DemoEntity]) {
	_gone_ecs_e.Link.Gen = _gone_ecs_v
}

func (_gone_ecs_e *Linker) DisposeGen() {
	_gone_ecs_e.Link.Gen = _gone_ecs_e.Link.Gen.Dispose()
}

func (_gone_ecs_e Linker) ResetGen() {
	_gone_ecs_e.Link.Gen.Id = ecs.InvalidId
}

func (_gone_ecs_e Linker) Gens() []ecs.Ref[DemoEntity] {
	return _gone_ecs_e.Link.Gens
}

func (_gone_ecs_e Linker) GensSeq() ecs.Seq[DemoEntity] {
	return func(_gone_ecs_yield func(DemoEntity) bool) {
		for _, _gone_ecs_u := range _gone_ecs_e.Link.Gens {
			if !_gone_ecs_yield(_gone_ecs_u.Get()) {
				return
			}
		}
	}
}

func (_gone_ecs_e Linker) GetGens(_gone_ecs_i int) DemoEntity {
	return _gone_ecs_e.Link.Gens[_gone_ecs_i].Get()
}

func (_gone_ecs_e Linker) GetGensRef(_gone_ecs_i int) ecs.Ref[DemoEntity] {
	return _gone_ecs_e.Link.Gens[_gone_ecs_i]
}

func (_gone_ecs_e Linker) SetGens(_gone_ecs_i int, _gone_ecs_v ecs.Ref[DemoEntity]) {
	_gone_ecs_e.Link.Gens[_gone_ecs_i] = _gone_ecs_v
}

func (_gone_ecs_e Linker) AppendGens(_gone_ecs_v ecs.Ref[DemoEntity]) {
	_gone_ecs_e.Link.Gens = append(_gone_ecs_e.Link.Gens, _gone_ecs_v)
}

func (_gone_ecs_e Linker) DeleteGens(_gone_ecs_v ecs.Ref[DemoEntity]) bool {
	_gone_ecs_r := _gone_ecs_e.Link.Gens
	for _gone_ecs_i := range _gone_ecs_r {
		if _gone_ecs_r[_gone_ecs_i].Id == _gone_ecs_v.Id {
			_gone_ecs_e.Link.Gens = append(_gone_ecs_r[:_gone_ecs_i], _gone_ecs_r[_gone_ecs_i+1:]...)
			return true
		}
	}
	return false
}

func (_gone_ecs_e Linker) ResetGens(_gone_ecs_v []ecs.Ref[DemoEntity]) {
	_gone_ecs_e.Link.Gens = _gone_ecs_v
}

func (_gone_ecs_e Overlay) Gold() int {
	return _gone_ecs_e.Data.Gold
}

func (_gone_ecs_e Overlay) SetGold(_gone_ecs_v int) {
	_gone_ecs_e.Data.Gold = _gone_ecs_v
}

func (_gone_ecs_q DemoQuery) Gold() int {
	return _gone_ecs_q.Data.Gold
}

func (_gone_ecs_q DemoQuery) SetGold(_gone_ecs_v int) {
	_gone_ecs_q.Data.Gold = _gone_ecs_v
}

func (_gone_ecs_e *TempLink) ClearSaveRefs() {
	_gone_ecs_e.EcsRemapIds(func(ecs.Id) ecs.Id {
		return ecs.InvalidId
	})
}

func (_gone_ecs_e *Watched) ClearSaveRefs() {
	_gone_ecs_e.EcsRemapIds(func(ecs.Id) ecs.Id {
		return ecs.InvalidId
	})
}

func (_gone_ecs_e TempEntity) ClearSaveRefs() {
	if _gone_ecs_e.Link != nil {
		_gone_ecs_e.Link.ClearSaveRefs()
	}
}

func (_gone_ecs_s *TempEntityStorage) ClearSaveRefs() {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_e.ClearSaveRefs()
	}
}

func (_gone_ecs_e Watcher) ClearSaveRefs() {
	if _gone_ecs_e.W != nil {
		_gone_ecs_e.W.ClearSaveRefs()
	}
}

func (_gone_ecs_s *WatcherStorage) ClearSaveRefs() {
	for _gone_ecs_e := range _gone_ecs_s.Enum() {
		_gone_ecs_e.ClearSaveRefs()
	}
}

func (_gone_ecs_c *DemoLink) EcsRemapIds(_gone_ecs_fn func(ecs.Id) ecs.Id) {
	_gone_ecs_c.To.Id = _gone_ecs_fn(_gone_ecs_c.To.Id)
	_gone_ecs_c.Gen.Id = _gone_ecs_fn(_gone_ecs_c.Gen.Id)
	for _gone_ecs_i0 := range _gone_ecs_c.Gens {
		_gone_ecs_c.Gens[_gone_ecs_i0].Id = _gone_ecs_fn(_gone_ecs_c.Gens[_gone_ecs_i0].Id)
	}
}

func (_gone_ecs_c *DemoLink) EcsCloneIds() {
	_gone_ecs_c.Gens = ecs.CloneSlice(_gone_ecs_c.Gens)
}

func (_gone_ecs_c *DemoLinkDto) EcsRemapIds(_gone_ecs_fn func(ecs.Id) ecs.Id) {
	_gone_ecs_c.To.Id = _gone_ecs_fn(_gone_ecs_c.To.Id)
	_gone_ecs_c.Gen.Id = _gone_ecs_fn(_gone_ecs_c.Gen.Id)
}

func (_gone_ecs_c *DemoLinkDto) EcsCloneIds() {}

func (_gone_ecs_c *TempLink) EcsRemapIds(_gone_ecs_fn func(ecs.Id) ecs.Id) {
	_gone_ecs_c.To.Id = _gone_ecs_fn(_gone_ecs_c.To.Id)
}

func (_gone_ecs_c *TempLink) EcsCloneIds() {}

func (_gone_ecs_c *Watched) EcsRemapIds(_gone_ecs_fn func(ecs.Id) ecs.Id) {
	_gone_ecs_c.Things.EcsRemapIds(_gone_ecs_fn)
}

func (_gone_ecs_c *Watched) EcsCloneIds() {
	_gone_ecs_c.Things.EcsCloneIds()
}

func (_gone_ecs_s *LinkerStorage) EcsRemapIds(_gone_ecs_fn func(ecs.Id) ecs.Id) {
	for _gone_ecs_c := range _gone_ecs_s.compDemoLink.All() {
		_gone_ecs_c.EcsRemapIds(_gone_ecs_fn)
	}
}

func (_gone_ecs_s *TempEntityStorage) EcsRemapIds(_gone_ecs_fn func(ecs.Id) ecs.Id) {
	for _gone_ecs_c := range _gone_ecs_s.compTempLink.All() {
		_gone_ecs_c.EcsRemapIds(_gone_ecs_fn)
	}
}

func (_gone_ecs_s *WatcherStorage) EcsRemapIds(_gone_ecs_fn func(ecs.Id) ecs.Id) {
	for _gone_ecs_c := range _gone_ecs_s.compWatched.All() {
		_gone_ecs_c.EcsRemapIds(_gone_ecs_fn)
	}
}

type lazy_data_DemoLazy struct {
	_count lazy.Of[int]
	_items lazy.Of[[]string]
	_name  lazy.Of[string]
	_pair  lazy.Of2[string, int]
}

func (_gone_lazy_lo *DemoLazy) lazy_data_init() {
	_gone_lazy_lo._count = lazy.NewRefFn((*DemoLazy).lazy_Count)
	_gone_lazy_lo._items = lazy.NewRefFn((*DemoLazy).lazy_Items)
	_gone_lazy_lo._name = lazy.NewRefFn((*DemoLazy).lazy_Name)
	_gone_lazy_lo._pair = lazy.New2RefFn((*DemoLazy).lazy_Pair)
}

func (_gone_lazy_lo *DemoLazy) Count() int {
	return _gone_lazy_lo._count.Value(_gone_lazy_lo)
}

func (_gone_lazy_lo *DemoLazy) CountRef() *int {
	return _gone_lazy_lo._count.ValueRef(_gone_lazy_lo)
}

func (_gone_lazy_lo *DemoLazy) SetCount(_gone_lazy_value int) {
	_gone_lazy_lo._count.(lazy.OfM[int]).SetValue(_gone_lazy_value)
}

func (_gone_lazy_lo *DemoLazy) ResetCount() {
	_gone_lazy_lo._count.Reset()
}

func (_gone_lazy_lo *DemoLazy) Items() []string {
	return _gone_lazy_lo._items.Value(_gone_lazy_lo)
}

func (_gone_lazy_lo *DemoLazy) ItemsSeq() func(yield func(string) bool) {
	return func(_gone_lazy_yield func(string) bool) {
		for _, _gone_lazy_v := range _gone_lazy_lo.Items() {
			if !_gone_lazy_yield(_gone_lazy_v) {
				return
			}
		}
	}
}

func (_gone_lazy_lo *DemoLazy) ResetItems() {
	_gone_lazy_lo._items.Reset()
}

func (_gone_lazy_lo *DemoLazy) Name() string {
	return _gone_lazy_lo._name.Value(_gone_lazy_lo)
}

func (_gone_lazy_lo *DemoLazy) ResetName() {
	_gone_lazy_lo._name.Reset()
}

func (_gone_lazy_lo *DemoLazy) Pair() (string, int) {
	return _gone_lazy_lo._pair.Value(_gone_lazy_lo)
}

func (_gone_lazy_lo *DemoLazy) SetPair(_gone_lazy_value1 string, _gone_lazy_value2 int) {
	_gone_lazy_lo._pair.(lazy.Of2M[string, int]).SetValue(_gone_lazy_value1, _gone_lazy_value2)
}

func (_gone_lazy_lo *DemoLazy) ResetPair() {
	_gone_lazy_lo._pair.Reset()
}
